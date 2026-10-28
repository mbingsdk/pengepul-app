package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"
)

type CommercialGrantRequest struct {
	Action, PrincipalID, GrantID, Scope, RegisteredBy, Evidence string
	ExpiresAt                                                   time.Time
	MaximumDuration                                             time.Duration
}

func CommercialProvision(ctx context.Context, tx pgx.Tx, r CommercialGrantRequest) (Credential, error) {
	var out Credential
	ref := r.RegisteredBy + ": " + r.Evidence
	if !reference(r.RegisteredBy, 200) || !reference(r.Evidence, 500) || !reference(ref, 500) {
		return out, ErrRequest
	}
	switch r.Action {
	case "issue":
		if !canonicalID(r.PrincipalID) || r.GrantID != "" || !validCommercialScope(r.Scope) || r.MaximumDuration < time.Hour || r.MaximumDuration > 8*time.Hour {
			return out, ErrRequest
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return out, err
		}
		if !r.ExpiresAt.After(now) || r.ExpiresAt.Sub(now) > r.MaximumDuration {
			return out, ErrRequest
		}
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return out, err
		}
		out = Credential{newID(), r.PrincipalID, r.Scope, r.ExpiresAt, commercialPrefix + hex.EncodeToString(secret)}
		h := sha256.Sum256([]byte(out.Token))
		if _, err := tx.Exec(ctx, `INSERT INTO platform_commercial_grants(id,principal_id,scope,token_hash,expires_at) VALUES($1,$2,$3,$4,$5)`, out.GrantID, out.OperatorID, out.Scope, h[:], out.ExpiresAt); err != nil {
			return Credential{}, err
		}
	case "revoke":
		if !canonicalID(r.GrantID) || r.PrincipalID != "" || r.Scope != "" || !r.ExpiresAt.IsZero() {
			return out, ErrRequest
		}
		var revoked *time.Time
		if err := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at,revoked_at FROM platform_commercial_grants WHERE id=$1 FOR UPDATE`, r.GrantID).Scan(&out.GrantID, &out.OperatorID, &out.Scope, &out.ExpiresAt, &revoked); err != nil {
			return out, err
		}
		if revoked == nil {
			if _, err := tx.Exec(ctx, `UPDATE platform_commercial_grants SET revoked_at=clock_timestamp() WHERE id=$1`, r.GrantID); err != nil {
				return out, err
			}
		}
	default:
		return out, ErrRequest
	}
	if _, err := tx.Exec(ctx, `INSERT INTO platform_commercial_audit(action,principal_id,commercial_grant_id,reference) VALUES($1,$2,$3,$4)`, "grant."+r.Action, out.OperatorID, out.GrantID, ref); err != nil {
		return Credential{}, err
	}
	return out, nil
}
