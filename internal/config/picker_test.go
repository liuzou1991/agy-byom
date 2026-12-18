package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexFastConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	s, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.Get()
	cfg.Providers = []ProviderConfig{{ID: "sub", AuthType: "chatgpt-oauth", Enabled: true, Models: []ModelConfig{{
		ID: "gpt-example", Name: "Example", Enabled: true, CodexFastSupported: true,
	}}}}
	for _, on := range []bool{false, true, false} {
		cfg.Providers[0].Models[0].CodexFastMode = on
		if _, err := s.UpdateFromAPI(cfg); err != nil {
			t.Fatal(err)
		}
		reloaded, err := NewStore(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg = reloaded.Get()
		models := cfg.Providers[0].Models
		if len(models) != 1 || models[0].IsCodexFastVariant() || models[0].CodexFastMode != on {
			t.Fatalf("persisted models: %+v", models)
		}
		var count int
		for _, m := range cfg.PickerModels() {
			if (count == 1) != m.IsCodexFastVariant() || m.ID != "gpt-example" {
				t.Fatalf("unexpected picker row: %+v", m)
			}
			count++
		}
		if on && count != 2 || !on && count != 1 {
			t.Fatalf("enabled=%v: got %d rows", on, count)
		}
	}
}

func TestCodexFastRejectsAmbiguousOptIn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		other ModelConfig
	}{
		{"id", ModelConfig{ID: "Gpt-Example-FAST", Alias: "another"}},
		{"alias", ModelConfig{ID: "other", Alias: "gpt-example-fast"}},
		{"label", ModelConfig{ID: "other", Name: "Example Fast"}},
		{"path", ModelConfig{ID: "models/gpt-example-fast"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Providers = []ProviderConfig{{ID: "sub", Enabled: true, AuthType: "chatgpt-oauth", Models: []ModelConfig{{ID: "gpt-example", Name: "Example", Enabled: true, CodexFastSupported: true, CodexFastMode: true}, tc.other}}}
			if err := ValidateConfig(&cfg); err == nil || !strings.Contains(err.Error(), "conflicts") {
				t.Fatalf("expected collision error, got %v", err)
			}
			cfg.Providers[0].Models[0].CodexFastMode = false
			if err := ValidateConfig(&cfg); err != nil {
				t.Fatalf("unrelated model rejected: %v", err)
			}
		})
	}
}

func TestCodexFastReservedAliasCollision(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers = []ProviderConfig{{ID: "sub", Enabled: true, AuthType: "chatgpt-oauth", Models: []ModelConfig{
		{ID: "gpt", Alias: "gemini-4-flash-lite", Enabled: true, CodexFastSupported: true, CodexFastMode: true},
		{ID: "other", Alias: "codex-gemini-4-flashlite-fast", Enabled: true},
	}}}
	if err := ValidateConfig(&cfg); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("expected collision with the alternate alias, got %v", err)
	}
}
