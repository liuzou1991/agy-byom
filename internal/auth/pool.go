package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Pool strategies and cooldown policy, modeled on 9router's accountFallback:
// fill-first drains accounts in priority order; round-robin spreads load with
// a sticky window so short bursts stay on one account (better cache reuse).
const (
	PoolStrategyFillFirst  = "fill-first"
	PoolStrategyRoundRobin = "round-robin"
	DefaultStickyLimit     = 3

	// PoolLockAll is the account-wide lock key (vs per-model locks).
	PoolLockAll = "__all"

	MaxRateLimitCooldown = 30 * time.Minute
	TransientCooldown    = 30 * time.Second
	AuthFailureCooldown  = 2 * time.Minute
	ModelUnsupportedLock = 30 * time.Minute

	BackoffBase     = 2 * time.Second
	BackoffMax      = 5 * time.Minute
	BackoffMaxLevel = 15
)

// PoolConfig is persisted in the accounts store (pool key).
type PoolConfig struct {
	Strategy    string `json:"strategy"`    // fill-first (default) | round-robin
	StickyLimit int    `json:"stickyLimit"` // consecutive uses per account in round-robin
}

// NormalizePoolConfig applies defaults and clamps out-of-range values.
func NormalizePoolConfig(cfg PoolConfig) PoolConfig {
	if strings.TrimSpace(cfg.Strategy) != PoolStrategyRoundRobin {
		cfg.Strategy = PoolStrategyFillFirst
	} else {
		cfg.Strategy = PoolStrategyRoundRobin
	}
	if cfg.StickyLimit <= 0 {
		cfg.StickyLimit = DefaultStickyLimit
	}
	if cfg.StickyLimit > 50 {
		cfg.StickyLimit = 50
	}
	return cfg
}

// PoolExhaustedError reports that every usable account is cooling down; the
// proxy turns it into HTTP 429 with the earliest reset time.
type PoolExhaustedError struct {
	Total           int
	EarliestResetAt int64 // unix ms
	LastError       string
	LastStatus      int
}

func (e *PoolExhaustedError) Error() string {
	msg := fmt.Sprintf("all %d ChatGPT account(s) are temporarily unavailable", e.Total)
	if e.EarliestResetAt > 0 {
		msg += "; earliest reset in " + FormatResetDuration(e.EarliestResetAt-time.Now().UnixMilli())
	}
	if e.LastError != "" {
		msg += " (" + e.LastError + ")"
	}
	return msg
}

// FormatResetDuration renders a millisecond duration as "Xm Ys" / "Ys".
func FormatResetDuration(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := (ms + 999) / 1000
	if sec >= 60 {
		return fmt.Sprintf("%dm %ds", sec/60, sec%60)
	}
	return fmt.Sprintf("%ds", sec)
}

// accountPoolState is in-memory only: cooldowns reset on gateway restart,
// which is intentional (a restart is a natural "try again" signal).
type accountPoolState struct {
	ModelLocks          map[string]int64 // model ID or PoolLockAll → unix ms expiry
	BackoffLevel        int
	LastError           string
	LastErrorCode       int
	LastErrorAt         int64
	LastUsedAt          int64
	LastUsedOrder       uint64 // monotonic tie-breaker for selections in the same millisecond
	ConsecutiveUseCount int
	RequestCount        int64
	ErrorCount          int64
}

// poolStateLocked returns (creating if needed) the state for one account.
// Callers must hold m.poolMu.
func (m *SIWCManager) poolStateLocked(id string) *accountPoolState {
	if m.poolState == nil {
		m.poolState = make(map[string]*accountPoolState)
	}
	st, ok := m.poolState[id]
	if !ok {
		st = &accountPoolState{ModelLocks: make(map[string]int64)}
		m.poolState[id] = st
	}
	if st.ModelLocks == nil {
		st.ModelLocks = make(map[string]int64)
	}
	return st
}

// nextPoolUseOrderLocked returns an order newer than every account's recorded
// selection. The caller holds poolMu; this makes LRU deterministic when the
// wall clock has only millisecond resolution and several picks share a tick.
func (m *SIWCManager) nextPoolUseOrderLocked() uint64 {
	var max uint64
	for _, st := range m.poolState {
		if st.LastUsedOrder > max {
			max = st.LastUsedOrder
		}
	}
	return max + 1
}

// pruneLocksLocked drops expired locks. Callers must hold m.poolMu.
func pruneLocksLocked(st *accountPoolState, nowMs int64) {
	for k, until := range st.ModelLocks {
		if until <= nowMs {
			delete(st.ModelLocks, k)
		}
	}
}

// lockUntilFor returns the active lock expiry for a model (model lock or the
// account-wide lock, whichever is later), or 0 when the account is usable.
func lockUntilFor(st *accountPoolState, model string, nowMs int64) int64 {
	var until int64
	if v, ok := st.ModelLocks[model]; ok && v > nowMs && v > until {
		until = v
	}
	if v, ok := st.ModelLocks[PoolLockAll]; ok && v > nowMs && v > until {
		until = v
	}
	return until
}

// summarizeWithPool overlays live pool state onto the persisted summary.
func (m *SIWCManager) summarizeWithPool(a Account) AccountSummary {
	s := summarize(a)
	m.poolMu.Lock()
	defer m.poolMu.Unlock()
	st, ok := m.poolState[a.ID]
	if !ok {
		return s
	}
	nowMs := m.now().UnixMilli()
	pruneLocksLocked(st, nowMs)
	var until int64
	for _, v := range st.ModelLocks {
		if v > until {
			until = v
		}
	}
	s.CooldownUntil = until
	if until > nowMs {
		s.CooldownReason = st.LastError
		s.LastErrorCode = st.LastErrorCode
	}
	s.RequestCount = st.RequestCount
	return s
}

// PoolConfig returns the normalized persisted pool configuration.
func (m *SIWCManager) PoolConfig() (PoolConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	doc, err := m.readStoreLocked()
	if err != nil {
		return PoolConfig{}, err
	}
	return NormalizePoolConfig(doc.Pool), nil
}

// SetPoolConfig validates and persists the pool configuration.
func (m *SIWCManager) SetPoolConfig(cfg PoolConfig) (PoolConfig, error) {
	cfg = NormalizePoolConfig(cfg)
	if err := m.updateStore(func(doc accountStoreFile) (accountStoreFile, error) {
		doc.Version = 1
		doc.Pool = cfg
		return doc, nil
	}); err != nil {
		return PoolConfig{}, err
	}
	return cfg, nil
}

// SetAccountEnabled enables/disables one account for pool selection. When the
// active account is disabled, the first enabled account becomes active.
func (m *SIWCManager) SetAccountEnabled(id string, enabled bool) ([]AccountSummary, error) {
	if err := m.updateStore(func(doc accountStoreFile) (accountStoreFile, error) {
		accounts := doc.Accounts
		found := false
		for i := range accounts {
			if accounts[i].ID == id {
				accounts[i].Disabled = !enabled
				found = true
				break
			}
		}
		if !found {
			return doc, fmt.Errorf("ChatGPT account %q not found", id)
		}
		if !enabled {
			activeUsable := false
			for _, a := range accounts {
				if a.Active && !a.Disabled {
					activeUsable = true
					break
				}
			}
			if !activeUsable {
				for i := range accounts {
					accounts[i].Active = false
				}
				for i := range accounts {
					if !accounts[i].Disabled {
						accounts[i].Active = true
						break // all disabled is allowed; pool selection reports it
					}
				}
			}
		}
		return doc, nil
	}); err != nil {
		return nil, err
	}
	return m.List()
}

// ReorderAccounts assigns Priority 1..N following orderedIDs; accounts not in
// the list keep their relative order after the listed ones.
func (m *SIWCManager) ReorderAccounts(orderedIDs []string) ([]AccountSummary, error) {
	if err := m.updateStore(func(doc accountStoreFile) (accountStoreFile, error) {
		accounts := doc.Accounts
		byID := make(map[string]int, len(accounts))
		for i := range accounts {
			byID[accounts[i].ID] = i
		}
		seen := make(map[string]bool, len(orderedIDs))
		next := 1
		for _, id := range orderedIDs {
			if seen[id] {
				continue
			}
			idx, ok := byID[id]
			if !ok {
				return doc, fmt.Errorf("ChatGPT account %q not found", id)
			}
			seen[id] = true
			accounts[idx].Priority = next
			next++
		}
		for i := range accounts {
			if !seen[accounts[i].ID] {
				accounts[i].Priority = next
				next++
			}
		}
		sort.SliceStable(accounts, func(i, j int) bool { return accounts[i].Priority < accounts[j].Priority })
		doc.Accounts = accounts
		return doc, nil
	}); err != nil {
		return nil, err
	}
	return m.List()
}

// ResetCooldown clears cooldown state for one account (or all when id == "").
func (m *SIWCManager) ResetCooldown(id string) ([]AccountSummary, error) {
	m.mu.Lock()
	accounts, err := m.readLocked()
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if id != "" {
		found := false
		for _, a := range accounts {
			if a.ID == id {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("ChatGPT account %q not found", id)
		}
	}
	m.poolMu.Lock()
	for accID, st := range m.poolState {
		if id != "" && accID != id {
			continue
		}
		st.ModelLocks = make(map[string]int64)
		st.BackoffLevel = 0
		st.LastError = ""
		st.LastErrorCode = 0
		st.LastErrorAt = 0
	}
	m.poolMu.Unlock()
	return m.accountSummaries(accounts), nil
}

// effectivePriority orders accounts: explicit positive Priority first, then
// store order for legacy accounts without a priority.
func effectivePriority(a Account, idx int) int {
	if a.Priority > 0 {
		return a.Priority
	}
	return 1000 + idx
}

// SelectPoolCandidate picks the next usable account for a model and returns
// its (possibly refreshed) token. preferredAccountID pins the provider to one
// account (no rotation); excludeIDs skips accounts already tried this request.
// The router may still fall back to another provider under the global policy.
func (m *SIWCManager) SelectPoolCandidate(ctx context.Context, preferredAccountID, model string, excludeIDs map[string]bool) (TokenInfo, error) {
	m.mu.Lock()
	doc, err := m.readStoreLocked()
	m.mu.Unlock()
	if err != nil {
		return TokenInfo{}, err
	}
	poolCfg := NormalizePoolConfig(doc.Pool)
	accounts := doc.Accounts
	nowMs := m.now().UnixMilli()

	if preferredAccountID != "" {
		var pinned *Account
		for i := range accounts {
			if accounts[i].ID == preferredAccountID {
				pinned = &accounts[i]
				break
			}
		}
		if pinned == nil {
			return TokenInfo{}, fmt.Errorf("ChatGPT account %q not found", preferredAccountID)
		}
		if pinned.Disabled {
			return TokenInfo{}, fmt.Errorf("ChatGPT account %q is disabled", preferredAccountID)
		}
		if excludeIDs[pinned.ID] {
			return TokenInfo{}, fmt.Errorf("ChatGPT account %q already failed for this request", preferredAccountID)
		}
		m.poolMu.Lock()
		st := m.poolStateLocked(pinned.ID)
		pruneLocksLocked(st, nowMs)
		until := lockUntilFor(st, model, nowMs)
		lastErr, lastStatus := st.LastError, st.LastErrorCode
		m.poolMu.Unlock()
		if until > nowMs {
			return TokenInfo{}, &PoolExhaustedError{Total: 1, EarliestResetAt: until, LastError: lastErr, LastStatus: lastStatus}
		}
		return m.tokenForAccount(ctx, pinned.ID, false)
	}

	// tried tracks accounts whose token fetch failed during THIS selection
	// (e.g. revoked refresh token): penalize just that account and try the
	// next candidate instead of failing while other accounts are healthy.
	tried := make(map[string]bool)
	for {
		ti, serr := m.selectPoolOnce(ctx, poolCfg, accounts, model, excludeIDs, tried, nowMs)
		var tokenErr *siwcTokenAttemptError
		if errors.As(serr, &tokenErr) {
			tried[tokenErr.accountID] = true
			m.MarkAccountFailed(tokenErr.accountID, model, http.StatusUnauthorized, nil, "")
			continue
		}
		return ti, serr
	}
}

// siwcTokenAttemptError marks a token-fetch failure for one specific account
// so SelectPoolCandidate can penalize just that account and rotate.
type siwcTokenAttemptError struct {
	accountID string
	err       error
}

func (e *siwcTokenAttemptError) Error() string { return e.err.Error() }
func (e *siwcTokenAttemptError) Unwrap() error { return e.err }

func (m *SIWCManager) selectPoolOnce(ctx context.Context, poolCfg PoolConfig, accounts []Account, model string, excludeIDs, tried map[string]bool, nowMs int64) (TokenInfo, error) {
	type candidate struct {
		acc Account
		idx int
	}
	var eligible []candidate
	totalUsable := 0
	var earliestReset int64
	var lastErr string
	var lastStatus int

	m.poolMu.Lock()
	for i, a := range accounts {
		if a.Disabled || a.Status == "reauth_required" || a.AccessToken == "" {
			continue
		}
		totalUsable++
		st := m.poolStateLocked(a.ID)
		pruneLocksLocked(st, nowMs)
		if until := lockUntilFor(st, model, nowMs); until > nowMs {
			if earliestReset == 0 || until < earliestReset {
				earliestReset = until
			}
			if st.LastError != "" {
				lastErr, lastStatus = st.LastError, st.LastErrorCode
			}
			continue
		}
		if excludeIDs[a.ID] || tried[a.ID] {
			continue
		}
		eligible = append(eligible, candidate{acc: a, idx: i})
	}

	if len(eligible) == 0 {
		m.poolMu.Unlock()
		if earliestReset > nowMs {
			return TokenInfo{}, &PoolExhaustedError{Total: totalUsable, EarliestResetAt: earliestReset, LastError: lastErr, LastStatus: lastStatus}
		}
		return TokenInfo{}, errors.New("no connected ChatGPT account found; sign in from BYOM Studio or `agy-byom chatgpt login`")
	}

	var chosen candidate
	if poolCfg.Strategy == PoolStrategyRoundRobin {
		// Sticky window: keep using the most-recent account until it has been
		// used StickyLimit times in a row, then move to the least-recently-used.
		// LastUsedOrder makes both choices deterministic when millisecond timestamps tie.
		useOrder := m.nextPoolUseOrderLocked()
		mostRecent := -1
		var mostRecentAt int64
		var mostRecentOrder uint64
		for i, c := range eligible {
			st := m.poolStateLocked(c.acc.ID)
			if st.LastUsedAt > mostRecentAt || (st.LastUsedAt == mostRecentAt && st.LastUsedOrder > mostRecentOrder) {
				mostRecentAt = st.LastUsedAt
				mostRecentOrder = st.LastUsedOrder
				mostRecent = i
			}
		}
		if mostRecent >= 0 {
			st := m.poolStateLocked(eligible[mostRecent].acc.ID)
			if st.ConsecutiveUseCount > 0 && st.ConsecutiveUseCount < poolCfg.StickyLimit {
				chosen = eligible[mostRecent]
				st.ConsecutiveUseCount++
				st.LastUsedAt = nowMs
				st.LastUsedOrder = useOrder
				m.poolMu.Unlock()
				ti, terr := m.tokenForAccount(ctx, chosen.acc.ID, false)
				if terr != nil {
					return TokenInfo{}, &siwcTokenAttemptError{accountID: chosen.acc.ID, err: terr}
				}
				return ti, nil
			}
		}
		// LRU with priority tie-break.
		best := 0
		for i := 1; i < len(eligible); i++ {
			a, b := eligible[i], eligible[best]
			sa := m.poolStateLocked(a.acc.ID)
			sb := m.poolStateLocked(b.acc.ID)
			switch {
			case sa.LastUsedAt != sb.LastUsedAt:
				if sa.LastUsedAt < sb.LastUsedAt {
					best = i
				}
			case sa.LastUsedOrder != sb.LastUsedOrder:
				if sa.LastUsedOrder < sb.LastUsedOrder {
					best = i
				}
			case effectivePriority(a.acc, a.idx) != effectivePriority(b.acc, b.idx):
				if effectivePriority(a.acc, a.idx) < effectivePriority(b.acc, b.idx) {
					best = i
				}
			case a.acc.Active != b.acc.Active:
				if a.acc.Active {
					best = i
				}
			}
		}
		chosen = eligible[best]
		st := m.poolStateLocked(chosen.acc.ID)
		st.ConsecutiveUseCount = 1
		st.LastUsedAt = nowMs
		st.LastUsedOrder = useOrder
	} else {
		// fill-first: priority asc, active first, then store order.
		best := 0
		for i := 1; i < len(eligible); i++ {
			a, b := eligible[i], eligible[best]
			pa, pb := effectivePriority(a.acc, a.idx), effectivePriority(b.acc, b.idx)
			if pa < pb || (pa == pb && a.acc.Active && !b.acc.Active) {
				best = i
			}
		}
		chosen = eligible[best]
		st := m.poolStateLocked(chosen.acc.ID)
		st.LastUsedAt = nowMs
	}
	m.poolMu.Unlock()
	ti, terr := m.tokenForAccount(ctx, chosen.acc.ID, false)
	if terr != nil {
		return TokenInfo{}, &siwcTokenAttemptError{accountID: chosen.acc.ID, err: terr}
	}
	return ti, nil
}

// ClassifyAccountError maps an upstream failure to a cooldown policy,
// following 9router's errorConfig: text rules first, then HTTP status.
// modelScoped locks only the failing model; shouldFailover=false means the
// error is request-scoped (bad payload) and must NOT penalize the account.
func ClassifyAccountError(status int, body []byte, retryAfterHeader string, backoffLevel int, now time.Time) (cooldown time.Duration, modelScoped bool, shouldFailover bool, reason string) {
	text := strings.ToLower(string(body))
	errType, errMessage, resetsAt, resetsIn := parseUpstreamError(body)
	if errType != "" {
		text += " " + strings.ToLower(errType)
	}
	if errMessage != "" {
		text += " " + strings.ToLower(errMessage)
	}

	backoff := func() time.Duration {
		level := backoffLevel
		if level > BackoffMaxLevel {
			level = BackoffMaxLevel
		}
		d := BackoffBase << uint(level)
		if d > BackoffMax || d <= 0 {
			d = BackoffMax
		}
		return d
	}
	capCooldown := func(d time.Duration) time.Duration {
		if d < BackoffBase {
			d = BackoffBase
		}
		if d > MaxRateLimitCooldown {
			d = MaxRateLimitCooldown
		}
		return d
	}

	// 1. Model unsupported → lock just this model, rotate to another account.
	if strings.Contains(text, "model is not supported") || strings.Contains(text, "model_not_found") ||
		strings.Contains(text, "model not found") || strings.Contains(text, "unsupported model") {
		return ModelUnsupportedLock, true, true, "model not supported on this account"
	}

	// 2. Codex usage_limit_reached carries the provider's own reset time.
	if strings.Contains(text, "usage_limit_reached") || strings.Contains(text, "usage limit") {
		d := time.Duration(0)
		if resetsAt > 0 {
			d = time.Unix(resetsAt, 0).Sub(now)
		} else if resetsIn > 0 {
			d = time.Duration(resetsIn) * time.Second
		}
		if d <= 0 {
			d = backoff()
		}
		return capCooldown(d), false, true, "usage limit reached"
	}

	// 3. Rate-limit wording (any status).
	rateLimitText := strings.Contains(text, "rate limit") || strings.Contains(text, "rate_limit") ||
		strings.Contains(text, "quota exceeded") || strings.Contains(text, "too many requests") ||
		strings.Contains(text, "capacity") || strings.Contains(text, "overloaded")
	if rateLimitText {
		d := backoff()
		if ra := parseRetryAfter(retryAfterHeader, now); ra > d {
			d = ra
		}
		return capCooldown(d), false, true, "rate limited"
	}

	// 4. HTTP status rules.
	switch {
	case status == http.StatusTooManyRequests:
		d := backoff()
		if ra := parseRetryAfter(retryAfterHeader, now); ra > d {
			d = ra
		}
		return capCooldown(d), false, true, "rate limited (429)"
	case status == http.StatusUnauthorized || status == http.StatusPaymentRequired || status == http.StatusForbidden:
		return AuthFailureCooldown, false, true, fmt.Sprintf("auth/plan failure (%d)", status)
	case status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusMethodNotAllowed ||
		status == http.StatusRequestEntityTooLarge || status == http.StatusUnprocessableEntity:
		// Request-scoped: the payload is wrong for every account.
		return 0, false, false, fmt.Sprintf("request rejected (%d)", status)
	case status == 0 || status >= 500:
		return TransientCooldown, false, true, fmt.Sprintf("transient upstream failure (%d)", status)
	default:
		return TransientCooldown, false, true, fmt.Sprintf("upstream failure (%d)", status)
	}
}

// parseUpstreamError extracts OpenAI/Codex error fields from a JSON body:
// {"error":{"type":"usage_limit_reached","message":"...","resets_at":169...,
// "resets_in_seconds":123}} (also flat shapes). Non-JSON bodies return zeros.
func parseUpstreamError(body []byte) (errType, errMessage string, resetsAt, resetsIn int64) {
	var doc map[string]any
	if json.Unmarshal(body, &doc) != nil {
		return "", "", 0, 0
	}
	src := doc
	if e, ok := doc["error"].(map[string]any); ok {
		src = e
	}
	errType, _ = src["type"].(string)
	if errType == "" {
		errType, _ = src["code"].(string)
	}
	errMessage, _ = src["message"].(string)
	resetsAt = jsonInt64(src["resets_at"])
	resetsIn = jsonInt64(src["resets_in_seconds"])
	return errType, errMessage, resetsAt, resetsIn
}

func jsonInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
			return i
		}
	}
	return 0
}

// parseRetryAfter accepts Retry-After as delta-seconds or an HTTP-date.
func parseRetryAfter(header string, now time.Time) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	if sec, err := strconv.ParseInt(header, 10, 64); err == nil && sec > 0 {
		return time.Duration(sec) * time.Second
	}
	if t, err := http.ParseTime(header); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

// MarkAccountFailed records an upstream failure and returns whether the proxy
// should fail over to another account.
func (m *SIWCManager) MarkAccountFailed(accountID, model string, status int, body []byte, retryAfterHeader string) (shouldFailover bool, cooldown time.Duration) {
	now := m.now()
	m.poolMu.Lock()
	st := m.poolStateLocked(accountID)
	cooldown, modelScoped, shouldFailover, reason := ClassifyAccountError(status, body, retryAfterHeader, st.BackoffLevel, now)
	st.ErrorCount++
	st.LastErrorAt = now.UnixMilli()
	st.LastErrorCode = status
	st.LastError = sanitizePoolError(reason, body)
	if cooldown > 0 {
		key := PoolLockAll
		if modelScoped && model != "" {
			key = model
		}
		st.ModelLocks[key] = now.Add(cooldown).UnixMilli()
		if st.BackoffLevel < BackoffMaxLevel {
			st.BackoffLevel++
		}
	}
	m.poolMu.Unlock()
	return shouldFailover, cooldown
}

// MarkAccountSuccess clears the model's lock (and the account-wide lock) and
// resets backoff once no locks remain — a healthy response proves recovery.
func (m *SIWCManager) MarkAccountSuccess(accountID, model string) {
	nowMs := m.now().UnixMilli()
	m.poolMu.Lock()
	defer m.poolMu.Unlock()
	st := m.poolStateLocked(accountID)
	st.RequestCount++
	delete(st.ModelLocks, model)
	delete(st.ModelLocks, PoolLockAll)
	pruneLocksLocked(st, nowMs)
	if len(st.ModelLocks) == 0 {
		st.BackoffLevel = 0
		st.LastError = ""
		st.LastErrorCode = 0
	}
}

// sanitizePoolError builds a short, secret-free error label for UI display.
func sanitizePoolError(reason string, body []byte) string {
	_, msg, _, _ := parseUpstreamError(body)
	out := reason
	if msg != "" {
		msg = sanitizeOAuthDescription(msg)
		if msg != "" {
			out += ": " + msg
		}
	}
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}
