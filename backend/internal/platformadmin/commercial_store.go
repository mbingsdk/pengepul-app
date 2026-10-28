package platformadmin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func commercialAuthorize(ctx context.Context, tx pgx.Tx, token, scope string) (approvalAccess, error) {
	var a approvalAccess
	if !commercialToken(token) {
		return a, ErrAccess
	}
	h := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_commercial_grants WHERE token_hash=$1 AND ($2='' OR scope=$2) AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, h[:], scope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, e
}

const commercialReceiptSQL = `SELECT o.operation_id::text,o.kind,o.plan_id::text,o.version::text,o.snapshot_hash,o.principal_id::text,o.grant_id::text,o.request_hash,o.recorded_at,coalesce(o.business_id::text,''),coalesce(pub.proposal_id::text,CASE WHEN o.kind='PROPOSE' THEN o.operation_id::text ELSE '' END),coalesce(sub.publication_id::text,CASE WHEN o.kind='PUBLISH' THEN o.operation_id::text ELSE '' END),sub.started_at,sub.ends_at FROM platform_commercial_operations o LEFT JOIN platform_plan_publications pub ON pub.operation_id=o.operation_id LEFT JOIN platform_tenant_subscriptions sub ON sub.operation_id=o.operation_id`

func scanCommercial(row pgx.Row) (CommercialReceipt, error) {
	var r CommercialReceipt
	var snapshot, request []byte
	e := row.Scan(&r.OperationID, &r.Kind, &r.PlanID, &r.Version, &snapshot, &r.PrincipalID, &r.GrantID, &request, &r.RecordedAt, &r.BusinessID, &r.ProposalID, &r.PublicationID, &r.StartedAt, &r.EndsAt)
	r.SnapshotDigest = hex.EncodeToString(snapshot)
	r.RequestDigest = hex.EncodeToString(request)
	r.RecordedAt = r.RecordedAt.UTC()
	if r.StartedAt != nil {
		v := r.StartedAt.UTC()
		r.StartedAt = &v
	}
	if r.EndsAt != nil {
		v := r.EndsAt.UTC()
		r.EndsAt = &v
	}
	return r, e
}
func (s Store) beginCommercial(ctx context.Context, token, scope, id string, hash []byte) (pgx.Tx, approvalAccess, *CommercialReceipt, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, approvalAccess{}, nil, e
	}
	fail := func(e error) (pgx.Tx, approvalAccess, *CommercialReceipt, error) {
		_ = tx.Rollback(ctx)
		return nil, approvalAccess{}, nil, e
	}
	a, e := commercialAuthorize(ctx, tx, token, scope)
	if e != nil {
		return fail(e)
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,708))`, id); e != nil {
		return fail(e)
	}
	prior, e := scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.operation_id=$1`, id))
	if check := approvalCheckExpiry(ctx, tx, a); check != nil {
		return fail(check)
	}
	if e == nil {
		if prior.PrincipalID != a.principal || prior.GrantID != a.grant || prior.RequestDigest != hex.EncodeToString(hash) {
			return fail(ErrCommercialConflict)
		}
		return tx, a, &prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return fail(e)
	}
	return tx, a, nil, nil
}
func insertCommercial(ctx context.Context, tx pgx.Tx, a approvalAccess, id, kind, plan, version, digest, business string, hash []byte) error {
	snapshot, _ := hex.DecodeString(digest)
	_, e := tx.Exec(ctx, `INSERT INTO platform_commercial_operations(operation_id,kind,principal_id,grant_id,scope,plan_id,version,snapshot_hash,business_id,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7::bigint,$8,NULLIF($9,'')::uuid,$10)`, id, kind, a.principal, a.grant, a.scope, plan, version, snapshot, business, hash)
	return e
}
func commercialAudit(ctx context.Context, tx pgx.Tx, a approvalAccess, action, id, business string) error {
	_, e := tx.Exec(ctx, `INSERT INTO platform_commercial_audit(action,commercial_grant_id,principal_id,operation_id,business_id,reference) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,'authenticated immutable commercial operation; enforcement off')`, action, a.grant, a.principal, id, business)
	return e
}
func finishCommercial(ctx context.Context, tx pgx.Tx, a approvalAccess, id string, prior *CommercialReceipt) (CommercialReceipt, error) {
	var empty CommercialReceipt
	if prior != nil {
		if _, e := finishTrial(ctx, tx, a.expiry); e != nil {
			return empty, e
		}
		return *prior, nil
	}
	r, e := scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.operation_id=$1`, id))
	if e != nil {
		return empty, e
	}
	if e = commercialAudit(ctx, tx, a, "operation.accept", id, r.BusinessID); e != nil {
		return empty, e
	}
	if _, e = finishTrial(ctx, tx, a.expiry); e != nil {
		return empty, e
	}
	return r, nil
}
func loadCommercialPlan(ctx context.Context, tx pgx.Tx, id, version, digest string) (PlanReceipt, error) {
	var empty PlanReceipt
	var locked string
	if e := tx.QueryRow(ctx, `SELECT id::text FROM platform_plans WHERE id=$1 FOR UPDATE`, id).Scan(&locked); errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	} else if e != nil {
		return empty, e
	}
	p, e := scanPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plan_versions WHERE plan_id=$1 AND version=$2::bigint`, id, version))
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if p.SnapshotDigest != digest {
		return empty, ErrCommercialConflict
	}
	return p, nil
}
func (s Store) ProposePublication(ctx context.Context, token string, r PublicationProposalRequest) (CommercialReceipt, error) {
	var empty CommercialReceipt
	if !r.valid() {
		return empty, ErrRequest
	}
	r.ExpiresAt = r.ExpiresAt.UTC()
	hash := commercialHash(struct {
		Kind    string
		Request PublicationProposalRequest
	}{"PROPOSE", r})
	tx, a, prior, e := s.beginCommercial(ctx, token, PublicationProposeScope, r.OperationID, hash)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if prior != nil {
		return finishCommercial(ctx, tx, a, r.OperationID, prior)
	}
	p, e := loadCommercialPlan(ctx, tx, r.PlanID, r.Version, r.SnapshotDigest)
	if e != nil {
		return empty, e
	}
	if !publishable(p.Draft, r.ZeroPriceConfirmed) {
		return empty, ErrCommercialPolicy
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return empty, e
	}
	if !r.ExpiresAt.After(now) || r.ExpiresAt.After(a.expiry) {
		return empty, ErrCommercialState
	}
	if e = insertCommercial(ctx, tx, a, r.OperationID, "PROPOSE", r.PlanID, r.Version, r.SnapshotDigest, "", hash); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_plan_publication_proposals(operation_id,expires_at,policy,zero_price_confirmed,reason) VALUES($1,$2,$3,$4,$5)`, r.OperationID, r.ExpiresAt, r.Policy, r.ZeroPriceConfirmed, r.Reason); e != nil {
		return empty, e
	}
	return finishCommercial(ctx, tx, a, r.OperationID, nil)
}
func (s Store) ApprovePublication(ctx context.Context, token, id string, r PublicationApprovalRequest) (CommercialReceipt, error) {
	var empty CommercialReceipt
	if !canonicalID(id) || !r.valid() {
		return empty, ErrRequest
	}
	hash := commercialHash(struct {
		ProposalID string
		Request    PublicationApprovalRequest
	}{id, r})
	tx, a, prior, e := s.beginCommercial(ctx, token, PublicationApproveScope, r.OperationID, hash)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if prior != nil {
		return finishCommercial(ctx, tx, a, r.OperationID, prior)
	}
	var source CommercialReceipt
	source, e = scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.operation_id=$1 AND o.kind='PROPOSE'`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if source.PrincipalID == a.principal {
		return empty, ErrSelfApproval
	}
	if source.SnapshotDigest != r.SnapshotDigest {
		return empty, ErrCommercialConflict
	}
	p, e := loadCommercialPlan(ctx, tx, source.PlanID, source.Version, r.SnapshotDigest)
	if e != nil {
		return empty, e
	}
	if !publishable(p.Draft, r.ZeroPriceConfirmed) {
		return empty, ErrCommercialPolicy
	}
	var expiry time.Time
	var zero bool
	if e = tx.QueryRow(ctx, `SELECT expires_at,zero_price_confirmed FROM platform_plan_publication_proposals WHERE operation_id=$1 FOR UPDATE`, id).Scan(&expiry, &zero); e != nil {
		return empty, e
	}
	var live bool
	if e = tx.QueryRow(ctx, `SELECT revoked_at IS NULL AND expires_at>clock_timestamp() AND $2::timestamptz>clock_timestamp() FROM platform_commercial_grants WHERE id=$1 FOR SHARE`, source.GrantID, expiry).Scan(&live); e != nil {
		return empty, e
	}
	if !live || !publishable(p.Draft, zero) {
		return empty, ErrCommercialState
	}
	if e = insertCommercial(ctx, tx, a, r.OperationID, "PUBLISH", source.PlanID, source.Version, r.SnapshotDigest, "", hash); e != nil {
		return empty, e
	}
	digest, _ := hex.DecodeString(r.SnapshotDigest)
	if _, e = tx.Exec(ctx, `INSERT INTO platform_plan_publications(operation_id,proposal_id,plan_id,version,snapshot_hash,policy,zero_price_confirmed,reason) VALUES($1,$2,$3,$4::bigint,$5,$6,$7,$8)`, r.OperationID, id, source.PlanID, source.Version, digest, r.Policy, r.ZeroPriceConfirmed, r.Reason); e != nil {
		return empty, e
	}
	return finishCommercial(ctx, tx, a, r.OperationID, nil)
}
func (s Store) AssignSubscription(ctx context.Context, token, business string, r SubscriptionAssignRequest) (CommercialReceipt, error) {
	var empty CommercialReceipt
	if !canonicalID(business) || !r.valid() {
		return empty, ErrRequest
	}
	hash := commercialHash(struct {
		BusinessID string
		Request    SubscriptionAssignRequest
	}{business, r})
	tx, a, prior, e := s.beginCommercial(ctx, token, SubscriptionAssignScope, r.OperationID, hash)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if prior != nil {
		return finishCommercial(ctx, tx, a, r.OperationID, prior)
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, business).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_tenant_subscriptions WHERE business_id=$1)`, business).Scan(&exists); e != nil {
		return empty, e
	}
	if exists {
		return empty, ErrCommercialState
	}
	var digest []byte
	e = tx.QueryRow(ctx, `SELECT snapshot_hash FROM platform_plan_publications WHERE operation_id=$1 AND plan_id=$2 AND version=$3::bigint`, r.PublicationID, r.PlanID, r.Version).Scan(&digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrCommercialState
	}
	if e != nil {
		return empty, e
	}
	if hex.EncodeToString(digest) != r.SnapshotDigest {
		return empty, ErrCommercialConflict
	}
	if e = insertCommercial(ctx, tx, a, r.OperationID, "ASSIGN", r.PlanID, r.Version, r.SnapshotDigest, business, hash); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_tenant_subscriptions(business_id,operation_id,publication_id,plan_id,version,reason) VALUES($1,$2,$3,$4,$5::bigint,$6)`, business, r.OperationID, r.PublicationID, r.PlanID, r.Version, r.Reason); e != nil {
		return empty, e
	}
	return finishCommercial(ctx, tx, a, r.OperationID, nil)
}
func (s Store) CommercialReceipt(ctx context.Context, token, id string) (CommercialReceiptPage, error) {
	var empty CommercialReceiptPage
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := commercialAuthorize(ctx, tx, token, "")
	if e != nil {
		return empty, e
	}
	r, e := scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.operation_id=$1 AND o.principal_id=$2 AND o.scope=$3`, id, a.principal, a.scope))
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if e = commercialAudit(ctx, tx, a, "receipt.read", id, r.BusinessID); e != nil {
		return empty, e
	}
	now, e := finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return CommercialReceiptPage{r, now, a.expiry}, nil
}
