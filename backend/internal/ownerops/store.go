package ownerops

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TrustedActorID must come from a trusted server caller, never a device role/ID
// claim. Each bearer must independently belong to that same actor and tenant.
// No overview grant exists. The HTTP adapter resolves identity before Read.
type Request struct {
	BusinessID, TrustedActorID                              string
	PurchaseToken, FinanceToken, InventoryToken, SalesToken string
	Filter                                                  Filter
	// Optional for trusted internal M1 callers; mandatory for the HTTP adapter.
	// Recheck the primary grant even when it is write-only and exposes no section.
	PrimaryToken, PrimaryModule string
}
type Store struct{ Pool *pgxpool.Pool }

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const maxRows = 10000

// Read performs SELECTs only. PostgreSQL READ WRITE is needed for authorization
// row locks, not data writes. Lock order matches existing APIs: business,
// membership, then device/grant. The business lock serializes cross-module grants
// and postings; repeatable read also fences Phase 1A writes outside that lock.
// No result leaves this function before commit and the final expiry check.
func (s Store) Read(ctx context.Context, r Request) (Overview, error) {
	return s.read(ctx, r, nil)
}

func (s Store) read(ctx context.Context, r Request, daily *DailyReport) (Overview, error) {
	failed := unknown(r.BusinessID)
	if !uuid.MatchString(r.BusinessID) || !uuid.MatchString(r.TrustedActorID) {
		return failed, ErrInvalid
	}
	if e := validateFilter(r.Filter); e != nil {
		return failed, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return failed, e
	}
	defer tx.Rollback(ctx)
	out := unknown(r.BusinessID)
	var exists string
	if e = tx.QueryRow(ctx, `SELECT id::text,statement_timestamp(),pg_current_snapshot()::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&exists, &out.ObservedAt, &out.Snapshot); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			e = ErrForbidden
		}
		return failed, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, r.BusinessID, r.TrustedActorID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && role != "OWNER" && role != "ADMIN" {
		return failed, ErrForbidden
	}
	if e != nil {
		return failed, e
	}
	var deadlines []time.Time
	allow := func(table, token, scope string) (bool, error) {
		ok, expiry, err := authorize(ctx, tx, r, role, table, token, scope)
		if ok {
			deadlines = append(deadlines, expiry)
		}
		return ok, err
	}
	if r.PrimaryToken != "" || r.PrimaryModule != "" {
		table, ok := grantTables[r.PrimaryModule]
		if !ok || r.PrimaryToken == "" {
			return failed, ErrForbidden
		}
		valid, err := allow(table, r.PrimaryToken, "")
		if err != nil {
			return failed, err
		}
		if !valid {
			return failed, ErrForbidden
		}
	}
	p, e := allow("purchase_device_grants", r.PurchaseToken, "")
	if e != nil {
		return failed, e
	}
	f, e := allow("supplier_finance_device_grants", r.FinanceToken, "finance.read")
	if e != nil {
		return failed, e
	}
	i, e := allow("inventory_device_grants", r.InventoryToken, "inventory.read")
	if e != nil {
		return failed, e
	}
	sa, e := allow("sales_device_grants", r.SalesToken, "sales.read")
	if e != nil {
		return failed, e
	}
	cr, e := allow("sales_device_grants", r.SalesToken, "receivable.read")
	if e != nil {
		return failed, e
	}
	if daily == nil {
		if out.Weighing, e = section(ctx, tx, r.BusinessID, out.ObservedAt, p, "", weighing); e != nil {
			return failed, projectionError(e)
		}
		if out.Purchases, e = section(ctx, tx, r.BusinessID, out.ObservedAt, p, "", purchases); e != nil {
			return failed, projectionError(e)
		}
		if out.Sales, e = section(ctx, tx, r.BusinessID, out.ObservedAt, sa, "", sales); e != nil {
			return failed, projectionError(e)
		}
		if out.SupplierFinance, e = section(ctx, tx, r.BusinessID, out.ObservedAt, f, `SELECT EXISTS(SELECT 1 FROM supplier_financial_cutovers WHERE business_id=$1 AND state='ACTIVE')`, supplierPositions); e != nil {
			return failed, projectionError(e)
		}
		if out.Inventory, e = section(ctx, tx, r.BusinessID, out.ObservedAt, i, `SELECT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=$1)`, stocks); e != nil {
			return failed, projectionError(e)
		}
		if out.CustomerReceivables, e = section(ctx, tx, r.BusinessID, out.ObservedAt, cr, `SELECT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=$1)`, receivables); e != nil {
			return failed, projectionError(e)
		}
	} else {
		if e = daily.project(ctx, tx, r.BusinessID, out, p, f, i, sa, cr); e != nil {
			return failed, projectionError(e)
		}
		// Attention is current-at-observation, independent of the selected day.
		if out.Purchases, e = section(ctx, tx, r.BusinessID, out.ObservedAt, p, "", purchases); e != nil {
			return failed, e
		}
		if out.Sales, e = section(ctx, tx, r.BusinessID, out.ObservedAt, sa, "", sales); e != nil {
			return failed, e
		}
	}
	var records []Activity
	for _, s := range []Section[[]Activity]{out.Purchases, out.Sales} {
		if s.Data != nil {
			records = append(records, (*s.Data)...)
		}
	}
	out.NeedsAttention, e = AttentionFor(records, r.Filter)
	if e != nil {
		return failed, e
	}
	if daily != nil {
		daily.NeedsAttention = out.NeedsAttention
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return failed, e
	}
	for _, deadline := range deadlines {
		if !now.Before(deadline) {
			return failed, ErrForbidden
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return failed, e
	}
	return out, nil
}

// table is a private constant selected above, never input. These SELECTs reproduce
// the source APIs' device, membership, role, revocation, capability and expiry checks.
func authorize(ctx context.Context, tx pgx.Tx, r Request, role, table, token, scope string) (bool, time.Time, error) {
	var expiry time.Time
	if token == "" {
		return false, expiry, nil
	}
	hash := sha256.Sum256([]byte(token))
	var device string
	e := tx.QueryRow(ctx, `SELECT id::text FROM weighing_devices WHERE business_id=$1 AND user_id=$2 AND token_hash=$3 AND NOT revoked FOR SHARE`, r.BusinessID, r.TrustedActorID, hash[:]).Scan(&device)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, expiry, nil
	}
	if e != nil {
		return false, expiry, e
	}
	capsSQL := "capabilities"
	if table == "purchase_device_grants" {
		capsSQL = "ARRAY[]::text[]"
	}
	var caps []string
	var allowed bool
	e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT %s,expires_at,revoked_at IS NULL AND issued_role=$4 AND expires_at>clock_timestamp() FROM %s WHERE business_id=$1 AND device_id=$2 AND user_id=$3 FOR SHARE`, capsSQL, table), r.BusinessID, device, r.TrustedActorID, role).Scan(&caps, &expiry, &allowed)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, expiry, nil
	}
	if e != nil {
		return false, expiry, e
	}
	return allowed && (scope == "" || slices.Contains(caps, scope)), expiry, nil
}

func section[T any](ctx context.Context, tx pgx.Tx, b string, at time.Time, allowed bool, activeSQL string, read func(context.Context, pgx.Tx, string) (T, error)) (Section[T], error) {
	if !allowed {
		return Section[T]{Status: AccessRequired}, nil
	}
	if activeSQL != "" {
		var active bool
		if e := tx.QueryRow(ctx, activeSQL, b).Scan(&active); e != nil {
			return Section[T]{Status: Unknown}, e
		}
		if !active {
			return Section[T]{Status: Inactive, ObservedAt: &at}, nil
		}
	}
	data, e := read(ctx, tx, b)
	if e != nil {
		return Section[T]{Status: Unknown}, e
	}
	return Section[T]{Status: Available, ObservedAt: &at, Data: &data}, nil
}
func projectionError(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) && p.Code == "22003" {
		return ErrOverflow
	}
	return e
}

// SQL aggregates use numeric intermediates and checked bigint conversion. Results
// remain per party / commodity-grade; no supplier/customer netting or cash estimate.
func supplierPositions(ctx context.Context, tx pgx.Tx, b string) ([]SupplierPosition, error) {
	rows, e := tx.Query(ctx, `SELECT supplier_id::text,coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)::bigint,coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0)::bigint,(coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)-coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0))::bigint FROM supplier_ledger_entries WHERE business_id=$1 GROUP BY supplier_id ORDER BY supplier_id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []SupplierPosition{}
	for rows.Next() {
		v := SupplierPosition{Reference: Reference{BusinessID: b, Kind: "SUPPLIER_LEDGER"}}
		if e = rows.Scan(&v.ID, &v.PayableRupiah, &v.AdvanceRupiah, &v.NetRupiah); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}
func stocks(ctx context.Context, tx pgx.Tx, b string) ([]Stock, error) {
	rows, e := tx.Query(ctx, `SELECT commodity_id::text,grade_id::text,sum(quantity_grams)::bigint FROM inventory_movements WHERE business_id=$1 GROUP BY commodity_id,grade_id ORDER BY commodity_id,grade_id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Stock{}
	for rows.Next() {
		v := Stock{Reference: Reference{BusinessID: b, Kind: "INVENTORY_MOVEMENTS"}}
		if e = rows.Scan(&v.ID, &v.GradeID, &v.Grams); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}
func receivables(ctx context.Context, tx pgx.Tx, b string) ([]Receivable, error) {
	rows, e := tx.Query(ctx, `SELECT customer_id::text,sum(amount_rupiah)::bigint FROM customer_receivable_entries WHERE business_id=$1 GROUP BY customer_id ORDER BY customer_id LIMIT 10001`, b)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Receivable{}
	for rows.Next() {
		v := Receivable{Reference: Reference{BusinessID: b, Kind: "CUSTOMER_RECEIVABLE_ENTRIES"}}
		if e = rows.Scan(&v.ID, &v.Rupiah); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if len(out) > maxRows {
		return nil, ErrLimit
	}
	return out, rows.Err()
}
