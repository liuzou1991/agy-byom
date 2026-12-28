package auth

import (
	"errors"
	"testing"
	"time"
)

func TestCodexRefreshVerifiedSubjectMismatch(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	issuer.refreshIDSub = "different-member"
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)
	a := poolAccount("a", 1, true, time.Now())
	seedPoolAccounts(t, path, PoolConfig{}, a)

	if ti, err := m.RefreshTokenForAccount(t.Context(), a.ID, ""); !errors.Is(err, errWorkspaceMismatch) || ti.AccessToken != "" {
		t.Fatalf("expected a member mismatch with no token, got %v", err)
	}
	row := readStoreAccounts(t, path)[0]
	if row.Subject != a.Subject || row.ChatGPTAccountID != a.ChatGPTAccountID || row.Status != "reauth_required" || row.AccessToken != "" || row.RefreshToken != "" {
		t.Fatal("mismatched refresh changed identity or retained credentials")
	}
	if _, err := m.RefreshTokenForAccount(t.Context(), a.ID, ""); err == nil {
		t.Fatal("blocked grant was accepted")
	}
	issuer.mu.Lock()
	defer issuer.mu.Unlock()
	if issuer.refreshCount != 1 {
		t.Fatal("retried a rejected grant")
	}
}

func TestCodexRefreshMismatchAfterNewLogin(t *testing.T) {
	m, path := newPoolManager(t)
	before := poolAccount("a", 1, true, time.Now())
	newer := before
	newer.RefreshToken = "replacement"
	seedPoolAccounts(t, path, PoolConfig{}, newer)
	if _, err := m.rejectCodexRefresh(t.Context(), before); !errors.Is(err, errWorkspaceMismatch) {
		t.Fatal("stale mismatch did not fail closed")
	}
	row := readStoreAccounts(t, path)[0]
	if row.Status != "connected" || row.RefreshToken != newer.RefreshToken || row.AccessToken != newer.AccessToken {
		t.Fatal("stale mismatch invalidated a newer login")
	}
}

func TestCodexRefreshRejectsDuplicateWorkspaceIdentity(t *testing.T) {
	issuer := newCodexTestIssuer(t)
	issuer.refreshIDSub = "codex-user-1"
	issuer.refreshWorkspaceID = "workspace-a"
	m, path := newPoolManager(t)
	m.SetIssuerForTest(issuer.srv.URL)

	opaque := Account{
		ID: "chatgpt-codex-opaque", ClientID: CodexOAuthClientID, AuthMode: AuthModeCodex,
		Status: "connected", Active: true, AccessToken: "opaque-at", RefreshToken: "opaque-rt",
		ExpiresAt: time.Now().Add(-time.Hour).UnixMilli(),
	}
	existing := Account{
		ID: "chatgpt-codex-existing", Subject: "codex-user-1", ChatGPTAccountID: "workspace-a",
		ClientID: CodexOAuthClientID, AuthMode: AuthModeCodex, Status: "connected",
		AccessToken: "keep-at", RefreshToken: "keep-rt",
		ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}
	seedPoolAccounts(t, path, PoolConfig{}, opaque, existing)

	if ti, err := m.RefreshTokenForAccount(t.Context(), opaque.ID, ""); !errors.Is(err, errDuplicateWorkspace) || ti.AccessToken != "" {
		t.Fatalf("expected duplicate workspace error with no token, got ti=%+v err=%v", ti, err)
	}
	rows := readStoreAccounts(t, path)
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].Status != "reauth_required" || rows[0].Subject != "" || rows[0].ChatGPTAccountID != "" || rows[0].AccessToken != "" || rows[0].RefreshToken != "" {
		t.Fatalf("duplicate opaque row was not safely blocked: %+v", rows[0])
	}
	if rows[1].ID != existing.ID || rows[1].AccessToken != "keep-at" || rows[1].RefreshToken != "keep-rt" {
		t.Fatalf("existing complete row was altered: %+v", rows[1])
	}
}
