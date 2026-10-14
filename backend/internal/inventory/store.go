package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

type OpeningInput struct {
	CommodityID string `json:"commodity_id"`
	GradeID     string `json:"grade_id"`
	Grams       int64  `json:"grams"`
	Reason      string `json:"reason"`
}
type Plan struct{ Canonical, Digest string }
type Approval struct {
	BusinessID, CutoverID, OwnerID, Operator, Reference, Reason string
	Plan                                                        Plan
}

// DryRun writes nothing. OPENING is the only enabled policy: all historical
// purchases are excluded. Backfill needs a separately reviewed physical-stock policy.
func DryRun(ctx context.Context, pool *pgxpool.Pool, business string, openings []OpeningInput) (Plan, error) {
	tx, e := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return Plan{}, e
	}
	defer tx.Rollback(ctx)
	var available bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1) AND NOT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1)`, business).Scan(&available)
	if e != nil {
		return Plan{}, e
	}
	if !available {
		return Plan{}, ErrCutover
	}
	normalized := append([]OpeningInput{}, openings...)
	seen := map[Dimension]bool{}
	for i := range normalized {
		o := &normalized[i]
		if o.Grams < 0 || strings.TrimSpace(o.Reason) == "" {
			return Plan{}, ErrQuantity
		}
		e = tx.QueryRow(ctx, `SELECT parent_id::text,id::text FROM weighing_catalog WHERE business_id=$1 AND id=$2 AND parent_id=$3 AND kind='GRADE'`, business, o.GradeID, o.CommodityID).Scan(&o.CommodityID, &o.GradeID)
		if e != nil {
			return Plan{}, e
		}
		d := Dimension{o.CommodityID, o.GradeID}
		if seen[d] {
			return Plan{}, ErrQuantity
		}
		seen[d] = true
	}
	raw, e := json.Marshal(normalized)
	if e != nil {
		return Plan{}, e
	}
	var p Plan
	if e = tx.QueryRow(ctx, `SELECT inventory_plan($1,$2::jsonb)::text`, business, string(raw)).Scan(&p.Canonical); e != nil {
		return p, e
	}
	sum := sha256.Sum256([]byte(p.Canonical))
	p.Digest = hex.EncodeToString(sum[:])
	return p, tx.Commit(ctx)
}

// Activate is an internal foundation primitive, not a capability or public route.
// Only disposable tests call it in M1. SQL locks and rechecks the reviewed manifest.
func Activate(ctx context.Context, pool *pgxpool.Pool, a Approval) error {
	tx, e := pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `INSERT INTO inventory_cutovers(business_id,id,policy,approved_by,operator_reference,approval_reference,reason,plan,approved_digest) VALUES($1,$2,'OPENING',$3,$4,$5,$6,$7::jsonb,$8)`, a.BusinessID, a.CutoverID, a.OwnerID, a.Operator, a.Reference, a.Reason, a.Plan.Canonical, a.Plan.Digest)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// PostPurchase uses the immutable commercial version ID as stable source identity.
// The caller's transaction includes all movements or none; retries never repost.
func PostPurchase(ctx context.Context, tx pgx.Tx, business, version string) (string, error) {
	var outcome string
	e := tx.QueryRow(ctx, `SELECT inventory_post_purchase($1,$2)`, business, version).Scan(&outcome)
	return outcome, e
}
func ReadStock(ctx context.Context, pool *pgxpool.Pool, business string) (map[Dimension]int64, error) {
	// One statement prevents mixing activation state and balance observations.
	rows, e := pool.Query(ctx, `SELECT c.business_id::text,m.commodity_id::text,m.grade_id::text,coalesce(sum(m.quantity_grams),0)::bigint
 FROM inventory_cutovers c LEFT JOIN inventory_movements m ON m.business_id=c.business_id
 WHERE c.business_id=$1 GROUP BY c.business_id,m.commodity_id,m.grade_id`, business)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[Dimension]int64{}
	active := false
	for rows.Next() {
		var b string
		var c, g *string
		var n int64
		if e = rows.Scan(&b, &c, &g, &n); e != nil {
			return nil, e
		}
		active = true
		if c != nil && g != nil {
			out[Dimension{*c, *g}] = n
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if !active {
		return nil, ErrInactive
	}
	return out, nil
}
