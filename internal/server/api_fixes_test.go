package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agy-byom/internal/auth"
	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
)

// POST /api/v1/reload picks up config.json changes written outside the gateway
// (CLI mutators) so the running store/router no longer serve stale config.
func TestReloadConfigEndpoint(t *testing.T) {
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Providers = []config.ProviderConfig{{
		ID: "p1", Name: "Provider 1", Enabled: true,
		API: "anthropic-messages", BaseURL: "https://api.example.com",
		AuthType: "apiKey", APIKey: config.NewSecret("sk-p1"),
		Models: []config.ModelConfig{{ID: "m1", Alias: "m1", Enabled: true}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// External writer (CLI) mutates the vault directly.
	ext, err := config.NewStore(store.Path())
	if err != nil {
		t.Fatalf("external NewStore: %v", err)
	}
	extCfg := ext.Get()
	extCfg.Guardrails.MaxConcurrent = 7
	extCfg.Providers[0].Models = append(extCfg.Providers[0].Models, config.ModelConfig{ID: "m2", Alias: "m2", Enabled: true})
	if err := ext.Save(extCfg); err != nil {
		t.Fatalf("external Save: %v", err)
	}
	if got := srv.store.Get().Guardrails.MaxConcurrent; got == 7 {
		t.Fatalf("running store unexpectedly already in sync before reload")
	}

	resp, err := ts.Client().Post(ts.URL+"/api/v1/reload", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST reload: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var out struct {
		OK         bool          `json:"ok"`
		ConfigPath string        `json:"configPath"`
		Config     config.Config `json:"config"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode reload response: %v", err)
	}
	if !out.OK || out.ConfigPath != store.Path() {
		t.Fatalf("unexpected reload response: %+v", out)
	}
	if out.Config.Guardrails.MaxConcurrent != 7 || len(out.Config.Providers[0].Models) != 2 {
		t.Fatalf("reload did not pick up external changes: %+v", out.Config)
	}
	if got := srv.store.Get().Guardrails.MaxConcurrent; got != 7 {
		t.Fatalf("running guard config not updated, MaxConcurrent=%d", got)
	}

	// Method + admin protections apply.
	if r, err := ts.Client().Get(ts.URL + "/api/v1/reload"); err != nil || r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET reload should be 405, got err=%v", err)
	} else {
		r.Body.Close()
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/reload", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "evil.example.com:24180"
	if r, err := ts.Client().Do(req); err != nil || r.StatusCode != http.StatusForbidden {
		t.Fatalf("non-loopback Host reload should be 403, got err=%v", err)
	} else {
		r.Body.Close()
	}
}

func TestReloadConfigMissingVault(t *testing.T) {
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reload", nil)
	req.Host = "127.0.0.1:24180"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing vault, got %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["ok"] != false || out["error"] == "" {
		t.Fatalf("expected ok:false with error, got %v", out)
	}
}

func TestListenAddrIPv6(t *testing.T) {
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Server.Host = "::1"
	cfg.Server.Port = 24180
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	if got := srv.ListenAddr(); got != "[::1]:24180" {
		t.Fatalf("ListenAddr for ::1 = %q, want [::1]:24180", got)
	}
	cfg.Server.Host = "127.0.0.1"
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save v4 host: %v", err)
	}
	if got := srv.ListenAddr(); got != "127.0.0.1:24180" {
		t.Fatalf("ListenAddr for 127.0.0.1 = %q, want 127.0.0.1:24180", got)
	}
}

// Discovering ChatGPT models must keep the reasoning/context metadata the
// Studio needs to prefill model settings (parity with /api/v1/chatgpt/models).
func TestDiscoverModelsPreservesChatGPTMetadata(t *testing.T) {
	issuer := newFakeSIWCIssuer(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/models") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":[{"slug":"gpt-6-luna","display_name":"GPT 6 Luna","context_window":272000,"default_reasoning_level":"medium","supported_reasoning_efforts":["low","medium","high","xhigh"],"input_modalities":["text","image"]}]}`)
			return
		}
		codexSSE(w, "pong")
	}))
	defer backend.Close()

	srv := newCodexTestServer(t, issuer, backend.URL)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/providers/models", strings.NewReader(`{"providerId":"chatgpt-sub"}`))
	req.Host = "127.0.0.1:24180"
	req.Header.Set("Content-Type", "application/json")
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("discover status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK     bool `json:"ok"`
		Models []struct {
			ID               string   `json:"id"`
			Name             string   `json:"name"`
			ContextWindow    int      `json:"contextWindow"`
			Reasoning        bool     `json:"reasoning"`
			ReasoningEfforts []string `json:"reasoningEfforts"`
			DefaultEffort    string   `json:"defaultEffort"`
			Inputs           []string `json:"inputs"`
		} `json:"models"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.OK || len(out.Models) != 1 {
		t.Fatalf("discover response: %s", rec.Body.String())
	}
	m := out.Models[0]
	if m.ContextWindow != 272000 || !m.Reasoning || m.DefaultEffort != "medium" {
		t.Fatalf("metadata lost in discover response: %+v", m)
	}
	if len(m.ReasoningEfforts) != 4 || len(m.Inputs) != 2 {
		t.Fatalf("efforts/inputs lost in discover response: %+v", m)
	}
}

func TestChatGPTFastDiscoveryByAuthMode(t *testing.T) {
	issuer := newFakeSIWCIssuer(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"models":[{"slug":"gpt-test","service_tiers":[{"id":"priority","name":"Fast"}]}]}`)
	}))
	defer backend.Close()
	for _, tc := range []struct {
		mode     string
		srv      *Server
		wantFast bool
	}{
		{"codex", newCodexTestServer(t, issuer, backend.URL), true},
		{"siwc", newSIWCTestServer(t, issuer, backend.URL), false},
	} {
		for _, path := range []string{"/api/v1/chatgpt/models", "/api/v1/providers/models"} {
			t.Run(tc.mode+path, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"providerId":"chatgpt-sub"}`))
				req.Host = "127.0.0.1:24180"
				req.Header.Set("Content-Type", "application/json")
				tc.srv.Handler().ServeHTTP(rec, req)
				var out struct {
					OK     bool             `json:"ok"`
					Models []map[string]any `json:"models"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || len(out.Models) != 1 {
					t.Fatalf("discovery: %s, err: %v", rec.Body.String(), err)
				}
				fast, present := out.Models[0]["codexFastSupported"]
				if present != tc.wantFast || (present && fast != true) {
					t.Fatalf("unexpected Fast metadata: %+v", out.Models)
				}
			})
		}
	}
}

// Probing an unsaved UI edit (baseUrl etc. present, no models in the request)
// must still see the saved model's reasoning flag.
func TestTestProviderDraftProbeKeepsSavedReasoning(t *testing.T) {
	var seenBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"chatcmpl-1","choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`)
	}))
	defer upstream.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Server.AllowInsecureLAN = true
	cfg.Providers = []config.ProviderConfig{{
		ID: "gemini-api", Name: "Google AI Studio", Enabled: true,
		API: "openai-compatible", BaseURL: upstream.URL,
		APIKey: config.NewSecret("sk-gem"),
		Models: []config.ModelConfig{{
			ID: "gemini-3.8-flash", Alias: "gemini-3.8-flash", Enabled: true, Reasoning: true,
		}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Draft-style probe: sends baseUrl/auth/apiKey but no models list.
	resp, err := ts.Client().Post(ts.URL+"/api/v1/providers/test", "application/json", strings.NewReader(`{
		"providerId":"gemini-api","modelId":"gemini-3.8-flash",
		"baseUrl":"`+upstream.URL+`","api":"openai-compatible","auth":"bearer","apiKey":"sk-gem"
	}`))
	if err != nil {
		t.Fatalf("POST test: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["ok"] != true {
		t.Fatalf("draft probe failed: %v", out)
	}
	if seenBody["reasoning_effort"] != "low" {
		t.Fatalf("expected reasoning_effort=low for saved reasoning model on draft probe, got %#v", seenBody["reasoning_effort"])
	}
}

// A malformed upstream body must surface a decode error, not the misleading
// "did not emit a tool call".
func TestTestToolsSurfacesUnmarshalError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `this is not json`)
	}))
	defer upstream.Close()

	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := store.Get()
	cfg.Server.AllowInsecureLAN = true
	cfg.Providers = []config.ProviderConfig{{
		ID: "p1", Name: "P1", Enabled: true,
		API: "openai-compatible", BaseURL: upstream.URL, AuthType: "bearer",
		APIKey: config.NewSecret("sk-p1"),
		Models: []config.ModelConfig{{ID: "m1", Alias: "m1", Enabled: true, SupportsTools: true}},
	}}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := ts.Client().Post(ts.URL+"/api/v1/providers/test-tools", "application/json", strings.NewReader(`{"providerId":"p1","modelId":"m1"}`))
	if err != nil {
		t.Fatalf("POST test-tools: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["ok"] != false {
		t.Fatalf("expected ok:false for malformed body, got %v", out)
	}
	errMsg, _ := out["error"].(string)
	if !strings.Contains(errMsg, "decode upstream tool-test response") {
		t.Fatalf("expected decode error surfaced, got %q", errMsg)
	}
	if strings.Contains(errMsg, "did not emit a tool call") {
		t.Fatalf("malformed body must not be reported as missing tool call: %q", errMsg)
	}
}

// handleKiroUsage must not short-circuit on the BYOM sign-in file: kiro-cli /
// Kiro IDE credentials are valid too (auth.KiroUsage resolves them).
func TestKiroUsageSupportsExternalCredentials(t *testing.T) {
	home := t.TempDir()
	isolateServerTestUserEnv(t, home)
	dir := t.TempDir()
	store, err := config.NewStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	srv := New(store, telemetry.NewStore(filepath.Join(dir, "data")))
	if auth.KiroSignedIn() {
		t.Fatalf("test env unexpectedly holds a BYOM Kiro sign-in")
	}

	// No credentials anywhere: signedIn=false.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/kiro/usage", nil)
	req.Host = "127.0.0.1:24180"
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out["ok"] != true || out["signedIn"] != false {
		t.Fatalf("expected ok:true signedIn:false without any credentials, got %d %v", rec.Code, out)
	}

	// Simulate a cached usage from an external (kiro-cli / IDE) sign-in: the
	// GET path must serve it instead of claiming signedOut because the BYOM
	// token file is absent.
	srv.kiroUsage.Lock()
	srv.kiroUsage.ok = true
	srv.kiroUsage.at = time.Now()
	srv.kiroUsage.acct = auth.KiroAccount{Email: "ide@example.com", Plan: "Pro", Method: "Social sign-in", CreditsUsed: 3, CreditsLimit: 50}
	srv.kiroUsage.Unlock()

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/kiro/usage", nil)
	req.Host = "127.0.0.1:24180"
	srv.Handler().ServeHTTP(rec, req)
	out = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out["ok"] != true || out["signedIn"] != true {
		t.Fatalf("cached external usage must be served, got %d %v", rec.Code, out)
	}
	acct, _ := out["account"].(map[string]any)
	if acct == nil || acct["email"] != "ide@example.com" {
		t.Fatalf("cached account lost: %v", out)
	}
}
