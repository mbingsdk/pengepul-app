package ownerops

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func weighing(ctx context.Context, tx pgx.Tx, b string) ([]Activity, error) {
	rows, e := tx.Query(ctx, `SELECT id::text,state,revision,started_at FROM weighing_sessions WHERE business_id=$1 ORDER BY id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		a := Activity{Reference: Reference{BusinessID: b, Kind: "WEIGHING"}}
		if e = rows.Scan(&a.ID, &a.State, &a.Revision, &a.RecordedAt); e != nil {
			return nil, e
		}
		a.SourceID = a.ID
		out = append(out, a)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}

func purchases(ctx context.Context, tx pgx.Tx, b string) ([]Activity, error) {
	// source_changed deliberately matches Purchase API, including finalized bases
	// whose weighing corrections have not yet been explicitly commercially accepted.
	rows, e := tx.Query(ctx, `SELECT p.id::text,p.weighing_session_id::text,p.source_version_id::text,p.state,p.revision,s.source_revision,w.revision,p.created_at,v.grand_total_rupiah,coalesce(v.id::text,'')
 FROM purchases p JOIN purchase_source_versions s ON s.business_id=p.business_id AND s.id=p.source_version_id
 JOIN weighing_sessions w ON w.business_id=p.business_id AND w.id=p.weighing_session_id
 LEFT JOIN purchase_versions v ON v.business_id=p.business_id AND v.id=p.latest_version_id
 WHERE p.business_id=$1 ORDER BY p.id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		a := Activity{Reference: Reference{BusinessID: b, Kind: "PURCHASE"}}
		if e = rows.Scan(&a.ID, &a.SourceID, &a.VersionID, &a.State, &a.Revision, &a.SourceRevision, &a.CurrentSourceRevision, &a.RecordedAt, &a.FinalRupiah, &a.AcceptedVersionID); e != nil {
			return nil, e
		}
		a.SourceChanged = a.SourceRevision != a.CurrentSourceRevision
		out = append(out, a)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}

func sales(ctx context.Context, tx pgx.Tx, b string) ([]Activity, error) {
	// Reviews and draft/customer revisions are immutable. Matching their identity
	// and revision tuple is equivalent to source freshness, without reimplementing
	// sales canonical hashing or attempting to price an incomplete draft.
	rows, e := tx.Query(ctx, `SELECT s.id::text,d.customer_id::text,coalesce(r.id::text,''),coalesce(f.operation_id,d.operation_id)::text,
 CASE WHEN f.sale_id IS NOT NULL THEN 'FINALIZED' WHEN r.id IS NOT NULL AND r.draft_revision=d.revision AND r.customer_id=d.customer_id AND r.customer_revision=c.revision AND c.active THEN 'REVIEW' ELSE 'DRAFT' END,
 d.revision,coalesce(r.customer_revision,0),c.revision,
 f.sale_id IS NULL AND r.id IS NOT NULL AND (r.draft_revision<>d.revision OR r.customer_id<>d.customer_id OR r.customer_revision<>c.revision OR NOT c.active),
 coalesce(f.accepted_at,d.created_at),f.grand_total_rupiah
 FROM sales s
 JOIN LATERAL (SELECT * FROM sales_drafts d WHERE d.business_id=s.business_id AND d.sale_id=s.id ORDER BY revision DESC LIMIT 1) d ON true
 JOIN LATERAL (SELECT * FROM sales_customer_versions c WHERE c.business_id=s.business_id AND c.customer_id=d.customer_id ORDER BY revision DESC LIMIT 1) c ON true
 LEFT JOIN LATERAL (SELECT * FROM sales_reviews r WHERE r.business_id=s.business_id AND r.sale_id=s.id ORDER BY created_at DESC,id DESC LIMIT 1) r ON true
 LEFT JOIN sales_finals f ON f.business_id=s.business_id AND f.sale_id=s.id
 WHERE s.business_id=$1 ORDER BY s.id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		a := Activity{Reference: Reference{BusinessID: b, Kind: "SALE"}}
		if e = rows.Scan(&a.ID, &a.SourceID, &a.VersionID, &a.OperationID, &a.State, &a.Revision, &a.SourceRevision, &a.CurrentSourceRevision, &a.ReviewStale, &a.RecordedAt, &a.FinalRupiah); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}
