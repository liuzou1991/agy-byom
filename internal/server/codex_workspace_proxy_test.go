package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agy-byom/internal/auth"
	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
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
		fallback   bool
		wantCalls  []string
		wantServed []string // empty ID means the pinned request must return 429
	}{
		{"round robin", "", false, false, []string{a, b, a}, []string{a, b, a}},
		{"pin inactive workspace", b, false, false, []string{b}, []string{b}},
		{"pin prevents rotation within one provider", a, true, false, []string{a}, []string{"", ""}},
		{"global fallback respects each provider's own pin", a, true, true, []string{a, b}, []string{b}},
		{"failover and cooldown", "", true, false, []string{a, b, b}, []string{b, b}},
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
			if tc.pin == a {
				// An account pin is not a global routing rule. With fallback on,
				// even an empty fallback order includes other enabled providers.
				other := cfg.Providers[0]
				other.ID, other.AccountID = "sub-b", b
				other.Models = []config.ModelConfig{other.Models[0]}
				other.Models[0].Alias = "other-test"
				cfg.Providers = append(cfg.Providers, other)
				cfg.Routing.FallbackOrder = nil
				cfg.Routing.FallbackEnabled = tc.fallback
			}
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

			for _, stat := range srv.telemetry.Summary(0).ByAccount {
				// Pool exhaustion may be attributed to the last attempted account.
				// A failed attempt must never receive the fallback's token usage.
				if tc.limitA && stat.AccountID == a {
					if stat.Requests != 1 || stat.Errors != 1 || stat.InputTokens != 0 || stat.OutputTokens != 0 {
						t.Errorf("unexpected rate-limited account usage: %+v", stat)
					}
					continue
				}
				n := counts[stat.AccountID]
				if n == 0 || stat.Requests != n || stat.Errors != 0 || stat.InputTokens != 3*n || stat.OutputTokens != 2*n {
					t.Errorf("account statistics: %+v, want %d completed requests", stat, n)
				}
				delete(counts, stat.AccountID)
			}
			if len(counts) != 0 {
				t.Errorf("missing completed requests: %v", counts)
			}
		})
	}
}

type syntheticCodexOIDCIssuer struct {
	srv          *httptest.Server
	key          *rsa.PrivateKey
	mu           sync.Mutex
	workspaceID  string
	accessToken  string
	refreshToken string
}

func newSyntheticCodexOIDCIssuer(t *testing.T) *syntheticCodexOIDCIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	iss := &syntheticCodexOIDCIssuer{key: key}
	signJWT := func(claims map[string]any) string {
		hdr, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "syn-k1", "typ": "JWT"})
		pl, _ := json.Marshal(claims)
		input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pl)
		digest := sha256.Sum256([]byte(input))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatalf("SignPKCS1v15: %v", err)
		}
		return input + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	iss.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                 iss.srv.URL,
				"authorization_endpoint": iss.srv.URL + "/authorize",
				"token_endpoint":         iss.srv.URL + "/oauth/token",
				"jwks_uri":               iss.srv.URL + "/jwks.json",
			})
		case "/jwks.json":
			eBytes := big.NewInt(int64(key.E)).Bytes()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]any{{
					"kty": "RSA", "kid": "syn-k1", "alg": "RS256", "use": "sig",
					"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
					"e": base64.RawURLEncoding.EncodeToString(eBytes),
				}},
			})
		case "/oauth/token":
			_ = r.ParseForm()
			iss.mu.Lock()
			ws, at, rt := iss.workspaceID, iss.accessToken, iss.refreshToken
			iss.mu.Unlock()
			now := time.Now().Unix()
			idTok := signJWT(map[string]any{
				"iss": iss.srv.URL, "aud": auth.CodexOAuthClientID, "sub": "same-member",
				"email": "member@example.com", "name": "Synthetic Member",
				"iat": now, "exp": now + 3600,
				"https://api.openai.com/auth": map[string]any{
					"chatgpt_account_id": ws,
					"chatgpt_plan_type":  "team",
				},
			})
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  at,
				"refresh_token": rt,
				"id_token":      idTok,
				"token_type":    "Bearer",
				"expires_in":    3600,
				"scope":         "openid profile email offline_access",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(iss.srv.Close)
	return iss
}

// TestCodexWorkspaceReauthPreservesOtherWorkspaceIdentityAndPins verifies with
// synthetic fixtures that reauthorizing one Codex workspace (and rejecting a
// mismatched workspace grant) leaves the other workspace's saved identity,
// credentials, label, and pinned provider routing completely unchanged.
func TestCodexWorkspaceReauthPreservesOtherWorkspaceIdentityAndPins(t *testing.T) {
	issuer := newSyntheticCodexOIDCIssuer(t)
	var capture codexCapture
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture.record(r)
		codexSSE(w, "ok")
	}))
	defer backend.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	srv.siwc.SetIssuerForTest(issuer.srv.URL)
	srv.siwc.SetHTTPClientForTest(issuer.srv.Client())
	srv.siwc.SetCodexBaseURLForTest(backend.URL)
	srv.siwc.SetCodexCallbackAddrForTest("127.0.0.1:0")

	cbClient := &http.Client{Timeout: 5 * time.Second}
	signIn := func(ws, at, rt, target string) (auth.AccountSummary, url.Values, int, string, error) {
		issuer.mu.Lock()
		issuer.workspaceID, issuer.accessToken, issuer.refreshToken = ws, at, rt
		issuer.mu.Unlock()
		var authQuery url.Values
		var cbStatus int
		var cbBody string
		var cbErr error
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		acc, err := srv.siwc.StartSignInWithMode(ctx, target, false, auth.AuthModeCodex, func(raw string) error {
			u, err := url.Parse(raw)
			if err != nil {
				cbErr = err
				cancel()
				return err
			}
			authQuery = u.Query()
			cbURL, err := url.Parse(authQuery.Get("redirect_uri"))
			if err != nil {
				cbErr = err
				cancel()
				return err
			}
			q := cbURL.Query()
			q.Set("code", "syn-code-"+ws)
			q.Set("state", authQuery.Get("state"))
			cbURL.RawQuery = q.Encode()
			resp, err := cbClient.Get(cbURL.String())
			if err != nil {
				cbErr = err
				cancel()
				return err
			}
			rawBody, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			cbStatus = resp.StatusCode
			cbBody = string(rawBody)
			return nil
		})
		if cbErr != nil {
			t.Fatalf("simulated OAuth callback request failed: %v", cbErr)
		}
		return acc, authQuery, cbStatus, cbBody, err
	}

	a, _, st, _, err := signIn("team-a", "access-a-1", "refresh-a-1", "")
	if err != nil || st != http.StatusOK {
		t.Fatalf("sign in workspace A: status=%d err=%v", st, err)
	}
	b, _, st, _, err := signIn("team-b", "access-b-1", "refresh-b-1", "")
	if err != nil || st != http.StatusOK || b.ID == a.ID {
		t.Fatalf("sign in workspace B: status=%d id=%q err=%v", st, b.ID, err)
	}
	if _, err := srv.siwc.SetWorkspaceLabel(a.ID, "Workspace A"); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.siwc.SetWorkspaceLabel(b.ID, "Workspace B"); err != nil {
		t.Fatal(err)
	}

	makeProvider := func(id, alias, pin string) config.ProviderConfig {
		return config.ProviderConfig{
			ID: id, Name: id, Enabled: true,
			API: "openai-responses", BaseURL: auth.DefaultCodexBaseURL,
			AuthType: "chatgpt-oauth", AccountID: pin, Source: "chatgpt",
			Models: []config.ModelConfig{{
				ID: "gpt-test", Alias: alias, Name: alias, Enabled: true,
				Inputs: []string{"text"}, SupportsTools: true,
				ContextWindow: 272000, MaxTokens: 128000,
			}},
		}
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{
		makeProvider("sub-a", "model-a", a.ID),
		makeProvider("sub-b", "model-b", b.ID),
	}
	cfg.Routing.FallbackEnabled = false
	cfg.Guardrails.MaxRetries = 0
	if err := store.Save(cfg); err != nil {
		t.Fatalf("save pinned providers: %v", err)
	}

	// Verify initial pinned routing before reauthorization.
	if rec := postGenerate(t, srv, "model-a", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != a.ID {
		t.Fatalf("initial model-a: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}
	if rec := postGenerate(t, srv, "model-b", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != b.ID {
		t.Fatalf("initial model-b: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}

	// Targeted reauthorization of workspace A rotates only A's credentials.
	updated, authQuery, cbStatus, cbBody, err := signIn("team-a", "access-a-2", "refresh-a-2", a.ID)
	if err != nil || updated.ID != a.ID || !updated.UpdatedExisting || updated.WorkspaceLabel != "Workspace A" {
		t.Fatalf("reauth A: %+v err=%v", updated, err)
	}
	if authQuery.Get("allowed_workspace_id") != "team-a" || authQuery.Get("current_workspace_id") != "team-a" {
		t.Fatalf("targeted reauth missing workspace params: %v", authQuery)
	}
	if cbStatus != http.StatusOK || !strings.Contains(cbBody, "Authorization complete") {
		t.Fatalf("reauth A callback: status=%d body=%s", cbStatus, cbBody)
	}

	// A mismatched targeted reauthorization of A returning team-b must fail and
	// leave both accounts and pins untouched.
	if _, _, cbStatus, cbBody, err = signIn("team-b", "wrong-token", "wrong-rt", a.ID); err == nil {
		t.Fatal("mismatched reauth unexpectedly succeeded")
	}
	if cbStatus != http.StatusBadRequest || !strings.Contains(cbBody, "Authorization failed") {
		t.Fatalf("mismatched callback: status=%d body=%s", cbStatus, cbBody)
	}

	// Re-read config.json and chatgpt-accounts.json from disk to confirm pins
	// and workspace B's saved identity/credentials did not change.
	reloaded, err := config.NewStore(store.Path())
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	reloadedCfg := reloaded.Get()
	if len(reloadedCfg.Providers) != 2 || reloadedCfg.Providers[0].AccountID != a.ID || reloadedCfg.Providers[1].AccountID != b.ID {
		t.Fatalf("provider pins changed after reauth: %+v", reloadedCfg.Providers)
	}

	rawAccounts, err := os.ReadFile(auth.DefaultChatGPTAccountsPath(dir))
	if err != nil {
		t.Fatalf("read accounts store: %v", err)
	}
	var persisted struct {
		Accounts []auth.Account `json:"accounts"`
	}
	if err := json.Unmarshal(rawAccounts, &persisted); err != nil {
		t.Fatalf("unmarshal accounts: %v", err)
	}
	if len(persisted.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(persisted.Accounts))
	}
	gotA, gotB := persisted.Accounts[0], persisted.Accounts[1]
	if gotA.ID != a.ID || gotA.ChatGPTAccountID != "team-a" || gotA.AccessToken != "access-a-2" || gotA.RefreshToken != "refresh-a-2" || gotA.WorkspaceLabel != "Workspace A" {
		t.Fatalf("unexpected workspace A after reauth: %+v", gotA)
	}
	if gotB.ID != b.ID || gotB.Subject != "same-member" || gotB.ChatGPTAccountID != "team-b" ||
		gotB.AccessToken != "access-b-1" || gotB.RefreshToken != "refresh-b-1" ||
		gotB.WorkspaceLabel != "Workspace B" || gotB.Priority != b.Priority || gotB.Active != b.Active || gotB.Disabled {
		t.Fatalf("workspace B changed after reauthorizing A: %+v", gotB)
	}

	// Verify pinned proxy requests after reauthorization: A uses rotated token,
	// B continues using its untouched identity and credentials.
	if rec := postGenerate(t, srv, "model-a", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != a.ID {
		t.Fatalf("post-reauth model-a: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}
	if rec := postGenerate(t, srv, "model-b", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != b.ID {
		t.Fatalf("post-reauth model-b: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}

	capture.mu.Lock()
	if len(capture.headers) != 4 {
		capture.mu.Unlock()
		t.Fatalf("expected 4 upstream proxy calls, got %d", len(capture.headers))
	}
	wantCalls := []struct{ token, ws string }{
		{"access-a-1", "team-a"},
		{"access-b-1", "team-b"},
		{"access-a-2", "team-a"},
		{"access-b-1", "team-b"},
	}
	for i, want := range wantCalls {
		h := capture.headers[i]
		if h.Get("Authorization") != "Bearer "+want.token || h.Get("ChatGPT-Account-ID") != want.ws {
			t.Errorf("proxy call %d: auth=%q ws=%q, want Bearer %s / %s", i, h.Get("Authorization"), h.Get("ChatGPT-Account-ID"), want.token, want.ws)
		}
	}
	capture.mu.Unlock()

	// CustomHeaders must never override the selected Codex workspace header or Bearer token,
	// while still allowing custom User-Agent / originator / version / session_id overrides as on main.
	cfgWithSpoof := reloaded.Get()
	cfgWithSpoof.Providers[0].CustomHeaders = map[string]string{
		"chatgpt-account-id": "workspace-spoof",
		"Authorization":      "Bearer spoof-token",
		"User-Agent":         "custom-agent/1.0",
		"originator":         "custom-originator",
		"version":            "9.9.9",
		"session_id":         "custom-session",
		"X-Keep-Custom":      "ok",
	}
	if err := store.Save(cfgWithSpoof); err != nil {
		t.Fatalf("save spoofed header config: %v", err)
	}
	if rec := postGenerate(t, srv, "model-a", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != a.ID {
		t.Fatalf("spoofed header request failed: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}
	capture.mu.Lock()
	last := capture.headers[len(capture.headers)-1]
	capture.mu.Unlock()
	if got := last.Get("Authorization"); got != "Bearer access-a-2" {
		t.Fatalf("CustomHeaders overwrote Authorization: got %q, want Bearer access-a-2", got)
	}
	if got := last.Get("ChatGPT-Account-ID"); got != "team-a" {
		t.Fatalf("CustomHeaders overwrote ChatGPT-Account-ID: got %q, want team-a", got)
	}
	if got := last.Get("User-Agent"); got != "custom-agent/1.0" {
		t.Fatalf("Codex headers overwrote custom User-Agent: got %q, want custom-agent/1.0", got)
	}
	if got := last.Get("originator"); got != "custom-originator" {
		t.Fatalf("Codex headers overwrote custom originator: got %q, want custom-originator", got)
	}
	if got := last.Get("version"); got != "9.9.9" {
		t.Fatalf("Codex headers overwrote custom version: got %q, want 9.9.9", got)
	}
	if got := last.Get("session_id"); got != "custom-session" {
		t.Fatalf("Codex headers overwrote custom session_id: got %q, want custom-session", got)
	}
	if got := last.Get("X-Keep-Custom"); got != "ok" {
		t.Fatalf("non-protected CustomHeader dropped: got %q", got)
	}

	// When the selected Codex account has an empty ChatGPTAccountID, a spoofed
	// CustomHeaders chatgpt-account-id must be stripped from the outbound request.
	persisted.Accounts[0].ChatGPTAccountID = ""
	rawEmptyWS, err := json.MarshalIndent(struct {
		Version  int            `json:"version"`
		Accounts []auth.Account `json:"accounts"`
	}{Version: 1, Accounts: persisted.Accounts}, "", "  ")
	if err != nil {
		t.Fatalf("marshal empty-ws accounts: %v", err)
	}
	if err := os.WriteFile(auth.DefaultChatGPTAccountsPath(dir), rawEmptyWS, 0o600); err != nil {
		t.Fatalf("write empty-ws accounts: %v", err)
	}
	if rec := postGenerate(t, srv, "model-a", "generateContent"); rec.Code != http.StatusOK || rec.Header().Get("X-BYOM-Account") != a.ID {
		t.Fatalf("empty-ws spoofed header request failed: code=%d acct=%q", rec.Code, rec.Header().Get("X-BYOM-Account"))
	}
	capture.mu.Lock()
	emptyWSLast := capture.headers[len(capture.headers)-1]
	capture.mu.Unlock()
	if got := emptyWSLast.Get("ChatGPT-Account-ID"); got != "" {
		t.Fatalf("spoofed ChatGPT-Account-ID leaked on empty-workspace account: got %q", got)
	}
	if got := emptyWSLast.Get("Authorization"); got != "Bearer access-a-2" {
		t.Fatalf("empty-ws Authorization mismatch: got %q", got)
	}
}
