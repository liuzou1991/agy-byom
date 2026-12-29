package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A Codex grant belongs to a member in one workspace. The same subject can
// join multiple teams; conversely, several members can share a workspace ID.
// Neither email nor a mutable plan/label can distinguish these cases.
var (
	errWorkspaceMismatch  = errors.New("ChatGPT member or workspace does not match the selected account; sign in to the original workspace")
	errWorkspaceAmbiguous = errors.New("cannot uniquely identify the ChatGPT workspace; reauthorize the matching account instead of replacing another login")
	errMemberUnknown      = errors.New("cannot verify the original Codex member; sign in without selecting an account to add a separate login. If blocked, check pins and remove the old login only after confirming it is unused")
	errDuplicateWorkspace = errors.New("refreshed Codex grant matches another saved workspace; check account pins and remove the duplicate login")
)

// Only explicit account IDs describe the selected workspace. In particular,
// organizations[0] is a membership, not necessarily the selected organization.
func codexWorkspaceID(access, idToken openAIJWTClaims, explicit ...string) (string, error) {
	if access.MalformedIdentity || idToken.MalformedIdentity {
		return "", errors.New("invalid or conflicting Codex workspace IDs; check the selected login")
	}
	if access.Subject != "" && idToken.Subject != "" && access.Subject != idToken.Subject {
		return "", errWorkspaceMismatch
	}
	var selected string
	for _, id := range append(explicit, access.ChatGPTAccountID, access.TopLevelAccountID, idToken.ChatGPTAccountID, idToken.TopLevelAccountID) {
		if id == "" {
			continue
		}
		if strings.TrimSpace(id) != id || strings.IndexFunc(id, unicode.IsControl) >= 0 || (selected != "" && selected != id) {
			return "", errors.New("invalid or conflicting Codex workspace IDs; check the selected login")
		}
		selected = id
	}
	return selected, nil
}

func codexRowID(a Account) (string, error) {
	// Only complete (member, workspace) pairs get a deterministic local ID.
	// Any incomplete grant (missing sub or missing workspace ID) gets an opaque
	// random handle so deleting a pinned row and later re-importing another
	// incomplete grant for the same member can never silently reactivate the old pin.
	if a.Subject == "" || a.ChatGPTAccountID == "" {
		id, err := randomBase64URL(16)
		if err != nil {
			return "", err
		}
		return "chatgpt-codex-" + id, nil
	}
	key := fmt.Sprintf("codex:v2:%d:%s%s", len(a.Subject), a.Subject, a.ChatGPTAccountID)
	return "chatgpt-codex-" + subjectHash(key)[:32], nil
}

func unidentifiedCodexGrant(a Account) bool {
	return normalizeAuthMode(a.AuthMode) == AuthModeCodex && a.Subject == "" && a.ChatGPTAccountID == ""
}

func sharedCodexCredentials(a, b Account) bool {
	return (a.RefreshToken != "" && a.RefreshToken == b.RefreshToken) ||
		(a.AccessToken != "" && a.AccessToken == b.AccessToken)
}

// Resolve before mutating any row. A directed reauthorization may fill in a
// legacy row's missing workspace, but cannot move a known binding to another
// team or silently fall back to creating a row after concurrent removal.
func resolveLoginRow(rows []Account, in Account, target string) (int, error) {
	ambiguous := errWorkspaceAmbiguous
	if target != "" && in.AuthMode == AuthModeCodex {
		ambiguous = errors.New("cannot safely reauthorize this Codex login; check account pins and remove only confirmed duplicates before signing in again")
	}
	if target != "" {
		// Validate the directed target before scanning earlier rows so picking
		// another already-saved workspace reports a clear workspace mismatch
		// rather than an unrelated duplicate-login error.
		targetIdx := -1
		for i, row := range rows {
			if row.ID == target {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			return -1, errWorkspaceMismatch
		}
		row := rows[targetIdx]
		if normalizeAuthMode(row.AuthMode) != in.AuthMode {
			return -1, errWorkspaceMismatch
		}
		sameMember := in.Subject != "" && in.Subject == row.Subject
		if in.AuthMode == AuthModeCodex {
			if row.Subject == "" {
				return -1, errMemberUnknown
			}
			if (in.Subject != "" && !sameMember) ||
				(row.ChatGPTAccountID != "" && in.ChatGPTAccountID != "" && row.ChatGPTAccountID != in.ChatGPTAccountID) {
				return -1, errWorkspaceMismatch
			}
		} else if !sameMember {
			return -1, errWorkspaceMismatch
		}
	}
	match := -1
	for i, row := range rows {
		directed := target != "" && target == row.ID
		if normalizeAuthMode(row.AuthMode) != in.AuthMode {
			if directed {
				return -1, errWorkspaceMismatch
			}
			continue
		}
		sameMember := in.Subject != "" && in.Subject == row.Subject
		if in.AuthMode == AuthModeCodex {
			if directed && row.Subject == "" {
				return -1, errMemberUnknown
			}
			// An unidentified grant cannot claim a new member/workspace pair.
			// Shared credentials are not independent, even if metadata changed.
			if unidentifiedCodexGrant(row) && in.Subject != "" {
				if in.ChatGPTAccountID == "" || sharedCodexCredentials(row, in) {
					return -1, errMemberUnknown
				}
				continue
			}
			if (row.Subject != "" && in.Subject != "" && !sameMember) ||
				(row.ChatGPTAccountID != "" && in.ChatGPTAccountID != "" && row.ChatGPTAccountID != in.ChatGPTAccountID) {
				if directed {
					return -1, errWorkspaceMismatch
				}
				// Distinct Codex accounts must never share the same refresh or
				// access token; doing so breaks per-account refresh locking and revocation.
				if sharedCodexCredentials(row, in) {
					return -1, errWorkspaceAmbiguous
				}
				continue
			}
			if !sameMember || row.ChatGPTAccountID == "" || in.ChatGPTAccountID == "" {
				// Partial-identity re-import is allowed only when strictly
				// idempotent (same subject, workspace, access token and refresh
				// token) so unverified import metadata cannot bind an unknown
				// member or drop/replace an existing refresh token.
				sameGrant := in.AccessToken != "" &&
					in.AccessToken == row.AccessToken &&
					row.Subject == in.Subject &&
					row.ChatGPTAccountID == in.ChatGPTAccountID &&
					row.RefreshToken == in.RefreshToken
				if !sameGrant && !(directed && sameMember && row.ChatGPTAccountID == "" && in.ChatGPTAccountID != "") {
					if row.Subject == "" {
						return -1, errMemberUnknown
					}
					return -1, ambiguous
				}
			}
		} else if !sameMember {
			if directed {
				return -1, errWorkspaceMismatch
			}
			continue
		}
		if match >= 0 || (target != "" && !directed) {
			return -1, ambiguous
		}
		match = i
	}
	if target != "" && match < 0 {
		return -1, errWorkspaceMismatch
	}
	return match, nil
}

// OAuth and file import use the same locked read/resolve/write transaction.
// Keep the original local ID: pins, usage, refresh locks and pool state use it.
func (m *SIWCManager) saveLogin(ctx context.Context, in Account, target string) (AccountSummary, error) {
	release, err := m.lockStore(ctx)
	if err != nil {
		return AccountSummary{}, err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return AccountSummary{}, err
	}
	doc, err := m.readStoreLocked()
	if err != nil {
		return AccountSummary{}, err
	}
	i, err := resolveLoginRow(doc.Accounts, in, target)
	if err != nil {
		return AccountSummary{}, err
	}
	unmatched := false
	if i >= 0 {
		old := doc.Accounts[i]
		in.ID, in.Active, in.Disabled, in.Priority = old.ID, old.Active, old.Disabled, old.Priority
		in.WorkspaceLabel = old.WorkspaceLabel
		in.WorkspaceName = firstNonEmpty(in.WorkspaceName, old.WorkspaceName)
		in.Email, in.Name = firstNonEmpty(in.Email, old.Email), firstNonEmpty(in.Name, old.Name)
		in.PlanType = firstNonEmpty(in.PlanType, old.PlanType)
		in.Subject = firstNonEmpty(in.Subject, old.Subject)
		doc.Accounts[i] = in
	} else {
		if in.AuthMode == AuthModeCodex {
			in.ID, err = codexRowID(in)
			if err != nil {
				return AccountSummary{}, err
			}
		}
		in.Active, in.Priority = true, 1
		for j, row := range doc.Accounts {
			if row.ID == in.ID {
				return AccountSummary{}, errWorkspaceAmbiguous
			}
			if in.AuthMode == AuthModeCodex && unidentifiedCodexGrant(row) {
				unmatched = true
			}
			if row.Active {
				in.Active = false
			}
			in.Priority = max(in.Priority, effectivePriority(row, j)+1)
		}
		doc.Accounts = append(doc.Accounts, in)
	}
	if err := m.writeStoreLocked(doc); err != nil {
		return AccountSummary{}, err
	}
	if i >= 0 && in.Status == "connected" && in.AccessToken != "" {
		m.clearAuthFailureCooldown(in.ID)
	}
	if unmatched {
		log.Print("[codex] Added a separate login. An old login with unknown member and workspace was left unchanged; check for duplicates and review account pins.")
	}
	out := m.summarizeWithPool(in)
	out.UpdatedExisting = i >= 0
	return out, nil
}

// clearAuthFailureCooldown clears account-wide cooldowns caused by prior
// 401/403 auth failures after fresh credentials are saved, while preserving
// 429/usage-limit cooldowns and independent per-model locks.
func (m *SIWCManager) clearAuthFailureCooldown(accountID string) {
	nowMs := m.now().UnixMilli()
	m.poolMu.Lock()
	defer m.poolMu.Unlock()
	st, ok := m.poolState[accountID]
	if !ok {
		return
	}
	if (st.LastErrorCode != 401 && st.LastErrorCode != 403) ||
		!strings.HasPrefix(st.LastError, "auth/plan failure (") {
		return
	}
	delete(st.ModelLocks, PoolLockAll)
	pruneLocksLocked(st, nowMs)
	if len(st.ModelLocks) == 0 {
		st.BackoffLevel = 0
		st.LastError = ""
		st.LastErrorCode = 0
	}
}

// SetWorkspaceLabel changes only the local display name. An empty label clears it.
func (m *SIWCManager) SetWorkspaceLabel(id, label string) ([]AccountSummary, error) {
	if !utf8.ValidString(label) || strings.IndexFunc(label, unicode.IsControl) >= 0 {
		return nil, errors.New("invalid workspace label")
	}
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > 64 {
		return nil, errors.New("workspace label must not exceed 64 characters")
	}
	if err := m.updateStore(func(doc accountStoreFile) (accountStoreFile, error) {
		for i, row := range doc.Accounts {
			if id != "" && row.ID == id && normalizeAuthMode(row.AuthMode) == AuthModeCodex {
				doc.Accounts[i].WorkspaceLabel = label
				return doc, nil
			}
		}
		return doc, errors.New("Codex account not found")
	}); err != nil {
		return nil, err
	}
	return m.List()
}

// Only use an explicit name for the selected account from a verified ID
// token. Never guess a workspace name from the profile or organization list.
func verifiedWorkspaceName(id openAIJWTClaims) string {
	if id.ChatGPTAccountID == "" || strings.IndexFunc(id.AccountName, unicode.IsControl) >= 0 || utf8.RuneCountInString(id.AccountName) > 128 {
		return ""
	}
	return strings.TrimSpace(id.AccountName)
}

// Short tags are for display only. Extend colliding tags in an account list;
// all mutations still use the full local ID.
func (m *SIWCManager) accountSummaries(rows []Account) []AccountSummary {
	out := make([]AccountSummary, len(rows))
	seen := make(map[string]int)
	for i, row := range rows {
		out[i] = m.summarizeWithPool(row)
		tag := out[i].WorkspaceTag
		if tag == "" {
			continue
		}
		if prev, ok := seen[tag]; ok {
			out[prev].WorkspaceTag = subjectHash(out[prev].ID)[:16]
			out[i].WorkspaceTag = subjectHash(row.ID)[:16]
		} else {
			seen[tag] = i
		}
	}
	return out
}
