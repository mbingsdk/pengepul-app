package purchase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/weighing"
	"strings"
	"time"
)

type GrantRequest struct {
	BusinessID, UserID, Role, DeviceID, Action, Operator, Approval, Reason string
	ExpiresAt                                                              time.Time
	MaximumDuration                                                        time.Duration
}
type Credential struct {
	BusinessID string    `json:"business_id"`
	UserID     string    `json:"user_id"`
	DeviceID   string    `json:"device_id"`
	Token      string    `json:"token,omitempty"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Caller owns the transaction and durable private-file output before commit.
func Provision(ctx context.Context, tx pgx.Tx, r GrantRequest) (Credential, error) {
	var out Credential
	if _, e := normalizeID(r.BusinessID); e != nil {
		return out, e
	}
	if strings.TrimSpace(r.Operator) == "" || strings.TrimSpace(r.Approval) == "" || strings.TrimSpace(r.Reason) == "" || len(r.Reason) > 500 {
		return out, errors.New("operator, independent approval and reason required")
	}
	var locked string
	if e := tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&locked); e != nil {
		return out, e
	}
	var now time.Time
	if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return out, e
	}
	if r.Action != "revoke" {
		// No configured policy means no issuance. 30 days is only a hard safety ceiling,
		// not a default duration or a permanently approved pilot policy.
		if r.MaximumDuration <= 0 || r.MaximumDuration > 30*24*time.Hour || !r.ExpiresAt.After(now) || r.ExpiresAt.Sub(now) > r.MaximumDuration {
			return out, errors.New("explicit finite expiry and configured maximum (at most 720 hours) required")
		}
	}
	if r.Action == "issue" {
		if r.DeviceID != "" || (r.Role != "OWNER" && r.Role != "ADMIN") {
			return out, fail("FORBIDDEN")
		}
		if r.UserID == "" {
			r.UserID = weighing.NewID()
			if _, e := tx.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, r.UserID); e != nil {
				return out, e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,$3)`, r.BusinessID, r.UserID, r.Role); e != nil {
				return out, e
			}
		} else {
			if _, e := normalizeID(r.UserID); e != nil {
				return out, e
			}
			var role string
			if e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE business_id=$1 AND user_id=$2 FOR SHARE`, r.BusinessID, r.UserID).Scan(&role); e != nil {
				return out, e
			}
			if role != r.Role {
				return out, fail("FORBIDDEN")
			}
		}
		secret := make([]byte, 32)
		if _, e := rand.Read(secret); e != nil {
			return out, e
		}
		out.Token = hex.EncodeToString(secret)
		hash := sha256.Sum256([]byte(out.Token))
		r.DeviceID = weighing.NewID()
		if _, e := tx.Exec(ctx, `INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)`, r.BusinessID, r.DeviceID, r.UserID, hash[:]); e != nil {
			return out, e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO purchase_device_grants(business_id,device_id,user_id,issued_role,issued_at,expires_at,operator_reference,approval_reference) VALUES($1,$2,$3,$4,clock_timestamp(),$5,$6,$7)`, r.BusinessID, r.DeviceID, r.UserID, r.Role, r.ExpiresAt, r.Operator, r.Approval); e != nil {
			return out, e
		}
	} else if r.Action == "renew" || r.Action == "revoke" {
		if _, e := normalizeID(r.DeviceID); e != nil {
			return out, e
		}
		var role, issued string
		var revoked bool
		if e := tx.QueryRow(ctx, `SELECT m.user_id::text,m.role FROM memberships m JOIN weighing_devices d ON d.business_id=m.business_id AND d.user_id=m.user_id WHERE d.business_id=$1 AND d.id=$2 FOR SHARE OF m`, r.BusinessID, r.DeviceID).Scan(&r.UserID, &role); e != nil {
			return out, e
		}
		if e := tx.QueryRow(ctx, `SELECT revoked FROM weighing_devices WHERE business_id=$1 AND id=$2 FOR SHARE`, r.BusinessID, r.DeviceID).Scan(&revoked); e != nil {
			return out, e
		}
		if e := tx.QueryRow(ctx, `SELECT issued_role FROM purchase_device_grants WHERE business_id=$1 AND device_id=$2 FOR UPDATE`, r.BusinessID, r.DeviceID).Scan(&issued); e != nil {
			return out, e
		}
		if r.Action == "renew" {
			if revoked || role != issued || role != r.Role {
				return out, fail("FORBIDDEN")
			}
			if _, e := tx.Exec(ctx, `UPDATE purchase_device_grants SET expires_at=$3,revoked_at=NULL,operator_reference=$4,approval_reference=$5 WHERE business_id=$1 AND device_id=$2`, r.BusinessID, r.DeviceID, r.ExpiresAt, r.Operator, r.Approval); e != nil {
				return out, e
			}
		} else {
			if _, e := tx.Exec(ctx, `UPDATE purchase_device_grants SET revoked_at=clock_timestamp() WHERE business_id=$1 AND device_id=$2`, r.BusinessID, r.DeviceID); e != nil {
				return out, e
			}
		}
	} else {
		return out, ErrState
	}
	if _, e := tx.Exec(ctx, `INSERT INTO purchase_security_events(business_id,id,device_id,action,operator_reference,approval_reference,expires_at,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.BusinessID, weighing.NewID(), r.DeviceID, r.Action, r.Operator, r.Approval, func() any {
		if r.Action == "revoke" {
			return nil
		}
		return r.ExpiresAt
	}(), r.Reason); e != nil {
		return out, e
	}
	out.BusinessID = r.BusinessID
	out.UserID = r.UserID
	out.DeviceID = r.DeviceID
	out.ExpiresAt = r.ExpiresAt
	return out, nil
}
