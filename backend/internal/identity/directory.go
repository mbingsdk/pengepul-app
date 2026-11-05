package identity

import (
	"context"
	"slices"

	"lame.local/backend/internal/platformadmin"
)

func (s Store) Directory(ctx context.Context, token, client string, q platformadmin.Query) (platformadmin.Page, error) {
	var empty platformadmin.Page
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return empty, e
	}
	if sess.Account.Kind != "PLATFORM_OWNER" || !slices.Contains(sess.Account.Permissions, "platform.tenants.read") {
		return empty, ErrAccess
	}
	out, e := platformadmin.ReadDirectory(ctx, tx, q)
	if e != nil {
		return empty, ErrInvalid
	}
	out.AccessExpiresAt = sess.Expires
	if out.ObservedAt.IsZero() {
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.ObservedAt); e != nil {
			return empty, e
		}
	}
	if e = audit(ctx, tx, sess.Account.ID, "TENANT_DIRECTORY_READ", "", "Explicit platform.tenants.read session permission"); e != nil {
		return empty, e
	}
	return out, finish(ctx, tx, sess)
}
