package purchase

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
)

type stored struct {
	p                                                          Purchase
	sessionID, sourceID, finalID, latestID, reason, reviewHash string
	reviewed                                                   *int64
	adjustmentSourceID                                         string
}

func sourceFromRows(ctx context.Context, tx pgx.Tx, business, session, supplier string, revision int64, finalized bool, sql string, args ...any) (Source, error) {
	rows, e := tx.Query(ctx, sql, args...)
	if e != nil {
		return Source{}, e
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		var v Entry
		e = rows.Scan(&v.ID, &v.CorrectionID, &v.Sequence, &v.CommodityID, &v.GradeID, &v.PresetID, &v.Gross, &v.Tare, &v.Net, &v.Status)
		if e != nil {
			return Source{}, e
		}
		entries = append(entries, v)
	}
	if e = rows.Err(); e != nil {
		return Source{}, e
	}
	return NewSource(SourceInput{business, session, supplier, revision, finalized, len(entries), entries})
}
func liveSource(ctx context.Context, tx pgx.Tx, business, session string) (Source, error) {
	var supplier, state string
	var rev int64
	if e := tx.QueryRow(ctx, `SELECT supplier_id::text,state,revision FROM weighing_sessions WHERE business_id=$1 AND id=$2`, business, session).Scan(&supplier, &state, &rev); e != nil {
		return Source{}, e
	}
	return sourceFromRows(ctx, tx, business, session, supplier, rev, state == "FINALIZED", `
 SELECT w.id::text,coalesce(c.id::text,''),w.sequence_number,coalesce(c.commodity_id,w.commodity_id)::text,coalesce(c.grade_id,w.grade_id)::text,
 coalesce((CASE WHEN c.id IS NULL THEN w.preset_id ELSE c.preset_id END)::text,''),
 coalesce(c.gross_weight_grams,w.gross_weight_grams),coalesce(c.tare_weight_grams,w.tare_weight_grams),coalesce(c.net_weight_grams,w.net_weight_grams),coalesce(c.status,'ACTIVE')
 FROM weighing_entries w LEFT JOIN LATERAL (SELECT * FROM weighing_corrections c WHERE c.business_id=w.business_id AND c.entry_id=w.id AND c.revision<=$3 ORDER BY c.revision DESC LIMIT 1) c ON true
 WHERE w.business_id=$1 AND w.session_id=$2 ORDER BY w.sequence_number`, business, session, rev)
}
func savedSource(ctx context.Context, tx pgx.Tx, business, purchase, id string) (Source, error) {
	var session, supplier string
	var rev int64
	e := tx.QueryRow(ctx, `SELECT s.session_id::text,p.supplier_id::text,s.source_revision FROM purchase_source_versions s JOIN purchases p ON p.business_id=s.business_id AND p.id=s.purchase_id WHERE s.business_id=$1 AND s.purchase_id=$2 AND s.id=$3`, business, purchase, id).Scan(&session, &supplier, &rev)
	if e != nil {
		return Source{}, e
	}
	return sourceFromRows(ctx, tx, business, session, supplier, rev, true, `SELECT entry_id::text,coalesce(correction_id::text,''),sequence_number,commodity_id::text,grade_id::text,coalesce(preset_id::text,''),gross_grams,tare_grams,net_grams,status FROM purchase_source_entries WHERE business_id=$1 AND source_version_id=$2 ORDER BY sequence_number`, business, id)
}
func importSource(ctx context.Context, tx pgx.Tx, business, purchase, id string, s Source) error {
	_, e := tx.Exec(ctx, `INSERT INTO purchase_source_versions(business_id,id,purchase_id,session_id,source_revision,source_hash,supplier_name,entry_count) SELECT $1,$2,$3,$4,$5,$6,name,$7 FROM weighing_catalog WHERE business_id=$1 AND id=$8`, business, id, purchase, s.input.SessionID, s.Revision(), s.Hash(), len(s.input.Entries), s.input.SupplierID)
	if e != nil {
		return e
	}
	for _, v := range s.input.Entries {
		_, e = tx.Exec(ctx, `INSERT INTO purchase_source_entries(business_id,purchase_id,source_version_id,session_id,entry_id,correction_id,sequence_number,commodity_id,grade_id,preset_id,commodity_name,grade_name,preset_name,gross_grams,tare_grams,net_grams,status)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,(SELECT name FROM weighing_catalog WHERE business_id=$1 AND id=$8),(SELECT name FROM weighing_catalog WHERE business_id=$1 AND id=$9),(SELECT name FROM weighing_catalog WHERE business_id=$1 AND id=$10),$11,$12,$13,$14)`, business, purchase, id, s.input.SessionID, v.ID, nullableID(v.CorrectionID), v.Sequence, v.CommodityID, v.GradeID, nullableID(v.PresetID), v.Gross, v.Tare, v.Net, v.Status)
		if e != nil {
			return e
		}
	}
	return nil
}

// A canceled proposal may already have imported this revision. Its immutable
// source identity remains reusable; never create a second snapshot for it.
func ensureSource(ctx context.Context, tx pgx.Tx, business, purchase, id string, s Source) error {
	var existing, hash string
	err := tx.QueryRow(ctx, `SELECT id::text,source_hash FROM purchase_source_versions WHERE business_id=$1 AND purchase_id=$2 AND source_revision=$3`, business, purchase, s.Revision()).Scan(&existing, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return importSource(ctx, tx, business, purchase, id, s)
	}
	if err != nil {
		return err
	}
	if existing != id || hash != s.Hash() {
		return ErrSource
	}
	return nil
}

// Table names are constants owned by the purchase module, never request input.
func draftTables(adjustmentID, purchaseID string) (lines, assignments, column, key string) {
	if adjustmentID != "" {
		return "purchase_adjustment_lines", "purchase_adjustment_assignments", "adjustment_id", adjustmentID
	}
	return "purchase_draft_lines", "purchase_entry_assignments", "purchase_id", purchaseID
}
func segments(ctx context.Context, tx pgx.Tx, b, p, adjustmentID string) ([]Segment, error) {
	lines, assignments, col, key := draftTables(adjustmentID, p)
	rows, e := tx.Query(ctx, fmt.Sprintf(`SELECT s.id::text,s.commodity_id::text,s.grade_id::text,coalesce(v.id::text,''),coalesce(v.status,''),v.unit_price_rupiah_per_kg,coalesce(v.reason,''),coalesce(v.zero_confirmed,false),array_agg(a.entry_id::text ORDER BY a.entry_id)
 FROM %s l JOIN purchase_price_segments s ON s.business_id=l.business_id AND s.id=l.segment_id
 JOIN %s a ON a.business_id=l.business_id AND a.%s=l.%s AND a.segment_id=l.segment_id
 LEFT JOIN purchase_price_versions v ON v.business_id=l.business_id AND v.id=l.price_version_id
 WHERE l.business_id=$1 AND l.%s=$2 GROUP BY s.id,s.commodity_id,s.grade_id,v.id,v.status,v.unit_price_rupiah_per_kg,v.reason,v.zero_confirmed ORDER BY s.id`, lines, assignments, col, col, col), b, key)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Segment{}
	for rows.Next() {
		var s Segment
		var pi PriceInput
		if e = rows.Scan(&s.ID, &s.CommodityID, &s.GradeID, &pi.ID, &pi.Status, &pi.RupiahPerKg, &pi.Reason, &pi.ZeroConfirmed, &s.EntryIDs); e != nil {
			return nil, e
		}
		if pi.ID == "" {
			return nil, ErrPrice
		}
		if s.Price, e = NewPrice(pi); e != nil {
			return nil, e
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func load(ctx context.Context, tx pgx.Tx, b, id string) (stored, error) {
	var h stored
	h.p.id = id
	h.p.usedAdjustments = map[string]bool{}
	e := tx.QueryRow(ctx, `SELECT weighing_session_id::text,device_id::text,state,revision,source_version_id::text,coalesce(finalized_version_id::text,''),coalesce(latest_version_id::text,''),reason,coalesce(review_hash,''),reviewed_revision FROM purchases WHERE business_id=$1 AND id=$2 FOR UPDATE`, b, id).Scan(&h.sessionID, &h.p.deviceID, &h.p.state, &h.p.revision, &h.sourceID, &h.finalID, &h.latestID, &h.reason, &h.reviewHash, &h.reviewed)
	if e != nil {
		return h, e
	}
	h.p.source, e = savedSource(ctx, tx, b, id, h.sourceID)
	if e != nil {
		return h, e
	}
	var adjustmentIDs []string
	if e = tx.QueryRow(ctx, `SELECT coalesce(array_agg(id::text),ARRAY[]::text[]) FROM purchase_adjustments WHERE business_id=$1 AND purchase_id=$2`, b, id).Scan(&adjustmentIDs); e != nil {
		return h, e
	}
	for _, used := range adjustmentIDs {
		h.p.usedAdjustments[used] = true
	}
	rows, e := tx.Query(ctx, `SELECT id::text,coalesce(prior_version_id::text,''),coalesce(adjustment_id::text,''),reason,grand_total_rupiah,delta_rupiah FROM purchase_versions WHERE business_id=$1 AND purchase_id=$2 ORDER BY reviewed_revision`, b, id)
	if e != nil {
		return h, e
	}
	for rows.Next() {
		var v Version
		if e = rows.Scan(&v.id, &v.priorID, &v.adjustmentID, &v.reason, &v.review.total, &v.delta); e != nil {
			rows.Close()
			return h, e
		}
		h.p.versions = append(h.p.versions, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return h, e
	}
	if h.p.state == InReview {
		ss, e := segments(ctx, tx, b, id, "")
		if e != nil {
			return h, e
		}
		h.p.review, e = NewReview(ReviewInput{BusinessID: b, PurchaseID: id, Revision: *h.reviewed, Source: h.p.source, Kind: "BASE_FINAL", Segments: ss})
		if e != nil {
			return h, e
		}
		if h.p.review.hash != h.reviewHash {
			return h, ErrReview
		}
	}
	var a adjustment
	var ar *int64
	var ah string
	e = tx.QueryRow(ctx, `SELECT id::text,kind,reason,base_version_id::text,source_version_id::text,state,reviewed_revision,coalesce(review_hash,'') FROM purchase_adjustments WHERE business_id=$1 AND purchase_id=$2 AND state IN ('DRAFT','REVIEW')`, b, id).Scan(&a.id, &a.kind, &a.reason, &a.base, &h.adjustmentSourceID, &a.state, &ar, &ah)
	if errors.Is(e, pgx.ErrNoRows) {
		return h, nil
	}
	if e != nil {
		return h, e
	}
	a.source, e = savedSource(ctx, tx, b, id, h.adjustmentSourceID)
	if e != nil {
		return h, e
	}
	if a.state == InReview {
		ss, e := segments(ctx, tx, b, id, a.id)
		if e != nil {
			return h, e
		}
		a.review, e = NewReview(ReviewInput{BusinessID: b, PurchaseID: id, Revision: *ar, Source: a.source, Kind: "ADJUSTMENT", AdjustmentID: a.id, BaseVersionID: a.base, Segments: ss})
		if e != nil {
			return h, e
		}
		if ah != a.review.hash {
			return h, ErrReview
		}
	}
	h.p.pending = &a
	return h, nil
}
func saveVersion(ctx context.Context, tx pgx.Tx, a Access, p Purchase, sourceID, kind string, v Version, adjustmentKind string) error {
	r := v.review
	_, e := tx.Exec(ctx, `INSERT INTO purchase_versions(business_id,purchase_id,id,kind,prior_version_id,adjustment_id,adjustment_kind,source_version_id,reviewed_revision,review_hash,subtotal_rupiah,grand_total_rupiah,delta_rupiah,reason,user_id,device_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11,$12,$13,$14,$15)`, a.BusinessID, p.id, v.id, kind, nullableID(v.priorID), nullableID(v.adjustmentID), nullableID(adjustmentKind), sourceID, r.input.Revision, r.hash, r.total, v.delta, v.reason, a.UserID, a.DeviceID)
	if e != nil {
		return e
	}
	entries := map[string]Entry{}
	for _, entry := range r.input.Source.input.Entries {
		entries[entry.ID] = entry
	}
	for _, s := range r.input.Segments {
		weights := []int64{}
		for _, id := range s.EntryIDs {
			weights = append(weights, entries[id].Net)
		}
		amount, e := CalculateLine(weights, *s.Price.rate)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO purchase_version_lines(business_id,purchase_id,version_id,segment_id,price_version_id,commodity_name,grade_name,package_count,net_grams,unit_price_rupiah_per_kg,remainder,subtotal_rupiah)
  SELECT $1,$2,$3,$4,$5,commodity_name,grade_name,$6,$7,$8,$9,$10 FROM purchase_source_entries WHERE business_id=$1 AND source_version_id=$11 AND entry_id=$12`, a.BusinessID, p.id, v.id, s.ID, s.Price.id, len(s.EntryIDs), amount.Grams, *s.Price.rate, amount.Remainder, amount.Rupiah, sourceID, s.EntryIDs[0])
		if e != nil {
			return e
		}
		for _, id := range s.EntryIDs {
			_, e = tx.Exec(ctx, `INSERT INTO purchase_version_entries(business_id,purchase_id,version_id,source_version_id,entry_id,segment_id) VALUES($1,$2,$3,$4,$5,$6)`, a.BusinessID, p.id, v.id, sourceID, id, s.ID)
			if e != nil {
				return e
			}
		}
	}
	return nil
}
