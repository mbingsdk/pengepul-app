package inventoryapi

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"lame.local/backend/internal/inventory"
	"net/http"
	"strings"
)

func (s Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/inventory/operations", s.write)
	mux.HandleFunc("GET /v1/inventory/operations/{operation_id}", s.readReceipt)
	for _, resource := range []string{"capabilities", "stocks", "movements"} {
		mux.HandleFunc("GET /v1/inventory/"+resource, func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || len(token) < 32 || len(token) > 256 {
				writeError(w, fault("UNAUTHORIZED"))
				return
			}
			out, e := s.Read(r.Context(), token, resource, r.URL.RawQuery)
			if e != nil {
				writeError(w, e)
				return
			}
			writeJSON(w, 200, out)
		})
	}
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
	case errors.Is(e, inventory.ErrQuantity):
		code = "INVALID_QUANTITY"
	case errors.Is(e, inventory.ErrOverflow):
		code = "QUANTITY_OVERFLOW"
	case errors.As(e, &pg):
		if pg.ConstraintName == "inventory_insufficient_stock" {
			code = "INSUFFICIENT_STOCK"
		} else if pg.ConstraintName == "inventory_inactive" {
			code = "INVENTORY_INACTIVE"
		} else if pg.Code == "42501" {
			code = "FORBIDDEN"
		} else if pg.Code == "40001" || pg.Code == "40P01" {
			code = "RETRY_REQUIRED"
		} else if pg.Code == "22003" {
			code = "QUANTITY_OVERFLOW"
		} else if strings.HasPrefix(pg.Code, "23") {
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
	case "INVENTORY_INACTIVE", "RETRY_REQUIRED", "OPERATION_REUSED", "SOURCE_ALREADY_RECORDED", "INSUFFICIENT_STOCK":
		status = 409
	case "INVALID_REQUEST", "QUANTITY_OVERFLOW", "INVALID_QUANTITY", "INVALID_STATE":
		status = 422
	}
	message := "Data stok belum dapat dibaca. Periksa permintaan dan akses stok."
	if code == "INVENTORY_INACTIVE" {
		message = "Stok belum diaktifkan melalui cutover yang disetujui."
	}
	if code == "UNAVAILABLE" || code == "RETRY_REQUIRED" {
		message = "Status belum dapat dipastikan. Periksa receipt atau ulangi operation_id dan isi permintaan yang sama."
	}
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
