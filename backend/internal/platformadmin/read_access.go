package platformadmin

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type readAccess struct {
	grant, operator string
	expiry          time.Time
}

// The shared grant lock orders reads against revocation; it remains held through
// audit and the final server-clock expiry check, until commit or rollback.
func authorizeRead(ctx context.Context, tx pgx.Tx, token string) (readAccess, error) {
	var access readAccess
	hash := sha256.Sum256([]byte(token))
	err := tx.QueryRow(ctx, `SELECT id::text,operator_reference,expires_at FROM platform_operator_grants
 WHERE token_hash=$1 AND role='PLATFORM_ADMIN' AND scope=$2 AND revoked_at IS NULL
 AND expires_at>clock_timestamp() FOR SHARE`, hash[:], Scope).Scan(&access.grant, &access.operator, &access.expiry)
	if errors.Is(err, pgx.ErrNoRows) {
		return readAccess{}, ErrAccess
	}
	return access, err
}

func finishRead(ctx context.Context, tx pgx.Tx, access readAccess, businessID string) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return now, err
	}
	if !access.expiry.After(now) {
		return now, ErrAccess
	}
	var err error
	if businessID == "" {
		_, err = tx.Exec(ctx, `INSERT INTO platform_directory_audit(grant_id,action,operator_reference,approval_reference,reason)
 VALUES($1,'directory.read',$2,'provisioned platform.tenants.read','tenant identity directory read')`, access.grant, access.operator)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO platform_directory_audit(grant_id,action,operator_reference,approval_reference,reason,business_id)
 VALUES($1,'lifecycle.read',$2,'provisioned platform.tenants.read','tenant lifecycle history read',$3)`, access.grant, access.operator, businessID)
	}
	if err != nil {
		return now, err
	}
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return now, err
	}
	if !access.expiry.After(now) {
		return now, ErrAccess
	}
	return now, tx.Commit(ctx)
}
