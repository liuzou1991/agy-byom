package config

import (
	"fmt"
	"iter"
	"strings"
)

// PickerModels is a read-only view. Emit real models first so optional Fast
// variants cannot displace them when Antigravity runs out of picker slots.
func (cfg Config) PickerModels() iter.Seq2[ProviderConfig, ModelConfig] {
	return func(yield func(ProviderConfig, ModelConfig) bool) {
		for _, p := range cfg.Providers {
			if !p.Enabled {
				continue
			}
			for _, m := range p.Models {
				if m.Enabled && !m.Hidden && !yield(p, m) {
					return
				}
			}
		}
		for p, m := range cfg.CodexFastVariants() {
			if !yield(p, m) {
				return
			}
		}
	}
}

// CodexFastVariants derives a second picker identity without duplicating the
// saved model or changing the upstream model ID, pricing, or reasoning levels.
func (cfg Config) CodexFastVariants() iter.Seq2[ProviderConfig, ModelConfig] {
	return func(yield func(ProviderConfig, ModelConfig) bool) {
		for _, p := range cfg.Providers {
			if !p.Enabled || p.AuthType != "chatgpt-oauth" {
				continue
			}
			for _, m := range p.Models {
				if !m.CodexFastMode || !m.CodexFastSupported || !m.Enabled || m.Hidden {
					continue
				}
				m.Alias = m.fastAlias()
				m.Name = m.pickerLabel() + " Fast"
				m.fastVariant = true
				if !yield(p, m) {
					return
				}
			}
		}
	}
}

func (m ModelConfig) fastAlias() string {
	alias := m.Alias
	if alias == "" {
		alias = m.ID
	}
	alias = SanitizeModelAlias(alias) + "-fast"
	// Only generated aliases must yield to built-in routes such as byom-fast.
	// The background guard also recognizes flash-lite anywhere in a name.
	if DetectTierKey(alias) != "" || strings.Contains(alias, "flash-lite") || strings.Contains(alias, "flash_lite") {
		alias = strings.ReplaceAll(strings.ReplaceAll(alias, "flash-lite", "flashlite"), "flash_lite", "flashlite")
		return "codex-" + alias
	}
	return alias
}

func (m ModelConfig) pickerLabel() string {
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

func (m ModelConfig) IsCodexFastVariant() bool { return m.fastVariant }

// PickerID is for local URLs only. Responses requests always use ID.
func (m ModelConfig) PickerID() string {
	if m.fastVariant {
		return m.Alias
	}
	return m.ID
}

// Router lookup is case-insensitive, while newer Antigravity settings are
// keyed by display label. Reject ambiguous opt-ins rather than shadowing a
// real model or silently turning a standard selection into a paid request.
func validateFastVariants(cfg Config) error {
	var aliases, labels map[string]bool
	for _, fast := range cfg.CodexFastVariants() {
		if aliases == nil {
			aliases, labels = map[string]bool{}, map[string]bool{}
			for _, p := range cfg.Providers {
				for _, m := range p.Models {
					aliases[strings.TrimPrefix(strings.ToLower(m.ID), "models/")] = true
					aliases[strings.ToLower(m.Alias)] = true
					labels[strings.ToLower(m.pickerLabel())] = true
				}
			}
		}
		label := strings.ToLower(fast.Name)
		if aliases[fast.Alias] || labels[label] {
			return fmt.Errorf("Codex Fast entry %q conflicts with another model name or alias %q", fast.Name, fast.Alias)
		}
		aliases[fast.Alias], labels[label] = true, true
	}
	return nil
}
