package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type approvalHTTPStub struct {
	calls int
	err   error
}

func (s *approvalHTTPStub) Preflight(context.Context, string, string) (PreflightReport, error) {
	s.calls++
	return PreflightReport{}, s.err
}

func (s *approvalHTTPStub) Approvals(context.Context, string, ApprovalQuery) (ApprovalPage, error) {
	s.calls++
	return ApprovalPage{}, s.err
}
func (s *approvalHTTPStub) Propose(context.Context, string, ProposalRequest) (ApprovalReceipt, error) {
	s.calls++
	return ApprovalReceipt{}, s.err
}
func (s *approvalHTTPStub) Decide(context.Context, string, string, DecisionRequest) (ApprovalReceipt, error) {
	s.calls++
	return ApprovalReceipt{}, s.err
}
func (s *approvalHTTPStub) ReadApprovalReceipt(context.Context, string, string) (ApprovalReceiptPage, error) {
	s.calls++
	return ApprovalReceiptPage{}, s.err
}

func TestApprovalHTTPEnvelopeAndSafeErrors(t *testing.T) {
	valid := `{"operation_id":"00000000-0000-4000-8000-000000000001","business_id":"00000000-0000-4000-8000-000000000002","target_status":"ACTIVE","expected_revision":1,"reason":"Checked independently","expires_at":"2030-01-01T00:00:00Z"}`
	for _, tc := range []struct {
		name, method, path, body, auth, content string
		err                                     error
		status, calls                           int
	}{
		{name: "valid proposal", method: "POST", body: valid, status: 200, calls: 1},
		{name: "duplicate auth", method: "GET", auth: "duplicate", status: 401},
		{name: "directory token", method: "GET", auth: "directory", status: 401},
		{name: "missing auth", method: "GET", auth: "missing", status: 401},
		{name: "unknown method", method: "PATCH", status: 405},
		{name: "get body", method: "GET", body: "{}", status: 400},
		{name: "unknown query", method: "GET", path: "?include=secret", status: 400},
		{name: "duplicate query", method: "GET", path: "?limit=1&limit=2", status: 400},
		{name: "invalid limit", method: "GET", path: "?limit=101", status: 400},
		{name: "detail filter", method: "GET", path: "/00000000-0000-4000-8000-000000000001?limit=1", status: 400},
		{name: "write query", method: "POST", body: valid, path: "?limit=1", status: 400},
		{name: "wrong content", method: "POST", body: valid, content: "text/plain", status: 400},
		{name: "duplicate key", method: "POST", body: strings.Replace(valid, `"target_status":"ACTIVE"`, `"target_status":"ACTIVE","target_status":"CLOSED"`, 1), status: 400},
		{name: "unknown field", method: "POST", body: strings.Replace(valid, `"reason":`, `"credential":"secret","reason":`, 1), status: 400},
		{name: "trailing JSON", method: "POST", body: valid + "{}", status: 400},
		{name: "oversized body", method: "POST", body: strings.Repeat(" ", 8193) + valid, status: 400},
		{name: "self approval", method: "GET", err: ErrSelfApproval, status: 403, calls: 1},
		{name: "revoked", method: "GET", err: ErrAccess, status: 403, calls: 1},
		{name: "payload conflict", method: "GET", err: ErrApprovalConflict, status: 409, calls: 1},
		{name: "private error", method: "GET", err: errors.New("private SQL credential detail"), status: 503, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &approvalHTTPStub{err: tc.err}
			mux := http.NewServeMux()
			ApprovalService{stub}.Register(mux)
			r := httptest.NewRequest(tc.method, "/v1/platform/approvals"+tc.path, strings.NewReader(tc.body))
			token := approvalPrefix + strings.Repeat("a", 64)
			if tc.auth == "directory" {
				token = tokenPrefix + strings.Repeat("a", 64)
			}
			if tc.auth != "missing" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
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
