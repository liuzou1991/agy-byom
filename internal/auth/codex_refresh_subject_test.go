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
