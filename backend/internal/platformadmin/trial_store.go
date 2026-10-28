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

func trialAuthorize(ctx context.Context, tx pgx.Tx, token string) (approvalAccess, error) {
	var a approvalAccess
	if !trialToken(token) {
		return a, ErrAccess
	}
	h := sha256.Sum256([]byte(token))
	err := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_trial_grants WHERE token_hash=$1 AND scope=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, h[:], TrialScope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, err
}

const trialColumns = `operation_id::text,business_id::text,principal_id::text,grant_id::text,kind,duration_days,reason,request_hash,started_at,ends_at`

func scanTrial(row pgx.Row) (TrialReceipt, []byte, error) {
	var r TrialReceipt
	var hash []byte
	err := row.Scan(&r.OperationID, &r.BusinessID, &r.PrincipalID, &r.GrantID, &r.Kind, &r.DurationDays, &r.Reason, &hash, &r.StartedAt, &r.EndsAt)
	r.StartedAt = r.StartedAt.UTC()
	r.EndsAt = r.EndsAt.UTC()
	r.RequestDigest = hex.EncodeToString(hash)
	return r, hash, err
}
func finishTrial(ctx context.Context, tx pgx.Tx, expiry time.Time) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return now, err
	}
	if !expiry.After(now) {
		return now, ErrAccess
	}
	return now.UTC(), tx.Commit(ctx)
}
func (s Store) StartTrial(ctx context.Context, token, business string, r TrialStartRequest) (TrialReceipt, error) {
	var empty TrialReceipt
	if !canonicalID(business) {
		return empty, ErrRequest
	}
	if err := r.validate(); err != nil {
		return empty, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	a, err := trialAuthorize(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,706))`, r.OperationID); err != nil {
		return empty, err
	}
	hash := trialHash(business, r)
	prior, stored, err := scanTrial(tx.QueryRow(ctx, `SELECT `+trialColumns+` FROM platform_trial_events WHERE operation_id=$1`, r.OperationID))
	if err == nil {
		if prior.BusinessID != business || prior.PrincipalID != a.principal || prior.GrantID != a.grant || !bytes.Equal(stored, hash) {
			return empty, ErrTrialConflict
		}
		if _, err = finishTrial(ctx, tx, a.expiry); err != nil {
			return empty, err
		}
		return prior, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	var found string
	err = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, business).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		if err = approvalCheckExpiry(ctx, tx, a); err != nil {
			return empty, err
		}
		return empty, ErrNotFound
	}
	if err != nil {
		return empty, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_trial_events WHERE business_id=$1)`, business).Scan(&exists); err != nil {
		return empty, err
	}
	if exists {
		if err = approvalCheckExpiry(ctx, tx, a); err != nil {
			return empty, err
		}
		return empty, ErrTrialStarted
	}
	out, _, err := scanTrial(tx.QueryRow(ctx, `INSERT INTO platform_trial_events(business_id,operation_id,principal_id,grant_id,kind,duration_days,reason,request_hash) VALUES($1,$2,$3,$4,'STARTED',$5,$6,$7) RETURNING `+trialColumns, business, r.OperationID, a.principal, a.grant, r.DurationDays, r.Reason, hash))
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform_trial_audit(action,business_id,principal_id,grant_id,operation_id,reference) VALUES('trial.start',$1,$2,$3,$4,'explicit authenticated start; no enforcement')`, business, a.principal, a.grant, r.OperationID); err != nil {
		return empty, err
	}
	if _, err = finishTrial(ctx, tx, a.expiry); err != nil {
		return empty, err
	}
	return out, nil
}
func (s Store) ReadTrial(ctx context.Context, token, business string) (TrialPage, error) {
	var empty TrialPage
	if !canonicalID(business) {
		return empty, ErrRequest
	}
	if !validToken(token) {
		return empty, ErrAccess
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	a, err := authorizeRead(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1)`, business).Scan(&exists); err != nil {
		return empty, err
	}
	if !exists {
		if _, err = finishTrial(ctx, tx, a.expiry); err != nil {
			return empty, err
		}
		return empty, ErrNotFound
	}
	out := TrialPage{BusinessID: business, History: []TrialReceipt{}, AccessExpiresAt: a.expiry}
	receipt, _, err := scanTrial(tx.QueryRow(ctx, `SELECT `+trialColumns+` FROM platform_trial_events WHERE business_id=$1`, business))
	if err == nil {
		out.History = append(out.History, receipt)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform_trial_audit(action,business_id,directory_grant_id,reference) VALUES('trial.read',$1,$2,'trial period and immutable history read')`, business, a.grant); err != nil {
		return empty, err
	}
	now, err := finishTrial(ctx, tx, a.expiry)
	if err != nil {
		return empty, err
	}
	out.ObservedAt = now
	var current *TrialReceipt
	if len(out.History) == 1 {
		current = &out.History[0]
	}
	out.Status = trialStatus(current, now)
	return out, nil
}
func (s Store) ReadTrialReceipt(ctx context.Context, token, id string) (TrialReceiptPage, error) {
	var empty TrialReceiptPage
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(ctx)
	a, err := trialAuthorize(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	receipt, _, err := scanTrial(tx.QueryRow(ctx, `SELECT `+trialColumns+` FROM platform_trial_events WHERE operation_id=$1 AND principal_id=$2`, id, a.principal))
	if errors.Is(err, pgx.ErrNoRows) {
		if err = approvalCheckExpiry(ctx, tx, a); err != nil {
			return empty, err
		}
		return empty, ErrNotFound
	}
	if err != nil {
		return empty, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform_trial_audit(action,business_id,principal_id,grant_id,operation_id,reference) VALUES('receipt.read',$1,$2,$3,$4,'same-principal trial receipt recovery')`, receipt.BusinessID, a.principal, a.grant, id); err != nil {
		return empty, err
	}
	now, err := finishTrial(ctx, tx, a.expiry)
	if err != nil {
		return empty, err
	}
	return TrialReceiptPage{receipt, now, a.expiry}, nil
}
