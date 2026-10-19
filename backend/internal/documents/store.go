package documents

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Request is for trusted server callers, not an HTTP body. The token must
// independently authorize this kind and match TrustedActorID and BusinessID.
// SourceID is purchase/sale ID or payment source ID; PurchaseFinal also requires
// an explicit commercial VersionID. No "latest" or writer-receipt fallback.
type Request struct {
	BusinessID, TrustedActorID string
	Kind                       Kind
	SourceID, VersionID        string
	Token                      string
}
type Store struct{ Pool *pgxpool.Pool }

func (r Request) validate() error {
	if !validID(r.BusinessID) || !validID(r.TrustedActorID) || !validID(r.SourceID) {
		return ErrInvalid
	}
	switch r.Kind {
	case PurchaseFinal:
		if !validID(r.VersionID) {
			return ErrInvalid
		}
	case SaleFinal, SupplierPayment, CustomerPayment:
		if r.VersionID != "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	if r.Token == "" || len(r.Token) > 4096 {
		return ErrForbidden
	}
	return nil
}

// Read performs SELECTs only. Lock order matches source APIs: business,
// membership, device, grant. No bytes leave before final expiry check/commit.
// A later renderer/delivery failure cannot roll back the source transaction.
func (s Store) Read(ctx context.Context, r Request) (Document, error) {
	if e := r.validate(); e != nil {
		return Document{}, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return Document{}, e
	}
	defer tx.Rollback(ctx)
	expiry, e := authorize(ctx, tx, r)
	if e != nil {
		return Document{}, e
	}
	c := Content{BusinessID: r.BusinessID, Kind: r.Kind, Source: Source{ID: r.SourceID}, TimeBasis: "SERVER_ACCEPTED"}
	switch r.Kind {
	case PurchaseFinal:
		e = readPurchase(ctx, tx, r, &c)
	case SaleFinal:
		e = readSale(ctx, tx, r, &c)
	default:
		e = readPayment(ctx, tx, r, &c)
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if e != nil {
		return Document{}, e
	}
	d, e := seal(c)
	if e != nil {
		return Document{}, e
	}
	var valid bool
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()<$1`, expiry).Scan(&valid); e != nil {
		return Document{}, e
	}
	if !valid {
		return Document{}, ErrForbidden
	}
	if e = tx.Commit(ctx); e != nil {
		return Document{}, e
	}
	return d, nil
}

// Static per-source mappings: possession of a different module/write token
// never confers financial document access. Original-writer policy is deferred.
func authorize(ctx context.Context, tx pgx.Tx, r Request) (time.Time, error) {
	var expiry time.Time
	var b, role, device string
	e := tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return expiry, ErrForbidden
	}
	if e != nil {
		return expiry, e
	}
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, r.BusinessID, r.TrustedActorID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && role != "OWNER" && role != "ADMIN" {
		return expiry, ErrForbidden
	}
	if e != nil {
		return expiry, e
	}
	h := sha256.Sum256([]byte(r.Token))
	e = tx.QueryRow(ctx, `SELECT id::text FROM weighing_devices WHERE business_id=$1 AND user_id=$2 AND token_hash=$3 AND NOT revoked FOR SHARE`, r.BusinessID, r.TrustedActorID, h[:]).Scan(&device)
	if errors.Is(e, pgx.ErrNoRows) {
		return expiry, ErrForbidden
	}
	if e != nil {
		return expiry, e
	}
	table, scope, caps := "purchase_device_grants", "", "ARRAY[]::text[]"
	switch r.Kind {
	case SaleFinal:
		table, scope, caps = "sales_device_grants", "sales.read", "capabilities"
	case SupplierPayment:
		table, scope, caps = "supplier_finance_device_grants", "finance.read", "capabilities"
	case CustomerPayment:
		table, scope, caps = "sales_device_grants", "receivable.read", "capabilities"
	}
	var allowed bool
	var capabilities []string
	e = tx.QueryRow(ctx, fmt.Sprintf(`SELECT %s,expires_at,revoked_at IS NULL AND issued_role=$4 AND expires_at>clock_timestamp() FROM %s WHERE business_id=$1 AND device_id=$2 AND user_id=$3 FOR SHARE`, caps, table), r.BusinessID, device, r.TrustedActorID, role).Scan(&capabilities, &expiry, &allowed)
	if errors.Is(e, pgx.ErrNoRows) {
		return expiry, ErrForbidden
	}
	if e != nil {
		return expiry, e
	}
	if !allowed || scope != "" && !slices.Contains(capabilities, scope) {
		return expiry, ErrForbidden
	}
	return expiry, nil
}
