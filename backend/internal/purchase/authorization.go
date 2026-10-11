package purchase

import (
	"context"
	"crypto/sha256"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/platform/dbgen"
	"lame.local/backend/internal/weighing"
	"time"
)

type Service struct{ Pool *pgxpool.Pool }
type Access struct {
	BusinessID string    `json:"business_id"`
	UserID     string    `json:"user_id"`
	DeviceID   string    `json:"device_id"`
	Role       string    `json:"role"`
	ExpiresAt  time.Time `json:"grant_expires_at"`
}

// Every route, including receipt replay, rechecks grant and current membership.
// Lock order: business -> membership -> device -> grant -> purchase. SHARE locks
// fence even the existing Phase 1A operator's direct bearer-revocation UPDATE.
func authorize(ctx context.Context, tx pgx.Tx, token string) (Access, error) {
	var a Access
	hash := sha256.Sum256([]byte(token))
	err := tx.QueryRow(ctx, `SELECT business_id::text,user_id::text,id::text FROM weighing_devices WHERE token_hash=$1 AND NOT revoked`, hash[:]).Scan(&a.BusinessID, &a.UserID, &a.DeviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, fail("UNAUTHORIZED")
	}
	if err != nil {
		return a, err
	}
	if _, err = dbgen.New(tx).LockPurchaseBusiness(ctx, weighing.UUID(a.BusinessID)); err != nil {
		return a, err
	}
	err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, a.BusinessID, a.UserID).Scan(&a.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, fail("FORBIDDEN")
	}
	if err != nil {
		return a, err
	}
	var revoked bool
	err = tx.QueryRow(ctx, `SELECT revoked FROM weighing_devices WHERE business_id=$1 AND id=$2 AND user_id=$3 AND token_hash=$4 FOR SHARE`, a.BusinessID, a.DeviceID, a.UserID, hash[:]).Scan(&revoked)
	if errors.Is(err, pgx.ErrNoRows) || revoked {
		return a, fail("UNAUTHORIZED")
	}
	if err != nil {
		return a, err
	}
	if a.Role != "OWNER" && a.Role != "ADMIN" {
		return a, fail("FORBIDDEN")
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT expires_at,revoked_at IS NULL AND expires_at>clock_timestamp() AND issued_role=$4 FROM purchase_device_grants WHERE business_id=$1 AND device_id=$2 AND user_id=$3 FOR SHARE`, a.BusinessID, a.DeviceID, a.UserID, a.Role).Scan(&a.ExpiresAt, &allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, fail("FORBIDDEN")
	}
	if err != nil {
		return a, err
	}
	if !allowed {
		return a, fail("FORBIDDEN")
	}
	return a, nil
}
