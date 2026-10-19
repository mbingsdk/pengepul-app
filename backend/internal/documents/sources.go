package documents

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/sales"
)

func readPurchase(ctx context.Context, tx pgx.Tx, r Request, c *Content) error {
	c.Party.Kind = "SUPPLIER"
	c.Source.VersionID = r.VersionID
	v := Commercial{Items: []Item{}}
	var kind string
	var delta int64
	var at time.Time
	// Never select latest_version_id. A version and its snapshot survive later
	// adjustments/catalog changes. Pre-API versions have no invented operation.
	e := tx.QueryRow(ctx, `SELECT p.supplier_id::text,s.supplier_name,s.session_id::text,v.source_version_id::text,s.source_hash,
 v.review_hash,coalesce(v.prior_version_id::text,''),coalesce(v.adjustment_id::text,''),coalesce(v.adjustment_kind,''),
 v.kind,v.user_id::text,v.device_id::text,v.reason,v.rounding_policy,v.subtotal_rupiah,v.grand_total_rupiah,v.delta_rupiah,
 coalesce(a.id::text,''),coalesce(a.accepted_at,v.created_at)
 FROM purchase_versions v JOIN purchases p ON (p.business_id,p.id)=(v.business_id,v.purchase_id)
 JOIN purchase_source_versions s ON (s.business_id,s.purchase_id,s.id)=(v.business_id,v.purchase_id,v.source_version_id)
 LEFT JOIN LATERAL (SELECT id,accepted_at FROM purchase_audit_events a WHERE a.business_id=v.business_id AND a.purchase_id=v.purchase_id
 AND a.references_json->>'commercial_version_id'=v.id::text AND a.command IN ('purchase.finalize','purchase.adjustment.apply') ORDER BY accepted_at,id LIMIT 1) a ON true
 WHERE v.business_id=$1 AND v.purchase_id=$2 AND v.id=$3 AND p.state='FINALIZED'`, r.BusinessID, r.SourceID, r.VersionID).Scan(
		&c.Party.ID, &c.Party.Name, &c.Source.SessionID, &c.Source.WeighingVersionID, &c.Source.SourceHash, &c.Source.ReviewHash,
		&c.Source.PriorVersionID, &c.Source.AdjustmentID, &c.Source.AdjustmentKind, &kind, &c.ActorID, &c.Source.DeviceID, &c.Reason,
		&v.RoundingPolicy, &v.SubtotalRupiah, &v.GrandTotalRupiah, &delta, &c.Source.OperationID, &at)
	if e != nil {
		return e
	}
	// Totals alone cannot detect a missing zero-priced segment. Verify the
	// existing source/review canonical contracts, including package membership,
	// before exposing even a zero-valued replacement from restored history.
	var sourceHash, reviewHash string
	if e = tx.QueryRow(ctx, `SELECT encode(sha256(convert_to(purchase_source_canonical($1,$2),'UTF8')),'hex'),
 encode(sha256(convert_to(purchase_review_canonical($1,$3),'UTF8')),'hex')`, r.BusinessID, c.Source.WeighingVersionID, r.VersionID).Scan(&sourceHash, &reviewHash); e != nil {
		return e
	}
	if sourceHash != c.Source.SourceHash || reviewHash != c.Source.ReviewHash {
		return ErrIncomplete
	}
	if c.Source.OperationID == "" {
		c.TimeBasis = "SERVER_VERSION_CREATED"
	}
	if c.AcceptedAt, e = timestamp(at); e != nil {
		return e
	}
	if kind == "ADJUSTMENT" {
		var prior int64
		if e = tx.QueryRow(ctx, `SELECT grand_total_rupiah FROM purchase_versions WHERE business_id=$1 AND purchase_id=$2 AND id=$3`, r.BusinessID, r.SourceID, c.Source.PriorVersionID).Scan(&prior); e != nil {
			return e
		}
		d, e := purchase.Delta(prior, v.GrandTotalRupiah)
		if e != nil {
			return e
		}
		if d != delta {
			return ErrIncomplete
		}
		v.DeltaRupiah = &delta
	} else if kind != "BASE_FINAL" || delta != 0 {
		return ErrIncomplete
	}
	rows, e := tx.Query(ctx, `SELECT l.segment_id::text,s.commodity_id::text,s.grade_id::text,l.commodity_name,l.grade_name,l.price_version_id::text,
 l.package_count::bigint,l.net_grams,l.unit_price_rupiah_per_kg,l.remainder::bigint,l.subtotal_rupiah,p.zero_confirmed,p.reason,p.status
 FROM purchase_version_lines l JOIN purchase_price_segments s ON (s.business_id,s.purchase_id,s.id)=(l.business_id,l.purchase_id,l.segment_id)
 JOIN purchase_price_versions p ON (p.business_id,p.purchase_id,p.segment_id,p.id)=(l.business_id,l.purchase_id,l.segment_id,l.price_version_id)
 WHERE l.business_id=$1 AND l.purchase_id=$2 AND l.version_id=$3 ORDER BY l.segment_id`, r.BusinessID, r.SourceID, r.VersionID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var i Item
		var status string
		if e = rows.Scan(&i.SegmentID, &i.CommodityID, &i.GradeID, &i.CommodityName, &i.GradeName, &i.PriceVersionID, &i.PackageCount, &i.Grams, &i.RupiahPerKg, &i.Remainder, &i.SubtotalRupiah, &i.ZeroConfirmed, &i.PriceReason, &status); e != nil {
			return e
		}
		if status != "FINAL" {
			return ErrIncomplete
		}
		v.Items = append(v.Items, i)
	}
	c.Commercial = &v
	return rows.Err()
}

func readSale(ctx context.Context, tx pgx.Tx, r Request, c *Content) error {
	c.Party.Kind = "CUSTOMER"
	v := Commercial{RoundingPolicy: purchase.RoundingPolicy, Items: []Item{}}
	var revision int64
	var at time.Time
	var canonical string
	cust := sales.Customer{BusinessID: r.BusinessID, Active: true}
	e := tx.QueryRow(ctx, `SELECT f.operation_id::text,f.review_id::text,f.review_hash,f.actor_id::text,f.accepted_at,f.reason,
 f.customer_id::text,f.customer_revision,f.draft_revision,f.canonical,f.grand_total_rupiah,c.name,c.phone,c.address,c.notes,c.active
 FROM sales_finals f JOIN sales_customer_versions c ON (c.business_id,c.customer_id,c.revision)=(f.business_id,f.customer_id,f.customer_revision)
 WHERE f.business_id=$1 AND f.sale_id=$2`, r.BusinessID, r.SourceID).Scan(&c.Source.OperationID, &c.Source.VersionID, &c.Source.ReviewHash, &c.ActorID, &at, &c.Reason,
		&cust.ID, &cust.Revision, &revision, &canonical, &v.GrandTotalRupiah, &cust.Name, &cust.Phone, &cust.Address, &cust.Notes, &cust.Active)
	if e != nil {
		return e
	}
	c.Party.ID, c.Party.Revision, c.Party.Name, c.Party.Phone, c.Party.Address = cust.ID, cust.Revision, &cust.Name, cust.Phone, &cust.Address
	if c.AcceptedAt, e = timestamp(at); e != nil {
		return e
	}
	draft := sales.Draft{BusinessID: r.BusinessID, ID: r.SourceID, Revision: revision, CustomerID: cust.ID}
	rows, e := tx.Query(ctx, `SELECT id::text,commodity_id::text,grade_id::text,grams,rupiah_per_kg,zero_confirmed,zero_reason
 FROM sales_draft_segments WHERE business_id=$1 AND sale_id=$2 AND draft_revision=$3 ORDER BY id`, r.BusinessID, r.SourceID, revision)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var s sales.Segment
		if e = rows.Scan(&s.ID, &s.CommodityID, &s.GradeID, &s.Grams, &s.RupiahPerKg, &s.ZeroConfirmed, &s.ZeroReason); e != nil {
			return e
		}
		if s.RupiahPerKg == nil {
			return ErrIncomplete
		}
		a, e := purchase.CalculateLine([]int64{s.Grams}, *s.RupiahPerKg)
		if e != nil {
			return e
		}
		v.Items = append(v.Items, Item{SegmentID: s.ID, CommodityID: s.CommodityID, GradeID: s.GradeID, Grams: s.Grams, RupiahPerKg: *s.RupiahPerKg, Remainder: a.Remainder, SubtotalRupiah: a.Rupiah, ZeroConfirmed: s.ZeroConfirmed, PriceReason: s.ZeroReason})
		draft.Segments = append(draft.Segments, s)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	// Revalidate the immutable final's exact review; never query current customer
	// revision or catalog names to manufacture missing historical labels.
	review, e := sales.NewReview(draft, cust)
	if e != nil {
		return e
	}
	if review.Canonical() != canonical || review.Hash() != c.Source.ReviewHash || review.Total() != v.GrandTotalRupiah {
		return ErrIncomplete
	}
	v.SubtotalRupiah = v.GrandTotalRupiah
	c.Commercial = &v
	return nil
}

func readPayment(ctx context.Context, tx pgx.Tx, r Request, c *Content) error {
	var at, occurred time.Time
	var amount int64
	query := `SELECT operation_id::text,device_id::text,actor_id::text,supplier_id::text,amount_rupiah,reason,occurred_at,accepted_at FROM supplier_finance_operations WHERE business_id=$1 AND source_id=$2 AND kind='PAYMENT'`
	c.Party.Kind = "SUPPLIER"
	if r.Kind == CustomerPayment {
		query = `SELECT operation_id::text,device_id::text,actor_id::text,customer_id::text,amount_rupiah,reason,occurred_at,accepted_at FROM customer_payment_operations WHERE business_id=$1 AND source_id=$2`
		c.Party.Kind = "CUSTOMER"
	}
	if e := tx.QueryRow(ctx, query, r.BusinessID, r.SourceID).Scan(&c.Source.OperationID, &c.Source.DeviceID, &c.ActorID, &c.Party.ID, &amount, &c.Reason, &occurred, &at); e != nil {
		return e
	}
	var e error
	if c.AcceptedAt, e = timestamp(at); e != nil {
		return e
	}
	if c.OccurredAt, e = timestamp(occurred); e != nil {
		return e
	}
	c.PaymentRupiah = &amount
	return nil
}
