package auth

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func workspaceLoginFile(t *testing.T, member, workspace, token string) string {
	t.Helper()
	return writeCodexAuthFile(t, t.TempDir(), map[string]any{
		"access_token": unsignedJWT(map[string]any{
			"sub": member, "chatgpt_account_id": workspace, "email": "free@example.com",
			"https://api.openai.com/auth": map[string]any{"chatgpt_account_name": "unverified", "chatgpt_plan_type": "team"},
		}), "refresh_token": token,
	})
}

func signInWorkspace(t *testing.T, m *SIWCManager, target string) (AccountSummary, error) {
	t.Helper()
	return m.StartSignInWithMode(t.Context(), target, false, AuthModeCodex, func(raw string) error {
		u, err := url.Parse(raw)
		if err != nil {
			return err
		}
		if u.Query().Has("prompt") {
			t.Error("changed the default OAuth prompt")
		}
		resp, err := http.Get(q2callback(u.Query()))
		if err != nil {
			return err
		}
		return resp.Body.Close()
	})
}

func TestCodexWorkspaceOAuthAndImport(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)
	m.SetCodexCallbackAddrForTest("127.0.0.1:0")
	login := func(workspace, target string) (AccountSummary, error) {
		issuer.mu.Lock()
		issuer.workspaceID = workspace
		issuer.mu.Unlock()
		return signInWorkspace(t, m, target)
	}
	a, err := login("workspace-a", "")
	if err != nil || a.UpdatedExisting || !a.Active || a.WorkspaceName != "Test Workspace" {
		t.Fatalf("first login: %+v %v", a, err)
	}
	b, err := login("workspace-b", "")
	if err != nil || b.ID == a.ID || b.Active || b.Disabled || b.Priority <= a.Priority || b.WorkspaceTag == a.WorkspaceTag {
		t.Fatalf("second login: %+v %v", b, err)
	}
	if _, err := m.SetWorkspaceLabel(a.ID, "  研发部  "); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetAccountEnabled(a.ID, false); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"", a.ID} {
		updated, err := login("workspace-a", target)
		if err != nil || updated.ID != a.ID || !updated.UpdatedExisting || !updated.Disabled || updated.WorkspaceLabel != "研发部" {
			t.Fatalf("update: %+v %v", updated, err)
		}
	}
	updated, err := m.ImportCodexAuthFile(workspaceLoginFile(t, "codex-user-1", "workspace-a", "only-a"))
	if err != nil || updated.ID != a.ID || !updated.UpdatedExisting || updated.WorkspaceName != "Test Workspace" || updated.Priority != a.Priority {
		t.Fatalf("cross-update: %+v %v", updated, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := login("workspace-b", a.ID); err == nil {
		t.Fatal("reauthorization changed workspace")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("mismatched grant changed the store")
	}
	rows := readStoreAccounts(t, path)
	if len(rows) != 2 || rows[0].RefreshToken != "only-a" || rows[1].RefreshToken != "rt_codex_1" {
		t.Fatal("credentials not isolated")
	}
	list, err := m.List()
	if err != nil || len(list) != 2 || list[0].UpdatedExisting || list[1].WorkspaceLabel != "" {
		t.Fatal("unexpected list after login")
	}
	raw, _ := json.Marshal(list)
	for _, secret := range []string{"workspace-a", "workspace-b", "codex-user-1", "only-a", "rt_codex_1"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("summary leaked upstream identity or credentials")
		}
	}
}

func TestCodexWorkspaceLegacyAndModes(t *testing.T) {
	m, path := newPoolManager(t)
	old := poolAccount("chatgpt-codex-old", 8, true, time.Now())
	old.ChatGPTAccountID, old.WorkspaceLabel = "", "旧记录"
	siwc := old
	siwc.AuthMode, siwc.ID, siwc.Active = "", "legacy-siwc", false
	seedPoolAccounts(t, path, PoolConfig{}, siwc, old)
	in := old
	in.ChatGPTAccountID, in.AccessToken = "workspace-a", "new-grant"
	if _, err := m.saveLogin(t.Context(), in, ""); err == nil {
		t.Fatal("ordinary login silently bound a legacy row")
	}
	if _, err := m.saveLogin(t.Context(), in, siwc.ID); err == nil {
		t.Fatal("cross-mode reauthorization")
	}
	if _, err := m.saveLogin(t.Context(), in, "removed"); err == nil {
		t.Fatal("deleted target recreated")
	}
	got, err := m.saveLogin(t.Context(), in, old.ID)
	if err != nil || got.ID != old.ID || got.WorkspaceMissing || got.WorkspaceLabel != old.WorkspaceLabel {
		t.Fatalf("explicit legacy binding: %+v %v", got, err)
	}
	if _, err := m.saveLogin(t.Context(), in, ""); err != nil {
		t.Fatal(err)
	}
	other := in
	other.Subject = "another-member"
	if _, err := m.saveLogin(t.Context(), other, ""); err != nil {
		t.Fatal(err)
	}
	in.ChatGPTAccountID, in.PlanType = "personal", "plus"
	if _, err := m.saveLogin(t.Context(), in, ""); err != nil {
		t.Fatal(err)
	}
	rows := readStoreAccounts(t, path)
	if len(rows) != 4 || rows[0].ID != siwc.ID || rows[0].AccessToken != siwc.AccessToken || rows[1].ID != old.ID || rows[1].Priority != 8 {
		t.Fatal("member, legacy or SIWC collision")
	}
	if _, err := resolveLoginRow([]Account{in, in}, in, ""); err == nil {
		t.Fatal("ambiguous duplicate silently updated")
	}
}

func TestCodexWorkspaceUnidentifiedGrant(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)
	m.SetCodexCallbackAddrForTest("127.0.0.1:0")
	old, err := m.ImportCodexAuthFile(writeCodexAuthFile(t, t.TempDir(), map[string]any{"access_token": "opaque-secret"}))
	if err != nil || !old.WorkspaceMemberMissing || !old.WorkspaceMissing {
		t.Fatalf("opaque import: %+v %v", old, err)
	}
	if _, err := signInWorkspace(t, m, old.ID); err != errMemberUnknown {
		t.Fatalf("expected recovery instructions, got %v", err)
	}
	var warning bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&warning)
	added, err := signInWorkspace(t, m, "")
	if err != nil || added.ID == old.ID || added.UpdatedExisting || added.Active || added.WorkspaceMemberMissing {
		t.Fatalf("independent login: %+v %v", added, err)
	}
	if !strings.Contains(warning.String(), "pins") || strings.Contains(warning.String(), "opaque-secret") {
		t.Fatal("missing or unsafe legacy login warning")
	}
	updated, err := signInWorkspace(t, m, "")
	if err != nil || !updated.UpdatedExisting || updated.ID != added.ID {
		t.Fatal("failed to update the identified login")
	}
	rows := readStoreAccounts(t, path)
	if len(rows) != 2 || rows[0].ID != old.ID || !rows[0].Active || rows[0].AccessToken != "opaque-secret" || !unidentifiedCodexGrant(rows[0]) {
		t.Fatal("unidentified login or its pin changed")
	}
}

func TestCodexWorkspaceUncertainMatches(t *testing.T) {
	old := Account{ID: "old", AuthMode: AuthModeCodex, AccessToken: "opaque", RefreshToken: "original"}
	in := poolAccount("new", 1, false, time.Now())
	for _, partial := range []Account{
		{ChatGPTAccountID: in.ChatGPTAccountID},
		{Subject: in.Subject},
		{Subject: in.Subject, AccessToken: old.AccessToken},
		{Subject: in.Subject, ChatGPTAccountID: in.ChatGPTAccountID, AccessToken: old.AccessToken},
		{Subject: in.Subject, ChatGPTAccountID: in.ChatGPTAccountID, RefreshToken: old.RefreshToken},
	} {
		partial.AuthMode = AuthModeCodex
		if _, err := resolveLoginRow([]Account{old}, partial, ""); err == nil {
			t.Error("accepted incomplete identity or shared credentials")
		}
	}
	old.ChatGPTAccountID = in.ChatGPTAccountID
	for _, target := range []string{"", old.ID} {
		if _, err := resolveLoginRow([]Account{old}, in, target); err != errMemberUnknown {
			t.Errorf("missing member, target %q: %v", target, err)
		}
	}
	if !summarize(old).WorkspaceMemberMissing || summarize(Account{}).WorkspaceMemberMissing {
		t.Fatal("missing member should be flagged only for Codex")
	}
}

func TestCodexWorkspaceConflictingImport(t *testing.T) {
	m, path := newPoolManager(t)
	for _, doc := range []map[string]any{
		{"access_token": unsignedJWT(map[string]any{"chatgpt_account_id": "A"}), "account_id": "B"},
		{"access_token": "opaque", "account_id": "A", "tokens": map[string]any{"account_id": "B"}},
		{"access_token": unsignedJWT(map[string]any{"sub": "one"}), "id_token": unsignedJWT(map[string]any{"sub": "two"})},
	} {
		if _, err := m.ImportCodexAuthFile(writeCodexAuthFile(t, t.TempDir(), doc)); err == nil {
			t.Fatal("conflicting identity accepted")
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote conflicting import")
	}
}

func TestCodexWorkspaceRefreshIsolation(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	issuer.refreshWorkspaceID = "other-workspace"
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)
	a := poolAccount("a", 1, true, time.Now())
	seedPoolAccounts(t, path, PoolConfig{}, a)
	if ti, err := m.RefreshTokenForAccount(t.Context(), a.ID, ""); err == nil || ti.AccessToken != "" {
		t.Fatal("accepted refresh for a different workspace")
	}
	row := readStoreAccounts(t, path)[0]
	if row.ChatGPTAccountID != a.ChatGPTAccountID || row.Status != "reauth_required" || row.RefreshToken != "" {
		t.Fatal("mismatched refresh rebound the account")
	}
	// Recreate the exact interleaving: sign-in and rename finish while a
	// refresh exchange is in flight, then the stale response arrives.
	if _, err := m.saveLogin(t.Context(), a, a.ID); err != nil {
		t.Fatal(err)
	}
	newLogin := a
	newLogin.RefreshToken = "replaced"
	if _, err := m.saveLogin(t.Context(), newLogin, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetWorkspaceLabel(a.ID, "项目组"); err != nil {
		t.Fatal(err)
	}
	stale := a
	stale.AccessToken = "late-result"
	if _, err := m.writeBackRefreshed(t.Context(), a, stale); err != nil {
		t.Fatal(err)
	}
	row = readStoreAccounts(t, path)[0]
	if row.RefreshToken != newLogin.RefreshToken || row.AccessToken != a.AccessToken || row.WorkspaceLabel != "项目组" {
		t.Fatal("stale exchange replaced a newer login")
	}
}

func TestCodexWorkspaceConcurrentImport(t *testing.T) {
	m, path := newPoolManager(t)
	peer := NewSIWCManager(path, nil)
	var wg sync.WaitGroup
	for i, ws := range []string{"a", "b", "b", "a"} {
		mgr := []*SIWCManager{m, peer}[i%2]
		file := workspaceLoginFile(t, "same", ws, "rt-"+ws)
		wg.Go(func() {
			if _, err := mgr.ImportCodexAuthFile(file); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	rows := readStoreAccounts(t, path)
	if len(rows) != 2 || rows[0].ID == rows[1].ID || rows[0].ChatGPTAccountID == rows[1].ChatGPTAccountID {
		t.Fatal("concurrent import lost or duplicated a workspace")
	}
	for _, row := range rows {
		if row.WorkspaceName != "" || row.RefreshToken != "rt-"+row.ChatGPTAccountID {
			t.Fatal("trusted imported name or mixed grants")
		}
	}
	for _, label := range []string{"embedded\nnewline", strings.Repeat("界", 65)} {
		if _, err := m.SetWorkspaceLabel(rows[0].ID, label); err == nil {
			t.Error("invalid label accepted")
		}
	}
}
