package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Codex CLI OAuth ("Sign in with ChatGPT" as used by the official Codex CLI).
// Unlike SIWC subscription sharing, this flow works on Free/Plus/Pro accounts
// and talks to the ChatGPT backend (chatgpt.com/backend-api/codex) instead of
// the metered api.openai.com. Parameters mirror the official codex_cli_rs
// client (see also decolua/9router's codex provider).
const (
	AuthModeCodex = "codex"
	AuthModeSIWC  = "siwc"

	CodexOAuthClientID  = "app_EMoamEEZ73f0CkXaXp7hrann"
	CodexCallbackAddr   = "127.0.0.1:1455"
	CodexRedirectURI    = "http://localhost:1455/auth/callback"
	DefaultCodexBaseURL = "https://chatgpt.com/backend-api/codex"
	CodexCLIVersion     = "0.177.3"
	CodexOriginator     = "codex_cli_rs"
)

// firstNonEmpty returns the first non-empty string (JWT claim fallbacks).
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// normalizeAuthMode maps legacy rows (no mode stored) to SIWC and validates
// explicit values. Empty input defaults to codex for new sign-ins.
func normalizeAuthMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case AuthModeCodex:
		return AuthModeCodex
	case AuthModeSIWC:
		return AuthModeSIWC
	case "":
		return AuthModeSIWC // legacy stored accounts predate dual-mode
	default:
		return AuthModeSIWC
	}
}

// TokenInfo carries everything callers need to reach the right backend with
// the right headers for one account.
type TokenInfo struct {
	AccessToken      string
	ChatGPTAccountID string
	AuthMode         string // codex | siwc
	Account          AccountSummary
}

// TokenForAccount returns a valid access token plus routing metadata for
// accountID (or the active account when empty), refreshing near expiry.
func (m *SIWCManager) TokenForAccount(ctx context.Context, accountID string) (TokenInfo, error) {
	return m.tokenForAccount(ctx, accountID, false)
}

// RefreshTokenForAccount forces a refresh (after an upstream 401) unless a
// concurrent caller already rotated the token away from staleToken.
func (m *SIWCManager) RefreshTokenForAccount(ctx context.Context, accountID, staleToken string) (TokenInfo, error) {
	return m.tokenForAccount(ctx, accountID, true, staleToken)
}

// ChatGPTModelInfo is the normalized, secret-free model metadata surfaced to
// CLI/API/UI for both Codex backend and SIWC /models responses.
type ChatGPTModelInfo struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	ContextWindow    int      `json:"contextWindow,omitempty"`
	MaxTokens        int      `json:"maxTokens,omitempty"`
	Reasoning        bool     `json:"reasoning"`
	ReasoningEfforts []string `json:"reasoningEfforts,omitempty"`
	DefaultEffort    string   `json:"defaultEffort,omitempty"`
	Inputs           []string `json:"inputs,omitempty"`
}

// ApplyCodexHeaders stamps the headers the ChatGPT Codex backend expects from
// the official CLI. accountID/sessionID may be empty (header then omitted).
func ApplyCodexHeaders(req *http.Request, accountID, sessionID string) {
	ver := ResolveCodexCLIVersion()
	req.Header.Set("originator", CodexOriginator)
	req.Header.Set("User-Agent", CodexOriginator+"/"+ver)
	req.Header.Set("version", ver)
	if sessionID != "" {
		req.Header.Set("session_id", sessionID)
	}
	ApplyCodexAccountHeader(req, accountID)
}

// ApplyCodexAccountHeader stamps the selected workspace's ChatGPT-Account-ID
// header and deletes any stale header (e.g. from CustomHeaders) when empty.
func ApplyCodexAccountHeader(req *http.Request, accountID string) {
	if accountID != "" {
		req.Header.Set("ChatGPT-Account-ID", accountID)
	} else {
		req.Header.Del("ChatGPT-Account-ID")
	}
}

type openAIJWTClaims struct {
	TopLevelAccountID string
	AccountName       string
	Subject           string
	Email             string
	Name              string
	ChatGPTAccountID  string
	PlanType          string
	ExpUnix           int64
	MalformedIdentity bool
}

func decodeOptionalStringField(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := m[key]
	if !ok {
		return "", true
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", true
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", false
	}
	return s, true
}

func decodeOptionalObjectField(m map[string]json.RawMessage, key string) (map[string]json.RawMessage, bool) {
	raw, ok := m[key]
	if !ok {
		return nil, true
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, true
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// extractOpenAIJWTClaims decodes the JWT payload for metadata and workspace
// routing. The signature is NOT verified here — member identity (sub) is
// verified separately via JWKS-checked verifyIDToken on OAuth sign-in/refresh.
//
// Identity fields (sub, chatgpt_account_id) are parsed independently from
// display fields (email, name, plan, workspace name, exp) so type drift in an
// optional display claim can never wipe out identity checks, while explicit
// non-string identity claims set MalformedIdentity so workspace checks fail closed.
func extractOpenAIJWTClaims(token string) openAIJWTClaims {
	var out openAIJWTClaims
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return out
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return out
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil || root == nil {
		return out
	}
	if v, ok := decodeOptionalStringField(root, "sub"); ok {
		out.Subject = v
	} else {
		out.MalformedIdentity = true
	}
	if v, ok := decodeOptionalStringField(root, "chatgpt_account_id"); ok {
		out.TopLevelAccountID = v
	} else {
		out.MalformedIdentity = true
	}
	if authObj, ok := decodeOptionalObjectField(root, "https://api.openai.com/auth"); !ok {
		out.MalformedIdentity = true
	} else if authObj != nil {
		if v, ok := decodeOptionalStringField(authObj, "chatgpt_account_id"); ok {
			out.ChatGPTAccountID = v
		} else {
			out.MalformedIdentity = true
		}
		if v, ok := decodeOptionalStringField(authObj, "chatgpt_plan_type"); ok {
			out.PlanType = v
		}
		if v, ok := decodeOptionalStringField(authObj, "chatgpt_account_name"); ok {
			out.AccountName = v
		}
	}
	if v, ok := decodeOptionalStringField(root, "email"); ok {
		out.Email = v
	}
	if v, ok := decodeOptionalStringField(root, "name"); ok {
		out.Name = v
	}
	if profileObj, ok := decodeOptionalObjectField(root, "https://api.openai.com/profile"); ok && profileObj != nil {
		if out.Email == "" {
			if v, ok := decodeOptionalStringField(profileObj, "email"); ok {
				out.Email = v
			}
		}
		if out.Name == "" {
			if v, ok := decodeOptionalStringField(profileObj, "name"); ok {
				out.Name = v
			}
		}
	}
	if expRaw, ok := root["exp"]; ok {
		var exp float64
		if json.Unmarshal(expRaw, &exp) == nil {
			out.ExpUnix = int64(exp)
		}
	}
	return out
}

// ParseChatGPTModels normalizes both model list shapes:
//   - Codex backend: {"models":[{slug, display_name, visibility, context_window,
//     default_reasoning_level, supported_reasoning_efforts, input_modalities}]}
//   - OpenAI /v1/models: {"data":[{id, display_name?, name?}]} (gpt-/o3/o4/codex only)
func ParseChatGPTModels(raw []byte) ([]ChatGPTModelInfo, error) {
	var doc struct {
		Models []struct {
			Slug                      string          `json:"slug"`
			ID                        string          `json:"id"`
			DisplayName               string          `json:"display_name"`
			Name                      string          `json:"name"`
			Visibility                string          `json:"visibility"`
			ContextWindow             int             `json:"context_window"`
			MaxOutputTokens           int             `json:"max_output_tokens"`
			MaxTokens                 int             `json:"max_tokens"`
			DefaultReasoningLevel     string          `json:"default_reasoning_level"`
			SupportedReasoningEfforts json.RawMessage `json:"supported_reasoning_efforts"`
			SupportedReasoningLevels  json.RawMessage `json:"supported_reasoning_levels"`
			InputModalities           []string        `json:"input_modalities"`
		} `json:"models"`
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Name        string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New("invalid /models JSON from ChatGPT")
	}

	seen := map[string]bool{}
	out := make([]ChatGPTModelInfo, 0, len(doc.Models)+len(doc.Data))
	for _, m := range doc.Models {
		vis := strings.ToLower(strings.TrimSpace(m.Visibility))
		if vis == "hide" || vis == "hidden" {
			continue
		}
		id := strings.TrimSpace(m.Slug)
		if id == "" {
			id = strings.TrimSpace(m.ID)
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = strings.TrimSpace(m.Name)
		}
		if name == "" {
			name = id
		}
		maxOut := m.MaxOutputTokens
		if maxOut == 0 {
			maxOut = m.MaxTokens
		}
		info := ChatGPTModelInfo{
			ID:            id,
			Name:          name,
			ContextWindow: m.ContextWindow,
			MaxTokens:     maxOut,
			DefaultEffort: strings.ToLower(strings.TrimSpace(m.DefaultReasoningLevel)),
		}
		info.ReasoningEfforts = parseReasoningEfforts(m.SupportedReasoningEfforts)
		if len(info.ReasoningEfforts) == 0 {
			// Live Codex backend names the field supported_reasoning_levels.
			info.ReasoningEfforts = parseReasoningEfforts(m.SupportedReasoningLevels)
		}
		info.Reasoning = len(info.ReasoningEfforts) > 0 || info.DefaultEffort != ""
		if info.DefaultEffort == "" && len(info.ReasoningEfforts) > 0 {
			info.DefaultEffort = info.ReasoningEfforts[len(info.ReasoningEfforts)-1]
		}
		for _, mod := range m.InputModalities {
			mod = strings.ToLower(strings.TrimSpace(mod))
			if mod == "text" || mod == "image" || mod == "audio" || mod == "video" {
				info.Inputs = append(info.Inputs, mod)
			}
		}
		if len(info.Inputs) == 0 {
			info.Inputs = []string{"text", "image"}
		}
		out = append(out, info)
	}
	for _, m := range doc.Data {
		id := strings.TrimSpace(m.ID)
		low := strings.ToLower(id)
		if id == "" || seen[id] {
			continue
		}
		if !(strings.HasPrefix(low, "gpt-") || strings.HasPrefix(low, "o3") || strings.HasPrefix(low, "o4") || strings.Contains(low, "codex")) {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = strings.TrimSpace(m.Name)
		}
		if name == "" {
			name = id
		}
		out = append(out, ChatGPTModelInfo{ID: id, Name: name, Reasoning: true, Inputs: []string{"text", "image"}})
	}
	return out, nil
}

// parseReasoningEfforts accepts ["low","medium"] or [{"effort":"low"},…].
func parseReasoningEfforts(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var strs []string
	if json.Unmarshal(raw, &strs) == nil {
		var out []string
		for _, s := range strs {
			if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	var objs []struct {
		Effort string `json:"effort"`
	}
	if json.Unmarshal(raw, &objs) == nil {
		var out []string
		for _, o := range objs {
			if s := strings.ToLower(strings.TrimSpace(o.Effort)); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// ImportCodexAuthFile imports an existing Codex CLI login (~/.codex/auth.json)
// into the vault. path=="" resolves to the default location; the HTTP API only
// ever passes "" (never a client-supplied path).
func (m *SIWCManager) ImportCodexAuthFile(path string) (AccountSummary, error) {
	if strings.TrimSpace(path) == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return AccountSummary{}, fmt.Errorf("resolve home directory: %w", err)
		}
		path = filepath.Join(home, ".codex", "auth.json")
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return AccountSummary{}, fmt.Errorf("no Codex CLI login found at %s; run `codex login` first or use Sign in (Codex OAuth) instead", path)
		}
		return AccountSummary{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return AccountSummary{}, fmt.Errorf("refusing symlink Codex auth file: %s", path)
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return AccountSummary{}, fmt.Errorf("unexpected Codex auth file at %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return AccountSummary{}, err
	}
	var doc struct {
		AuthMode     string `json:"auth_mode"`
		OpenAIAPIKey string `json:"OPENAI_API_KEY"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		IDToken      string `json:"id_token"`
		AccountID    string `json:"account_id"`
		LastRefresh  string `json:"last_refresh"`
		Tokens       *struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			IDToken      string `json:"id_token"`
			AccountID    string `json:"account_id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return AccountSummary{}, fmt.Errorf("parse Codex auth file: %w", err)
	}
	accessToken, refreshToken, idToken, accountID := doc.AccessToken, doc.RefreshToken, doc.IDToken, doc.AccountID
	if doc.Tokens != nil {
		if doc.Tokens.AccessToken != "" {
			accessToken = doc.Tokens.AccessToken
		}
		if doc.Tokens.RefreshToken != "" {
			refreshToken = doc.Tokens.RefreshToken
		}
		if doc.Tokens.IDToken != "" {
			idToken = doc.Tokens.IDToken
		}
		if doc.Tokens.AccountID != "" {
			accountID = doc.Tokens.AccountID
		}
	}
	if strings.TrimSpace(accessToken) == "" {
		if strings.TrimSpace(doc.OpenAIAPIKey) != "" {
			return AccountSummary{}, errors.New("found API key mode in ~/.codex/auth.json (no ChatGPT OAuth tokens); click Sign in (Codex OAuth) instead, or add the key via `agy-byom add-provider --preset openai-responses --api-key-env OPENAI_API_KEY --sync`")
		}
		return AccountSummary{}, errors.New("no ChatGPT OAuth access token in Codex auth file; run `codex login` first or use Sign in (Codex OAuth)")
	}

	claims := extractOpenAIJWTClaims(accessToken)
	idClaims := extractOpenAIJWTClaims(idToken)
	subject := firstNonEmpty(idClaims.Subject, claims.Subject)
	email := firstNonEmpty(claims.Email, idClaims.Email)
	name := firstNonEmpty(claims.Name, idClaims.Name)
	accountID, err = codexWorkspaceID(claims, idClaims, accountID, doc.AccountID)
	if err != nil {
		return AccountSummary{}, err
	}
	plan := firstNonEmpty(claims.PlanType, idClaims.PlanType)
	nowMs := m.now().UnixMilli()
	expiresAt := nowMs + int64((55 * time.Minute).Milliseconds())
	if exp := claims.ExpUnix; exp > 0 {
		expiresAt = exp * 1000
	} else if idClaims.ExpUnix > 0 {
		expiresAt = idClaims.ExpUnix * 1000
	}

	acc := Account{
		Email:            email,
		Name:             name,
		Subject:          subject,
		ClientID:         CodexOAuthClientID,
		AuthMode:         AuthModeCodex,
		ChatGPTAccountID: accountID,
		PlanType:         plan,
		Status:           "connected",
		Scopes:           []string{"openid", "profile", "email", "offline_access"},
		SharingEnabled:   true, // Codex backend uses the subscription directly
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		ExpiresAt:        expiresAt,
		UpdatedAt:        m.now().UTC(),
	}

	return m.saveLogin(context.Background(), acc, "")
}

// FetchModels lists the models available to one ChatGPT account on its proper
// backend (Codex: chatgpt.com/backend-api/codex/models; SIWC: resource /models),
// retrying once through a forced refresh on 401.
func (m *SIWCManager) FetchModels(ctx context.Context, accountID string) ([]ChatGPTModelInfo, AccountSummary, error) {
	var ti TokenInfo
	var err error
	if accountID == "" {
		// Pool mode: pick any enabled, non-cooling account.
		ti, err = m.SelectPoolCandidate(ctx, "", "", nil)
	} else {
		ti, err = m.TokenForAccount(ctx, accountID)
	}
	if err != nil {
		return nil, AccountSummary{}, err
	}
	endpoint := strings.TrimRight(m.resourceURL, "/") + "/models"
	if ti.AuthMode == AuthModeCodex {
		endpoint = strings.TrimRight(m.codexBaseURL, "/") + "/models?client_version=" + ResolveCodexCLIVersion()
	}

	fetch := func(token string) (int, []byte, error) {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if rerr != nil {
			return 0, nil, rerr
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if ti.AuthMode == AuthModeCodex {
			ApplyCodexHeaders(req, ti.ChatGPTAccountID, "")
		}
		resp, derr := m.httpClient.Do(req)
		if derr != nil {
			return 0, nil, fmt.Errorf("fetch ChatGPT models: %w", derr)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		return resp.StatusCode, body, nil
	}

	status, body, err := fetch(ti.AccessToken)
	if err != nil {
		return nil, ti.Account, err
	}
	if status == http.StatusUnauthorized {
		ti, err = m.RefreshTokenForAccount(ctx, ti.Account.ID, ti.AccessToken)
		if err != nil {
			return nil, ti.Account, err
		}
		status, body, err = fetch(ti.AccessToken)
		if err != nil {
			return nil, ti.Account, err
		}
	}
	if status >= 400 {
		return nil, ti.Account, FormatSIWCError(status, body)
	}
	models, err := ParseChatGPTModels(body)
	if err != nil {
		return nil, ti.Account, err
	}
	return models, ti.Account, nil
}
