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

type BillingBackend interface {
	IssueInvoice(context.Context, string, InvoiceIssueRequest) (BillingReceipt, error)
	RecordInvoicePayment(context.Context, string, string, InvoicePaymentRequest) (BillingReceipt, error)
	ReadBilling(context.Context, string, BillingQuery) (BillingPage, error)
	BillingReceipt(context.Context, string, string) (BillingReceiptPage, error)
}
type BillingService struct{ Store BillingBackend }

func (s BillingService) Register(m *http.ServeMux) {
	for _, p := range []string{"/v1/platform/invoices", "/v1/platform/invoices/{invoice}", "/v1/platform/invoices/{invoice}/payments", "/v1/platform/invoice-candidates", "/v1/platform/invoice-operations/{operation}"} {
		m.HandleFunc(p, s.serve)
	}
}
func (s BillingService) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(n int, c string) { w.WriteHeader(n); _ = json.NewEncoder(w).Encode(map[string]string{"code": c}) }
	receipt := r.PathValue("operation") != ""
	candidate := strings.HasSuffix(r.URL.Path, "/invoice-candidates")
	payment := strings.HasSuffix(r.URL.Path, "/payments")
	invoice := r.PathValue("invoice")
	read := r.Method == "GET" && !payment
	write := r.Method == "POST" && !candidate && !receipt && (invoice == "" || payment)
	if !read && !write {
		w.Header().Set("Allow", "GET")
		if payment {
			w.Header().Set("Allow", "POST")
		} else if !candidate && !receipt && invoice == "" {
			w.Header().Set("Allow", "GET, POST")
		}
		fail(405, "METHOD_NOT_ALLOWED")
		return
	}
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") {
		fail(401, "BILLING_ACCESS_REQUIRED")
		return
	}
	token := strings.TrimPrefix(auth[0], "Bearer ")
	if !billingToken(token) {
		fail(401, "BILLING_ACCESS_REQUIRED")
		return
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 2048 {
		fail(400, "INVALID_REQUEST")
		return
	}
	for k, v := range values {
		if write || receipt || len(v) != 1 || (k != "cursor" && k != "limit" && k != "business_id" && k != "status") || (k == "status" && (candidate || invoice != "")) {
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
		if receipt {
			out, e = s.Store.BillingReceipt(ctx, token, r.PathValue("operation"))
		} else {
			out, e = s.Store.ReadBilling(ctx, token, BillingQuery{ID: invoice, BusinessID: values.Get("business_id"), Cursor: values.Get("cursor"), Status: values.Get("status"), Limit: limit, Candidates: candidate})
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
		if payment {
			var body InvoicePaymentRequest
			if d.Decode(&body) != nil || !body.valid() {
				fail(400, "INVALID_REQUEST")
				return
			}
			out, e = s.Store.RecordInvoicePayment(ctx, token, invoice, body)
		} else {
			var body InvoiceIssueRequest
			if d.Decode(&body) != nil || !body.valid() {
				fail(400, "INVALID_REQUEST")
				return
			}
			out, e = s.Store.IssueInvoice(ctx, token, body)
		}
	}
	var pg *pgconn.PgError
	switch {
	case errors.Is(e, ErrAccess):
		fail(403, "BILLING_ACCESS_REQUIRED")
	case errors.Is(e, ErrRequest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(e, ErrNotFound):
		fail(404, "BILLING_NOT_FOUND")
	case errors.Is(e, ErrBillingConflict):
		fail(409, "BILLING_OPERATION_CONFLICT")
	case errors.Is(e, ErrBillingState):
		fail(409, "BILLING_STATE_CONFLICT")
	case errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23514"):
		fail(409, "BILLING_CONFLICT")
	case e != nil:
		fail(503, "BILLING_UNAVAILABLE")
	default:
		_ = json.NewEncoder(w).Encode(out)
	}
}
