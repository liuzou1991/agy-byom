package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	cbClient := &http.Client{Timeout: 5 * time.Second}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var cbErr error
	acc, err := m.StartSignInWithMode(ctx, target, false, AuthModeCodex, func(raw string) error {
		u, err := url.Parse(raw)
		if err != nil {
			cbErr = err
			cancel()
			return err
		}
		if u.Query().Has("prompt") {
			t.Error("changed the default OAuth prompt")
		}
		resp, err := cbClient.Get(q2callback(u.Query()))
		if err != nil {
			cbErr = err
			cancel()
			return err
		}
		return resp.Body.Close()
	})
	if cbErr != nil {
		t.Fatalf("simulated callback request failed: %v", cbErr)
	}
	return acc, err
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
	if _, err := login("workspace-a", b.ID); !errors.Is(err, errWorkspaceMismatch) {
		t.Fatalf("reauthorizing later row with earlier saved workspace should report mismatch, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("mismatched grant changed the store")
	}
	rows := readStoreAccounts(t, path)
	if len(rows) != 2 || rows[0].RefreshToken != "only-a" || rows[1].RefreshToken != "rt_codex_workspace-b" {
		t.Fatalf("credentials not isolated: %+v", rows)
	}
	list, err := m.List()
	if err != nil || len(list) != 2 || list[0].UpdatedExisting || list[1].WorkspaceLabel != "" {
		t.Fatal("unexpected list after login")
	}
	raw, _ := json.Marshal(list)
	for _, secret := range []string{"workspace-a", "workspace-b", "codex-user-1", "only-a", "rt_codex_workspace-b"} {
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
	other.AccessToken, other.RefreshToken = "other-grant", "other-rt"
	if _, err := m.saveLogin(t.Context(), other, ""); err != nil {
		t.Fatal(err)
	}
	in.ChatGPTAccountID, in.PlanType = "personal", "plus"
	in.AccessToken, in.RefreshToken = "personal-grant", "personal-rt"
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

func TestCodexWorkspaceTargetedReauthParamsAndCallback(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)
	m.SetCodexCallbackAddrForTest("127.0.0.1:0")

	type callbackProbe struct {
		authQuery    url.Values
		statusCode   int
		body         string
		replayStatus int
	}
	cbClient := &http.Client{Timeout: 5 * time.Second}
	runLogin := func(workspace, target string, replay bool) (AccountSummary, callbackProbe, error) {
		issuer.mu.Lock()
		issuer.workspaceID = workspace
		issuer.mu.Unlock()
		var probe callbackProbe
		var cbErr error
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		acc, err := m.StartSignInWithMode(ctx, target, false, AuthModeCodex, func(raw string) error {
			u, err := url.Parse(raw)
			if err != nil {
				cbErr = err
				cancel()
				return err
			}
			probe.authQuery = u.Query()
			cbURL := q2callback(probe.authQuery)
			resp, err := cbClient.Get(cbURL)
			if err != nil {
				cbErr = err
				cancel()
				return err
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			probe.statusCode = resp.StatusCode
			probe.body = string(body)
			if replay {
				dup, derr := cbClient.Get(cbURL)
				if derr != nil {
					cbErr = derr
					cancel()
					return derr
				}
				_ = dup.Body.Close()
				probe.replayStatus = dup.StatusCode
			}
			return nil
		})
		if cbErr != nil {
			t.Fatalf("simulated callback request failed: %v", cbErr)
		}
		return acc, probe, err
	}

	// Untargeted sign-in must not lock the OAuth URL to any workspace.
	a, probe, err := runLogin("workspace-a", "", false)
	if err != nil {
		t.Fatalf("initial sign-in: %v", err)
	}
	if probe.authQuery.Has("allowed_workspace_id") || probe.authQuery.Has("current_workspace_id") {
		t.Fatalf("untargeted login set workspace params: %v", probe.authQuery)
	}
	if probe.statusCode != http.StatusOK || !strings.Contains(probe.body, "Authorization complete") {
		t.Fatalf("expected 200 success callback page, got %d: %s", probe.statusCode, probe.body)
	}

	// Targeted reauth of a bound workspace must pass both workspace params and
	// reject replaying the single-use callback state.
	updated, probe, err := runLogin("workspace-a", a.ID, true)
	if err != nil || updated.ID != a.ID {
		t.Fatalf("targeted reauth: %+v %v", updated, err)
	}
	if got := probe.authQuery.Get("allowed_workspace_id"); got != "workspace-a" {
		t.Fatalf("allowed_workspace_id = %q, want workspace-a", got)
	}
	if got := probe.authQuery.Get("current_workspace_id"); got != "workspace-a" {
		t.Fatalf("current_workspace_id = %q, want workspace-a", got)
	}
	if got := probe.authQuery.Get("login_hint"); got != a.Email || got == "" {
		t.Fatalf("login_hint = %q, want %q", got, a.Email)
	}
	if probe.statusCode != http.StatusOK || probe.replayStatus != http.StatusBadRequest {
		t.Fatalf("callback statuses = (%d, replay %d), want (200, 400)", probe.statusCode, probe.replayStatus)
	}

	// Mismatched targeted reauth must surface the failure directly in the browser callback.
	if _, probe, err = runLogin("workspace-b", a.ID, false); err == nil {
		t.Fatal("expected mismatched workspace reauth to fail")
	}
	if probe.statusCode != http.StatusBadRequest || !strings.Contains(probe.body, "Authorization failed") || !strings.Contains(probe.body, "does not match") {
		t.Fatalf("expected 400 failure callback page, got %d: %s", probe.statusCode, probe.body)
	}
	if strings.Contains(probe.body, "Authorization complete") {
		t.Fatalf("failure callback claimed completion: %s", probe.body)
	}

	// Targeted reauth of a legacy row missing ChatGPTAccountID must omit workspace params.
	legacy := Account{
		ID: "chatgpt-codex-legacy", Subject: "codex-user-1", Email: "codex@example.com",
		ClientID: CodexOAuthClientID, AuthMode: AuthModeCodex, Status: "reauth_required",
		AccessToken: "old-token", ExpiresAt: time.Now().Add(-time.Hour).UnixMilli(),
	}
	seedPoolAccounts(t, path, PoolConfig{}, legacy)
	bound, probe, err := runLogin("workspace-legacy", legacy.ID, false)
	if err != nil || bound.ID != legacy.ID || bound.WorkspaceMissing {
		t.Fatalf("legacy bind: %+v %v", bound, err)
	}
	if probe.authQuery.Has("allowed_workspace_id") || probe.authQuery.Has("current_workspace_id") {
		t.Fatalf("legacy row without workspace ID set workspace params: %v", probe.authQuery)
	}
	if got := probe.authQuery.Get("login_hint"); got != "codex@example.com" {
		t.Fatalf("legacy login_hint = %q, want codex@example.com", got)
	}
}

func TestCodexWorkspaceDeletedPinNotReusedByIncompleteImport(t *testing.T) {
	m, path := newPoolManager(t)
	firstImport := Account{
		Subject: "member-s", Email: "s@example.com", AuthMode: AuthModeCodex,
		ClientID: CodexOAuthClientID, Status: "connected",
		AccessToken: "at-1", RefreshToken: "rt-1",
	}
	first, err := m.saveLogin(t.Context(), firstImport, "")
	if err != nil {
		t.Fatalf("first incomplete import: %v", err)
	}
	rebindA := firstImport
	rebindA.ChatGPTAccountID, rebindA.AccessToken, rebindA.RefreshToken = "ws-a", "at-a", "rt-a"
	boundA, err := m.saveLogin(t.Context(), rebindA, first.ID)
	if err != nil || boundA.ID != first.ID {
		t.Fatalf("rebind A: %+v %v", boundA, err)
	}
	// Remove the pinned row (its refresh token is cleared first to avoid hitting network).
	rows := readStoreAccounts(t, path)
	rows[0].RefreshToken = ""
	seedPoolAccounts(t, path, PoolConfig{}, rows...)
	if _, err := m.Remove(t.Context(), first.ID); err != nil {
		t.Fatalf("remove first: %v", err)
	}
	secondImport := firstImport
	secondImport.AccessToken, secondImport.RefreshToken = "at-2", "rt-2"
	second, err := m.saveLogin(t.Context(), secondImport, "")
	if err != nil {
		t.Fatalf("second incomplete import: %v", err)
	}
	if second.ID == first.ID {
		t.Fatalf("incomplete import reused deleted local ID %q", first.ID)
	}
	rebindB := secondImport
	rebindB.ChatGPTAccountID, rebindB.AccessToken, rebindB.RefreshToken = "ws-b", "at-b", "rt-b"
	if _, err := m.saveLogin(t.Context(), rebindB, second.ID); err != nil {
		t.Fatalf("rebind B: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), first.ID, "gpt-test", nil); err == nil {
		t.Fatal("deleted pin resolved to newly imported workspace B")
	}
}

func TestCodexWorkspacePartialSameGrantAndSharedCreds(t *testing.T) {
	m, path := newPoolManager(t)
	unknown := Account{
		ID: "chatgpt-codex-unknown", AuthMode: AuthModeCodex, ClientID: CodexOAuthClientID,
		ChatGPTAccountID: "team-a", Status: "connected", Active: true,
		AccessToken: "opaque-x", RefreshToken: "refresh-a",
	}
	seedPoolAccounts(t, path, PoolConfig{}, unknown)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []Account{
		{AuthMode: AuthModeCodex, Subject: "member-b", ChatGPTAccountID: "team-a", AccessToken: "opaque-x", RefreshToken: "refresh-a"},
		{AuthMode: AuthModeCodex, ChatGPTAccountID: "team-a", AccessToken: "opaque-x", RefreshToken: "refresh-b"},
		{AuthMode: AuthModeCodex, ChatGPTAccountID: "team-a", AccessToken: "opaque-x", RefreshToken: ""},
	} {
		if _, err := m.saveLogin(t.Context(), attempt, ""); err == nil {
			t.Fatalf("accepted unsafe partial re-import: %+v", attempt)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected partial re-imports modified the store")
	}

	// Distinct workspaces sharing a refresh token or access token must be rejected.
	wsA := poolAccount("chatgpt-codex-a", 1, true, time.Now())
	wsA.Subject, wsA.ChatGPTAccountID, wsA.AccessToken, wsA.RefreshToken = "member-1", "team-a", "at-shared", "rt-shared"
	seedPoolAccounts(t, path, PoolConfig{}, wsA)
	for _, dup := range []Account{
		{AuthMode: AuthModeCodex, Subject: "member-1", ChatGPTAccountID: "team-b", AccessToken: "at-other", RefreshToken: "rt-shared"},
		{AuthMode: AuthModeCodex, Subject: "member-1", ChatGPTAccountID: "team-b", AccessToken: "at-shared", RefreshToken: "rt-other"},
	} {
		if _, err := m.saveLogin(t.Context(), dup, ""); err == nil {
			t.Fatalf("accepted distinct workspace sharing credentials: %+v", dup)
		}
	}
}

func TestCodexWorkspaceCancelGuardsAndCooldownReset(t *testing.T) {
	m, path := newPoolManager(t)
	a := poolAccount("chatgpt-codex-a", 1, true, time.Now())
	a.Subject, a.ChatGPTAccountID, a.AccessToken, a.RefreshToken = "member-1", "team-a", "at-1", "rt-1"
	seedPoolAccounts(t, path, PoolConfig{}, a)

	// A cancelled context must never persist credentials in saveLogin.
	cancelledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	updated := a
	updated.AccessToken, updated.RefreshToken = "at-cancelled", "rt-cancelled"
	if _, err := m.saveLogin(cancelledCtx, updated, a.ID); err == nil {
		t.Fatal("saveLogin succeeded with cancelled context")
	}
	if row := readStoreAccounts(t, path)[0]; row.AccessToken != "at-1" {
		t.Fatalf("cancelled saveLogin mutated store: %+v", row)
	}

	// Reauthorization clears prior 401 auth-failure cooldowns, but preserves 429 rate-limit cooldowns.
	m.MarkAccountFailed(a.ID, "gpt-test", http.StatusUnauthorized, nil, "")
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-test", nil); err == nil {
		t.Fatal("expected 401 cooldown before reauth")
	}
	updated.AccessToken, updated.RefreshToken = "at-2", "rt-2"
	if _, err := m.saveLogin(t.Context(), updated, a.ID); err != nil {
		t.Fatalf("reauth saveLogin: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-test", nil); err != nil {
		t.Fatalf("401 cooldown survived reauth: %v", err)
	}
	m.MarkAccountFailed(a.ID, "gpt-test", http.StatusTooManyRequests, nil, "")
	updated.AccessToken, updated.RefreshToken = "at-3", "rt-3"
	if _, err := m.saveLogin(t.Context(), updated, a.ID); err != nil {
		t.Fatalf("reauth during 429: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-test", nil); err == nil {
		t.Fatal("reauth cleared 429 rate-limit cooldown")
	}

	// CancelSignInIfStartedAt must ignore mismatched flow timestamps.
	issuer := newCodexTestIssuer(t)
	m.SetIssuerForTest(issuer.srv.URL)
	m.SetCodexCallbackAddrForTest("127.0.0.1:0")
	m.SetBrowserOpenerForTestHold()
	st, err := m.BeginSignInWithMode("", false, AuthModeCodex, nil)
	if err != nil {
		t.Fatalf("BeginSignInWithMode: %v", err)
	}
	if m.CancelSignInIfStartedAt(st.StartedAt.Add(-time.Second).Format(time.RFC3339Nano)) {
		t.Fatal("mismatched startedAt cancelled active sign-in")
	}
	if !m.CancelSignInIfStartedAt(st.StartedAt.Format(time.RFC3339Nano)) {
		t.Fatal("matching startedAt did not cancel active sign-in")
	}
	waitStatus(t, m, "cancelled")

	// Independent per-model locks and 403 usage_limit_reached must survive reauth cooldown reset.
	m.MarkAccountFailed(a.ID, "gpt-unsupported", http.StatusBadRequest, []byte(`{"error":{"code":"model_not_found","message":"model is not supported"}}`), "")
	m.MarkAccountFailed(a.ID, "gpt-test", http.StatusUnauthorized, nil, "")
	updated.AccessToken, updated.RefreshToken = "at-4", "rt-4"
	if _, err := m.saveLogin(t.Context(), updated, a.ID); err != nil {
		t.Fatalf("reauth with mixed locks: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-test", nil); err != nil {
		t.Fatalf("account-wide 401 lock survived reauth: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-unsupported", nil); err == nil {
		t.Fatal("reauth cleared unrelated per-model unsupported lock")
	}
	m.MarkAccountFailed(a.ID, "gpt-test", http.StatusForbidden, []byte(`{"error":{"type":"usage_limit_reached","resets_in_seconds":600}}`), "")
	updated.AccessToken, updated.RefreshToken = "at-5", "rt-5"
	if _, err := m.saveLogin(t.Context(), updated, a.ID); err != nil {
		t.Fatalf("reauth during 403 usage limit: %v", err)
	}
	if _, err := m.SelectPoolCandidate(t.Context(), a.ID, "gpt-test", nil); err == nil {
		t.Fatal("reauth cleared 403 usage_limit_reached cooldown")
	}
}

func TestExtractOpenAIJWTClaimsIsolatesIdentityFromDisplayDrift(t *testing.T) {
	// A type-drifted optional display field must NOT erase sub / chatgpt_account_id
	// and mask a workspace conflict on refresh or login.
	driftedAccess := extractOpenAIJWTClaims(unsignedJWT(map[string]any{
		"sub": "member-1",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id":   "team-b",
			"chatgpt_account_name": map[string]any{"nested": true},
			"chatgpt_plan_type":    12345,
		},
		"email": []string{"not-a-string"},
	}))
	if driftedAccess.MalformedIdentity || driftedAccess.Subject != "member-1" || driftedAccess.ChatGPTAccountID != "team-b" {
		t.Fatalf("display drift corrupted identity claims: %+v", driftedAccess)
	}
	if _, err := codexWorkspaceID(driftedAccess, openAIJWTClaims{Subject: "member-1", ChatGPTAccountID: "team-a"}, "team-a"); err == nil {
		t.Fatal("expected workspace conflict despite drifted display claim")
	}

	// Non-string identity claim must fail closed via MalformedIdentity.
	badIdentity := extractOpenAIJWTClaims(unsignedJWT(map[string]any{
		"sub": "member-1",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": 99999,
		},
	}))
	if !badIdentity.MalformedIdentity {
		t.Fatalf("expected MalformedIdentity for non-string chatgpt_account_id: %+v", badIdentity)
	}
	if _, err := codexWorkspaceID(badIdentity, openAIJWTClaims{}, "team-a"); err == nil {
		t.Fatal("codexWorkspaceID accepted malformed identity claim")
	}

	// Opaque non-JWT tokens stay tolerated without setting MalformedIdentity.
	if opaque := extractOpenAIJWTClaims("opaque-token"); opaque.MalformedIdentity || opaque.Subject != "" || opaque.ChatGPTAccountID != "" {
		t.Fatalf("unexpected claims for opaque token: %+v", opaque)
	}

	// ApplyCodexHeaders must strip any stale ChatGPT-Account-ID header when accountID is empty.
	req, err := http.NewRequest(http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("ChatGPT-Account-ID", "stale-workspace")
	ApplyCodexHeaders(req, "", "")
	if got := req.Header.Get("ChatGPT-Account-ID"); got != "" {
		t.Fatalf("ApplyCodexHeaders kept stale ChatGPT-Account-ID %q when accountID is empty", got)
	}
}

func TestCancelledSignInDoesNotOpenBrowserWithCachedMetadata(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	m := NewSIWCManager(DefaultChatGPTAccountsPath(t.TempDir()), issuer.srv.Client())
	m.SetIssuerForTest(issuer.srv.URL)
	m.SetCodexCallbackAddrForTest("127.0.0.1:0")
	// Prime OIDC metadata cache first.
	if _, err := m.discover(t.Context()); err != nil {
		t.Fatalf("discover: %v", err)
	}
	opened := false
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := m.runSignIn(ctx, "", false, AuthModeCodex, func(string) error {
		opened = true
		return nil
	}, func(string) {
		t.Error("onAuthURL called after context cancellation")
	})
	if err == nil {
		t.Fatal("expected cancelled runSignIn error")
	}
	if opened {
		t.Fatal("openBrowser was called after context cancellation")
	}
}
