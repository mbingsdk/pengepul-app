package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ApprovalGrantRequest struct {
	Action, PrincipalID, Subject, DisplayName, GrantID, Scope, RegisteredBy, Evidence string
	ExpiresAt                                                                         time.Time
	MaximumDuration                                                                   time.Duration
}

// ApprovalProvision is restricted to the trusted pilot CLI. Stable verified
// subjects, not display references, identify people across reissued grants.
func ApprovalProvision(ctx context.Context, tx pgx.Tx, r ApprovalGrantRequest) (Credential, error) {
	var out Credential
	if !reference(r.RegisteredBy, 200) || !reference(r.Evidence, 500) {
		return out, ErrRequest
	}
	switch r.Action {
	case "register":
		if !canonicalID(r.PrincipalID) || !reference(r.Subject, 200) || r.Subject != strings.ToLower(strings.TrimSpace(r.Subject)) || !reference(r.DisplayName, 200) || r.GrantID != "" || r.Scope != "" || !r.ExpiresAt.IsZero() {
			return out, ErrRequest
		}
		if _, e := tx.Exec(ctx, `INSERT INTO platform_approval_principals(id,subject,display_name,registered_by,identity_evidence) VALUES($1,$2,$3,$4,$5)`, r.PrincipalID, r.Subject, r.DisplayName, r.RegisteredBy, r.Evidence); e != nil {
			return out, e
		}
		_, e := tx.Exec(ctx, `INSERT INTO platform_approval_audit(action,principal_id,reference) VALUES('identity.register',$1,$2)`, r.PrincipalID, r.RegisteredBy+": "+r.Evidence)
		return out, e
	case "issue":
		if !canonicalID(r.PrincipalID) || r.GrantID != "" || (r.Scope != ProposeScope && r.Scope != DecideScope) || r.MaximumDuration < time.Hour || r.MaximumDuration > 8*time.Hour || r.Subject != "" || r.DisplayName != "" {
			return out, ErrRequest
		}
		var now time.Time
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return out, e
		}
		if !r.ExpiresAt.After(now) || r.ExpiresAt.Sub(now) > r.MaximumDuration {
			return out, ErrRequest
		}
		secret := make([]byte, 32)
		if _, e := rand.Read(secret); e != nil {
			return out, e
		}
		out = Credential{GrantID: newID(), OperatorID: r.PrincipalID, Scope: r.Scope, ExpiresAt: r.ExpiresAt, Token: approvalPrefix + hex.EncodeToString(secret)}
		h := sha256.Sum256([]byte(out.Token))
		if _, e := tx.Exec(ctx, `INSERT INTO platform_approval_grants(id,principal_id,scope,token_hash,expires_at) VALUES($1,$2,$3,$4,$5)`, out.GrantID, r.PrincipalID, r.Scope, h[:], r.ExpiresAt); e != nil {
			return Credential{}, e
		}
	case "revoke":
		if !canonicalID(r.GrantID) || r.PrincipalID != "" || r.Scope != "" || !r.ExpiresAt.IsZero() || r.Subject != "" || r.DisplayName != "" {
			return out, ErrRequest
		}
		var revoked *time.Time
		if e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at,revoked_at FROM platform_approval_grants WHERE id=$1 FOR UPDATE`, r.GrantID).Scan(&out.GrantID, &out.OperatorID, &out.Scope, &out.ExpiresAt, &revoked); e != nil {
			return out, e
		}
		if revoked == nil {
			if _, e := tx.Exec(ctx, `UPDATE platform_approval_grants SET revoked_at=clock_timestamp() WHERE id=$1`, r.GrantID); e != nil {
				return out, e
			}
		}
	default:
		return out, ErrRequest
	}
	_, e := tx.Exec(ctx, `INSERT INTO platform_approval_audit(action,principal_id,grant_id,reference) VALUES($1,$2,$3,$4)`, "grant."+r.Action, out.OperatorID, out.GrantID, r.RegisteredBy+": "+r.Evidence)
	if e != nil {
		return Credential{}, e
	}
	return out, nil
}
