package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func sameMemberPool(t *testing.T) (*SIWCManager, Account, Account) {
	t.Helper()
	m, path := newPoolManager(t)
	now := time.Now()
	a, b := poolAccount("a", 1, true, now), poolAccount("b", 2, false, now)
	b.Subject = a.Subject
	a.Email, b.Email = "member@example.com", "member@example.com"
	a.PlanType, b.PlanType = "team", "team"
	// Removing these synthetic rows must not contact a revocation endpoint.
	a.RefreshToken, b.RefreshToken = "", ""
	seedPoolAccounts(t, path, PoolConfig{}, a, b)
	return m, a, b
}

func TestCodexWorkspaceCatalogAndUsage(t *testing.T) {
	m, a, b := sameMemberPool(t)
	used := map[string]int{a.ID: 15, b.ID: 80}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, row := range []Account{a, b} {
			if r.Header.Get("Authorization") != "Bearer "+row.AccessToken || r.Header.Get("ChatGPT-Account-ID") != row.ChatGPTAccountID {
				continue
			}
			switch r.URL.Path {
			case "/models":
				fmt.Fprintf(w, `{"models":[{"slug":"gpt-%s"}]}`, row.ID)
			case "/usage":
				fmt.Fprintf(w, `{"rate_limit":{"primary_window":{"used_percent":%d,"limit_window_seconds":18000}}}`, used[row.ID])
			default:
				http.NotFound(w, r)
			}
			return
		}
		t.Error("unexpected bearer/workspace pairing")
		http.Error(w, "mismatch", http.StatusBadRequest)
	}))
	defer backend.Close()
	m.codexBaseURL, m.codexUsageURL = backend.URL, backend.URL+"/usage"
	for _, row := range []Account{a, b} {
		models, acct, err := m.FetchModels(t.Context(), row.ID)
		if err != nil || acct.ID != row.ID || len(models) != 1 || models[0].ID != "gpt-"+row.ID {
			t.Fatalf("catalog %s: got %s %v, err=%v", row.ID, acct.ID, models, err)
		}
	}
	for _, cached := range []bool{false, true} {
		usage, err := m.FetchAllChatGPTUsage(t.Context(), false)
		if err != nil || len(usage) != 2 {
			t.Fatalf("usage: %v err=%v", usage, err)
		}
		for i, id := range []string{a.ID, b.ID} {
			u := usage[i]
			if u.AccountID != id || u.Status != "ok" || u.Cached != cached || u.Quotas["session"].UsedPct != float64(used[id]) {
				t.Errorf("usage %s (cached=%t): %+v", id, cached, u)
			}
		}
	}
}

func TestCodexWorkspacePoolOperations(t *testing.T) {
	m, a, b := sameMemberPool(t)
	ctx := t.Context()
	if _, err := m.Activate(b.ID); err != nil {
		t.Fatal(err)
	}
	if tok, err := m.TokenForAccount(ctx, ""); err != nil || tok.Account.ID != b.ID || tok.ChatGPTAccountID != b.ChatGPTAccountID {
		t.Fatalf("active account: %s err=%v", tok.Account.ID, err)
	}
	for _, id := range []string{a.ID, b.ID} {
		m.MarkAccountFailed(id, "gpt-test", http.StatusTooManyRequests, nil, "")
	}
	if _, err := m.ResetCooldown(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SelectPoolCandidate(ctx, b.ID, "gpt-test", nil); err == nil {
		t.Error("resetting A cleared B's cooldown")
	}
	if _, err := m.ResetCooldown(b.ID); err != nil {
		t.Fatal(err)
	}
	if tok, err := m.SelectPoolCandidate(ctx, b.ID, "gpt-test", nil); err != nil || tok.Account.ID != b.ID {
		t.Fatalf("reset workspace B: %s err=%v", tok.Account.ID, err)
	}

	if _, err := m.SetAccountEnabled(b.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SelectPoolCandidate(ctx, b.ID, "gpt-test", nil); err == nil {
		t.Error("disabled workspace accepted a pinned request")
	}
	if tok, err := m.SelectPoolCandidate(ctx, "", "gpt-test", nil); err != nil || tok.Account.ID != a.ID || tok.AccessToken != a.AccessToken {
		t.Fatalf("enabled account: %s err=%v", tok.Account.ID, err)
	}
	if rows, err := m.Remove(ctx, b.ID); err != nil || len(rows) != 1 || rows[0].ID != a.ID || !rows[0].Active {
		t.Fatalf("remaining accounts: %+v err=%v", rows, err)
	}
}
