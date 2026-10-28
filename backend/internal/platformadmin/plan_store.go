package platformadmin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func planToken(s string) bool {
	if len(s) != len(planPrefix)+64 || !strings.HasPrefix(s, planPrefix) {
		return false
	}
	_, e := hex.DecodeString(s[len(planPrefix):])
	return e == nil
}
func planAuthorize(ctx context.Context, tx pgx.Tx, token, scope string) (approvalAccess, error) {
	var a approvalAccess
	if !planToken(token) {
		return a, ErrAccess
	}
	h := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_plan_grants WHERE token_hash=$1 AND scope=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, h[:], scope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, e
}

const planColumns = `plan_id::text,version::text,operation_id::text,principal_id::text,status,code,name,description,period_unit,period_count,price_rupiah,entitlements,snapshot_hash,reason,recorded_at,grant_id::text,request_hash`

func scanPlan(row pgx.Row) (PlanReceipt, error) {
	var r PlanReceipt
	var unit *string
	var count, price *int64
	var ent, snapshot, request []byte
	e := row.Scan(&r.PlanID, &r.Version, &r.OperationID, &r.PrincipalID, &r.Status, &r.Draft.Code, &r.Draft.Name, &r.Draft.Description, &unit, &count, &price, &ent, &snapshot, &r.Reason, &r.RecordedAt, &r.GrantID, &request)
	if e != nil {
		return r, e
	}
	if unit != nil && count != nil {
		r.Draft.Period = &PlanPeriod{*unit, *count}
	} else if unit != nil || count != nil {
		return PlanReceipt{}, ErrRequest
	}
	if price != nil {
		s := strconv.FormatInt(*price, 10)
		r.Draft.PriceRupiah = &s
	}
	if json.Unmarshal(ent, &r.Draft.Entitlements) != nil {
		return PlanReceipt{}, ErrRequest
	}
	d, e := r.Draft.normalize()
	if e != nil || r.Status != "DRAFT" || !bytes.Equal(snapshot, planSnapshotHash(d)) {
		return PlanReceipt{}, errors.New("invalid plan snapshot")
	}
	r.Draft = d
	r.SnapshotDigest = hex.EncodeToString(snapshot)
	r.RequestDigest = hex.EncodeToString(request)
	r.RecordedAt = r.RecordedAt.UTC()
	return r, nil
}
func planAudit(ctx context.Context, tx pgx.Tx, a approvalAccess, action string, plan, operation *string) error {
	_, e := tx.Exec(ctx, `INSERT INTO platform_plan_audit(action,principal_id,grant_id,scope,plan_id,operation_id,reference) VALUES($1,$2,$3,$4,$5,$6,'authenticated plan catalog operation; publication disabled')`, action, a.principal, a.grant, a.scope, plan, operation)
	return e
}
func (s Store) SavePlan(ctx context.Context, token, id string, r PlanSaveRequest) (PlanReceipt, error) {
	var empty PlanReceipt
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	r, base, e := r.normalize()
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := planAuthorize(ctx, tx, token, PlanWriteScope)
	if e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,707))`, r.OperationID); e != nil {
		return empty, e
	}
	hash := planHash(id, r)
	prior, e := scanPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plan_versions WHERE operation_id=$1`, r.OperationID))
	if check := approvalCheckExpiry(ctx, tx, a); check != nil {
		return empty, check
	}
	if e == nil {
		if prior.PlanID != id || prior.PrincipalID != a.principal || prior.GrantID != a.grant || prior.RequestDigest != hex.EncodeToString(hash) {
			return empty, ErrPlanConflict
		}
		if _, e = finishTrial(ctx, tx, a.expiry); e != nil {
			return empty, e
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	if base == 0 {
		// Identity insertion and first version are one transaction; no empty catalog rows.
		if _, e = tx.Exec(ctx, `INSERT INTO platform_plans(id,code) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, r.Draft.Code); e != nil {
			return empty, e
		}
	}
	var code string
	e = tx.QueryRow(ctx, `SELECT code FROM platform_plans WHERE id=$1 FOR UPDATE`, id).Scan(&code)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if code != r.Draft.Code {
		return empty, ErrPlanConflict
	}
	var latest int64
	if e = tx.QueryRow(ctx, `SELECT coalesce(max(version),0) FROM platform_plan_versions WHERE plan_id=$1`, id).Scan(&latest); e != nil {
		return empty, e
	}
	if e = approvalCheckExpiry(ctx, tx, a); e != nil {
		return empty, e
	}
	if latest != base {
		return empty, ErrPlanStale
	}
	var unit *string
	var count *int64
	var price *int64
	if r.Draft.Period != nil {
		unit = &r.Draft.Period.Unit
		count = &r.Draft.Period.Count
	}
	if r.Draft.PriceRupiah != nil {
		v, _ := planInteger(*r.Draft.PriceRupiah)
		price = &v
	}
	ent, _ := json.Marshal(r.Draft.Entitlements)
	out, e := scanPlan(tx.QueryRow(ctx, `INSERT INTO platform_plan_versions(plan_id,version,previous_version,operation_id,principal_id,grant_id,scope,code,name,description,period_unit,period_count,price_rupiah,status,entitlements,reason,request_hash,snapshot_hash)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'DRAFT',$14,$15,$16,$17) RETURNING `+planColumns, id, base+1, base, r.OperationID, a.principal, a.grant, a.scope, code, r.Draft.Name, r.Draft.Description, unit, count, price, ent, r.Reason, hash, planSnapshotHash(r.Draft)))
	if e != nil {
		return empty, e
	}
	if e = planAudit(ctx, tx, a, "plan.save", &id, &r.OperationID); e != nil {
		return empty, e
	}
	if _, e = finishTrial(ctx, tx, a.expiry); e != nil {
		return empty, e
	}
	return out, nil
}
func (s Store) PlanReceipt(ctx context.Context, token, id string) (PlanReceiptPage, error) {
	var empty PlanReceiptPage
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := planAuthorize(ctx, tx, token, PlanWriteScope)
	if e != nil {
		return empty, e
	}
	out, e := scanPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plan_versions WHERE operation_id=$1 AND principal_id=$2`, id, a.principal))
	if e == pgx.ErrNoRows {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if e = planAudit(ctx, tx, a, "receipt.read", &out.PlanID, &id); e != nil {
		return empty, e
	}
	now, e := finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return PlanReceiptPage{out, now, a.expiry}, nil
}
