package weighing

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

type accountQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Existing Phase 1A deployments/credentials retain their contract. New account-
// issued credentials must additionally respect their explicit module and expiry.
func accountDeviceAccess(ctx context.Context, q accountQuery, scope Scope, write bool) (*time.Time, error) {
	var installed bool
	if e := q.QueryRow(ctx, `SELECT to_regclass('auth_device_enrollments') IS NOT NULL`).Scan(&installed); e != nil {
		return nil, e
	}
	if !installed {
		return nil, nil
	}
	var account, module string
	var expires time.Time
	e := q.QueryRow(ctx, `SELECT account_id::text,module,expires_at FROM auth_device_enrollments WHERE business_id=$1 AND device_id=$2`, scope.BusinessID, scope.DeviceID).Scan(&account, &module, &expires)
	if e == pgx.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if module != "FIELD" && (write || module != "PURCHASE") {
		return nil, pgx.ErrNoRows
	}
	var valid bool
	if e = q.QueryRow(ctx, `SELECT disabled_at IS NULL AND phone_verified_at IS NOT NULL FROM auth_accounts WHERE id=$1 FOR SHARE`, account).Scan(&valid); e != nil {
		return nil, e
	}
	if !valid {
		return nil, pgx.ErrNoRows
	}
	if e = q.QueryRow(ctx, `SELECT NOT d.revoked AND d.user_id=$3 AND e.expires_at>clock_timestamp() FROM weighing_devices d JOIN auth_device_enrollments e ON e.business_id=d.business_id AND e.device_id=d.id WHERE d.business_id=$1 AND d.id=$2 FOR SHARE OF d`, scope.BusinessID, scope.DeviceID, scope.UserID).Scan(&valid); e != nil {
		return nil, e
	}
	if !valid {
		return nil, pgx.ErrNoRows
	}
	return &expires, nil
}
