package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agy-byom/internal/auth"
)

func TestCodexWorkspaceLabelAPI(t *testing.T) {
	srv := newCodexTestServer(t, newFakeSIWCIssuer(t), "http://localhost.invalid")
	const id = "chatgpt-codex-t1"
	const path = "http://localhost/api/v1/chatgpt/label"
	for _, tc := range []struct {
		body    string
		want    int
		label   string
		foreign bool
	}{
		{`{"accountId":"chatgpt-codex-t1","label":"  研发部  "}`, 200, "研发部", false},
		{`{"accountId":"chatgpt-codex-t1"}`, 400, "研发部", false},
		{`{"accountId":"chatgpt-codex-t1","label":null}`, 400, "研发部", false},
		{`{"accountId":"chatgpt-codex-t1","label":"bad\nlabel"}`, 400, "研发部", false},
		{`{"accountId":"chatgpt-codex-t1","label":""}`, 403, "研发部", true},
		{`{"accountId":"acct_test_1","label":"upstream ID"}`, 400, "研发部", false},
		{`{"accountId":"chatgpt-codex-t1","label":""}`, 200, "", false},
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		if tc.foreign {
			req.Header.Set("Origin", "https://not-local.invalid")
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("%s: got %d want %d", tc.body, w.Code, tc.want)
		}
		if w.Code == 200 {
			var response struct {
				Accounts []auth.AccountSummary `json:"accounts"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.Accounts) != 1 || response.Accounts[0].WorkspaceLabel != tc.label {
				t.Fatal("incorrect account summary")
			}
			for _, private := range []string{"at_cached", "rt_initial", "acct_test_1", "codex-user"} {
				if strings.Contains(w.Body.String(), private) {
					t.Error("label endpoint leaked private metadata")
				}
			}
		}
		list, err := srv.siwc.List()
		if err != nil || len(list) != 1 || list[0].ID != id || !list[0].Active || list[0].WorkspaceLabel != tc.label {
			t.Fatal("label mutation changed wrong fields")
		}
	}
}

func TestChatGPTSignInCancelAndPoolOverrideValidation(t *testing.T) {
	srv := newCodexTestServer(t, newFakeSIWCIssuer(t), "http://localhost.invalid")
	for _, body := range []string{
		`{"mode":"codex","accountId":null}`,
		`{"mode":"codex","accountId":"   "}`,
		`{"mode":"codex","account_id":"chatgpt-codex-t1"}`,
		`{"mode":"codex","accountID":"chatgpt-codex-t1"}`,
		`{"mode":"codex","AccountId":"chatgpt-codex-t1"}`,
		`{"mode":"codex","accountId":"chatgpt-codex-t1","accountId":"chatgpt-codex-t2"}`,
		`{"mode":"invalid-mode"}`,
		`{"mode":"codex"}{"extra":true}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost/api/v1/chatgpt/signin", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("signin %s: got %d, want 400 (%s)", body, w.Code, w.Body.String())
		}
		if st := srv.siwc.SignInStatus(); st.Status != "idle" {
			t.Fatalf("rejected signin %s occupied sign-in slot: %+v", body, st)
		}
	}

	// Start a valid flow, reject cancel with a mismatched startedAt, then cancel with matching startedAt.
	startReq := httptest.NewRequest(http.MethodPost, "http://localhost/api/v1/chatgpt/signin", strings.NewReader(`{"mode":"codex"}`))
	startReq.Header.Set("Content-Type", "application/json")
	startRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusAccepted {
		t.Fatalf("start signin: %d %s", startRec.Code, startRec.Body.String())
	}
	var started struct {
		Status struct {
			StartedAt string `json:"startedAt"`
		} `json:"status"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &started); err != nil || started.Status.StartedAt == "" {
		t.Fatalf("unexpected start response: %s", startRec.Body.String())
	}

	mismatchReq := httptest.NewRequest(http.MethodPost, "http://localhost/api/v1/chatgpt/cancel", strings.NewReader(`{"startedAt":"2020-01-01T00:00:00Z"}`))
	mismatchReq.Header.Set("Content-Type", "application/json")
	mismatchRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(mismatchRec, mismatchReq)
	var cancelResp struct {
		Cancelled bool `json:"cancelled"`
	}
	if err := json.Unmarshal(mismatchRec.Body.Bytes(), &cancelResp); err != nil || cancelResp.Cancelled {
		t.Fatalf("mismatched cancel should not cancel active flow: %s", mismatchRec.Body.String())
	}

	matchReq := httptest.NewRequest(http.MethodPost, "http://localhost/api/v1/chatgpt/cancel", strings.NewReader(`{"startedAt":"`+started.Status.StartedAt+`"}`))
	matchReq.Header.Set("Content-Type", "application/json")
	matchRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(matchRec, matchReq)
	if err := json.Unmarshal(matchRec.Body.Bytes(), &cancelResp); err != nil || !cancelResp.Cancelled {
		t.Fatalf("matching cancel should cancel active flow: %s", matchRec.Body.String())
	}

	// Explicit empty accountId in providerActionReq must override a saved ChatGPT pin to pool mode.
	var actionReq providerActionReq
	if err := json.Unmarshal([]byte(`{"providerId":"chatgpt-sub","auth":"chatgpt-oauth","accountId":""}`), &actionReq); err != nil {
		t.Fatal(err)
	}
	prov, _, err := resolveActionProvider(srv.store.Get(), actionReq)
	if err != nil {
		t.Fatalf("resolveActionProvider: %v", err)
	}
	if prov.AccountID != "" {
		t.Fatalf("explicit empty accountId reverted to saved pin %q", prov.AccountID)
	}
}
