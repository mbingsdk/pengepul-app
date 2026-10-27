package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

type GrantRequest struct {
	Action, OperatorID, OperatorReference, GrantID, Scope string
	ApprovedBy, Approval, Reason                          string
	ExpiresAt                                             time.Time
	MaximumDuration                                       time.Duration
}
type Credential struct {
	GrantID    string    `json:"grant_id"`
	OperatorID string    `json:"operator_id"`
	Scope      string    `json:"scope"`
	ExpiresAt  time.Time `json:"expires_at"`
	Token      string    `json:"token,omitempty"`
}

func reference(s string, max int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Provision runs only in the controlled operator CLI. The database operator must
// verify identity and independent approval out of band; no HTTP enrollment exists.
func Provision(ctx context.Context, tx pgx.Tx, r GrantRequest) (Credential, error) {
	var out Credential
	if !reference(r.OperatorReference, 200) || !reference(r.ApprovedBy, 200) || strings.EqualFold(strings.TrimSpace(r.ApprovedBy), strings.TrimSpace(r.OperatorReference)) || !reference(r.Approval, 250) || !reference(r.Reason, 500) {
		return out, errors.New("independent approval, operator and reason required")
	}
	switch r.Action {
	case "issue":
		if !validID(r.OperatorID) || r.GrantID != "" || r.Scope != Scope || r.MaximumDuration < time.Hour || r.MaximumDuration > 8*time.Hour {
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
		out = Credential{newID(), r.OperatorID, Scope, r.ExpiresAt, tokenPrefix + hex.EncodeToString(secret)}
		hash := sha256.Sum256([]byte(out.Token))
		_, e := tx.Exec(ctx, `INSERT INTO platform_operator_grants(id,operator_id,operator_reference,token_hash,role,scope,expires_at)
   VALUES($1,$2,$3,$4,'PLATFORM_ADMIN',$5,$6)`, out.GrantID, out.OperatorID, r.OperatorReference, hash[:], Scope, out.ExpiresAt)
		if e != nil {
			return Credential{}, e
		}
	case "revoke":
		if !validID(r.GrantID) || r.OperatorID != "" || r.Scope != "" || !r.ExpiresAt.IsZero() {
			return out, ErrRequest
		}
		var revoked *time.Time
		e := tx.QueryRow(ctx, `SELECT id::text,operator_id::text,scope,expires_at,revoked_at FROM platform_operator_grants WHERE id=$1 FOR UPDATE`, r.GrantID).Scan(&out.GrantID, &out.OperatorID, &out.Scope, &out.ExpiresAt, &revoked)
		if e != nil {
			return out, e
		}
		if revoked == nil {
			if _, e = tx.Exec(ctx, `UPDATE platform_operator_grants SET revoked_at=clock_timestamp() WHERE id=$1`, r.GrantID); e != nil {
				return out, e
			}
		}
	default:
		return out, ErrRequest
	}
	_, e := tx.Exec(ctx, `INSERT INTO platform_directory_audit(grant_id,action,operator_reference,approval_reference,reason) VALUES($1,$2,$3,$4,$5)`, out.GrantID, r.Action, r.OperatorReference, r.ApprovedBy+": "+r.Approval, r.Reason)
	if e != nil {
		return Credential{}, e
	}
	return out, nil
}
