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

type PlanBackend interface {
	Plans(context.Context, string, PlanQuery) (PlanPage, error)
	SavePlan(context.Context, string, string, PlanSaveRequest) (PlanReceipt, error)
	PlanReceipt(context.Context, string, string) (PlanReceiptPage, error)
}
type PlanService struct{ Store PlanBackend }

func (s PlanService) Register(m *http.ServeMux) {
	for _, path := range []string{"/v1/platform/plans", "/v1/platform/plans/{plan}", "/v1/platform/plans/{plan}/versions", "/v1/platform/plans/{plan}/versions/{version}", "/v1/platform/plans/{plan}/drafts", "/v1/platform/plan-operations/{operation}"} {
		m.HandleFunc(path, s.serve)
	}
}

// The nested entitlement envelope must have one meaning at every object level.
func planUniqueJSON(raw []byte) bool {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 12 {
			return false
		}
		t, e := d.Token()
		if e != nil {
			return false
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return true
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				k, ok := key.(string)
				if e != nil || !ok || seen[k] {
					return false
				}
				seen[k] = true
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := d.Token()
			return e == nil && end == json.Delim('}')
		case '[':
			for d.More() {
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := d.Token()
			return e == nil && end == json.Delim(']')
		}
		return false
	}
	if !walk(0) {
		return false
	}
	var extra any
	return errors.Is(d.Decode(&extra), io.EOF)
}
func (s PlanService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(n int, code string) {
		w.WriteHeader(n)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
	}
	write := strings.HasSuffix(r.URL.Path, "/drafts")
	receipt := r.PathValue("operation") != ""
	method := "GET"
	if write {
		method = "POST"
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 || !strings.HasPrefix(headers[0], "Bearer ") || !planToken(strings.TrimPrefix(headers[0], "Bearer ")) {
		fail(401, "PLATFORM_PLAN_ACCESS_REQUIRED")
		return
	}
	token := strings.TrimPrefix(headers[0], "Bearer ")
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var result any
	if write {
		media, _, parse := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if len(values) != 0 || parse != nil || media != "application/json" {
			fail(400, "INVALID_REQUEST")
			return
		}
		raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if readErr != nil || !planUniqueJSON(raw) {
			fail(400, "INVALID_REQUEST")
			return
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		var body PlanSaveRequest
		if d.Decode(&body) != nil {
			fail(400, "INVALID_REQUEST")
			return
		}
		if _, _, e = body.normalize(); e != nil {
			fail(400, "INVALID_REQUEST")
			return
		}
		result, e = s.Store.SavePlan(ctx, token, r.PathValue("plan"), body)
	} else {
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			fail(400, "INVALID_REQUEST")
			return
		}
		if receipt {
			if len(values) != 0 {
				fail(400, "INVALID_REQUEST")
				return
			}
			result, e = s.Store.PlanReceipt(ctx, token, r.PathValue("operation"))
		} else {
			q := PlanQuery{ID: r.PathValue("plan"), Version: r.PathValue("version"), History: strings.HasSuffix(r.URL.Path, "/versions"), Limit: 25}
			for k, v := range values {
				if len(v) != 1 || (q.ID != "" && !q.History) || (k != "q" && k != "status" && k != "limit" && k != "cursor") || (q.History && (k == "q" || k == "status")) {
					fail(400, "INVALID_REQUEST")
					return
				}
			}
			q.Search = strings.TrimSpace(values.Get("q"))
			q.Status = values.Get("status")
			q.Cursor = values.Get("cursor")
			if values.Has("status") && q.Status == "" {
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
			if _, e = q.validate(); e != nil {
				fail(400, "INVALID_REQUEST")
				return
			}
			result, e = s.Store.Plans(ctx, token, q)
		}
	}
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, ErrAccess):
		fail(403, "PLATFORM_PLAN_ACCESS_REQUIRED")
	case errors.Is(e, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(e, ErrNotFound):
		fail(404, "PLAN_NOT_FOUND")
	case errors.Is(e, ErrPlanConflict):
		fail(409, "PLAN_OPERATION_CONFLICT")
	case errors.Is(e, ErrPlanStale):
		fail(409, "PLAN_VERSION_STALE")
	case errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		fail(409, "PLAN_CONFLICT")
	case e != nil:
		fail(503, "PLAN_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(result)
	}
}
