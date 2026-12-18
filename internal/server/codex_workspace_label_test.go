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
