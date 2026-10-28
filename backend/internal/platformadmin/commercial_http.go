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

type CommercialBackend interface {
	ProposePublication(context.Context, string, PublicationProposalRequest) (CommercialReceipt, error)
	ApprovePublication(context.Context, string, string, PublicationApprovalRequest) (CommercialReceipt, error)
	AssignSubscription(context.Context, string, string, SubscriptionAssignRequest) (CommercialReceipt, error)
	CommercialReceipt(context.Context, string, string) (CommercialReceiptPage, error)
	PublicationEvidence(context.Context, string, string, string, string, int) (PublicationPage, error)
	PublishedOffers(context.Context, string, string, int) (PublicationPage, error)
	Subscription(context.Context, string, string) (SubscriptionPage, error)
}
type CommercialService struct{ Store CommercialBackend }

func (s CommercialService) Register(m *http.ServeMux) {
	for _, path := range []string{"/v1/platform/publication-proposals", "/v1/platform/publication-proposals/{proposal}/approve", "/v1/platform/plans/{plan}/versions/{version}/publication-proposals", "/v1/platform/published-plans", "/v1/platform/tenants/{business}/subscription", "/v1/platform/commercial-operations/{operation}"} {
		m.HandleFunc(path, s.serve)
	}
}
func (s CommercialService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(n int, c string) { w.WriteHeader(n); _ = json.NewEncoder(w).Encode(map[string]string{"code": c}) }
	subscription := r.PathValue("business") != ""
	approve := r.PathValue("proposal") != ""
	proposalList := r.PathValue("plan") != ""
	receipt := r.PathValue("operation") != ""
	offers := strings.HasSuffix(r.URL.Path, "/published-plans")
	read := r.Method == "GET" && (subscription || proposalList || offers || receipt)
	write := r.Method == "POST" && (!proposalList && !offers && !receipt)
	if !read && !write {
		w.Header().Set("Allow", "GET")
		if subscription {
			w.Header().Set("Allow", "GET, POST")
		} else if !offers && !receipt && !proposalList {
			w.Header().Set("Allow", "POST")
		}
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") {
		fail(401, "COMMERCIAL_ACCESS_REQUIRED")
		return
	}
	token := strings.TrimPrefix(auth[0], "Bearer ")
	valid := commercialToken(token)
	if read && !receipt {
		valid = planToken(token)
		if subscription {
			valid = validToken(token)
		}
	}
	if !valid {
		fail(401, "COMMERCIAL_ACCESS_REQUIRED")
		return
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	for k, v := range values {
		if write || subscription || receipt || len(v) != 1 || (k != "limit" && k != "cursor") {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	limit := 25
	if values.Has("limit") {
		limit, e = strconv.Atoi(values.Get("limit"))
		if e != nil || limit < 1 || limit > 100 {
			fail(400, "INVALID_REQUEST")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var out any
	if read {
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			fail(400, "INVALID_REQUEST")
			return
		}
		switch {
		case receipt:
			out, e = s.Store.CommercialReceipt(ctx, token, r.PathValue("operation"))
		case subscription:
			out, e = s.Store.Subscription(ctx, token, r.PathValue("business"))
		case offers:
			out, e = s.Store.PublishedOffers(ctx, token, values.Get("cursor"), limit)
		default:
			out, e = s.Store.PublicationEvidence(ctx, token, r.PathValue("plan"), r.PathValue("version"), values.Get("cursor"), limit)
		}
	} else {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			fail(400, "INVALID_REQUEST")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
		if err != nil || !planUniqueJSON(raw) {
			fail(400, "INVALID_REQUEST")
			return
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		switch {
		case subscription:
			var body SubscriptionAssignRequest
			if d.Decode(&body) != nil || !body.valid() {
				fail(400, "INVALID_REQUEST")
				return
			}
			out, e = s.Store.AssignSubscription(ctx, token, r.PathValue("business"), body)
		case approve:
			var body PublicationApprovalRequest
			if d.Decode(&body) != nil || !body.valid() {
				fail(400, "INVALID_REQUEST")
				return
			}
			out, e = s.Store.ApprovePublication(ctx, token, r.PathValue("proposal"), body)
		default:
			var body PublicationProposalRequest
			if d.Decode(&body) != nil || !body.valid() {
				fail(400, "INVALID_REQUEST")
				return
			}
			out, e = s.Store.ProposePublication(ctx, token, body)
		}
	}
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, ErrAccess):
		fail(403, "COMMERCIAL_ACCESS_REQUIRED")
	case errors.Is(e, ErrSelfApproval):
		fail(403, "INDEPENDENT_OPERATOR_REQUIRED")
	case errors.Is(e, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(e, ErrCommercialPolicy):
		fail(400, "COMMERCIAL_VALIDATION_REQUIRED")
	case errors.Is(e, ErrNotFound):
		fail(404, "COMMERCIAL_NOT_FOUND")
	case errors.Is(e, ErrCommercialConflict):
		fail(409, "COMMERCIAL_OPERATION_CONFLICT")
	case errors.Is(e, ErrCommercialState):
		fail(409, "COMMERCIAL_STATE_CONFLICT")
	case errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		fail(409, "COMMERCIAL_CONFLICT")
	case e != nil:
		fail(503, "COMMERCIAL_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(out)
	}
}
