package supplierledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Policy string

const (
	Backfill      Policy = "BACKFILL"
	OpeningPolicy Policy = "OPENING"
)

type OpeningInput struct {
	SupplierID       string
	Payable, Advance int64
	Reason           string
}
type HistoricalVersion struct {
	ID, PurchaseID, SupplierID, Kind, ReviewHash string
	Amount                                       int64
}
type SupplierReconciliation struct {
	SupplierID              string
	HistoricalPurchaseValue int64
	Proposed                Position
}
type Report struct {
	BusinessID        string
	Policy            Policy
	Versions          []HistoricalVersion
	Openings          []OpeningInput
	Suppliers         []SupplierReconciliation
	Canonical, Digest string
}

// DryRun is read-only and returns a repeatable snapshot for explicit review.
// It does not persist a plan, seed opening positions, or enable any posting.
func DryRun(ctx context.Context, pool *pgxpool.Pool, business string, policy Policy, openings []OpeningInput) (Report, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Report{}, err
	}
	defer tx.Rollback(ctx)
	r, err := reconcile(ctx, tx, business, policy, openings)
	if err != nil {
		return r, err
	}
	return r, tx.Commit(ctx)
}

func reconcile(ctx context.Context, tx pgx.Tx, business string, policy Policy, openings []OpeningInput) (Report, error) {
	r := Report{Policy: policy, Openings: append([]OpeningInput{}, openings...)}
	if policy != Backfill && policy != OpeningPolicy || policy == Backfill && len(openings) != 0 {
		return r, ErrCutover
	}
	if err := tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1`, business).Scan(&r.BusinessID); err != nil {
		return r, err
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM supplier_financial_cutovers WHERE business_id=$1)`, business).Scan(&active); err != nil {
		return r, err
	}
	if active {
		return r, ErrCutover
	}
	rows, err := tx.Query(ctx, `SELECT v.id::text,v.purchase_id::text,p.supplier_id::text,v.kind,v.review_hash,
 CASE WHEN v.kind='BASE_FINAL' THEN v.grand_total_rupiah ELSE v.delta_rupiah END
 FROM purchase_versions v JOIN purchases p ON (p.business_id,p.id)=(v.business_id,v.purchase_id)
 WHERE v.business_id=$1 ORDER BY v.purchase_id,v.reviewed_revision`, business)
	if err != nil {
		return r, err
	}
	history := map[string][]Effect{}
	for rows.Next() {
		var v HistoricalVersion
		if err = rows.Scan(&v.ID, &v.PurchaseID, &v.SupplierID, &v.Kind, &v.ReviewHash, &v.Amount); err != nil {
			rows.Close()
			return r, err
		}
		r.Versions = append(r.Versions, v)
		kind := PurchaseAdjustment
		if v.Kind == "BASE_FINAL" {
			kind = PurchaseBase
		}
		history[v.SupplierID] = append(history[v.SupplierID], Effect{kind, v.Amount, 0})
		// Match ordered backfill's checked intermediate supplier balances.
		if policy == Backfill {
			if _, err = Balance(history[v.SupplierID]); err != nil {
				rows.Close()
				return r, err
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return r, err
	}
	proposed := map[string]Position{}
	for i := range r.Openings {
		o := &r.Openings[i]
		if strings.TrimSpace(o.Reason) == "" || len([]rune(o.Reason)) > 500 {
			return r, ErrCutover
		}
		var supplier string
		if err = tx.QueryRow(ctx, `SELECT id::text FROM weighing_catalog WHERE business_id=$1 AND id=$2 AND kind='SUPPLIER'`, business, o.SupplierID).Scan(&supplier); err != nil {
			return r, err
		}
		o.SupplierID = supplier
		if _, exists := proposed[supplier]; exists {
			return r, ErrCutover
		}
		e, err := Opening(o.Payable, o.Advance)
		if err != nil {
			return r, err
		}
		position, err := Balance([]Effect{e})
		if err != nil {
			return r, err
		}
		proposed[supplier] = position
	}
	for supplier, effects := range history {
		position, err := Balance(effects)
		if err != nil {
			return r, err
		}
		if policy == Backfill {
			proposed[supplier] = position
		} else if _, exists := proposed[supplier]; !exists {
			return r, ErrCutover
		}
	}
	for supplier, p := range proposed {
		h, err := Balance(history[supplier])
		if err != nil {
			return r, err
		}
		r.Suppliers = append(r.Suppliers, SupplierReconciliation{supplier, h.Payable, p})
	}
	sort.Slice(r.Suppliers, func(i, j int) bool { return r.Suppliers[i].SupplierID < r.Suppliers[j].SupplierID })
	sort.Slice(r.Openings, func(i, j int) bool { return r.Openings[i].SupplierID < r.Openings[j].SupplierID })
	// Keep Versions in posting order; hash a separate sorted copy.
	canonicalVersions := append([]HistoricalVersion{}, r.Versions...)
	sort.Slice(canonicalVersions, func(i, j int) bool { return canonicalVersions[i].ID < canonicalVersions[j].ID })
	var canonical strings.Builder
	fmt.Fprintf(&canonical, "supplier-cutover-v1\n%s\n%s\n", r.BusinessID, r.Policy)
	for _, v := range canonicalVersions {
		fmt.Fprintf(&canonical, "V|%s|%s|%s|%s|%s|%d\n", v.ID, v.PurchaseID, v.SupplierID, v.Kind, v.ReviewHash, v.Amount)
	}
	for _, o := range r.Openings {
		fmt.Fprintf(&canonical, "O|%s|%d|%d|%s\n", o.SupplierID, o.Payable, o.Advance, hex.EncodeToString([]byte(o.Reason)))
	}
	r.Canonical = canonical.String()
	hash := sha256.Sum256([]byte(r.Canonical))
	r.Digest = hex.EncodeToString(hash[:])
	return r, nil
}

type Approval struct {
	BusinessID, CutoverID, Digest, OwnerID, Operator, Reference, Reason string
	Policy                                                              Policy
	Openings                                                            []OpeningInput
}

// Activate is an INTERNAL supervised boundary, deliberately not wired to an
// executable, HTTP route, startup, migration or device capability. M1 exercises
// it only in disposable tests. A future operator tool needs separate approval.
func Activate(ctx context.Context, pool *pgxpool.Pool, approval Approval) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var b string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, approval.BusinessID).Scan(&b); err != nil {
		return err
	}
	r, err := reconcile(ctx, tx, b, approval.Policy, approval.Openings)
	if err != nil {
		return err
	}
	if approval.Digest != r.Digest {
		return ErrCutover
	}
	_, err = tx.Exec(ctx, `INSERT INTO supplier_financial_cutovers(business_id,id,state,policy,approved_digest,approved_by,operator_reference,approval_reference,reason)
 VALUES($1,$2,'PREPARED',$3,$4,$5,$6,$7,$8)`, b, approval.CutoverID, string(approval.Policy), r.Digest, approval.OwnerID, approval.Operator, approval.Reference, approval.Reason)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO supplier_financial_history(business_id,version_id,cutover_id) SELECT business_id,id,$2 FROM purchase_versions WHERE business_id=$1`, b, approval.CutoverID)
	if err != nil {
		return err
	}
	for _, o := range r.Openings {
		_, err = tx.Exec(ctx, `INSERT INTO supplier_opening_positions(business_id,supplier_id,cutover_id,payable_rupiah,advance_rupiah,reason) VALUES($1,$2,$3,$4,$5,$6)`, b, o.SupplierID, approval.CutoverID, o.Payable, o.Advance, o.Reason)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE supplier_financial_cutovers SET state='ACTIVE' WHERE business_id=$1`, b)
	if err != nil {
		return err
	}
	if approval.Policy == Backfill {
		for _, v := range r.Versions {
			if _, err = PostPurchase(ctx, tx, b, v.ID); err != nil {
				return err
			}
		}
	} else {
		for _, o := range r.Openings {
			_, err = tx.Exec(ctx, `INSERT INTO supplier_financial_effects(business_id,kind,source_id,operation_id,supplier_id,payable_delta,advance_delta,actor_id,reason)
 VALUES($1,'OPENING',$2,$2,$2,$3,$4,$5,$6)`, b, o.SupplierID, o.Payable, o.Advance, approval.OwnerID, o.Reason)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// PostPurchase never accepts an amount from callers. PostgreSQL derives it from
// the immutable version. The deferred purchase trigger calls the same function.
func PostPurchase(ctx context.Context, tx pgx.Tx, business, version string) (string, error) {
	var outcome string
	err := tx.QueryRow(ctx, `SELECT supplier_post_purchase($1,$2)`, business, version).Scan(&outcome)
	return outcome, err
}

// ReadPosition is scoped repository access, not an authorization endpoint.
func ReadPosition(ctx context.Context, pool *pgxpool.Pool, business, supplier string) (Position, error) {
	var p Position
	err := pool.QueryRow(ctx, `SELECT coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)::bigint,
 coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0)::bigint,
 (coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)-coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0))::bigint
 FROM supplier_ledger_entries WHERE business_id=$1 AND supplier_id=$2`, business, supplier).Scan(&p.Payable, &p.AvailableAdvance, &p.Net)
	return p, err
}
