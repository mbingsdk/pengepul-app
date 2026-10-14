package inventoryapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
// Every read reauthorizes; cached capabilities never authorize server access.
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
	e = tx.QueryRow(ctx, `SELECT capabilities,expires_at,revoked_at IS NULL AND expires_at>clock_timestamp() AND issued_role=$4 FROM inventory_device_grants WHERE business_id=$1 AND device_id=$2 AND user_id=$3 FOR SHARE`, a.BusinessID, a.DeviceID, a.UserID, a.Role).Scan(&a.Capabilities, &a.ExpiresAt, &allowed)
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
