package platformadmin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type approvalAccess struct {
	grant, principal, scope string
	expiry                  time.Time
}

func approvalAuthorize(ctx context.Context, tx pgx.Tx, token, scope string) (approvalAccess, error) {
	var a approvalAccess
	if !approvalToken(token) {
		return a, ErrAccess
	}
	h := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_approval_grants
 WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>clock_timestamp() AND ($2='' OR scope=$2) FOR SHARE`, h[:], scope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, e
}
func approvalCheckExpiry(ctx context.Context, tx pgx.Tx, a approvalAccess) error {
	var now time.Time
	if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return e
	}
	if !a.expiry.After(now) {
		return ErrAccess
	}
	return nil
}
func approvalReplay(ctx context.Context, tx pgx.Tx, a approvalAccess, id string, hash []byte) (ApprovalReceipt, bool, error) {
	var out ApprovalReceipt
	var stored []byte
	e := tx.QueryRow(ctx, `SELECT o.operation_id::text,COALESCE(d.proposal_id,o.operation_id)::text,o.business_id::text,o.principal_id::text,o.grant_id::text,o.kind,o.request_hash,o.recorded_at
 FROM platform_approval_operations o LEFT JOIN platform_lifecycle_decisions d ON d.operation_id=o.operation_id WHERE o.operation_id=$1`, id).Scan(&out.OperationID, &out.ProposalID, &out.BusinessID, &out.PrincipalID, &out.GrantID, &out.Kind, &stored, &out.RecordedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, false, nil
	}
	if e != nil {
		return ApprovalReceipt{}, false, e
	}
	if out.PrincipalID != a.principal || out.GrantID != a.grant || !bytes.Equal(stored, hash) {
		return ApprovalReceipt{}, false, ErrApprovalConflict
	}
	out.RequestDigest = hex.EncodeToString(stored)
	out.RecordedAt = out.RecordedAt.UTC()
	return out, true, nil
}
func approvalLockOperation(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,704))`, id)
	return e
}
func approvalBusiness(ctx context.Context, tx pgx.Tx, business string, expected int64) error {
	var id string
	if e := tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, business).Scan(&id); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return e
	}
	var revision int64
	if e := tx.QueryRow(ctx, `SELECT revision FROM tenant_lifecycle_events WHERE business_id=$1 ORDER BY revision DESC LIMIT 1`, business).Scan(&revision); e != nil {
		return e
	}
	if revision != expected {
		return ErrStaleProposal
	}
	return nil
}
func insertApprovalOperation(ctx context.Context, tx pgx.Tx, a approvalAccess, id, business, kind string, hash []byte) error {
	_, e := tx.Exec(ctx, `INSERT INTO platform_approval_operations(operation_id,business_id,principal_id,grant_id,scope,kind,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, business, a.principal, a.grant, a.scope, kind, hash)
	return e
}
func finishApproval(ctx context.Context, tx pgx.Tx, a approvalAccess, id, business string, hash []byte) (ApprovalReceipt, error) {
	var empty ApprovalReceipt
	if _, e := tx.Exec(ctx, `INSERT INTO platform_approval_audit(action,principal_id,grant_id,business_id,operation_id,reference) VALUES('operation.accept',$1,$2,$3,$4,'authenticated approval evidence; execution disabled')`, a.principal, a.grant, business, id); e != nil {
		return empty, e
	}
	if e := approvalCheckExpiry(ctx, tx, a); e != nil {
		return empty, e
	}
	out, found, e := approvalReplay(ctx, tx, a, id, hash)
	if e != nil {
		return empty, e
	}
	if !found {
		return empty, ErrApprovalConflict
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return out, nil
}

func (s Store) Propose(ctx context.Context, token string, r ProposalRequest) (ApprovalReceipt, error) {
	var empty ApprovalReceipt
	if e := r.validate(); e != nil {
		return empty, e
	}
	r.ExpiresAt = r.ExpiresAt.UTC()
	hash, e := approvalHash(r)
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := approvalAuthorize(ctx, tx, token, ProposeScope)
	if e != nil {
		return empty, e
	}
	if e = approvalLockOperation(ctx, tx, r.OperationID); e != nil {
		return empty, e
	}
	if out, found, e := approvalReplay(ctx, tx, a, r.OperationID, hash); e != nil {
		return empty, e
	} else if found {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		if e = tx.Commit(ctx); e != nil {
			return empty, e
		}
		return out, nil
	}
	if e = approvalBusiness(ctx, tx, r.BusinessID, r.ExpectedRevision); e != nil {
		return empty, e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return empty, e
	}
	if !r.ExpiresAt.After(now) || r.ExpiresAt.After(a.expiry) {
		return empty, ErrApprovalState
	}
	if e = insertApprovalOperation(ctx, tx, a, r.OperationID, r.BusinessID, "PROPOSE", hash); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_lifecycle_proposals(id,business_id,target_status,expected_revision,reason,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, r.OperationID, r.BusinessID, r.Target, r.ExpectedRevision, r.Reason, r.ExpiresAt); e != nil {
		return empty, e
	}
	return finishApproval(ctx, tx, a, r.OperationID, r.BusinessID, hash)
}
func (s Store) Decide(ctx context.Context, token, proposalID string, r DecisionRequest) (ApprovalReceipt, error) {
	var empty ApprovalReceipt
	if !canonicalID(proposalID) {
		return empty, ErrRequest
	}
	if e := r.validate(); e != nil {
		return empty, e
	}
	hash, e := approvalHash(struct {
		ProposalID string `json:"proposal_id"`
		DecisionRequest
	}{proposalID, r})
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := approvalAuthorize(ctx, tx, token, DecideScope)
	if e != nil {
		return empty, e
	}
	if e = approvalLockOperation(ctx, tx, r.OperationID); e != nil {
		return empty, e
	}
	if out, found, e := approvalReplay(ctx, tx, a, r.OperationID, hash); e != nil {
		return empty, e
	} else if found {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		if e = tx.Commit(ctx); e != nil {
			return empty, e
		}
		return out, nil
	}
	// Business first, then proposal. All new decisions for one proposal serialize.
	var expected int64
	e = tx.QueryRow(ctx, `SELECT expected_revision FROM platform_lifecycle_proposals WHERE id=$1 AND business_id=$2`, proposalID, r.BusinessID).Scan(&expected)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if e = approvalBusiness(ctx, tx, r.BusinessID, expected); e != nil {
		return empty, e
	}
	var proposer, grant string
	var expires time.Time
	var digest []byte
	e = tx.QueryRow(ctx, `SELECT o.principal_id::text,o.grant_id::text,p.expires_at,o.request_hash FROM platform_lifecycle_proposals p JOIN platform_approval_operations o ON o.operation_id=p.id WHERE p.id=$1 AND p.business_id=$2 FOR UPDATE OF p`, proposalID, r.BusinessID).Scan(&proposer, &grant, &expires, &digest)
	if e != nil {
		return empty, e
	}
	if proposer == a.principal {
		return empty, ErrSelfApproval
	}
	if hex.EncodeToString(digest) != r.ProposalDigest {
		return empty, ErrApprovalConflict
	}
	var live bool
	if e = tx.QueryRow(ctx, `SELECT revoked_at IS NULL AND expires_at>clock_timestamp() AND $2::timestamptz>clock_timestamp() FROM platform_approval_grants WHERE id=$1 FOR SHARE`, grant, expires).Scan(&live); e != nil {
		return empty, e
	}
	if !live {
		return empty, ErrApprovalState
	}
	var decided bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_lifecycle_decisions WHERE proposal_id=$1)`, proposalID).Scan(&decided); e != nil {
		return empty, e
	}
	if decided {
		return empty, ErrApprovalState
	}
	if e = insertApprovalOperation(ctx, tx, a, r.OperationID, r.BusinessID, r.Decision, hash); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_lifecycle_decisions(operation_id,business_id,proposal_id,proposal_digest,reason) VALUES($1,$2,$3,$4,$5)`, r.OperationID, r.BusinessID, proposalID, digest, r.Reason); e != nil {
		return empty, e
	}
	return finishApproval(ctx, tx, a, r.OperationID, r.BusinessID, hash)
}
