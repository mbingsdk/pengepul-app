package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type ApprovalBackend interface {
	Preflight(context.Context, string, string) (PreflightReport, error)
	Approvals(context.Context, string, ApprovalQuery) (ApprovalPage, error)
	Propose(context.Context, string, ProposalRequest) (ApprovalReceipt, error)
	Decide(context.Context, string, string, DecisionRequest) (ApprovalReceipt, error)
	ReadApprovalReceipt(context.Context, string, string) (ApprovalReceiptPage, error)
}
type ApprovalService struct{ Store ApprovalBackend }

func (s ApprovalService) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/platform/approvals/{proposal}/preflight", s.serve)
	mux.HandleFunc("/v1/platform/approvals", s.serve)
	mux.HandleFunc("/v1/platform/approvals/{proposal}", s.serve)
	mux.HandleFunc("/v1/platform/approvals/{proposal}/decisions", s.serve)
	mux.HandleFunc("/v1/platform/approval-operations/{operation}", s.serve)
}
func (s ApprovalService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
	}
	decision := strings.HasSuffix(r.URL.Path, "/decisions")
	preflight := strings.HasSuffix(r.URL.Path, "/preflight")
	receipt := r.PathValue("operation") != ""
	detail := r.PathValue("proposal") != ""
	allowed := r.Method == "GET" && !decision || r.Method == "POST" && !receipt && (!detail || decision)
	if !allowed {
		w.Header().Set("Allow", "GET")
		if decision {
			w.Header().Set("Allow", "POST")
		} else if !detail && !receipt {
			w.Header().Set("Allow", "GET, POST")
		}
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || !approvalToken(strings.TrimPrefix(auth[0], "Bearer ")) {
		fail(401, "PLATFORM_APPROVAL_ACCESS_REQUIRED")
		return
	}
	token := strings.TrimPrefix(auth[0], "Bearer ")
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var result any
	if r.Method == "GET" {
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			fail(400, "INVALID_REQUEST")
			return
		}
		for k, v := range values {
			if detail || receipt || (k != "limit" && k != "cursor" && k != "business_id") || len(v) != 1 {
				fail(400, "INVALID_REQUEST")
				return
			}
		}
		if preflight {
			result, e = s.Store.Preflight(ctx, token, r.PathValue("proposal"))
		} else if receipt {
			result, e = s.Store.ReadApprovalReceipt(ctx, token, r.PathValue("operation"))
		} else {
			q := ApprovalQuery{ID: r.PathValue("proposal"), BusinessID: values.Get("business_id"), Cursor: values.Get("cursor"), Limit: 25}
			if values.Has("business_id") && q.BusinessID == "" {
				fail(400, "INVALID_REQUEST")
				return
			}
			if values.Has("limit") {
				q.Limit, e = strconv.Atoi(values.Get("limit"))
				if e != nil {
					fail(400, "INVALID_REQUEST")
					return
				}
			}
			if e = q.validate(); e != nil {
				fail(400, "INVALID_REQUEST")
				return
			}
			result, e = s.Store.Approvals(ctx, token, q)
		}
	} else {
		media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if len(values) != 0 || parseErr != nil || media != "application/json" {
			fail(400, "INVALID_REQUEST")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		// Duplicate JSON keys are rejected separately; a review must have one meaning.
		raw, readErr := io.ReadAll(r.Body)
		if readErr != nil || !approvalUniqueKeys(raw) {
			fail(400, "INVALID_REQUEST")
			return
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		if decision {
			var req DecisionRequest
			e = d.Decode(&req)
			if e == nil {
				e = req.validate()
			}
			if e == nil {
				result, e = s.Store.Decide(ctx, token, r.PathValue("proposal"), req)
			}
		} else {
			var req ProposalRequest
			e = d.Decode(&req)
			if e == nil {
				e = req.validate()
			}
			if e == nil {
				result, e = s.Store.Propose(ctx, token, req)
			}
		}
		var syntax *json.SyntaxError
		var typ *json.UnmarshalTypeError
		if errors.As(e, &syntax) || errors.As(e, &typ) || (e != nil && strings.HasPrefix(e.Error(), "json:")) {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, ErrAccess):
		fail(403, "PLATFORM_APPROVAL_ACCESS_REQUIRED")
	case errors.Is(e, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(e, ErrNotFound):
		fail(404, "APPROVAL_NOT_FOUND")
	case errors.Is(e, ErrSelfApproval):
		fail(403, "INDEPENDENT_APPROVER_REQUIRED")
	case errors.Is(e, ErrStaleProposal):
		fail(409, "STALE_LIFECYCLE_REVISION")
	case errors.Is(e, ErrApprovalConflict):
		fail(409, "APPROVAL_OPERATION_CONFLICT")
	case errors.Is(e, ErrApprovalState):
		fail(409, "APPROVAL_NOT_PENDING")
	case errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		fail(409, "APPROVAL_CONFLICT")
	case e != nil:
		fail(503, "APPROVAL_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(result)
	}
}
func approvalUniqueKeys(raw []byte) bool {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	start, e := d.Token()
	if e != nil || start != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return false
		}
		k, ok := key.(string)
		if !ok || seen[k] {
			return false
		}
		seen[k] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return false
		}
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') {
		return false
	}
	var extra any
	return errors.Is(d.Decode(&extra), io.EOF)
}
