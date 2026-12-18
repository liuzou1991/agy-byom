package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/auth"
	"agy-byom/internal/config"
	"agy-byom/internal/protocol"
	"agy-byom/internal/router"
)

func enableTestFast(cfg *config.Config) {
	m := &cfg.Providers[0].Models[0]
	m.Alias, m.Name = "astra", "Astra"
	m.CodexFastSupported, m.CodexFastMode = true, true
	m.Reasoning = true
	m.Thinking = config.ThinkingConfig{Mode: "anthropic-adaptive", Efforts: []string{"low", "high"}, DefaultLevel: "low"}
}

func codexTierSSE(w http.ResponseWriter, tier string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, `data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","service_tier":%q,"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}}`+"\n\ndata: [DONE]\n\n", tier)
}

func TestCodexFastPickerRoundTrip(t *testing.T) {
	// Start with one saved model, then feed the actual generated picker URLs
	// back through the proxy. Only an explicit Fast selection can spend more.
	capture := &codexCapture{}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := capture.record(r)
		if p["service_tier"] == nil {
			codexSSE(w, "standard")
			return
		}
		codexTierSSE(w, "priority")
	}))
	defer backend.Close()
	srv := newCodexTestServer(t, newFakeSIWCIssuer(t), backend.URL)
	cfg := srv.store.Get()
	enableTestFast(&cfg)
	if err := srv.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	groups := map[string]any{"native": map[string]any{"displayName": "Native"}}
	doc := map[string]any{"groupedModels": groups, "models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(doc, cfg)
	rows := doc["models"].(map[string]any)
	if len(rows) != 4 || len(groups) != 3 || len(srv.store.Get().Providers[0].Models) != 1 {
		t.Fatalf("expected two groups with two efforts from one model, got %d rows, %v", len(rows), groups)
	}
	for _, tc := range []struct{ key, label, wire, tier string }{
		{"astra", "Astra", "gpt-test", ""},
		{"astra-fast", "Astra Fast", "astra-fast", "priority"},
	} {
		if groups["byom/"+tc.key].(map[string]any)["displayName"] != tc.label {
			t.Fatalf("missing group %s", tc.label)
		}
		entry := catalogEntryByName(t, doc, "byom/"+tc.key+"-high", tc.label+" (High)")
		wire := strings.TrimPrefix(entry["modelUrl"].(string), "gemini-api://")
		if wire != tc.wire+"@high" {
			t.Fatalf("unexpected wire ID: %s", wire)
		}
		for _, action := range []string{"generateContent", "streamGenerateContent"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1beta/models/"+wire+":"+action+"?alt=sse", strings.NewReader(siwcTestBody))
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s: %d %s", wire, action, rec.Code, rec.Body.String())
			}
			capture.mu.Lock()
			i := len(capture.payloads) - 1
			p, h := capture.payloads[i], capture.headers[i]
			capture.mu.Unlock()
			if p["model"] != "gpt-test" || p["reasoning"].(map[string]any)["effort"] != "high" {
				t.Fatalf("model or effort changed: %v", p)
			}
			got, ok := p["service_tier"].(string)
			if got != tc.tier || ok != (tc.tier != "") {
				t.Fatalf("%s: unexpected tier %v", wire, p["service_tier"])
			}
			wantHint := ""
			if tc.tier != "" {
				wantHint = "model=gpt-test;tier=priority"
			}
			if h.Get("x-codex-routing-hint") != wantHint {
				t.Fatalf("%s: unexpected routing hint", wire)
			}
			ev := srv.telemetry.Summary(1).RecentRequests[0]
			wantConfirmation := ""
			if tc.tier != "" {
				wantConfirmation = "unverified"
			}
			if ev.ModelID != "gpt-test" || ev.RequestedTier != tc.tier || ev.ServiceTier != tc.tier || ev.TierConfirmation != wantConfirmation {
				t.Fatalf("%s: unexpected event %+v", wire, ev)
			}
		}
	}
	entries := antigravity.BuildCustomModelsList(cfg)
	if len(entries) != 2 || !strings.HasSuffix(entries[0].ModelName, "/models/gpt-test") || !strings.HasSuffix(entries[1].ModelName, "/models/astra-fast") {
		t.Fatalf("static entries: %v", entries)
	}
	cfg.Providers[0].Models[0].CodexFastMode = false
	InjectBYOMModelsIntoCatalog(doc, cfg)
	if len(rows) != 2 || len(groups) != 2 || groups["byom/astra-fast"] != nil || len(antigravity.BuildCustomModelsList(cfg)) != 1 {
		t.Fatal("Fast entry survived disable")
	}
	if _, ok := router.ResolveExplicitModel(cfg, "astra-fast"); ok {
		t.Fatal("stale alias still resolves")
	}
}

func TestCodexFastVisibilityAndRouting(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Providers = []config.ProviderConfig{{ID: "p", Enabled: true, AuthType: "chatgpt-oauth", API: "openai-responses", Models: []config.ModelConfig{{ID: "gpt-test", Enabled: true}}}}
	enableTestFast(&cfg)
	cfg.Routing.BackgroundGuard = false
	cfg.Routing.DefaultModel = "astra-fast"
	cfg.Routing.FallbackEnabled = true
	flat := map[string]any{"models": map[string]any{}}
	InjectBYOMModelsIntoCatalog(flat, cfg)
	if got := catalogEntryByName(t, flat, "byom/astra-fast", "Astra Fast")["modelUrl"]; got != "gemini-api://astra-fast@low" {
		t.Fatalf("flat URL=%v", got)
	}
	for _, tc := range []struct {
		key  string
		sig  protocol.RequestSignals
		fast bool
	}{
		{"astra-fast", protocol.RequestSignals{}, true},
		{"gpt-test", protocol.RequestSignals{}, false},
		{"p/gpt-test", protocol.RequestSignals{}, false},
		{"astra", protocol.RequestSignals{}, false},
		{"unknown", protocol.RequestSignals{}, false},
		{"astra-fast", protocol.RequestSignals{IsCompaction: true}, false},
		{"astra-fast", protocol.RequestSignals{SubagentMode: "flash"}, false},
		{"astra-fast", protocol.RequestSignals{SystemPreview: "generate a short title"}, false},
	} {
		plan, err := router.Resolve(cfg, tc.key, tc.sig, nil)
		if err != nil || plan.Primary.CodexFast != tc.fast || plan.Primary.Ref != "p/gpt-test" || len(plan.Fallbacks) != 0 {
			t.Errorf("%s %+v: fast=%t ref=%s fallbacks=%d err=%v", tc.key, tc.sig, plan.Primary.CodexFast, plan.Primary.Ref, len(plan.Fallbacks), err)
		}
	}
	m := &cfg.Providers[0].Models[0]
	m.Hidden = true
	if _, ok := router.ResolveExplicitModel(cfg, "astra-fast"); ok {
		t.Fatal("hidden Fast entry exposed")
	}
	m.Hidden = false
	m.Enabled = false
	if len(antigravity.BuildCustomModelsList(cfg)) != 0 {
		t.Fatal("disabled Fast entry exposed")
	}
}

func TestCodexFastUnconfirmedTier(t *testing.T) {
	// Neither an omitted tier nor a default echo warrants a retry or fallback.
	for _, echo := range []string{"", "default", "auto"} {
		t.Run("echo="+echo, func(t *testing.T) {
			var calls atomic.Int32
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if (&codexCapture{}).record(r)["service_tier"] != "priority" {
					t.Error("missing outbound priority tier")
				}
				if echo == "" {
					codexSSE(w, "ok")
					return
				}
				codexTierSSE(w, echo)
			}))
			defer backend.Close()
			srv := newCodexTestServer(t, newFakeSIWCIssuer(t), backend.URL)
			cfg := srv.store.Get()
			enableTestFast(&cfg)
			if err := srv.store.Save(cfg); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1beta/models/astra-fast@high:streamGenerateContent?alt=sse", strings.NewReader(siwcTestBody)))
			if rec.Code != http.StatusOK {
				t.Fatal(rec.Body.String())
			}
			ev := srv.telemetry.Summary(1).RecentRequests[0]
			if calls.Load() != 1 || ev.FallbackUsed || ev.ErrorClass != "" || ev.RequestedTier != "priority" || ev.ServiceTier != echo || ev.TierConfirmation != "unverified" {
				t.Fatalf("calls=%d, event=%+v", calls.Load(), ev)
			}
		})
	}
}

func TestCodexFastIgnoresSIWC(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := (&codexCapture{}).record(r)
		if p["service_tier"] != nil || r.Header.Get("x-codex-routing-hint") != "" {
			t.Error("Codex tier sent to SIWC")
		}
		codexSSE(w, "ok")
	}))
	defer backend.Close()
	srv := newSIWCTestServer(t, newFakeSIWCIssuer(t), backend.URL)
	cfg := srv.store.Get()
	enableTestFast(&cfg)
	if err := srv.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1beta/models/astra-fast@high:generateContent", strings.NewReader(siwcTestBody)))
	if rec.Code != http.StatusOK || srv.telemetry.Summary(1).RecentRequests[0].RequestedTier != "" {
		t.Fatalf("unexpected SIWC response: %s", rec.Body.String())
	}
}

func TestCodexFastPoolExhaustion(t *testing.T) {
	for _, tc := range []struct {
		name        string
		calls       int32
		lastAccount string
	}{
		{"pinned", 1, "chatgpt-codex-t1"},
		{"pool", 2, "chatgpt-codex-p2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if (&codexCapture{}).record(r)["service_tier"] != "priority" {
					t.Error("missing outbound priority tier")
				}
				http.Error(w, `{"error":{"type":"usage_limit_reached","resets_in_seconds":1800}}`, http.StatusTooManyRequests)
			}))
			defer backend.Close()
			issuer := newFakeSIWCIssuer(t)
			var srv *Server
			if tc.calls == 1 {
				srv = newCodexTestServer(t, issuer, backend.URL)
			} else {
				srv = newCodexPoolTestServer(t, issuer, backend.URL, auth.PoolConfig{})
			}
			cfg := srv.store.Get()
			enableTestFast(&cfg)
			if err := srv.store.Save(cfg); err != nil {
				t.Fatal(err)
			}
			// The next request sees only cooling accounts and sends nothing.
			for _, want := range []struct{ tier, account string }{{"priority", tc.lastAccount}, {"", ""}} {
				rec := postGenerate(t, srv, "astra-fast@high", "generateContent")
				ev := srv.telemetry.Summary(1).RecentRequests[0]
				if rec.Code != http.StatusTooManyRequests || calls.Load() != tc.calls || ev.RequestedTier != want.tier || ev.AccountID != want.account || ev.ServiceTier != "" {
					t.Fatalf("status=%d calls=%d event=%+v", rec.Code, calls.Load(), ev)
				}
			}
		})
	}
}

func TestCodexFastInvalidEndpointHasNoRequestedTier(t *testing.T) {
	srv := newCodexTestServer(t, newFakeSIWCIssuer(t), "http://invalid%zz")
	cfg := srv.store.Get()
	enableTestFast(&cfg)
	if err := srv.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	rec := postGenerate(t, srv, "astra-fast@high", "generateContent")
	if ev := srv.telemetry.Summary(1).RecentRequests[0]; rec.Code != http.StatusBadRequest || ev.RequestedTier != "" {
		t.Fatalf("status=%d event=%+v", rec.Code, ev)
	}
}

func TestCodexFastKeepsFlashWireRequest(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := (&codexCapture{}).record(r)
		if payload["model"] != "lite" || payload["service_tier"] != nil {
			t.Errorf("byom-fast sent model=%v tier=%v", payload["model"], payload["service_tier"])
		}
		codexSSE(w, "ok")
	}))
	defer backend.Close()
	srv := newCodexTestServer(t, newFakeSIWCIssuer(t), backend.URL)
	cfg := srv.store.Get()
	enableTestFast(&cfg)
	p := &cfg.Providers[0]
	p.Models[0].Alias = "byom"
	p.Models = append(p.Models, config.ModelConfig{ID: "lite", Alias: "lite", Name: "Lite", Enabled: true})
	cfg.Routing.TierMap = map[string]string{"flash": p.ID + "/lite"}
	for _, on := range []bool{false, true} {
		p.Models[0].CodexFastMode = on
		if err := srv.store.Save(cfg); err != nil {
			t.Fatal(err)
		}
		if rec := postGenerate(t, srv, "byom-fast", "generateContent"); rec.Code != http.StatusOK {
			t.Fatalf("Fast=%v: status=%d", on, rec.Code)
		}
	}
}
