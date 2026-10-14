package inventoryapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

func validateFilters(ctx context.Context, tx pgx.Tx, b string, q query) error {
	var found bool
	if q.Commodity != "" {
		if e := tx.QueryRow(ctx, `SELECT true FROM weighing_catalog WHERE business_id=$1 AND id=$2 AND kind='COMMODITY'`, b, q.Commodity).Scan(&found); e != nil {
			return e
		}
	}
	if q.Grade != "" {
		if e := tx.QueryRow(ctx, `SELECT true FROM weighing_catalog WHERE business_id=$1 AND id=$2 AND kind='GRADE' AND ($3::uuid IS NULL OR parent_id=$3::uuid)`, b, q.Grade, optional(q.Commodity)).Scan(&found); e != nil {
			return e
		}
	}
	if q.After != nil {
		c := q.After
		if c.Business != b {
			return fault("INVALID_REQUEST")
		}
		// Cursor is a position, not authority. Verify its full scoped anchor and filters.
		e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements m JOIN inventory_sources s USING(business_id,source_id)
   WHERE m.business_id=$1 AND (s.posted_at,m.source_id,m.commodity_id,m.grade_id)=($2,$3::uuid,$4::uuid,$5::uuid)
   AND ($6::uuid IS NULL OR m.commodity_id=$6::uuid) AND ($7::uuid IS NULL OR m.grade_id=$7::uuid))`, b, c.At, c.Source, c.Commodity, c.Grade, optional(q.Commodity), optional(q.Grade)).Scan(&found)
		if e != nil {
			return e
		}
		if !found {
			return fault("INVALID_REQUEST")
		}
	}
	return nil
}
func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func stocks(ctx context.Context, tx pgx.Tx, b string, q query, at time.Time) (Stocks, error) {
	out := Stocks{BusinessID: b, ObservedAt: at, Items: []Stock{}}
	rows, e := tx.Query(ctx, `SELECT commodity_id::text,grade_id::text,sum(quantity_grams)::bigint
 FROM inventory_movements WHERE business_id=$1 AND ($2::uuid IS NULL OR commodity_id=$2::uuid) AND ($3::uuid IS NULL OR grade_id=$3::uuid)
 GROUP BY commodity_id,grade_id ORDER BY commodity_id,grade_id`, b, optional(q.Commodity), optional(q.Grade))
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var s Stock
		if e = rows.Scan(&s.CommodityID, &s.GradeID, &s.Grams); e != nil {
			return out, e
		}
		out.Items = append(out.Items, s)
	}
	return out, rows.Err()
}
func movements(ctx context.Context, tx pgx.Tx, b string, q query, at time.Time) (Movements, error) {
	out := Movements{BusinessID: b, ObservedAt: at, Items: []Movement{}}
	start := cursor{At: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), Source: "00000000-0000-0000-0000-000000000000", Commodity: "00000000-0000-0000-0000-000000000000", Grade: "00000000-0000-0000-0000-000000000000"}
	if q.After != nil {
		start = *q.After
	}
	rows, e := tx.Query(ctx, `SELECT m.commodity_id::text,m.grade_id::text,m.quantity_grams,s.source_id::text,s.kind,s.purchase_version_id::text,s.actor_id::text,s.reason,s.posted_at
 FROM inventory_movements m JOIN inventory_sources s USING(business_id,source_id)
 WHERE m.business_id=$1 AND ($2::uuid IS NULL OR m.commodity_id=$2::uuid) AND ($3::uuid IS NULL OR m.grade_id=$3::uuid)
 AND (s.posted_at,m.source_id,m.commodity_id,m.grade_id)>($4,$5::uuid,$6::uuid,$7::uuid)
 ORDER BY s.posted_at,m.source_id,m.commodity_id,m.grade_id LIMIT $8`, b, optional(q.Commodity), optional(q.Grade), start.At, start.Source, start.Commodity, start.Grade, q.Limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var m Movement
		if e = rows.Scan(&m.CommodityID, &m.GradeID, &m.Grams, &m.SourceID, &m.Kind, &m.PurchaseVersionID, &m.ActorID, &m.Reason, &m.PostedAt); e != nil {
			return out, e
		}
		if len(out.Items) == q.Limit {
			last := out.Items[len(out.Items)-1]
			raw, _ := json.Marshal(cursor{b, q.Commodity, q.Grade, last.PostedAt, last.SourceID, last.CommodityID, last.GradeID})
			out.Next = base64.RawURLEncoding.EncodeToString(raw)
			break
		}
		out.Items = append(out.Items, m)
	}
	return out, rows.Err()
}

// Read holds the existing business -> membership -> device -> grant lock order.
// One stock response is an aggregate snapshot; no network output precedes commit.
func (s Service) Read(ctx context.Context, token, resource, rawQuery string) (any, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	required := Read
	if resource == "capabilities" {
		required = ""
	}
	a, e := authorize(ctx, tx, token, required)
	if e != nil {
		return nil, e
	}
	var active bool
	var observed time.Time
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1),clock_timestamp()`, a.BusinessID).Scan(&active, &observed); e != nil {
		return nil, e
	}
	var result any
	if resource == "capabilities" {
		if rawQuery != "" {
			return nil, fault("INVALID_REQUEST")
		}
		state := "DISABLED"
		if active {
			state = "ACTIVE"
		}
		result = map[string]any{"access": a, "cutover_state": state, "policy_version": "inventory-read-pilot-v1"}
	} else {
		if !active {
			return nil, fault("INVENTORY_INACTIVE")
		}
		q, err := parseQuery(rawQuery, resource == "movements")
		if err != nil {
			return nil, err
		}
		if e = validateFilters(ctx, tx, a.BusinessID, q); e != nil {
			return nil, e
		}
		switch resource {
		case "stocks":
			result, e = stocks(ctx, tx, a.BusinessID, q, observed)
		case "movements":
			result, e = movements(ctx, tx, a.BusinessID, q, observed)
		default:
			return nil, fault("NOT_FOUND")
		}
	}
	if e != nil {
		return nil, e
	}
	if e = commitAuthorized(ctx, tx, a); e != nil {
		return nil, e
	}
	return result, nil
}
