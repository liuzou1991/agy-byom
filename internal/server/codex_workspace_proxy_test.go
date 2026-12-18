package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agy-byom/internal/auth"
)

func TestCodexWorkspaceProxy(t *testing.T) {
	const a, b = "chatgpt-codex-a", "chatgpt-codex-b"
	// The member, email and plan cannot distinguish these two rows.
	first := auth.Account{
		ID: a, Subject: "same-member", Email: "member@example.com", PlanType: "team",
		ClientID: auth.CodexOAuthClientID, AuthMode: auth.AuthModeCodex, Status: "connected", Active: true,
		ChatGPTAccountID: "team-a", AccessToken: "token-a", ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}
	second := first
	second.ID, second.Active, second.ChatGPTAccountID, second.AccessToken = b, false, "team-b", "token-b"
	rows := map[string]auth.Account{a: first, b: second}
	raw, err := json.Marshal(map[string]any{
		"version": 1, "accounts": []auth.Account{first, second},
		"pool": auth.PoolConfig{Strategy: auth.PoolStrategyRoundRobin, StickyLimit: 1},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		pin        string
		limitA     bool
		wantCalls  []string
		wantServed []string // empty ID means the pinned request must return 429
	}{
		{"round robin", "", false, []string{a, b, a}, []string{a, b, a}},
		{"pin inactive workspace", b, false, []string{b}, []string{b}},
		{"pin never crosses workspaces", a, true, []string{a}, []string{"", ""}},
		{"failover and cooldown", "", true, []string{a, b, b}, []string{b, b}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var capture codexCapture
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capture.record(r)
				if tc.limitA && r.Header.Get("ChatGPT-Account-ID") == first.ChatGPTAccountID {
					http.Error(w, `{"error":{"type":"usage_limit_reached","resets_in_seconds":1800}}`, http.StatusTooManyRequests)
					return
				}
				codexSSE(w, "pong")
			}))
			defer backend.Close()
			srv := newCodexPoolTestServer(t, newFakeSIWCIssuer(t), backend.URL, auth.PoolConfig{})
			cfg := srv.store.Get()
			cfg.Providers[0].AccountID = tc.pin
			if err := srv.store.Save(cfg); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(auth.DefaultChatGPTAccountsPath(filepath.Dir(srv.store.Path())), raw, 0o600); err != nil {
				t.Fatal(err)
			}

			counts := map[string]int64{}
			for _, want := range tc.wantServed {
				rec := postGenerate(t, srv, "gpt-test", "generateContent")
				if want == "" {
					if rec.Code != http.StatusTooManyRequests {
						t.Fatalf("pinned request: status %d, want 429", rec.Code)
					}
					continue
				}
				if got := rec.Header().Get("X-BYOM-Account"); rec.Code != http.StatusOK || got != want {
					t.Fatalf("status %d, served by %q, want %q", rec.Code, got, want)
				}
				counts[want]++
			}
			capture.mu.Lock()
			defer capture.mu.Unlock()
			if len(capture.headers) != len(tc.wantCalls) {
				t.Fatalf("%d upstream calls, want %v", len(capture.headers), tc.wantCalls)
			}
			for i, id := range tc.wantCalls {
				h, row := capture.headers[i], rows[id]
				if h.Get("Authorization") != "Bearer "+row.AccessToken || h.Get("ChatGPT-Account-ID") != row.ChatGPTAccountID {
					t.Errorf("upstream call %d: incorrect credentials or workspace for %s", i, id)
				}
			}

			if len(counts) == 0 {
				return // No completed responses to attribute.
			}
			stats := srv.telemetry.Summary(0).ByAccount
			if len(stats) != len(counts) {
				t.Fatalf("account statistics: %+v, want %v", stats, counts)
			}
			for _, s := range stats {
				if n := counts[s.AccountID]; n == 0 || s.Requests != n || s.InputTokens != 3*n || s.OutputTokens != 2*n {
					t.Errorf("account statistics: %+v, want %d completed requests", s, n)
				}
			}
		})
	}
}
