package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agy-byom/internal/filelock"
)

// H1: a forced refresh (upstream rejected the token) must bypass the
// earliest_refresh_at gate; a non-forced call in the same state must not.
func TestForcedRefreshBypassesEarliestRefreshAt(t *testing.T) {
	f := newFakeOpenAI(t)
	m, path := newTestManager(t, f)
	now := time.Now()

	acc := baseAccount(now)
	acc.EarliestRefreshAt = now.Add(time.Hour).UnixMilli()
	seedAccount(t, path, acc)

	tok, _, err := m.AccessToken(context.Background(), acc.ID)
	if err != nil || tok != "at_cached" {
		t.Fatalf("non-forced call must serve cached token, got %q err=%v", tok, err)
	}
	if n, _ := f.counts(); n != 0 {
		t.Fatalf("non-forced call refreshed (count=%d)", n)
	}

	tok, _, err = m.RefreshAccessToken(context.Background(), acc.ID, "at_cached")
	if err != nil || tok != "at_fresh" {
		t.Fatalf("forced refresh must exchange, got %q err=%v", tok, err)
	}
	if n, _ := f.counts(); n != 1 {
		t.Fatalf("want exactly 1 token exchange, got %d", n)
	}

	// The stale-token dedupe still applies after a forced refresh.
	if tok, _, err = m.RefreshAccessToken(context.Background(), acc.ID, "at_cached"); err != nil || tok != "at_fresh" {
		t.Fatalf("dedupe: got %q err=%v", tok, err)
	}
	if n, _ := f.counts(); n != 1 {
		t.Fatalf("dedupe must not re-exchange, count=%d", n)
	}
}

// H5: user-controlled changes (Disabled, Priority) made while a refresh is in
// flight must survive both the success and the grant-error write-back.
func TestRefreshKeepsConcurrentEnabledAndPriorityChanges(t *testing.T) {
	for _, tc := range []struct {
		name       string
		failGrant  string
		wantStatus string
		wantAccess string
	}{
		{"success", "", "connected", "at_fresh"},
		{"grant_error", "invalid_grant", "reauth_required", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeOpenAI(t)
			f.failGrant = tc.failGrant
			m, path := newTestManager(t, f)
			now := time.Now()

			a := baseAccount(now)
			a.ID = "acc-a"
			b := baseAccount(now)
			b.ID = "acc-b"
			b.Active = false
			b.Priority = 2
			b.ExpiresAt = now.Add(-time.Minute).UnixMilli() // due for refresh
			seedMany(t, path, a, b)

			entered := make(chan struct{})
			unblock := make(chan struct{})
			f.setRefreshHook(func() {
				close(entered)
				<-unblock
			})

			type res struct {
				tok string
				err error
			}
			done := make(chan res, 1)
			go func() {
				tok, _, err := m.AccessToken(context.Background(), "acc-b")
				done <- res{tok, err}
			}()
			<-entered

			// User edits while the token exchange is blocked.
			if _, err := m.SetAccountEnabled("acc-b", false); err != nil {
				t.Fatalf("disable: %v", err)
			}
			if _, err := m.ReorderAccounts([]string{"acc-b", "acc-a"}); err != nil {
				t.Fatalf("reorder: %v", err)
			}
			close(unblock)

			r := <-done
			if tc.failGrant == "" {
				if r.err != nil || r.tok != "at_fresh" {
					t.Fatalf("refresh: got %q err=%v", r.tok, r.err)
				}
			} else if r.err == nil {
				t.Fatal("grant error must be returned")
			}

			accounts := readStoreAccounts(t, path)
			var got Account
			for _, acc := range accounts {
				if acc.ID == "acc-b" {
					got = acc
				}
			}
			if !got.Disabled {
				t.Fatal("concurrent disable was reverted by refresh")
			}
			if got.Priority != 1 {
				t.Fatalf("concurrent reorder was reverted: priority=%d", got.Priority)
			}
			if got.Status != tc.wantStatus || got.AccessToken != tc.wantAccess {
				t.Fatalf("status=%q access-nonempty=%v, want %q/%q", got.Status, got.AccessToken != "", tc.wantStatus, tc.wantAccess)
			}
		})
	}
}

// H4: two managers on one file (CLI + gateway) must not lose accounts or
// rotated refresh tokens to concurrent read-modify-write cycles.
func TestTwoManagersConcurrentAddNoLostUpdate(t *testing.T) {
	f := newFakeOpenAI(t)
	m1, path := newTestManager(t, f)
	m2 := NewSIWCManager(path, f.srv.Client())
	m2.issuer = f.srv.URL
	now := time.Now()

	const perWriter = 4
	var wg sync.WaitGroup
	for i := range perWriter {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			a := baseAccount(now)
			a.ID = fmt.Sprintf("cli-%d", i)
			a.RefreshToken = "rt-" + a.ID
			a.Active = false
			if _, err := m1.ImportCodexAuthFile(writeCodexAuth(t, a)); err != nil {
				t.Errorf("m1 import %d: %v", i, err)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			a := baseAccount(now)
			a.ID = fmt.Sprintf("gw-%d", i)
			a.RefreshToken = "rt-" + a.ID
			a.Active = false
			if _, err := m2.ImportCodexAuthFile(writeCodexAuth(t, a)); err != nil {
				t.Errorf("m2 import %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	accounts := readStoreAccounts(t, path)
	seen := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		seen[a.Subject] = true
	}
	if len(accounts) != 2*perWriter {
		t.Fatalf("lost accounts: have %d, want %d", len(accounts), 2*perWriter)
	}
	for i := range perWriter {
		if !seen[fmt.Sprintf("sub-cli-%d", i)] || !seen[fmt.Sprintf("sub-gw-%d", i)] {
			t.Fatalf("missing account pair %d: %v", i, seen)
		}
	}
}

// H4: concurrent forced refreshes from two managers spend the refresh token
// exactly once; the loser adopts the rotated token without a second exchange.
func TestTwoManagersForcedRefreshSpendsTokenOnce(t *testing.T) {
	f := newFakeOpenAI(t)
	f.setRefreshDelay(150 * time.Millisecond)
	m1, path := newTestManager(t, f)
	m2 := NewSIWCManager(path, f.srv.Client())
	m2.issuer = f.srv.URL
	acc := baseAccount(time.Now())
	seedAccount(t, path, acc)

	type res struct {
		tok string
		err error
	}
	out := make(chan res, 2)
	for _, m := range []*SIWCManager{m1, m2} {
		go func(m *SIWCManager) {
			tok, _, err := m.RefreshAccessToken(context.Background(), acc.ID, "at_cached")
			out <- res{tok, err}
		}(m)
	}
	for i := range 2 {
		r := <-out
		if r.err != nil || r.tok != "at_fresh" {
			t.Fatalf("refresh %d: got %q err=%v", i, r.tok, r.err)
		}
	}
	n, grants := f.counts()
	if n != 1 {
		t.Fatalf("token endpoint called %d times, want 1", n)
	}
	if len(grants) != 1 || grants[0] != "rt_initial" {
		t.Fatalf("refresh token spent more than once: %d grants", len(grants))
	}
	stored := readStoreAccounts(t, path)
	if len(stored) != 1 || stored[0].RefreshToken != "rt_rotated" || stored[0].AccessToken != "at_fresh" {
		t.Fatalf("rotated token not persisted: %+v", stored)
	}
}

// H4: a writer blocked on the store lock must fail with an error on timeout,
// never proceed unlocked.
func TestStoreWriterLockTimeoutErrors(t *testing.T) {
	f := newFakeOpenAI(t)
	m, path := newTestManager(t, f)
	seedAccount(t, path, baseAccount(time.Now()))

	release, err := filelock.Acquire(context.Background(), path+".lock", time.Second)
	if err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	defer release()

	orig := storeLockTimeout
	storeLockTimeout = 150 * time.Millisecond
	defer func() { storeLockTimeout = orig }()

	if _, err := m.SetAccountEnabled("chatgpt-test1", false); !errors.Is(err, filelock.ErrTimeout) {
		t.Fatalf("want lock timeout error, got %v", err)
	}
	accounts := readStoreAccounts(t, path)
	if accounts[0].Disabled {
		t.Fatal("write happened despite lock timeout")
	}
}

// H5 unit level: the merge copies only refresh-owned fields.
func TestMergeRefreshedAccountFields(t *testing.T) {
	fresh := Account{
		ID: "id", Subject: "sub", ClientID: "client", HostID: "host", AuthMode: AuthModeCodex,
		Active: true, Disabled: true, Priority: 3,
		Email: "old@example.com", AccessToken: "old", RefreshToken: "rt-old", Status: "connected",
	}
	refreshed := fresh
	refreshed.Active = false
	refreshed.Disabled = false
	refreshed.Priority = 9
	refreshed.Subject = "other"
	refreshed.ClientID = "other"
	refreshed.Email = "new@example.com"
	refreshed.Name = "New Name"
	refreshed.ChatGPTAccountID = "cgpt"
	refreshed.PlanType = "plus"
	refreshed.Status = "reauth_required"
	refreshed.Scopes = []string{"openid"}
	refreshed.SharingEnabled = false
	refreshed.AccessToken = ""
	refreshed.RefreshToken = ""
	refreshed.ExpiresAt = 123
	refreshed.EarliestRefreshAt = 456
	refreshed.UpdatedAt = time.Unix(789, 0).UTC()

	got := mergeRefreshedAccount(fresh, refreshed)
	for _, keep := range []struct {
		name string
		ok   bool
	}{
		{"ID", got.ID == "id"},
		{"Subject", got.Subject == "sub"},
		{"ClientID", got.ClientID == "client"},
		{"HostID", got.HostID == "host"},
		{"AuthMode", got.AuthMode == AuthModeCodex},
		{"Active", got.Active},
		{"Disabled", got.Disabled},
		{"Priority", got.Priority == 3},
	} {
		if !keep.ok {
			t.Errorf("user/sign-in field %s was overwritten", keep.name)
		}
	}
	if got.Email != refreshed.Email || got.Name != refreshed.Name || got.ChatGPTAccountID != refreshed.ChatGPTAccountID ||
		got.PlanType != refreshed.PlanType || got.Status != refreshed.Status || got.SharingEnabled != refreshed.SharingEnabled ||
		got.AccessToken != refreshed.AccessToken || got.RefreshToken != refreshed.RefreshToken ||
		got.ExpiresAt != refreshed.ExpiresAt || got.EarliestRefreshAt != refreshed.EarliestRefreshAt ||
		!got.UpdatedAt.Equal(refreshed.UpdatedAt) || strings.Join(got.Scopes, ",") != "openid" {
		t.Errorf("refresh-owned fields not copied: %+v", got)
	}
}

// H5 (round 2): an EMPTY profile value from the refresh must not wipe the
// stored one — the refresh path fills Email/Name/ChatGPTAccountID/PlanType
// only when the upstream response carries them, so a peer-process sign-in
// enrichment written during the exchange would be lost otherwise.
func TestMergeRefreshedAccountKeepsNonEmptyProfileFields(t *testing.T) {
	fresh := Account{
		ID: "id", Status: "connected",
		Email: "peer@example.com", Name: "Peer Name",
		ChatGPTAccountID: "cgpt-peer", PlanType: "pro",
		AccessToken: "old", RefreshToken: "rt-old",
	}
	refreshed := fresh
	refreshed.Email = ""
	refreshed.Name = ""
	refreshed.ChatGPTAccountID = ""
	refreshed.PlanType = ""
	refreshed.AccessToken = "new"
	refreshed.RefreshToken = "rt-new"

	got := mergeRefreshedAccount(fresh, refreshed)
	if got.Email != "peer@example.com" || got.Name != "Peer Name" ||
		got.ChatGPTAccountID != "cgpt-peer" || got.PlanType != "pro" {
		t.Errorf("empty refreshed profile fields wiped the stored ones: %+v", got)
	}
	if got.AccessToken != "new" || got.RefreshToken != "rt-new" {
		t.Errorf("tokens must always be copied: %+v", got)
	}
}

// H4 (round 2): a slow exchange for account A must NOT delay account B's
// refresh. The exchange holds only the per-account refresh lock, never the
// store-wide lock.
func TestRefreshOfOneAccountDoesNotBlockAnother(t *testing.T) {
	slow := newFakeOpenAI(t)
	fast := newFakeOpenAI(t)
	m1, path := newTestManager(t, slow)
	m2 := NewSIWCManager(path, fast.srv.Client())
	m2.issuer = fast.srv.URL
	now := time.Now()

	a := baseAccount(now)
	a.ID = "acc-a"
	a.RefreshToken = "rt_a"
	b := baseAccount(now)
	b.ID = "acc-b"
	b.Active = false
	b.RefreshToken = "rt_b"
	seedMany(t, path, a, b)

	entered := make(chan struct{})
	unblock := make(chan struct{})
	slow.setRefreshHook(func() {
		close(entered)
		<-unblock
	})

	type res struct {
		tok string
		err error
	}
	doneA := make(chan res, 1)
	go func() {
		tok, _, err := m1.RefreshAccessToken(context.Background(), "acc-a", "at_cached")
		doneA <- res{tok, err}
	}()
	<-entered

	start := time.Now()
	tok, _, err := m2.RefreshAccessToken(context.Background(), "acc-b", "at_cached")
	if err != nil || tok != "at_fresh" {
		t.Fatalf("account B refresh: got %q err=%v", tok, err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("account B refresh waited %v behind account A's exchange", elapsed)
	}

	close(unblock)
	r := <-doneA
	if r.err != nil || r.tok != "at_fresh" {
		t.Fatalf("account A refresh: got %q err=%v", r.tok, r.err)
	}
}

// H4 (round 2): the rotated refresh token must survive a transient store
// write failure — the write-back is retried once.
func TestRefreshRetriesPersistAfterTransientWriteFailure(t *testing.T) {
	f := newFakeOpenAI(t)
	m, path := newTestManager(t, f)
	acc := baseAccount(time.Now())
	seedAccount(t, path, acc)

	writes := 0
	m.storeWriteFailHook = func() error {
		writes++
		if writes == 1 {
			return errors.New("injected transient store write failure")
		}
		return nil
	}

	tok, _, err := m.RefreshAccessToken(context.Background(), acc.ID, "at_cached")
	if err != nil || tok != "at_fresh" {
		t.Fatalf("refresh: got %q err=%v", tok, err)
	}
	if writes < 2 {
		t.Fatalf("write-back was not retried (writes=%d)", writes)
	}
	stored := readStoreAccounts(t, path)
	if len(stored) != 1 || stored[0].RefreshToken != "rt_rotated" || stored[0].AccessToken != "at_fresh" {
		t.Fatalf("rotated token not persisted after retry: %+v", stored)
	}
}

// H4 (round 2): unlockStore must not go negative nor call a nil release
// when it is called without a matching lockStore.
func TestUnlockStoreWithoutHoldIsSafe(t *testing.T) {
	m := NewSIWCManager(filepath.Join(t.TempDir(), "chatgpt-accounts.json"), nil)
	m.unlockStore()
	m.unlockStore()
	m.storeLockMu.Lock()
	depth := m.storeLockDepth
	m.storeLockMu.Unlock()
	if depth != 0 {
		t.Fatalf("store lock depth went negative: %d", depth)
	}
}

// --- helpers ---

func (f *fakeOpenAI) setRefreshHook(h func()) {
	f.mu.Lock()
	f.refreshHook = h
	f.mu.Unlock()
}

func (f *fakeOpenAI) setRefreshDelay(d time.Duration) {
	f.mu.Lock()
	f.refreshDelay = d
	f.mu.Unlock()
}

// seedMany writes several accounts without touching tokens in output.
func seedMany(t *testing.T, path string, accounts ...Account) {
	t.Helper()
	raw, err := json.MarshalIndent(accountStoreFile{Version: 1, Accounts: accounts}, "", "  ")
	if err != nil {
		t.Fatalf("marshal seed: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write seed: %v", err)
	}
}

func readStoreAccounts(t *testing.T, path string) []Account {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}
	var doc accountStoreFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse store: %v", err)
	}
	return doc.Accounts
}

// writeCodexAuth materializes a Codex-style auth.json for ImportCodexAuthFile
// with a JWT carrying a per-account subject, so concurrent imports create
// distinct rows (the import matches on subject).
func writeCodexAuth(t *testing.T, a Account) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"sub": "sub-" + a.ID,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	tok := hdr + "." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
	doc := map[string]any{
		"auth_mode":     "chatgpt",
		"access_token":  tok,
		"refresh_token": a.RefreshToken,
	}
	raw, _ := json.Marshal(doc)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write codex auth: %v", err)
	}
	return path
}
