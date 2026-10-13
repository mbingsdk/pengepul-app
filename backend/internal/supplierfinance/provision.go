package supplierfinance

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/weighing"
)

type GrantRequest struct {
	BusinessID, UserID, Role, DeviceID, Action, Operator, Approval, Reason string
	Capabilities                                                           []string
	ExpiresAt                                                              time.Time
	MaximumDuration                                                        time.Duration
}
type Credential struct {
	Access
	Token string `json:"token,omitempty"`
}

// Provision is operator-only. Caller durably stores the private credential before
// commit. Existing tokens are never upgraded; scope/TTL changes require reissue.
func Provision(ctx context.Context, tx pgx.Tx, r GrantRequest) (Credential, error) {
	var out Credential
	b, e := normalizeID(r.BusinessID)
	if e != nil {
		return out, e
	}
	r.BusinessID = b
	for _, v := range []string{r.Operator, r.Approval, r.Reason} {
		if strings.TrimSpace(v) == "" || len(v) > 500 {
			return out, errors.New("operator, independent approval and reason required (1..500 bytes)")
		}
	}
	var locked string
	if e = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, b).Scan(&locked); e != nil {
		return out, e
	}
	switch r.Action {
	case "issue":
		if r.DeviceID != "" || (r.Role != "OWNER" && r.Role != "ADMIN") {
			return out, fault("FORBIDDEN")
		}
		r.UserID, e = normalizeID(r.UserID)
		if e != nil {
			return out, e
		}
		var role string
		if e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, b, r.UserID).Scan(&role); e != nil {
			return out, e
		}
		if role != r.Role {
			return out, fault("FORBIDDEN")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return out, e
		}
		if r.MaximumDuration <= 0 || r.MaximumDuration > 30*24*time.Hour || !r.ExpiresAt.After(now) || r.ExpiresAt.Sub(now) > r.MaximumDuration {
			return out, errors.New("explicit finite expiry and approved maximum (at most 720 hours) required")
		}
		r.Capabilities = slices.Clone(r.Capabilities)
		slices.Sort(r.Capabilities)
		if len(r.Capabilities) < 1 || len(r.Capabilities) > 4 {
			return out, fault("FORBIDDEN")
		}
		for i, c := range r.Capabilities {
			if !slices.Contains([]string{Read, "payment.record", "advance.record", "advance.apply"}, c) || (i > 0 && c == r.Capabilities[i-1]) {
				return out, fault("FORBIDDEN")
			}
		}
		secret := make([]byte, 32)
		if _, e = rand.Read(secret); e != nil {
			return out, e
		}
		out.Token = hex.EncodeToString(secret)
		hash := sha256.Sum256([]byte(out.Token))
		r.DeviceID = weighing.NewID()
		if _, e = tx.Exec(ctx, `INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)`, b, r.DeviceID, r.UserID, hash[:]); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO supplier_finance_device_grants(business_id,device_id,user_id,issued_role,capabilities,expires_at,operator_reference,approval_reference) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, b, r.DeviceID, r.UserID, r.Role, r.Capabilities, r.ExpiresAt, r.Operator, r.Approval); e != nil {
			return out, e
		}
	case "revoke":
		r.DeviceID, e = normalizeID(r.DeviceID)
		if e != nil {
			return out, e
		}
		// Revocation stays available after role removal, expiry or bearer revocation.
		e = tx.QueryRow(ctx, `UPDATE supplier_finance_device_grants SET revoked_at=coalesce(revoked_at,clock_timestamp()) WHERE business_id=$1 AND device_id=$2 RETURNING user_id::text,issued_role,capabilities,expires_at`, b, r.DeviceID).Scan(&r.UserID, &r.Role, &r.Capabilities, &r.ExpiresAt)
		if e != nil {
			return out, e
		}
	default:
		return out, errors.New("finance grant action must be issue or revoke")
	}
	_, e = tx.Exec(ctx, `INSERT INTO supplier_finance_security_events(business_id,id,device_id,action,operator_reference,approval_reference,reason,capabilities,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, b, weighing.NewID(), r.DeviceID, r.Action, r.Operator, r.Approval, r.Reason, r.Capabilities, r.ExpiresAt)
	if e != nil {
		return out, e
	}
	out.Access = Access{BusinessID: b, UserID: r.UserID, DeviceID: r.DeviceID, Role: r.Role, Capabilities: r.Capabilities, ExpiresAt: r.ExpiresAt}
	return out, nil
}
