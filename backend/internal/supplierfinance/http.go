package supplierfinance

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"lame.local/backend/internal/supplierledger"
)

func (s Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/supplier-finance/operations", s.write)
	for _, route := range []string{"GET /v1/supplier-finance/capabilities", "GET /v1/supplier-finance/operations/{operation_id}", "GET /v1/supplier-finance/suppliers/{supplier_id}/position", "GET /v1/supplier-finance/suppliers/{supplier_id}/history"} {
		mux.HandleFunc(route, s.read)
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
	case errors.Is(e, supplierledger.ErrOverflow):
		code = "AMOUNT_OVERFLOW"
	case errors.Is(e, supplierledger.ErrAdvance):
		code = "INSUFFICIENT_ADVANCE_OR_PAYABLE"
	case errors.Is(e, supplierledger.ErrAmount):
		code = "INVALID_AMOUNT"
	case errors.As(e, &pg):
		switch {
		case pg.Code == "22003":
			code = "AMOUNT_OVERFLOW"
		case pg.Code == "40001" || pg.Code == "40P01":
			code = "RETRY_REQUIRED"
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
	case "FINANCE_INACTIVE", "OPERATION_REUSED", "SOURCE_ALREADY_RECORDED", "RETRY_REQUIRED", "INSUFFICIENT_ADVANCE_OR_PAYABLE":
		status = 409
	case "UNAVAILABLE":
	default:
		status = 422
	}
	message := "Permintaan belum diterima. Periksa data dan akses keuangan."
	if code == "FINANCE_INACTIVE" {
		message = "Keuangan pemasok belum diaktifkan melalui cutover yang disetujui. Tidak ada pencatatan keuangan yang dibuat."
	}
	if code == "UNAVAILABLE" || code == "RETRY_REQUIRED" {
		message = "Status belum dapat dipastikan. Periksa receipt atau ulangi operation_id dan isi permintaan yang sama."
	}
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func (s Service) write(w http.ResponseWriter, r *http.Request) {
	token, e := bearer(r)
	if e != nil {
		writeError(w, e)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var op Operation
	if e = d.Decode(&op); e != nil {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	if e = d.Decode(&struct{}{}); e != io.EOF {
		writeError(w, fault("INVALID_REQUEST"))
		return
	}
	out, e := s.Apply(r.Context(), token, op)
	if e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}

type cursor struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	ID   string    `json:"id"`
}

func (s Service) read(w http.ResponseWriter, r *http.Request) {
	token, e := bearer(r)
	if e != nil {
		writeError(w, e)
		return
	}
	ctx := r.Context()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		writeError(w, e)
		return
	}
	defer tx.Rollback(ctx)
	required := Read
	if r.PathValue("operation_id") != "" || strings.HasSuffix(r.Pattern, "/capabilities") {
		required = ""
	}
	a, e := authorize(ctx, tx, token, required)
	if e != nil {
		writeError(w, e)
		return
	}
	var result any
	switch r.Pattern {
	case "GET /v1/supplier-finance/capabilities":
		var state string
		e = tx.QueryRow(ctx, `SELECT coalesce((SELECT state FROM supplier_financial_cutovers WHERE business_id=$1),'DISABLED')`, a.BusinessID).Scan(&state)
		result = map[string]any{"access": a, "cutover_state": state, "policy_version": "supplier-finance-pilot-v1"}
	case "GET /v1/supplier-finance/operations/{operation_id}":
		var id string
		id, e = normalizeID(r.PathValue("operation_id"))
		if e == nil {
			result, _, e = receipt(ctx, tx, a, id)
		}
	default:
		var id string
		id, e = normalizeID(r.PathValue("supplier_id"))
		if e != nil {
			break
		}
		if e = active(ctx, tx, a.BusinessID); e != nil {
			break
		}
		if e = supplier(ctx, tx, a.BusinessID, id); e != nil {
			break
		}
		if strings.HasSuffix(r.Pattern, "/position") {
			var p Position
			p, e = position(ctx, tx, a.BusinessID, id)
			result = map[string]any{"business_id": a.BusinessID, "supplier_id": id, "position": p}
			break
		}
		limit := 100
		if v := r.URL.Query().Get("limit"); v != "" {
			limit, e = strconv.Atoi(v)
			if e != nil || limit < 1 || limit > 200 {
				e = fault("INVALID_REQUEST")
				break
			}
		}
		after := cursor{At: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), ID: "00000000-0000-0000-0000-000000000000"}
		if v := r.URL.Query().Get("after"); v != "" {
			var raw []byte
			raw, e = base64.RawURLEncoding.DecodeString(v)
			if e != nil || len(raw) > 256 || json.Unmarshal(raw, &after) != nil {
				e = fault("INVALID_REQUEST")
				break
			}
			if _, e = normalizeID(after.ID); e != nil {
				break
			}
			if after.At.IsZero() || len(after.Kind) > 32 {
				e = fault("INVALID_REQUEST")
				break
			}
		}
		var rows pgx.Rows
		rows, e = tx.Query(ctx, `SELECT e.posted_at,e.kind,e.source_id::text,
   (to_jsonb(e)-'sealed_transaction'-'supplier_kind')||jsonb_build_object('occurred_at',o.occurred_at,'device_id',o.device_id,
   'available_from_source_rupiah',CASE WHEN e.kind IN ('ADVANCE','OPENING') THEN
   (e.advance_delta::numeric+coalesce((SELECT sum(x.advance_delta) FROM supplier_financial_effects x WHERE x.business_id=e.business_id AND x.advance_kind=e.kind AND x.advance_source_id=e.source_id),0))::bigint ELSE NULL END)
   FROM supplier_financial_effects e LEFT JOIN supplier_finance_operations o ON (o.business_id,o.kind,o.source_id)=(e.business_id,e.kind,e.source_id)
   WHERE e.business_id=$1 AND e.supplier_id=$2 AND (e.posted_at,e.kind,e.source_id)>($3,$4,$5::uuid)
   ORDER BY e.posted_at,e.kind,e.source_id LIMIT $6`, a.BusinessID, id, after.At, after.Kind, after.ID, limit+1)
		if e != nil {
			break
		}
		items := []json.RawMessage{}
		next := ""
		var last cursor
		for rows.Next() {
			var c cursor
			var raw []byte
			if e = rows.Scan(&c.At, &c.Kind, &c.ID, &raw); e != nil {
				break
			}
			if len(items) == limit {
				encoded, _ := json.Marshal(last)
				next = base64.RawURLEncoding.EncodeToString(encoded)
				break
			}
			items = append(items, json.RawMessage(raw))
			last = c
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		result = map[string]any{"business_id": a.BusinessID, "supplier_id": id, "items": items, "next_cursor": next}
	}
	if e == nil {
		e = commitAuthorized(ctx, tx, a)
	}
	if e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, result)
}
