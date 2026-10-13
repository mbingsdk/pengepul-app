package supplierfinance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/supplierledger"
)

type Service struct{ Pool *pgxpool.Pool }
type Access struct {
	BusinessID   string    `json:"business_id"`
	UserID       string    `json:"user_id"`
	DeviceID     string    `json:"device_id"`
	Role         string    `json:"role"`
	Capabilities []string  `json:"capabilities"`
	ExpiresAt    time.Time `json:"grant_expires_at"`
}

// Same lock order as purchase: business -> membership -> device -> grant.
// Authorization is repeated for receipts and retries, not just new postings.
func authorize(ctx context.Context, tx pgx.Tx, token, required string) (Access, error) {
	var a Access
	hash := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT business_id::text,user_id::text,id::text FROM weighing_devices WHERE token_hash=$1 AND NOT revoked`, hash[:]).Scan(&a.BusinessID, &a.UserID, &a.DeviceID)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, fault("UNAUTHORIZED")
	}
	if e != nil {
		return a, e
	}
	if _, e = tx.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, a.BusinessID); e != nil {
		return a, e
	}
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, a.BusinessID, a.UserID).Scan(&a.Role)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, fault("FORBIDDEN")
	}
	if e != nil {
		return a, e
	}
	var revoked bool
	e = tx.QueryRow(ctx, `SELECT revoked FROM weighing_devices WHERE business_id=$1 AND id=$2 AND user_id=$3 AND token_hash=$4 FOR SHARE`, a.BusinessID, a.DeviceID, a.UserID, hash[:]).Scan(&revoked)
	if errors.Is(e, pgx.ErrNoRows) || revoked {
		return a, fault("UNAUTHORIZED")
	}
	if e != nil {
		return a, e
	}
	if a.Role != "OWNER" && a.Role != "ADMIN" {
		return a, fault("FORBIDDEN")
	}
	var allowed bool
	e = tx.QueryRow(ctx, `SELECT capabilities,expires_at,revoked_at IS NULL AND expires_at>clock_timestamp() AND issued_role=$4 FROM supplier_finance_device_grants WHERE business_id=$1 AND device_id=$2 AND user_id=$3 FOR SHARE`, a.BusinessID, a.DeviceID, a.UserID, a.Role).Scan(&a.Capabilities, &a.ExpiresAt, &allowed)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, fault("FORBIDDEN")
	}
	if e != nil {
		return a, e
	}
	if !allowed || (required != "" && !slices.Contains(a.Capabilities, required)) {
		return a, fault("FORBIDDEN")
	}
	return a, nil
}
func commitAuthorized(ctx context.Context, tx pgx.Tx, a Access) error {
	var valid bool
	if e := tx.QueryRow(ctx, `SELECT clock_timestamp()<$1`, a.ExpiresAt).Scan(&valid); e != nil {
		return e
	}
	if !valid {
		return fault("FORBIDDEN")
	}
	return tx.Commit(ctx)
}
func active(ctx context.Context, tx pgx.Tx, business string) error {
	var enabled bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM supplier_financial_cutovers WHERE business_id=$1 AND state='ACTIVE')`, business).Scan(&enabled); e != nil {
		return e
	}
	if !enabled {
		return fault("FINANCE_INACTIVE")
	}
	return nil
}
func supplier(ctx context.Context, tx pgx.Tx, b, id string) error {
	var found bool
	return tx.QueryRow(ctx, `SELECT true FROM weighing_catalog WHERE business_id=$1 AND id=$2 AND kind='SUPPLIER'`, b, id).Scan(&found)
}
func position(ctx context.Context, tx pgx.Tx, b, id string) (Position, error) {
	var p Position
	e := tx.QueryRow(ctx, `SELECT coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)::bigint,
 coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0)::bigint,
 (coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0)-coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0))::bigint
 FROM supplier_ledger_entries WHERE business_id=$1 AND supplier_id=$2`, b, id).Scan(&p.Payable, &p.AvailableAdvance, &p.Net)
	return p, e
}
func receipt(ctx context.Context, tx pgx.Tx, a Access, id string) (Receipt, []byte, error) {
	var result Receipt
	var raw, hash []byte
	var device string
	e := tx.QueryRow(ctx, `SELECT device_id::text,request_hash,result FROM supplier_finance_operations WHERE business_id=$1 AND operation_id=$2`, a.BusinessID, id).Scan(&device, &hash, &raw)
	if e != nil {
		return result, nil, e
	}
	if e = json.Unmarshal(raw, &result); e != nil {
		return result, nil, e
	}
	// Original writer can recover using its explicit command scope. Independently
	// provisioned readers can reconcile after expiry/revocation or device loss.
	if !(device == a.DeviceID && slices.Contains(a.Capabilities, capability(result.Operation.Kind))) && !slices.Contains(a.Capabilities, Read) {
		return Receipt{}, nil, fault("FORBIDDEN")
	}
	return result, hash, nil
}

func (s Service) Apply(ctx context.Context, token string, op Operation) (Receipt, error) {
	var out Receipt
	if e := op.validate(); e != nil {
		return out, e
	}
	raw, e := requestBytes(op)
	if e != nil {
		return out, e
	}
	hash := sha256.Sum256(raw)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token, capability(op.Kind))
	if e != nil {
		return out, e
	}
	if op.BusinessID != a.BusinessID || op.DeviceID != a.DeviceID {
		return out, fault("FORBIDDEN")
	}
	previous, priorHash, e := receipt(ctx, tx, a, op.OperationID)
	if e == nil {
		if previous.Operation.DeviceID != a.DeviceID || !bytes.Equal(hash[:], priorHash) {
			return out, fault("OPERATION_REUSED")
		}
		return previous, commitAuthorized(ctx, tx, a)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = active(ctx, tx, a.BusinessID); e != nil {
		return out, e
	}
	if e = supplier(ctx, tx, a.BusinessID, op.SupplierID); e != nil {
		return out, e
	}
	var exists bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM supplier_financial_effects WHERE business_id=$1 AND kind=$2 AND source_id=$3)`, a.BusinessID, op.Kind, op.SourceID).Scan(&exists)
	if e != nil {
		return out, e
	}
	if exists {
		return out, fault("SOURCE_ALREADY_RECORDED")
	}
	p, e := position(ctx, tx, a.BusinessID, op.SupplierID)
	if e != nil {
		return out, e
	}
	var effect supplierledger.Effect
	switch op.Kind {
	case supplierledger.Payment:
		effect, e = supplierledger.SupplierPayment(op.Amount)
	case supplierledger.Advance:
		effect, e = supplierledger.SupplierAdvance(op.Amount)
	case supplierledger.AdvanceApplication:
		var available int64
		e = tx.QueryRow(ctx, `SELECT (e.advance_delta::numeric+coalesce((SELECT sum(x.advance_delta) FROM supplier_financial_effects x WHERE x.business_id=e.business_id AND x.advance_kind=e.kind AND x.advance_source_id=e.source_id),0))::bigint
 FROM supplier_financial_effects e WHERE e.business_id=$1 AND e.kind=$2 AND e.source_id=$3 AND e.supplier_id=$4`, a.BusinessID, op.AdvanceKind, op.AdvanceSourceID, op.SupplierID).Scan(&available)
		if e != nil {
			return out, e
		}
		effect, e = supplierledger.ApplyAdvance(supplierledger.Position{Payable: p.Payable, AvailableAdvance: p.AvailableAdvance, Net: p.Net}, available, op.Amount)
	}
	if e != nil {
		return out, e
	}
	// Wide checked sums, plus independent PostgreSQL checks at the posting boundary.
	next, e := supplierledger.Balance([]supplierledger.Effect{{Kind: supplierledger.OpeningPosition, Payable: p.Payable, Advance: p.AvailableAdvance}, effect})
	if e != nil {
		return out, e
	}
	var advanceKind, advanceID any
	if op.Kind == supplierledger.AdvanceApplication {
		advanceKind = op.AdvanceKind
		advanceID = op.AdvanceSourceID
	}
	e = tx.QueryRow(ctx, `INSERT INTO supplier_financial_effects(business_id,kind,source_id,operation_id,supplier_id,advance_kind,advance_source_id,payable_delta,advance_delta,actor_id,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING posted_at`, a.BusinessID, op.Kind, op.SourceID, op.OperationID, op.SupplierID, advanceKind, advanceID, effect.Payable, effect.Advance, a.UserID, op.Reason).Scan(&out.AcceptedAt)
	if e != nil {
		return Receipt{}, e
	}
	out.Operation = op
	out.ActorID = a.UserID
	out.Position = Position{next.Payable, next.AvailableAdvance, next.Net}
	encoded, e := json.Marshal(out)
	if e != nil {
		return Receipt{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO supplier_finance_operations(business_id,operation_id,device_id,actor_id,kind,source_id,supplier_id,amount_rupiah,occurred_at,reason,request_hash,result)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, a.BusinessID, op.OperationID, a.DeviceID, a.UserID, op.Kind, op.SourceID, op.SupplierID, op.Amount, op.OccurredAt, op.Reason, hash[:], encoded)
	if e != nil {
		return Receipt{}, e
	}
	return out, commitAuthorized(ctx, tx, a)
}
