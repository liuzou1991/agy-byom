package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agy-byom/internal/auth"
	"agy-byom/internal/config"
	"agy-byom/internal/telemetry"
	"agy-byom/internal/version"
)

// --- helpers ---

// cliEnv isolates HOME / config dir / Antigravity settings so a CLI test never
// touches the user's real vault, plugin or settings.
func cliEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	isolateSyncCommandEnvironment(t, dir)
	return dir
}

// runCLI runs a command, returning stdout, stderr and the error (captureSync
// CommandOutput fails the test on error, which these cases need to inspect).
func runCLI(t *testing.T, run func() error) (string, string, error) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outFile, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = outFile, errFile
	runErr := run()
	os.Stdout, os.Stderr = oldOut, oldErr
	read := func(f *os.File) string {
		_, _ = f.Seek(0, io.SeekStart)
		b, _ := io.ReadAll(f)
		_ = f.Close()
		return string(b)
	}
	return read(outFile), read(errFile), runErr
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func closedGatewayPort(t *testing.T) int {
	t.Helper()
	// A port nothing listens on: bind, note it, close.
	return freePort(t)
}

func writeVault(t *testing.T, home string, port int, mutate func(*config.Config)) string {
	t.Helper()
	cfgPath := filepath.Join(home, "config.json")
	store, err := config.NewStore(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = port
	cfg.Antigravity.SettingsPath = filepath.Join(home, "antigravity-settings.json")
	cfg.Antigravity.IDESettingsPath = filepath.Join(home, "ide-settings.json")
	cfg.Antigravity.HubSettingsPath = filepath.Join(home, "hub-settings.json")
	if mutate != nil {
		mutate(&cfg)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func localProvider(id string, models ...string) config.ProviderConfig {
	p := config.ProviderConfig{
		ID: id, Name: id, Enabled: true, API: "openai-compatible",
		BaseURL: "http://127.0.0.1:11434/v1", AuthType: "none", Source: "local",
	}
	for _, m := range models {
		p.Models = append(p.Models, config.ModelConfig{ID: m, Alias: m, Enabled: true, SupportsTools: true})
	}
	return p
}

// --- serve shutdown ---

func TestServeWaitsForTelemetryFlushBeforeReturning(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	orig := flushTelemetry
	defer func() { flushTelemetry = orig }()
	var flushed atomic.Bool
	release := make(chan struct{})
	flushTelemetry = func(*telemetry.Store) {
		<-release // a slow flush: the old code returned before this finished
		flushed.Store(true)
	}

	returned := make(chan error, 1)
	go func() {
		returned <- serveUntilSignalled(ctx, httpServer, ln, telemetry.NewStore(""), ln.Addr().String(), "vault.json")
	}()

	// Wait for the listener to accept, then signal shutdown.
	deadline := time.Now().Add(3 * time.Second)
	for {
		resp, gerr := http.Get("http://" + ln.Addr().String() + "/")
		if gerr == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never came up: %v", gerr)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	select {
	case err := <-returned:
		t.Fatalf("serveUntilSignalled returned before the flush finished (err=%v)", err)
	case <-time.After(150 * time.Millisecond):
	}
	if flushed.Load() {
		t.Fatal("flush completed but the test still observed an early return")
	}
	close(release)
	select {
	case err := <-returned:
		if err != nil {
			t.Fatalf("serveUntilSignalled: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveUntilSignalled never returned after the flush")
	}
	if !flushed.Load() {
		t.Fatal("telemetry flush was skipped on shutdown")
	}
}

// --- status ---

func TestStatusAcceptsJSONFlag(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/overview" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"endpoint":"http://127.0.0.1:24180","uptimeSec":12,"inFlight":0,"health":{"breakers":[]},"antigravity":{"inSync":true}}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	for _, args := range [][]string{{"--config", cfgPath, "--json"}, {"--config", cfgPath}} {
		stdout, stderr, err := runCLI(t, func() error { return cmdStatus(args) })
		if err != nil {
			t.Fatalf("status %v: %v (stderr=%s)", args, err, stderr)
		}
		var out map[string]any
		if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
			t.Fatalf("status %v did not print JSON: %s", args, stdout)
		}
		if out["endpoint"] != "http://127.0.0.1:24180" {
			t.Fatalf("unexpected status payload: %v", out)
		}
	}
}

func TestStatusJSONOfflineReportsJSONError(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, stderr, err := runCLI(t, func() error { return cmdStatus([]string{"--config", cfgPath, "--json"}) })
	if err == nil {
		t.Fatal("status --json against an offline gateway must fail")
	}
	if !errors.Is(err, errSilent) {
		t.Fatalf("expected errSilent so main prints no second error line, got %v", err)
	}
	if stderr != "" {
		t.Fatalf("stderr must stay empty under --json, got %q", stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("offline status did not print JSON: %s", stdout)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "offline") {
		t.Fatalf("unexpected offline payload: %v", out)
	}
}

// --- test-tools ---

func TestTestToolsJSONErrorExitsNonZero(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":false,"error":"provider not found"}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	stdout, stderr, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "nonexistent", "--json"})
	})
	if err == nil {
		t.Fatal("test-tools --json must exit non-zero when the probe fails")
	}
	if !errors.Is(err, errSilent) || stderr != "" {
		t.Fatalf("expected a silent JSON failure, got err=%v stderr=%q", err, stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("stdout is not one JSON object: %s", stdout)
	}
	if out["ok"] != false || out["error"] != "provider not found" {
		t.Fatalf("gateway error payload was not preserved: %v", out)
	}
}

func TestTestToolsJSONOfflineEmitsJSON(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, stderr, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err == nil || !errors.Is(err, errSilent) {
		t.Fatalf("expected silent non-zero exit, got %v", err)
	}
	if stderr != "" {
		t.Fatalf("--json must not print plain text to stderr: %q", stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("offline test-tools did not print JSON: %s", stdout)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "offline") {
		t.Fatalf("unexpected offline payload: %v", out)
	}
}

func TestTestToolsJSONNonJSONBody(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html>bad gateway</html>")
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err == nil {
		t.Fatal("non-JSON gateway answer must fail")
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("stdout is not one JSON object: %s", stdout)
	}
	if !strings.Contains(fmt.Sprint(out["error"]), "502") {
		t.Fatalf("error should mention the HTTP status: %v", out)
	}
}

func TestTestToolsSuccessStillPassesThrough(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"providerId":"p1","modelId":"m1","latencyMs":42,"toolName":"ping"}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdTestTools([]string{"--config", cfgPath, "--provider", "p1", "--json"})
	})
	if err != nil {
		t.Fatalf("successful probe failed: %v", err)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil || out["ok"] != true {
		t.Fatalf("success payload changed: %s (%v)", stdout, jerr)
	}
}

// --- chatgpt CLI parsing ---

func TestChatGPTHelpForms(t *testing.T) {
	cliEnv(t)
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {}, {"--json"}, {"status", "--help"}, {"label", "--help"}} {
		stdout, _, err := runCLI(t, func() error { return cmdChatGPT(args) })
		if err != nil {
			t.Fatalf("chatgpt %v: %v", args, err)
		}
		if !strings.Contains(stdout, "Usage: agy-byom chatgpt") || !strings.Contains(stdout, `label --account id --label text`) || !strings.Contains(stdout, `--label ""`) {
			t.Fatalf("chatgpt %v did not print usage: %s", args, stdout)
		}
	}
}

func TestChatGPTFlagsAfterPositionalArgs(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	stdout, _, err := runCLI(t, func() error {
		return cmdChatGPT([]string{"--config", cfgPath, "status", "--json"})
	})
	if err != nil {
		t.Fatalf("chatgpt status --json: %v", err)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("trailing --json was ignored: %s", stdout)
	}
	if _, has := out["accounts"]; !has {
		t.Fatalf("unexpected status payload: %v", out)
	}

	// A flag before the subcommand still works.
	stdout, _, err = runCLI(t, func() error {
		return cmdChatGPT([]string{"--json", "--config", cfgPath, "status"})
	})
	if err != nil {
		t.Fatalf("chatgpt --json status: %v", err)
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("leading --json was ignored: %s", stdout)
	}

	// Positional account id with a trailing flag.
	stdout, _, err = runCLI(t, func() error {
		return cmdChatGPT([]string{"--config", cfgPath, "enable", "acc-1", "--json"})
	})
	if !errors.Is(err, errSilent) || !json.Valid([]byte(stdout)) || !strings.Contains(stdout, "acc-1") || strings.Contains(stdout, "unknown") {
		t.Fatalf("enable acc-1 --json must reach the account lookup, got %v: %s", err, stdout)
	}
}

func TestChatGPTWorkspaceCLI(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)
	before, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		stdout, stderr, err := runCLI(t, func() error {
			return cmdChatGPT(append([]string{"--config", cfgPath}, args...))
		})
		if err != nil || stderr != "" {
			t.Fatalf("chatgpt %v: %v %s %s", args, err, stdout, stderr)
		}
		for _, secret := range []string{"private-member", "private-workspace", "fake-token", "refresh-secret"} {
			if strings.Contains(stdout, secret) {
				t.Fatalf("chatgpt %v exposed private account data", args)
			}
		}
		return stdout
	}
	// Only local metadata parsing is exercised. Never import from the default path.
	path := filepath.Join(home, "fake-codex.json")
	importRow := func(workspace string, updated bool) auth.AccountSummary {
		t.Helper()
		claims := `{"sub":"private-member","email":"u@example.org","https://api.openai.com/auth":{"chatgpt_plan_type":"team","chatgpt_account_id":"private-workspace-` + workspace + `"}}`
		token := "fake-token." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".sig"
		if err := os.WriteFile(path, []byte(`{"access_token":"`+token+`","refresh_token":"refresh-secret-`+workspace+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
		out := run("import-codex", "--file", path, "--json")
		var a auth.AccountSummary
		if err := json.Unmarshal([]byte(out), &a); err != nil || a.ID == "" || a.WorkspaceTag == "" || !strings.Contains(out, `"updatedExisting"`) || a.UpdatedExisting != updated {
			t.Fatalf("import %s: %s (%v)", workspace, out, err)
		}
		return a
	}
	a, b := importRow("a", false), importRow("b", false)
	if a.ID == b.ID || a.WorkspaceTag == b.WorkspaceTag {
		t.Fatalf("same-email workspaces indistinguishable: %+v, %+v", a, b)
	}
	out := run("label", "--account", a.ID, "--label", "  研发部  ", "--json")
	var result struct {
		Accounts []auth.AccountSummary `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || len(result.Accounts) != 2 || result.Accounts[0].WorkspaceLabel != "研发部" || result.Accounts[1].WorkspaceLabel != "" {
		t.Fatalf("label: %s (%v)", out, err)
	}
	for _, args := range [][]string{
		{"--account", a.ID}, {"--label", "missing account"}, {"--account", a.ID, "--label"},
		{"--account", "", "--label", "empty ID"},
		{"--account", a.WorkspaceTag, "--label", "short tag"}, {"--account", a.ID, "--label", strings.Repeat("字", 65)},
	} {
		stdout, stderr, err := runCLI(t, func() error {
			return cmdChatGPT(append(append([]string{"--config", cfgPath, "label"}, args...), "--json"))
		})
		var failure map[string]any
		if !errors.Is(err, errSilent) || stderr != "" || json.Unmarshal([]byte(stdout), &failure) != nil || failure["ok"] != false || failure["error"] == nil {
			t.Fatalf("label %v: want a JSON error, got %v %s %s", args, err, stdout, stderr)
		}
	}
	if again := importRow("a", true); again.ID != a.ID || again.WorkspaceLabel != "研发部" {
		t.Fatalf("reimport changed identity or lost label: %+v", again)
	}
	out = run("status")
	for _, want := range []string{a.ID, b.ID, "研发部 · u@example.org · team · #" + a.WorkspaceTag, "u@example.org · team · #" + b.WorkspaceTag, "Unpinned", "only to this provider", "Global fallback"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status missing %q: %s", want, out)
		}
	}
	diagnostics, _, _ := runCLI(t, func() error { return cmdDoctor([]string{"--config", cfgPath, "--json", "--no-picker"}) })
	if !strings.Contains(diagnostics, a.ID) || strings.Contains(diagnostics, "研发部") {
		t.Fatalf("doctor must omit local labels: %s", diagnostics)
	}
	run("--label", "", "label", "--account", a.ID)
	out = run("status", "--json")
	if !json.Valid([]byte(out)) || strings.Contains(out, "研发部") || !strings.Contains(out, a.WorkspaceTag) || !strings.Contains(out, b.WorkspaceTag) {
		t.Fatalf("clear label changed identity or retained label: %s", out)
	}
	if after, err := os.ReadFile(cfgPath); err != nil || string(before) != string(after) {
		t.Fatalf("account commands changed model config: %v", err)
	}
}

func TestChatGPTWorkspaceDisplay(t *testing.T) {
	a := auth.AccountSummary{ID: "row", WorkspaceName: "Verified", WorkspaceTag: "123ABC"}
	if got := chatGPTAccountDisplay(a); got != "Verified · #123ABC" {
		t.Fatalf("name fallback: %s", got)
	}
	a.WorkspaceLabel = "Custom"
	if got := chatGPTAccountDisplay(a); got != "Custom · #123ABC" {
		t.Fatalf("label takes precedence: %s", got)
	}
	for _, action := range []string{"Added", "Updated"} {
		a.UpdatedExisting = action == "Updated"
		out, _, _ := runCLI(t, func() error { printChatGPTSaveResult(a, false); return nil })
		if !strings.Contains(out, action+" ChatGPT account: Custom · #123ABC") {
			t.Fatalf("unexpected login result: %s", out)
		}
	}
	a.WorkspaceMissing = true
	if got := chatGPTAccountDisplay(a); !strings.Contains(got, "login --account row") {
		t.Fatalf("missing workspace did not offer targeted sign-in: %s", got)
	}
	a.WorkspaceMemberMissing = true
	if got := chatGPTAccountDisplay(a); strings.Contains(got, "--account") || !strings.Contains(got, "separate account") {
		t.Fatalf("unknown member must not offer targeted sign-in: %s", got)
	}
}

func TestSplitFlagArgs(t *testing.T) {
	fs := flag.NewFlagSet("chatgpt", flag.ContinueOnError)
	fs.Bool("json", false, "")
	fs.String("account", "", "")
	fs.String("mode", "codex", "")
	flags, pos, err := splitFlagArgs(fs, []string{"enable", "acc-1", "--json", "--account", "acc-2", "--mode=codex", "extra"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(pos, ",") != "enable,acc-1,extra" {
		t.Fatalf("positional = %v", pos)
	}
	if strings.Join(flags, ",") != "--json,--account,acc-2,--mode=codex" {
		t.Fatalf("flags = %v", flags)
	}
	if err := fs.Parse(append(flags, pos...)); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if fs.Args()[0] != "enable" {
		t.Fatalf("subcommand lost: %v", fs.Args())
	}
}

// --- model merge on chatgpt models --add ---

func TestMergeChatGPTModelsPreservesUserCuration(t *testing.T) {
	existing := &config.ProviderConfig{ID: "chatgpt-sub", Models: []config.ModelConfig{
		{ID: "gpt-a", Alias: "my-a", Name: "My A", Enabled: false, Roles: []string{"executor"}, Tags: []string{"fast"}, Priority: 3,
			Thinking: config.ThinkingConfig{DefaultLevel: "high"}, ContextWindow: 1000, MaxTokens: 1000, DefaultMaxOut: 512},
		{ID: "gpt-old", Alias: "old", Enabled: true, Roles: []string{"orchestrator"}},
	}}
	fetched := []config.ModelConfig{
		{ID: "gpt-a", Alias: "gpt-a", Name: "GPT A", Enabled: true, ContextWindow: 400000, MaxTokens: 128000,
			Thinking: config.ThinkingConfig{Efforts: []string{"low", "medium", "high"}, DefaultLevel: "medium"}},
		{ID: "gpt-b", Alias: "gpt-b", Enabled: true},
	}
	got := mergeChatGPTModels(fetched, existing)
	if len(got) != 3 {
		t.Fatalf("expected fetched + retained models, got %d: %+v", len(got), got)
	}
	a := got[0]
	if a.Enabled || a.Alias != "my-a" || a.Name != "My A" || strings.Join(a.Roles, ",") != "executor" ||
		strings.Join(a.Tags, ",") != "fast" || a.Priority != 3 || a.Thinking.DefaultLevel != "high" {
		t.Fatalf("user curation was overwritten: %+v", a)
	}
	if a.ContextWindow != 400000 || a.MaxTokens != 128000 {
		t.Fatalf("upstream metadata was not refreshed: %+v", a)
	}
	if got[2].ID != "gpt-old" || !got[2].Enabled || strings.Join(got[2].Roles, ",") != "orchestrator" {
		t.Fatalf("model missing upstream was dropped: %+v", got[2])
	}

	// An effort upstream no longer offers must not be kept.
	existing.Models[0].Thinking.DefaultLevel = "xhigh"
	got = mergeChatGPTModels(fetched, existing)
	if got[0].Thinking.DefaultLevel != "medium" {
		t.Fatalf("stale effort kept: %+v", got[0].Thinking)
	}

	// Thinking Off, Hidden, SupportsTools=false, and extended user curation survive refresh.
	existing.Models[0].Hidden = true
	existing.Models[0].Reasoning = false
	existing.Models[0].SupportsTools = false
	existing.Models[0].PreserveReasoning = true
	existing.Models[0].CompactionEffort = "low"
	existing.Models[0].SystemPrompt = "custom prompt"
	existing.Models[0].StopSequences = []string{"STOP"}
	existing.Models[0].Pricing = &config.ModelPricingConfig{InputPerM: 1.5, OutputPerM: 6.0}
	existing.Models[0].Thinking = config.ThinkingConfig{Mode: "off", DefaultLevel: "off"}
	fetched[0].Reasoning = true
	fetched[0].SupportsTools = true
	fetched[0].Thinking.Mode = "anthropic-adaptive"
	got = mergeChatGPTModels(fetched, existing)
	if !got[0].Hidden || got[0].Reasoning || got[0].SupportsTools || got[0].Thinking.Mode != "off" ||
		got[0].Thinking.DefaultLevel != "off" || !got[0].PreserveReasoning || got[0].CompactionEffort != "low" ||
		got[0].SystemPrompt != "custom prompt" || strings.Join(got[0].StopSequences, ",") != "STOP" ||
		got[0].Pricing == nil || got[0].Pricing.InputPerM != 1.5 {
		t.Fatalf("extended user curation lost on refresh: %+v", got[0])
	}

	// No existing provider: fetched models pass through unchanged.
	if got := mergeChatGPTModels(fetched, nil); len(got) != 2 || got[0].Alias != "gpt-a" {
		t.Fatalf("nil existing changed the fetched list: %+v", got)
	}
}

// --- reload notification ---

func TestNotifyGatewayReloadPostsJSON(t *testing.T) {
	var gotPath, gotMethod, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotCT = r.URL.Path, r.Method, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = io.WriteString(w, `{"ok":true,"configPath":"/vault/config.json"}`)
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, srv.URL)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if gotPath != "/api/v1/reload" || gotMethod != http.MethodPost || gotCT != "application/json" || gotBody != "{}" {
		t.Fatalf("reload request = %s %s ct=%q body=%q", gotMethod, gotPath, gotCT, gotBody)
	}
	if stderr != "" {
		t.Fatalf("successful reload must be silent, got %q", stderr)
	}
}

func TestNotifyGatewayReloadOfflineIsNoOp(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", closedGatewayPort(t)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if stderr != "" {
		t.Fatalf("offline gateway must be a no-op, got %q", stderr)
	}
}

func TestNotifyGatewayReloadNon2xxWarns(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"ok":false,"error":"unknown route"}`)
	}))
	defer srv.Close()
	cfg := config.DefaultConfig()
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, srv.URL)
	_, stderr, _ := runCLI(t, func() error { notifyGatewayReload(cfg); return nil })
	if !strings.Contains(stderr, "404") || !strings.Contains(stderr, "unknown route") || !strings.Contains(stderr, "Restart") {
		t.Fatalf("expected an actionable warning, got %q", stderr)
	}
}

func TestAddProviderNotifiesRunningGateway(t *testing.T) {
	home := cliEnv(t)
	var reloaded atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/reload" {
			reloaded.Add(1)
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	cfgPath := writeVault(t, home, portOf(t, srv.URL), nil)
	_, _, err := runCLI(t, func() error {
		return cmdAddProvider([]string{"--config", cfgPath, "--preset", "ollama", "--json"})
	})
	if err != nil {
		t.Fatalf("add-provider: %v", err)
	}
	if reloaded.Load() != 1 {
		t.Fatalf("add-provider did not ask the gateway to reload (count=%d)", reloaded.Load())
	}
	store, _ := config.NewStore(cfgPath)
	if len(store.Get().Providers) != 1 {
		t.Fatal("provider was not saved")
	}
}

// --- check-update ---

// withUpdateCheckAPI points the release check at a local server for the
// duration of fn so the CLI test suite never reaches GitHub.
func withUpdateCheckAPI(t *testing.T, apiURL string, fn func()) {
	t.Helper()
	orig := updateCheckAPIURL
	updateCheckAPIURL = apiURL
	defer func() { updateCheckAPIURL = orig }()
	fn()
}

func releaseServer(t *testing.T, tag, htmlURL string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"html_url": htmlURL,
		})
	}))
}

func TestCheckUpdateJSONReportsAvailableRelease(t *testing.T) {
	cliEnv(t)
	srv := releaseServer(t, "v99.0.0", "https://example.test/releases/v99.0.0")
	defer srv.Close()

	var stdout string
	var err error
	withUpdateCheckAPI(t, srv.URL, func() {
		stdout, _, err = runCLI(t, func() error { return cmdCheckUpdate([]string{"--json"}) })
	})
	if err != nil {
		t.Fatalf("check-update --json: %v", err)
	}
	var info version.UpdateInfo
	if jerr := json.Unmarshal([]byte(stdout), &info); jerr != nil {
		t.Fatalf("check-update did not print an UpdateInfo JSON: %v (%s)", jerr, stdout)
	}
	if info.CurrentVersion != version.Version {
		t.Fatalf("currentVersion = %q, want %q", info.CurrentVersion, version.Version)
	}
	if !info.UpdateAvailable || info.LatestVersion != "99.0.0" {
		t.Fatalf("update not reported: %+v", info)
	}
	if info.ReleaseURL != "https://example.test/releases/v99.0.0" {
		t.Fatalf("releaseUrl = %q", info.ReleaseURL)
	}
}

func TestCheckUpdateJSONReportsUpToDate(t *testing.T) {
	cliEnv(t)
	srv := releaseServer(t, "v"+version.Version, "https://example.test/releases/v"+version.Version)
	defer srv.Close()

	var stdout string
	var err error
	withUpdateCheckAPI(t, srv.URL, func() {
		stdout, _, err = runCLI(t, func() error { return cmdCheckUpdate([]string{"--json"}) })
	})
	if err != nil {
		t.Fatalf("check-update --json: %v", err)
	}
	var info version.UpdateInfo
	if jerr := json.Unmarshal([]byte(stdout), &info); jerr != nil {
		t.Fatalf("check-update did not print an UpdateInfo JSON: %v (%s)", jerr, stdout)
	}
	if info.UpdateAvailable {
		t.Fatalf("expected no update: %+v", info)
	}
}

func TestCheckUpdateHumanOutputNamesBothVersions(t *testing.T) {
	cliEnv(t)
	srv := releaseServer(t, "v99.0.0", "https://example.test/releases/v99.0.0")
	defer srv.Close()

	var stdout string
	var err error
	withUpdateCheckAPI(t, srv.URL, func() {
		stdout, _, err = runCLI(t, func() error { return cmdCheckUpdate(nil) })
	})
	if err != nil {
		t.Fatalf("check-update: %v", err)
	}
	if !strings.Contains(stdout, "Update available") || !strings.Contains(stdout, "99.0.0") {
		t.Fatalf("human output does not report the update: %s", stdout)
	}
}

func TestCheckUpdateDisabledExitsNonZeroInJSONMode(t *testing.T) {
	cliEnv(t)
	t.Setenv(version.UpdateCheckEnvVar, "1")

	stdout, stderr, err := runCLI(t, func() error { return cmdCheckUpdate([]string{"--json"}) })
	if err == nil {
		t.Fatal("check-update --json must exit non-zero when the check is disabled")
	}
	if !errors.Is(err, errSilent) {
		t.Fatalf("expected errSilent so main prints no second error line, got %v", err)
	}
	if stderr != "" {
		t.Fatalf("stderr must stay empty under --json, got %q", stderr)
	}
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("disabled check did not print JSON: %v (%s)", jerr, stdout)
	}
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), version.UpdateCheckEnvVar) {
		t.Fatalf("unexpected disabled payload: %v", out)
	}
}

func TestCheckUpdateHelpNeedsNoGateway(t *testing.T) {
	cliEnv(t)
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		stdout, _, err := runCLI(t, func() error { return cmdCheckUpdate(args) })
		if err != nil {
			t.Fatalf("check-update %v must not fail: %v", args, err)
		}
		if !strings.Contains(stdout, "Usage: agy-byom check-update") {
			t.Fatalf("check-update %v did not print help: %s", args, stdout)
		}
	}
}

func TestPrintUsageListsCheckUpdate(t *testing.T) {
	stdout, _ := captureSyncCommandOutput(t, func() error {
		printUsage()
		return nil
	})
	if !strings.Contains(stdout, "check-update") {
		t.Fatalf("usage does not mention check-update: %s", stdout)
	}
}

// --- status update visibility ---

func TestStatusSurfacesUpdateBlock(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/overview" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"endpoint":"http://127.0.0.1:24180","update":{"currentVersion":"1.4.1","latestVersion":"9.9.9","updateAvailable":true,"releaseUrl":"https://example.test/v9.9.9"}}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	stdout, _, err := runCLI(t, func() error { return cmdStatus([]string{"--config", cfgPath, "--json"}) })
	if err != nil {
		t.Fatalf("status --json: %v", err)
	}
	var out struct {
		Update struct {
			CurrentVersion  string `json:"currentVersion"`
			LatestVersion   string `json:"latestVersion"`
			UpdateAvailable bool   `json:"updateAvailable"`
		} `json:"update"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("status --json: %v (%s)", jerr, stdout)
	}
	if !out.Update.UpdateAvailable || out.Update.LatestVersion != "9.9.9" {
		t.Fatalf("status did not surface the update block: %s", stdout)
	}
}

func TestStatusHumanModePrintsUpdateNotice(t *testing.T) {
	home := cliEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/overview" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"endpoint":"http://127.0.0.1:24180","update":{"currentVersion":"1.4.1","latestVersion":"9.9.9","updateAvailable":true,"releaseUrl":"https://example.test/v9.9.9"}}`)
	}))
	defer srv.Close()
	port, _ := strconv.Atoi(strings.TrimPrefix(srv.URL, "http://127.0.0.1:"))
	cfgPath := writeVault(t, home, port, nil)

	stdout, stderr, err := runCLI(t, func() error { return cmdStatus([]string{"--config", cfgPath}) })
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(stderr, "Update available") || !strings.Contains(stderr, "9.9.9") {
		t.Fatalf("human status did not print the update notice: stderr=%q stdout=%q", stderr, stdout)
	}
	// stdout stays machine-readable JSON in human mode.
	var out map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("human status stdout is not JSON: %v (%s)", jerr, stdout)
	}
}

func portOf(t *testing.T, url string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// --- doctor build identity ---

// TestDoctorJSONIncludesBuildInfo pins the doctor --json contract used by bug
// reports: the build object must always carry origin, os, arch and version so
// official release binaries are distinguishable from self-built ones.
func TestDoctorJSONIncludesBuildInfo(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)

	stdout, _, err := runCLI(t, func() error { return cmdDoctor([]string{"--config", cfgPath, "--json"}) })
	if err == nil {
		t.Fatal("doctor must fail when the gateway is offline")
	}
	var out struct {
		Build struct {
			Version string `json:"version"`
			Origin  string `json:"origin"`
			OS      string `json:"os"`
			Arch    string `json:"arch"`
		} `json:"build"`
	}
	if jerr := json.Unmarshal([]byte(stdout), &out); jerr != nil {
		t.Fatalf("doctor --json: %v (%s)", jerr, stdout)
	}
	if out.Build.Version != "v"+version.Version {
		t.Fatalf("build.version = %q, want v%s", out.Build.Version, version.Version)
	}
	if out.Build.Origin != "source" {
		t.Fatalf("build.origin = %q, want source for a test binary", out.Build.Origin)
	}
	if out.Build.OS != runtime.GOOS || out.Build.Arch != runtime.GOARCH {
		t.Fatalf("build os/arch = %s/%s, want %s/%s", out.Build.OS, out.Build.Arch, runtime.GOOS, runtime.GOARCH)
	}
}

func TestDoctorHumanPrintsBuildLine(t *testing.T) {
	home := cliEnv(t)
	cfgPath := writeVault(t, home, closedGatewayPort(t), nil)

	stdout, _, err := runCLI(t, func() error { return cmdDoctor([]string{"--config", cfgPath}) })
	if err == nil {
		t.Fatal("doctor must fail when the gateway is offline")
	}
	want := "[Build]            v" + version.Version + " (source, " + runtime.GOOS + "/" + runtime.GOARCH
	if !strings.Contains(stdout, want) {
		t.Fatalf("human doctor missing build line %q: %s", want, stdout)
	}
}

func TestBuildLineFormatsIdentity(t *testing.T) {
	dirty := true
	cases := []struct {
		name string
		bi   version.BuildInfo
		want string
	}{
		{
			name: "source with revision",
			bi:   version.BuildInfo{Version: "v1.4.2", Origin: "source", OS: "linux", Arch: "amd64", VCSRevision: "99d4b41c0ffee"},
			want: "v1.4.2 (source, linux/amd64, rev 99d4b41)",
		},
		{
			name: "release without VCS data",
			bi:   version.BuildInfo{Version: "v1.4.2", Origin: "release", OS: "darwin", Arch: "arm64"},
			want: "v1.4.2 (release, darwin/arm64)",
		},
		{
			name: "dirty source build",
			bi:   version.BuildInfo{Version: "v1.4.2", Origin: "source", OS: "linux", Arch: "amd64", VCSRevision: "abc1234def", VCSModified: &dirty},
			want: "v1.4.2 (source, linux/amd64, rev abc1234, dirty)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildLine(tc.bi); got != tc.want {
				t.Fatalf("buildLine = %q, want %q", got, tc.want)
			}
		})
	}
}
