package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type TrialBackend interface {
	ReadTrial(context.Context, string, string) (TrialPage, error)
	StartTrial(context.Context, string, string, TrialStartRequest) (TrialReceipt, error)
	ReadTrialReceipt(context.Context, string, string) (TrialReceiptPage, error)
}
type TrialService struct{ Store TrialBackend }

func (s TrialService) Register(mux *http.ServeMux) {
	mux.HandleFunc("/v1/platform/tenants/{business}/trial", s.serve)
	mux.HandleFunc("/v1/platform/tenants/{business}/trial/start", s.serve)
	mux.HandleFunc("/v1/platform/trial-operations/{operation}", s.serve)
}
func (s TrialService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
	}
	start := strings.HasSuffix(r.URL.Path, "/trial/start")
	receipt := r.PathValue("operation") != ""
	method := "GET"
	if start {
		method = "POST"
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") {
		fail(401, "PLATFORM_TRIAL_ACCESS_REQUIRED")
		return
	}
	token := strings.TrimPrefix(auth[0], "Bearer ")
	if ((start || receipt) && !trialToken(token)) || (!start && !receipt && !validToken(token)) {
		fail(401, "PLATFORM_TRIAL_ACCESS_REQUIRED")
		return
	}
	if r.URL.RawQuery != "" {
		fail(400, "INVALID_REQUEST")
		return
	}
	id := r.PathValue("business")
	if receipt {
		id = r.PathValue("operation")
	}
	if !canonicalID(id) {
		fail(400, "INVALID_REQUEST")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out any
	var err error
	if start {
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" {
			fail(400, "INVALID_REQUEST")
			return
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
		if e != nil || !approvalUniqueKeys(raw) {
			fail(400, "INVALID_REQUEST")
			return
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		var body TrialStartRequest
		if d.Decode(&body) != nil || body.validate() != nil {
			fail(400, "INVALID_REQUEST")
			return
		}
		out, err = s.Store.StartTrial(ctx, token, id, body)
	} else {
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			fail(400, "INVALID_REQUEST")
			return
		}
		if receipt {
			out, err = s.Store.ReadTrialReceipt(ctx, token, id)
		} else {
			out, err = s.Store.ReadTrial(ctx, token, id)
		}
	}
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, ErrAccess):
		fail(403, "PLATFORM_TRIAL_ACCESS_REQUIRED")
	case errors.Is(err, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(err, ErrNotFound):
		fail(404, "TRIAL_NOT_FOUND")
	case errors.Is(err, ErrTrialConflict):
		fail(409, "TRIAL_OPERATION_CONFLICT")
	case errors.Is(err, ErrTrialStarted):
		fail(409, "TRIAL_ALREADY_STARTED")
	case errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		fail(409, "TRIAL_CONFLICT")
	case err != nil:
		fail(503, "TRIAL_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(out)
	}
}
