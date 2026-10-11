package purchase

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/purchases/operations", func(w http.ResponseWriter, r *http.Request) {
		token, e := bearer(r)
		if e != nil {
			writeError(w, e)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		var op Operation
		if e = d.Decode(&op); e != nil {
			writeError(w, ErrAmount)
			return
		}
		if e = d.Decode(&struct{}{}); e != io.EOF {
			writeError(w, ErrSource)
			return
		}
		result, e := s.Apply(r.Context(), token, op)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	for _, route := range []string{"GET /v1/purchases/capabilities", "GET /v1/purchases/sources/{session_id}", "GET /v1/purchases", "GET /v1/purchases/{id}", "GET /v1/purchases/{id}/versions/{version_id}", "GET /v1/purchases/{id}/versions/{version_id}/entries"} {
		mux.HandleFunc(route, s.read)
	}
}
func bearer(r *http.Request) (string, error) {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(t) < 32 || len(t) > 256 {
		return "", fail("UNAUTHORIZED")
	}
	return t, nil
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, e error) {
	code := "UNAVAILABLE"
	status := 500
	var details any
	var f *Fault
	var pg *pgconn.PgError
	switch {
	case errors.As(e, &f):
		code = f.Code
		details = f.Details
	case errors.Is(e, pgx.ErrNoRows):
		code = "NOT_FOUND"
	case errors.Is(e, ErrOverflow), errors.Is(e, ErrAmount), errors.Is(e, ErrSource), errors.Is(e, ErrAssignment), errors.Is(e, ErrPrice), errors.Is(e, ErrState), errors.Is(e, ErrStale), errors.Is(e, ErrSourceChanged), errors.Is(e, ErrReview):
		code = e.Error()
	case errors.As(e, &pg):
		if pg.Code == "22003" {
			code = "AMOUNT_OVERFLOW"
		} else if strings.HasPrefix(pg.Code, "23") {
			code = "INVALID_STATE"
		} else if pg.Code == "40001" || pg.Code == "40P01" {
			code = "STALE_REVISION"
		}
	}
	switch code {
	case "UNAUTHORIZED":
		status = 401
	case "FORBIDDEN", "DEVICE_NOT_OWNER":
		status = 403
	case "NOT_FOUND":
		status = 404
	case "STALE_REVISION", "SOURCE_CHANGED", "REVIEW_CHANGED", "PURCHASE_ALREADY_EXISTS", "OPERATION_REUSED", "DEPENDENCY_PENDING":
		status = 409
	case "UNAVAILABLE":
	default:
		status = 422
	}
	body := map[string]any{"code": code, "message": "Permintaan belum diterima. Periksa data dan akses perangkat."}
	if details != nil {
		body["details"] = details
	}
	writeJSON(w, status, map[string]any{"error": body})
}
func pageLimit(r *http.Request, max int) (int, error) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return max, nil
	}
	n, e := strconv.Atoi(v)
	if e != nil || n < 1 || n > max {
		return 0, ErrSource
	}
	return n, nil
}
func jsonRows(rows pgx.Rows) ([]json.RawMessage, error) {
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if e := rows.Scan(&raw); e != nil {
			return nil, e
		}
		out = append(out, raw)
	}
	return out, rows.Err()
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
	a, e := authorize(ctx, tx, token)
	if e != nil {
		writeError(w, e)
		return
	}
	var result any
	switch r.Pattern {
	case "GET /v1/purchases/sources/{session_id}":
		var session string
		session, e = normalizeID(r.PathValue("session_id"))
		if e != nil {
			break
		}
		var source Source
		source, e = liveSource(ctx, tx, a.BusinessID, session)
		if e != nil {
			break
		}
		// The shared business lock fences weighing corrections during this complete
		// manifest read. Count/hash include canceled entries, unlike priced membership.
		var names []json.RawMessage
		var rows pgx.Rows
		ids := []string{source.input.SupplierID}
		for _, entry := range source.input.Entries {
			ids = append(ids, entry.CommodityID, entry.GradeID)
			if entry.PresetID != "" {
				ids = append(ids, entry.PresetID)
			}
		}
		rows, e = tx.Query(ctx, `SELECT jsonb_build_object('id',id,'name',name) FROM weighing_catalog WHERE business_id=$1 AND id=ANY($2::uuid[]) ORDER BY id`, a.BusinessID, ids)
		if e != nil {
			break
		}
		names, e = jsonRows(rows)
		entries := make([]map[string]any, 0, len(source.input.Entries))
		for _, entry := range source.input.Entries {
			entries = append(entries, map[string]any{"entry_id": entry.ID, "correction_id": nullableID(entry.CorrectionID), "sequence": entry.Sequence, "commodity_id": entry.CommodityID, "grade_id": entry.GradeID, "preset_id": nullableID(entry.PresetID), "gross": entry.Gross, "tare": entry.Tare, "net": entry.Net, "status": entry.Status})
		}
		result = map[string]any{"business_id": a.BusinessID, "session_id": session, "supplier_id": source.input.SupplierID, "revision": source.Revision(), "entry_count": len(entries), "source_hash": source.Hash(), "hash_version": "weighing-source-v1", "entries": entries, "names": names}
	case "GET /v1/purchases/capabilities":
		result = map[string]any{"business_id": a.BusinessID, "user_id": a.UserID, "device_id": a.DeviceID, "role": a.Role, "allowed_actions": commands, "role_policy_version": "purchase-pilot-v1", "grant_expires_at": a.ExpiresAt, "fetched_at": time.Now().UTC(), "single_writer": true}
	case "GET /v1/purchases":
		limit, err := pageLimit(r, 100)
		if err != nil {
			writeError(w, err)
			return
		}
		after := r.URL.Query().Get("after")
		if after == "" {
			after = "00000000-0000-0000-0000-000000000000"
		} else if _, err = normalizeID(after); err != nil {
			writeError(w, err)
			return
		}
		rows, err := tx.Query(ctx, `SELECT to_jsonb(p)||jsonb_build_object('source_revision',s.source_revision,'current_source_revision',w.revision,'source_changed',s.source_revision<>w.revision) FROM purchases p JOIN purchase_source_versions s ON s.business_id=p.business_id AND s.id=p.source_version_id JOIN weighing_sessions w ON w.business_id=p.business_id AND w.id=p.weighing_session_id WHERE p.business_id=$1 AND p.id>$2 ORDER BY p.id LIMIT $3`, a.BusinessID, after, limit)
		if err != nil {
			writeError(w, err)
			return
		}
		result, e = jsonRows(rows)
	default:
		id, err := normalizeID(r.PathValue("id"))
		if err != nil {
			writeError(w, ErrSource)
			return
		}
		version := r.PathValue("version_id")
		if version != "" {
			if _, err = normalizeID(version); err != nil {
				writeError(w, ErrSource)
				return
			}
		}
		var raw []byte
		switch r.Pattern {
		case "GET /v1/purchases/{id}":
			e = tx.QueryRow(ctx, `SELECT to_jsonb(p)||jsonb_build_object('source_revision',s.source_revision,'source_hash',s.source_hash,'supplier_name',s.supplier_name,'current_source_revision',w.revision,'source_changed',s.source_revision<>w.revision,
   'segments',coalesce((SELECT jsonb_agg(to_jsonb(g) ORDER BY g.id) FROM purchase_price_segments g WHERE g.business_id=p.business_id AND g.purchase_id=p.id),'[]'),
   'price_history',coalesce((SELECT jsonb_agg(to_jsonb(v) ORDER BY v.created_at,v.id) FROM purchase_price_versions v WHERE v.business_id=p.business_id AND v.purchase_id=p.id),'[]'),
   'draft_lines',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.segment_id) FROM purchase_draft_lines l WHERE l.business_id=p.business_id AND l.purchase_id=p.id),'[]'),
   'assignments',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.entry_id) FROM purchase_entry_assignments l WHERE l.business_id=p.business_id AND l.purchase_id=p.id),'[]'),
   'adjustments',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.id) FROM purchase_adjustments l WHERE l.business_id=p.business_id AND l.purchase_id=p.id),'[]'),
   'adjustment_lines',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.adjustment_id,l.segment_id) FROM purchase_adjustment_lines l WHERE l.business_id=p.business_id AND l.purchase_id=p.id),'[]'),
   'adjustment_assignments',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.adjustment_id,l.entry_id) FROM purchase_adjustment_assignments l WHERE l.business_id=p.business_id AND l.purchase_id=p.id),'[]'))
   FROM purchases p JOIN purchase_source_versions s ON s.business_id=p.business_id AND s.id=p.source_version_id JOIN weighing_sessions w ON w.business_id=p.business_id AND w.id=p.weighing_session_id WHERE p.business_id=$1 AND p.id=$2`, a.BusinessID, id).Scan(&raw)
			result = json.RawMessage(raw)
		case "GET /v1/purchases/{id}/versions/{version_id}":
			e = tx.QueryRow(ctx, `SELECT (to_jsonb(v)-'sealed_transaction')||jsonb_build_object('source_hash',s.source_hash,'source_revision',s.source_revision,'supplier_name',s.supplier_name,'lines',coalesce((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.segment_id) FROM purchase_version_lines l WHERE l.business_id=v.business_id AND l.version_id=v.id),'[]')) FROM purchase_versions v JOIN purchase_source_versions s ON s.business_id=v.business_id AND s.id=v.source_version_id WHERE v.business_id=$1 AND v.purchase_id=$2 AND v.id=$3`, a.BusinessID, id, version).Scan(&raw)
			result = json.RawMessage(raw)
		case "GET /v1/purchases/{id}/versions/{version_id}/entries":
			var present bool
			e = tx.QueryRow(ctx, `SELECT true FROM purchase_versions WHERE business_id=$1 AND purchase_id=$2 AND id=$3`, a.BusinessID, id, version).Scan(&present)
			if e != nil {
				break
			}
			limit, err := pageLimit(r, 200)
			if err != nil {
				writeError(w, err)
				return
			}
			after := int64(0)
			if v := r.URL.Query().Get("after_sequence"); v != "" {
				after, err = strconv.ParseInt(v, 10, 64)
				if err != nil || after < 0 || after > 10000 {
					writeError(w, ErrSource)
					return
				}
			}
			rows, err := tx.Query(ctx, `SELECT to_jsonb(s)||jsonb_build_object('segment_id',e.segment_id) FROM purchase_version_entries e JOIN purchase_source_entries s ON s.business_id=e.business_id AND s.source_version_id=e.source_version_id AND s.entry_id=e.entry_id WHERE e.business_id=$1 AND e.purchase_id=$2 AND e.version_id=$3 AND s.sequence_number>$4 ORDER BY s.sequence_number LIMIT $5`, a.BusinessID, id, version, after, limit)
			if err != nil {
				writeError(w, err)
				return
			}
			result, e = jsonRows(rows)
		}
	}
	if e != nil {
		writeError(w, e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		writeError(w, e)
		return
	}
	writeJSON(w, 200, result)
}
