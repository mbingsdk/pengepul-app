package salesapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/sales"
)

func (s Service) Register(mux *http.ServeMux) {
	for route, kind := range map[string]string{"customers/commands": "CUSTOMER", "drafts/commands": "DRAFT", "reviews": "REVIEW", "finalizations": "FINALIZE", "payments": "PAYMENT"} {
		mux.HandleFunc("POST /v1/sales/"+route, func(w http.ResponseWriter, r *http.Request) {
			token, e := bearer(r)
			if e != nil {
				writeError(w, e)
				return
			}
			if r.URL.RawQuery != "" {
				writeError(w, fault("INVALID_REQUEST"))
				return
			}
			raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			if e != nil {
				writeError(w, fault("INVALID_REQUEST"))
				return
			}
			var c Command
			if e = decode(raw, &c); e != nil {
				writeError(w, e)
				return
			}
			out, e := s.Apply(r.Context(), token, kind, c)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, out)
		})
	}
	for route, resource := range map[string]string{"capabilities": "capabilities", "customers": "customers", "customers/{id}": "customer", "drafts/{id}": "draft", "details/{id}": "detail", "reviews/{id}": "review", "receivables/{id}": "position", "receivables/{id}/history": "history", "receipts/{kind}/{id}": "receipt"} {
		mux.HandleFunc("GET /v1/sales/"+route, func(w http.ResponseWriter, r *http.Request) {
			token, e := bearer(r)
			if e != nil {
				writeError(w, e)
				return
			}
			out, e := s.Read(r.Context(), token, resource, r.PathValue("id"), r.PathValue("kind"), r.URL.RawQuery)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, out)
		})
	}
}
func bearer(r *http.Request) (string, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(token) > 256 {
		return "", fault("UNAUTHORIZED")
	}
	return token, nil
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, e error) {
	code := "UNAVAILABLE"
	status := 500
	var f fault
	var pg *pgconn.PgError
	switch {
	case errors.As(e, &f):
		code = string(f)
	case errors.Is(e, pgx.ErrNoRows):
		code = "NOT_FOUND"
	case errors.Is(e, sales.ErrReused):
		code = "OPERATION_REUSED"
	case errors.Is(e, sales.ErrStale):
		code = "STALE_REVIEW"
	case errors.Is(e, sales.ErrReceivableInactive):
		code = "CUSTOMER_RECEIVABLE_INACTIVE"
	case errors.Is(e, purchase.ErrOverflow):
		code = "AMOUNT_OVERFLOW"
	case errors.Is(e, sales.ErrInvalid), errors.Is(e, sales.ErrUnpriced):
		code = "INVALID_REQUEST"
	case errors.As(e, &pg):
		switch {
		case pg.ConstraintName == "customer_insufficient_outstanding":
			code = "INSUFFICIENT_OUTSTANDING"
		case pg.ConstraintName == "customer_receivable_inactive":
			code = "CUSTOMER_RECEIVABLE_INACTIVE"
		case pg.ConstraintName == "inventory_inactive":
			code = "INVENTORY_INACTIVE"
		case pg.Message == "negative inventory requires approved policy":
			code = "INSUFFICIENT_STOCK"
		case pg.Code == "42501":
			code = "FORBIDDEN"
		case pg.Code == "40001" || pg.Code == "40P01":
			code = "RETRY_REQUIRED"
		case pg.Code == "22003":
			code = "AMOUNT_OVERFLOW"
		case pg.Code == "23503":
			code = "NOT_FOUND"
		case strings.HasPrefix(pg.Code, "23"):
			code = "INVALID_STATE"
		}
	}
	switch code {
	case "UNAUTHORIZED":
		status = 401
	case "FORBIDDEN":
		status = 403
	case "NOT_FOUND":
		status = 404
	case "CUSTOMER_RECEIVABLE_INACTIVE", "INVENTORY_INACTIVE", "INSUFFICIENT_OUTSTANDING", "INSUFFICIENT_STOCK", "OPERATION_REUSED", "SOURCE_ALREADY_RECORDED", "STALE_REVIEW", "RETRY_REQUIRED":
		status = 409
	case "INVALID_REQUEST", "INVALID_STATE", "AMOUNT_OVERFLOW":
		status = 422
	}
	message := "Permintaan belum dapat diterima. Periksa data dan akses penjualan."
	if code == "CUSTOMER_RECEIVABLE_INACTIVE" || code == "INVENTORY_INACTIVE" {
		message = "Aktivasi usaha belum lengkap. Tidak ada transaksi yang dicatat."
	}
	if status == 500 || code == "RETRY_REQUIRED" {
		message = "Hasil belum dapat dipastikan. Periksa receipt atau ulangi operation_id dan permintaan yang sama."
	}
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
