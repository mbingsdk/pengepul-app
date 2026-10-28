package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type trialHTTPStub struct {
	calls int
	err   error
}

func (s *trialHTTPStub) ReadTrial(context.Context, string, string) (TrialPage, error) {
	s.calls++
	return TrialPage{}, s.err
}
func (s *trialHTTPStub) StartTrial(context.Context, string, string, TrialStartRequest) (TrialReceipt, error) {
	s.calls++
	return TrialReceipt{}, s.err
}
func (s *trialHTTPStub) ReadTrialReceipt(context.Context, string, string) (TrialReceiptPage, error) {
	s.calls++
	return TrialReceiptPage{}, s.err
}
func TestTrialHTTPStrictTransport(t *testing.T) {
	business := newID()
	valid := `{"operation_id":"` + newID() + `","duration_days":1,"reason":"Explicit"}`
	for _, tc := range []struct {
		name, method, suffix, body, auth, content string
		err                                       error
		status, calls                             int
	}{
		{name: "read", method: "GET", status: 200, calls: 1},
		{name: "start", method: "POST", suffix: "/start", body: valid, status: 200, calls: 1},
		{name: "write directory forbidden", method: "POST", suffix: "/start", body: valid, auth: "directory", status: 401},
		{name: "read writer forbidden", method: "GET", auth: "trial", status: 401},
		{name: "duplicate bearer", method: "GET", auth: "duplicate", status: 401},
		{name: "read body", method: "GET", body: "{}", status: 400},
		{name: "write wrong method", method: "GET", suffix: "/start", status: 405},
		{name: "extra query", method: "GET", suffix: "?include=secrets", status: 400},
		{name: "zero duration", method: "POST", suffix: "/start", body: strings.Replace(valid, `"duration_days":1`, `"duration_days":0`, 1), status: 400},
		{name: "overflow", method: "POST", suffix: "/start", body: strings.Replace(valid, `"duration_days":1`, `"duration_days":9223372036854775808`, 1), status: 400},
		{name: "duplicate key", method: "POST", suffix: "/start", body: strings.Replace(valid, `"duration_days":1`, `"duration_days":1,"duration_days":2`, 1), status: 400},
		{name: "unknown field", method: "POST", suffix: "/start", body: strings.Replace(valid, `"reason":`, `"activate":true,"reason":`, 1), status: 400},
		{name: "trailing JSON", method: "POST", suffix: "/start", body: valid + "{}", status: 400},
		{name: "wrong content", method: "POST", suffix: "/start", body: valid, content: "text/plain", status: 400},
		{name: "safe error", method: "GET", err: errors.New("private SQL secret"), status: 503, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &trialHTTPStub{err: tc.err}
			mux := http.NewServeMux()
			TrialService{stub}.Register(mux)
			r := httptest.NewRequest(tc.method, "/v1/platform/tenants/"+business+"/trial"+tc.suffix, strings.NewReader(tc.body))
			prefix := tokenPrefix
			if strings.HasSuffix(tc.suffix, "/start") || tc.auth == "trial" {
				prefix = trialPrefix
			}
			if tc.auth == "directory" {
				prefix = tokenPrefix
			}
			token := prefix + strings.Repeat("a", 64)
			r.Header.Set("Authorization", "Bearer "+token)
			if tc.auth == "duplicate" {
				r.Header.Add("Authorization", "Bearer "+token)
			}
			content := tc.content
			if content == "" {
				content = "application/json"
			}
			r.Header.Set("Content-Type", content)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || stub.calls != tc.calls || strings.Contains(w.Body.String(), "private") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(w.Code, w.Body.String(), stub.calls)
			}
		})
	}
}
