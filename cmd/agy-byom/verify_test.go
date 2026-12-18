package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"agy-byom/internal/config"
)

const agyModelsNative = `Fetching available models...
gemini-4-neon-high	Gemini 4 Neon (High)
gemini-pro-orchestrator	Orchestrator (Carbon)
claude-opus-5-5-high	Claude Opus 5.5 (High)
`

const agyModelsWithBYOM = agyModelsNative + `byom/minimax-m3.1-flash-high	MiniMax M3.1 Flash (High)
byom/minimax-m3.1-flash-low	MiniMax M3.1 Flash (Low)
byom/gpt-6.2-sol-medium	GPT-6.2-Sol (Medium)
`

func verifyCfg() config.Config {
	return config.Config{Providers: []config.ProviderConfig{
		{ID: "a", Enabled: true, Models: []config.ModelConfig{
			{ID: "MiniMax-M3.1-Flash", Enabled: true},
			{ID: "hidden-one", Enabled: true, Hidden: true},
			{ID: "off-model", Enabled: false},
		}},
		{ID: "b", Enabled: true, Models: []config.ModelConfig{{ID: "gpt-6.2-sol", Alias: "gpt-6.2-sol", Enabled: true}}},
		{ID: "disabled", Enabled: false, Models: []config.ModelConfig{{ID: "zzz", Enabled: true}}},
	}}
}

func TestParseAgyModels(t *testing.T) {
	rows := parseAgyModels(agyModelsWithBYOM)
	if len(rows) != 6 {
		t.Fatalf("want 6 rows (progress line dropped), got %d: %+v", len(rows), rows)
	}
	if rows[3].ID != "byom/minimax-m3.1-flash-high" || rows[3].Label != "MiniMax M3.1 Flash (High)" {
		t.Fatalf("unexpected row: %+v", rows[3])
	}
}

func TestExpectedPickerModelsSkipsHiddenDisabled(t *testing.T) {
	got := expectedPickerModels(verifyCfg())
	want := []string{"minimax-m3.1-flash", "gpt-6.2-sol"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestEvaluatePickerStates(t *testing.T) {
	cfg := verifyCfg()
	cases := []struct {
		name        string
		out         string
		cfg         config.Config
		wantStatus  pickerStatus
		wantMissing []string
	}{
		{"all present", agyModelsWithBYOM, cfg, pickerOK, nil},
		{"native only is empty", agyModelsNative, cfg, pickerEmpty, nil},
		{"partial lists missing", agyModelsNative + "byom/minimax-m3.1-flash-high\tx\n", cfg, pickerPartial, []string{"gpt-6.2-sol"}},
		{"nothing enabled is idle", agyModelsNative, config.Config{}, pickerIdle, nil},
	}
	for _, c := range cases {
		r := evaluatePicker(c.cfg, parseAgyModels(c.out))
		if r.Status != c.wantStatus {
			t.Errorf("%s: status %v want %v", c.name, r.Status, c.wantStatus)
		}
		if strings.Join(r.Missing, ",") != strings.Join(c.wantMissing, ",") {
			t.Errorf("%s: missing %v want %v", c.name, r.Missing, c.wantMissing)
		}
	}
}

func TestPickerMatchTolerant(t *testing.T) {
	// Slashes and mixed case in a model ID must not cause a false "missing".
	cfg := config.Config{Providers: []config.ProviderConfig{{ID: "or", Enabled: true,
		Models: []config.ModelConfig{{ID: "Anthropic/Claude-Sonnet-4.5", Enabled: true}}}}}
	rows := parseAgyModels("byom/anthropic-claude-sonnet-4.5-high\tClaude Sonnet 4.5 (High)\n")
	if r := evaluatePicker(cfg, rows); r.Status != pickerOK {
		t.Fatalf("want ok, got %v missing %v", r.Status, r.Missing)
	}
}

type fakeRun struct {
	out string
	err error
}

func TestProbeAgyPickerDiagnosis(t *testing.T) {
	cfg := verifyCfg()
	base := "http://127.0.0.1:24180"
	run := func(gateway, typed fakeRun) pickerReport {
		return probeAgyPicker(context.Background(), cfg, base, "", pickerDeps{
			lookPath: func(string) (string, error) { return "/usr/bin/agy", nil },
			run: func(_ context.Context, _ string, args []string, env []string) (string, error) {
				if len(args) == 1 && args[0] == "--version" {
					return "agy 1.5.30\n", nil
				}
				for _, e := range env {
					if e == "AGY_BYOM_ACTIVE=1" {
						return gateway.out, gateway.err
					}
				}
				return typed.out, typed.err
			},
			environ: func() []string { return []string{"HOME=/h"} },
		})
	}

	ok := run(fakeRun{out: agyModelsWithBYOM}, fakeRun{out: agyModelsWithBYOM})
	if ok.Gateway.Status != pickerOK || ok.AsTyped.Status != pickerOK || ok.Failed() {
		t.Fatalf("expected healthy report: %+v", ok)
	}
	if ok.AgyVersion != "agy 1.5.30" {
		t.Fatalf("version %q", ok.AgyVersion)
	}

	envGap := run(fakeRun{out: agyModelsWithBYOM}, fakeRun{out: agyModelsNative})
	if envGap.Failed() {
		t.Fatalf("gateway path works, so verify must not fail: %+v", envGap)
	}
	if !envGap.PlainAgyGap() || ok.PlainAgyGap() {
		t.Fatalf("PlainAgyGap should flag only the env-gap report")
	}
	if !strings.Contains(envGap.Hint(), "agy-byom agy") {
		t.Fatalf("hint should point plain-agy users at `agy-byom agy`: %q", envGap.Hint())
	}
	if !strings.Contains(envGap.Hint(), `GOOGLE_API_KEY="agy-byom-local"`) {
		t.Fatalf("hint should include GOOGLE_API_KEY placeholder for BYOM Executor: %q", envGap.Hint())
	}

	broken := run(fakeRun{out: agyModelsNative}, fakeRun{out: agyModelsNative})
	if !broken.Failed() {
		t.Fatalf("empty picker through the gateway env must fail: %+v", broken)
	}
	if !strings.Contains(broken.Hint(), "sync-antigravity") {
		t.Fatalf("hint should suggest sync-antigravity: %q", broken.Hint())
	}

	errRun := run(fakeRun{err: errors.New("boom")}, fakeRun{err: errors.New("boom")})
	if errRun.Gateway.Status != pickerError || !errRun.Failed() {
		t.Fatalf("agy failure must be reported as an error: %+v", errRun)
	}
}

func TestProbeAgyPickerNoAgy(t *testing.T) {
	r := probeAgyPicker(context.Background(), verifyCfg(), "http://127.0.0.1:24180", "", pickerDeps{
		lookPath: func(string) (string, error) { return "", errors.New("not found") },
	})
	if !r.Skipped || r.Failed() {
		t.Fatalf("missing agy must be skipped, not failed: %+v", r)
	}
}

func TestEvaluatePickerFastVariants(t *testing.T) {
	cfg := config.Config{Providers: []config.ProviderConfig{{ID: "sub", Enabled: true, AuthType: "chatgpt-oauth", Models: []config.ModelConfig{
		{ID: "gpt", Alias: "sample", Enabled: true, CodexFastSupported: true, CodexFastMode: true},
	}}}}
	for _, tc := range []struct {
		ids     []string
		missing string
	}{
		{[]string{"sample-high"}, "sample-fast"},
		{[]string{"sample-fast-high", "sample-fast-low"}, "sample"},
		{[]string{"sample", "sample-fast"}, ""},
		{[]string{"sub/sample-medium", "sample-fast-xhigh"}, ""},
		{[]string{"sample-fast-v2", "sample-plus"}, "sample,sample-fast"},
	} {
		var rows []agyModelRow
		for _, id := range tc.ids {
			rows = append(rows, agyModelRow{ID: "byom/" + id})
		}
		want := pickerOK
		if tc.missing != "" {
			want = pickerPartial
		}
		r := evaluatePicker(cfg, rows)
		if r.Expected != 2 || r.Status != want || strings.Join(r.Missing, ",") != tc.missing {
			t.Errorf("%v: got %+v, want %v missing %q", tc.ids, r, want, tc.missing)
		}
	}
}

func TestEvaluatePickerLiteralSuffixes(t *testing.T) {
	cfg := config.Config{Providers: []config.ProviderConfig{{Enabled: true, Models: []config.ModelConfig{
		{ID: "sample", Enabled: true}, {ID: "sample-high", Enabled: true}, {ID: "sample-fast", Enabled: true},
	}}}}
	rows := []agyModelRow{{ID: "byom/sample-high"}, {ID: "byom/sample-fast-ultra"}}
	if r := evaluatePicker(cfg, rows); r.Status != pickerPartial || strings.Join(r.Missing, ",") != "sample" {
		t.Fatalf("literal suffixes must not cover the base model: %+v", r)
	}
}
