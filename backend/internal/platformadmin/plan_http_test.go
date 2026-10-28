package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type planHTTPStub struct {
	calls int
	err   error
}

func (s *planHTTPStub) Plans(context.Context, string, PlanQuery) (PlanPage, error) {
	s.calls++
	return PlanPage{}, s.err
}
func (s *planHTTPStub) SavePlan(context.Context, string, string, PlanSaveRequest) (PlanReceipt, error) {
	s.calls++
	return PlanReceipt{}, s.err
}
func (s *planHTTPStub) PlanReceipt(context.Context, string, string) (PlanReceiptPage, error) {
	s.calls++
	return PlanReceiptPage{}, s.err
}
func TestPlanStrictTransportAndNestedKeys(t *testing.T) {
	command := PlanSaveRequest{newID(), "0", "Explicit", emptyPlanDraft()}
	b, _ := json.Marshal(command)
	valid := string(b)
	id := newID()
	for _, tc := range []struct {
		name, method, path, body, auth string
		err                            error
		status, calls                  int
	}{
		{name: "read", method: "GET", status: 200, calls: 1},
		{name: "save", method: "POST", path: "/" + id + "/drafts", body: valid, status: 200, calls: 1},
		{name: "duplicate auth", method: "GET", auth: "duplicate", status: 401},
		{name: "directory token", method: "GET", auth: "directory", status: 401},
		{name: "read body", method: "GET", body: "{}", status: 400},
		{name: "duplicate filter", method: "GET", path: "?status=DRAFT&status=ARCHIVED", status: 400},
		{name: "detail query", method: "GET", path: "/" + id + "?q=secret", status: 400},
		{name: "unknown field", method: "POST", path: "/" + id + "/drafts", body: strings.Replace(valid, `"draft":`, `"publish":true,"draft":`, 1), status: 400},
		{name: "nested duplicate", method: "POST", path: "/" + id + "/drafts", body: strings.Replace(valid, `"mode":"UNSPECIFIED"`, `"mode":"UNSPECIFIED","mode":"UNLIMITED"`, 1), status: 400},
		{name: "numeric price", method: "POST", path: "/" + id + "/drafts", body: strings.Replace(valid, `"price_rupiah":null`, `"price_rupiah":9007199254740993`, 1), status: 400},
		{name: "unknown entitlement", method: "POST", path: "/" + id + "/drafts", body: strings.Replace(valid, `"features":[]`, `"features":[],"unknown":true`, 1), status: 400},
		{name: "private failure", method: "GET", err: errors.New("private SQL enrollment"), status: 503, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &planHTTPStub{err: tc.err}
			mux := http.NewServeMux()
			PlanService{stub}.Register(mux)
			r := httptest.NewRequest(tc.method, "/v1/platform/plans"+tc.path, strings.NewReader(tc.body))
			prefix := planPrefix
			if tc.auth == "directory" {
				prefix = tokenPrefix
			}
			r.Header.Set("Authorization", "Bearer "+prefix+strings.Repeat("a", 64))
			if tc.auth == "duplicate" {
				r.Header.Add("Authorization", r.Header.Get("Authorization"))
			}
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || stub.calls != tc.calls || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private") {
				t.Fatal(w.Code, w.Body.String(), stub.calls)
			}
		})
	}
}
