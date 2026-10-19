package ownerops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"math"
	"net/url"
	"sort"
	"time"
	_ "time/tzdata" // Reports must not depend on the host/container timezone installation.
)

type DailyEvent struct {
	Reference
	EventKind   string    `json:"event_kind"`
	ActorID     string    `json:"actor_id"`
	PostedAt    time.Time `json:"posted_at"`
	CommodityID string    `json:"commodity_id,omitempty"`
	GradeID     string    `json:"grade_id,omitempty"`
	Rupiah      *int64    `json:"rupiah,omitempty"`
	Grams       *int64    `json:"grams,omitempty"`
}
type DailyTotal struct {
	EventKind   string `json:"event_kind"`
	CommodityID string `json:"commodity_id,omitempty"`
	GradeID     string `json:"grade_id,omitempty"`
	Count       int64  `json:"count"`
	Rupiah      *int64 `json:"rupiah,omitempty"`
	Grams       *int64 `json:"grams,omitempty"`
}
type DailyData struct {
	Events []DailyEvent `json:"events"`
	Totals []DailyTotal `json:"totals"`
}
type DailyReport struct {
	BusinessID     string                        `json:"business_id"`
	Date           string                        `json:"date"`
	Timezone       string                        `json:"timezone"`
	Start          time.Time                     `json:"start_at"`
	End            time.Time                     `json:"end_at"`
	ObservedAt     time.Time                     `json:"observed_at"`
	Snapshot       string                        `json:"snapshot_id"`
	Sections       map[string]Section[DailyData] `json:"sections"`
	NeedsAttention []Attention                   `json:"needs_attention"`
}

func parseReportDate(raw string) (string, error) {
	q, e := url.ParseQuery(raw)
	if e != nil || len(raw) > 64 || len(q) != 1 || len(q["date"]) != 1 {
		return "", ErrInvalid
	}
	d := q.Get("date")
	_, _, e = dayBounds(d, "UTC")
	return d, e
}

// Find the first instant of a civil date, including missing/duplicated midnight.
// Adding 24 hours would silently misreport DST days. A skipped civil date is invalid.
func dayBounds(date, zone string) (time.Time, time.Time, error) {
	d, e := time.Parse("2006-01-02", date)
	if e != nil || d.Format("2006-01-02") != date || d.Year() < 1970 || d.Year() > 9998 || zone == "" || zone == "Local" {
		return time.Time{}, time.Time{}, ErrInvalid
	}
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return time.Time{}, time.Time{}, e
	}
	boundary := func(day time.Time) time.Time {
		target := day.Format("2006-01-02")
		lo, hi := day.Add(-48*time.Hour).Unix(), day.Add(48*time.Hour).Unix()
		for lo < hi {
			mid := lo + (hi-lo)/2
			if time.Unix(mid, 0).In(loc).Format("2006-01-02") < target {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return time.Unix(lo, 0).UTC()
	}
	start, end := boundary(d), boundary(d.AddDate(0, 0, 1))
	if !start.Before(end) || start.In(loc).Format("2006-01-02") != date {
		return time.Time{}, time.Time{}, ErrInvalid
	}
	return start, end, nil
}
func (s Store) ReadDaily(ctx context.Context, r Request, date string) (DailyReport, error) {
	if _, _, e := dayBounds(date, "UTC"); e != nil {
		return DailyReport{}, e
	}
	out := DailyReport{Date: date}
	_, e := s.read(ctx, r, &out)
	if e != nil {
		return DailyReport{}, e
	}
	return out, nil
}
func (d *DailyReport) project(ctx context.Context, tx pgx.Tx, b string, o Overview, p, f, i, sa, cr bool) error {
	d.BusinessID = b
	d.ObservedAt = o.ObservedAt
	d.Snapshot = o.Snapshot
	if e := tx.QueryRow(ctx, `SELECT timezone FROM businesses WHERE id=$1`, b).Scan(&d.Timezone); e != nil {
		return e
	}
	var e error
	d.Start, d.End, e = dayBounds(d.Date, d.Timezone)
	if e != nil {
		return e
	}
	d.Sections = map[string]Section[DailyData]{}
	for _, src := range []struct {
		key     string
		allowed bool
		active  string
	}{
		{"weighing", p, ""}, {"purchases", p, ""}, {"sales", sa, ""},
		{"supplier_finance", f, `SELECT EXISTS(SELECT 1 FROM supplier_financial_cutovers WHERE business_id=$1 AND state='ACTIVE')`},
		{"inventory", i, `SELECT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1)`},
		{"customer_receivables", cr, `SELECT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=$1)`},
	} {
		v, err := section(ctx, tx, b, o.ObservedAt, src.allowed, src.active, func(ctx context.Context, tx pgx.Tx, b string) (DailyData, error) {
			return dailyEvents(ctx, tx, b, src.key, d.Start, d.End)
		})
		if err != nil {
			return err
		}
		d.Sections[src.key] = v
	}
	return nil
}
func checkedDaily(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, ErrOverflow
	}
	return a + b, nil
}
func summarize(events []DailyEvent) ([]DailyTotal, error) {
	totals := map[string]*DailyTotal{}
	for _, e := range events {
		key := e.EventKind + "/" + e.CommodityID + "/" + e.GradeID
		t := totals[key]
		if t == nil {
			t = &DailyTotal{EventKind: e.EventKind, CommodityID: e.CommodityID, GradeID: e.GradeID}
			totals[key] = t
		}
		t.Count++
		for _, pair := range []struct {
			src *int64
			dst **int64
		}{{e.Rupiah, &t.Rupiah}, {e.Grams, &t.Grams}} {
			if pair.src != nil {
				if *pair.dst == nil {
					*pair.dst = new(int64)
				}
				v, err := checkedDaily(**pair.dst, *pair.src)
				if err != nil {
					return nil, err
				}
				**pair.dst = v
			}
		}
	}
	keys := make([]string, 0, len(totals))
	for k := range totals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []DailyTotal{}
	for _, k := range keys {
		out = append(out, *totals[k])
	}
	return out, nil
}

// Each query produces one event per authoritative receipt/version or movement key.
// Null money/weight means not applicable, never a hidden zero or inferred balance.
var dailySQL = map[string]string{
	"weighing": `SELECT (SELECT x FROM (VALUES(s.id),(e.session_id),(c.session_id)) ids(x) WHERE x IS NOT NULL)::text AS id,'WEIGHING' AS kind,(SELECT x FROM (VALUES(s.id),(e.session_id),(c.session_id)) ids(x) WHERE x IS NOT NULL)::text AS source_id,'' AS version_id,o.operation_id::text AS operation_id,
 CASE WHEN e.id IS NOT NULL THEN 'ENTRY' WHEN c.id IS NOT NULL THEN 'CORRECTION' ELSE 'SESSION_'||(o.result->>'state') END AS event_kind,coalesce(s.user_id,e.user_id,c.user_id)::text AS actor_id,o.accepted_at AS posted_at,'' AS commodity_id,'' AS grade_id,NULL::bigint AS rupiah,NULL::bigint AS grams
 FROM weighing_operations o
 LEFT JOIN weighing_sessions s ON s.business_id=o.business_id AND s.id::text=o.result->>'entity_id'
 LEFT JOIN weighing_entries e ON e.business_id=o.business_id AND e.id::text=o.result->>'entity_id'
 LEFT JOIN weighing_corrections c ON c.business_id=o.business_id AND c.id::text=o.result->>'entity_id'
 WHERE o.business_id=$1 AND coalesce(o.result->>'state','')<>'' AND coalesce(s.id,e.session_id,c.session_id) IS NOT NULL`,
	"purchases": `SELECT v.purchase_id::text AS id,'PURCHASE' AS kind,v.source_version_id::text AS source_id,v.id::text AS version_id,coalesce(a.id::text,'') AS operation_id,
 CASE WHEN v.kind='BASE_FINAL' THEN 'BASE_FINAL' ELSE 'ADJUSTMENT_'||v.adjustment_kind END AS event_kind,v.user_id::text AS actor_id,coalesce(a.accepted_at,v.created_at) AS posted_at,'' AS commodity_id,'' AS grade_id,CASE WHEN v.kind='BASE_FINAL' THEN v.grand_total_rupiah ELSE v.delta_rupiah END AS rupiah,NULL::bigint AS grams
 FROM purchase_versions v LEFT JOIN LATERAL (SELECT id,accepted_at FROM purchase_audit_events a WHERE a.business_id=v.business_id AND a.purchase_id=v.purchase_id AND a.references_json->>'commercial_version_id'=v.id::text ORDER BY accepted_at,id LIMIT 1) a ON true WHERE v.business_id=$1
 UNION ALL SELECT a.purchase_id::text,'PURCHASE',a.purchase_id::text,'',a.id::text,a.command,a.user_id::text,a.accepted_at,'','',NULL::bigint,NULL::bigint FROM purchase_audit_events a WHERE a.business_id=$1 AND coalesce(a.references_json->>'commercial_version_id','')=''`,
	"sales":                `SELECT sale_id::text AS id,'SALE' AS kind,source_id::text AS source_id,review_id::text AS version_id,operation_id::text AS operation_id,'FINAL' AS event_kind,actor_id::text AS actor_id,accepted_at AS posted_at,'' AS commodity_id,'' AS grade_id,grand_total_rupiah AS rupiah,NULL::bigint AS grams FROM sales_finals WHERE business_id=$1`,
	"supplier_finance":     `SELECT supplier_id::text AS id,'SUPPLIER_LEDGER' AS kind,source_id::text AS source_id,'' AS version_id,operation_id::text AS operation_id,kind AS event_kind,actor_id::text AS actor_id,accepted_at AS posted_at,'' AS commodity_id,'' AS grade_id,amount_rupiah AS rupiah,NULL::bigint AS grams FROM supplier_finance_operations WHERE business_id=$1`,
	"customer_receivables": `SELECT customer_id::text AS id,'CUSTOMER_RECEIVABLE_ENTRIES' AS kind,source_id::text AS source_id,'' AS version_id,operation_id::text AS operation_id,'PAYMENT' AS event_kind,actor_id::text AS actor_id,accepted_at AS posted_at,'' AS commodity_id,'' AS grade_id,amount_rupiah AS rupiah,NULL::bigint AS grams FROM customer_payment_operations WHERE business_id=$1`,
	"inventory":            `SELECT m.commodity_id::text AS id,'INVENTORY_MOVEMENTS' AS kind,s.source_id::text AS source_id,coalesce(s.purchase_version_id::text,'') AS version_id,coalesce(op.operation_id::text,f.operation_id::text,'') AS operation_id,s.kind AS event_kind,s.actor_id::text AS actor_id,s.posted_at AS posted_at,m.commodity_id::text AS commodity_id,m.grade_id::text AS grade_id,NULL::bigint AS rupiah,m.quantity_grams AS grams FROM inventory_movements m JOIN inventory_sources s ON (s.business_id,s.source_id)=(m.business_id,m.source_id) LEFT JOIN inventory_operations op ON (op.business_id,op.source_id)=(s.business_id,s.source_id) LEFT JOIN sales_finals f ON (f.business_id,f.source_id)=(s.business_id,s.source_id) AND s.kind='SALE_OUT' WHERE m.business_id=$1`,
}

func dailyEvents(ctx context.Context, tx pgx.Tx, b, key string, start, end time.Time) (DailyData, error) {
	out := DailyData{Events: []DailyEvent{}}
	rows, e := tx.Query(ctx, `SELECT * FROM (`+dailySQL[key]+`) events WHERE posted_at >= $2 AND posted_at < $3 ORDER BY posted_at,event_kind,id,source_id,operation_id,commodity_id,grade_id LIMIT 10001`, b, start, end)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		v := DailyEvent{Reference: Reference{BusinessID: b}}
		if e = rows.Scan(&v.ID, &v.Kind, &v.SourceID, &v.VersionID, &v.OperationID, &v.EventKind, &v.ActorID, &v.PostedAt, &v.CommodityID, &v.GradeID, &v.Rupiah, &v.Grams); e != nil {
			return out, e
		}
		out.Events = append(out.Events, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Events) > maxRows {
		return out, ErrLimit
	}
	out.Totals, e = summarize(out.Events)
	return out, e
}
