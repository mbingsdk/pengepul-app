package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/salesapi"
	"lame.local/backend/internal/supplierfinance"
)

type InstallationRequest struct {
	ID         string `json:"installation_id"`
	Proof      string `json:"proof"`
	BusinessID string `json:"business_id"`
}

func (s Store) RegisterInstallation(ctx context.Context, token, client, csrf string, in InstallationRequest) error {
	if client != "ANDROID" || !validID(in.ID) || len(in.Proof) != 64 || in.BusinessID != "" {
		return ErrInvalid
	}
	if _, e := hex.DecodeString(in.Proof); e != nil {
		return ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, csrf, true)
	if e != nil {
		return e
	}
	if sess.Account.Kind != "TENANT" || !sess.Account.PhoneVerified {
		return ErrAccess
	}
	_, e = tx.Exec(ctx, `INSERT INTO auth_client_installations(id,account_id,proof_hash) VALUES($1,$2,$3) ON CONFLICT(id) DO NOTHING`, in.ID, sess.Account.ID, digest(in.Proof))
	if e != nil {
		return e
	}
	var ok bool
	if e = tx.QueryRow(ctx, `SELECT account_id=$2 AND proof_hash=$3 FROM auth_client_installations WHERE id=$1 FOR SHARE`, in.ID, sess.Account.ID, digest(in.Proof)).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return ErrAccess
	}
	if e = audit(ctx, tx, sess.Account.ID, "INSTALLATION_REGISTERED", in.ID, "Account installation proof; no module grant"); e != nil {
		return e
	}
	return finish(ctx, tx, sess)
}

type EnrollmentGrant struct {
	BusinessID, AccountID, InstallationID, Module, Role, Operator, Approval, Reason string
	Capabilities                                                                    []string
	ExpiresAt                                                                       time.Time
	MaximumDuration                                                                 time.Duration
}

func enrollmentCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, ErrDelivery
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}

// ProvisionAccountDevice is a database-operator CLI boundary. Login cannot invoke
// it. Each module calls its existing provisioner with explicit approval/scopes.
func (s Store) ProvisionAccountDevice(ctx context.Context, r EnrollmentGrant) (string, error) {
	if !validID(r.BusinessID) || !validID(r.AccountID) || !validID(r.InstallationID) || !textValid(r.Reason, 8, 500) || !textValid(r.Operator, 1, 160) || !textValid(r.Approval, 1, 500) {
		return "", ErrInvalid
	}
	aead, e := enrollmentCipher(s.EnrollmentKey)
	if e != nil {
		return "", e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	if e = operator(ctx, tx); e != nil {
		return "", e
	}
	// Use the existing module lock order; authentication does not hold a business
	// lock while waiting for an account lock on any other path.
	var id string
	if e = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&id); e != nil {
		return "", e
	}
	var ok bool
	if e = tx.QueryRow(ctx, `SELECT a.kind='TENANT' AND a.disabled_at IS NULL AND a.phone_verified_at IS NOT NULL AND m.role=$4 FROM auth_accounts a JOIN auth_client_installations i ON i.account_id=a.id JOIN memberships m ON m.user_id=a.id WHERE a.id=$1 AND i.id=$2 AND m.business_id=$3 FOR SHARE OF a,m,i`, r.AccountID, r.InstallationID, r.BusinessID, r.Role).Scan(&ok); e != nil {
		return "", e
	}
	if !ok {
		return "", ErrAccess
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return "", e
	}
	if r.MaximumDuration <= 0 || r.MaximumDuration > 720*time.Hour || !r.ExpiresAt.After(now) || r.ExpiresAt.Sub(now) > r.MaximumDuration {
		return "", ErrInvalid
	}
	var device, credential string
	switch r.Module {
	case "PURCHASE":
		if !slices.Equal(r.Capabilities, []string{"purchase.manage"}) {
			return "", ErrInvalid
		}
		v, err := purchase.Provision(ctx, tx, purchase.GrantRequest{BusinessID: r.BusinessID, UserID: r.AccountID, Role: r.Role, Action: "issue", Operator: r.Operator, Approval: r.Approval, Reason: r.Reason, ExpiresAt: r.ExpiresAt, MaximumDuration: r.MaximumDuration})
		if err != nil {
			return "", err
		}
		device, credential = v.DeviceID, v.Token
	case "FINANCE":
		v, err := supplierfinance.Provision(ctx, tx, supplierfinance.GrantRequest{BusinessID: r.BusinessID, UserID: r.AccountID, Role: r.Role, Action: "issue", Operator: r.Operator, Approval: r.Approval, Reason: r.Reason, Capabilities: r.Capabilities, ExpiresAt: r.ExpiresAt, MaximumDuration: r.MaximumDuration})
		if err != nil {
			return "", err
		}
		device, credential = v.DeviceID, v.Token
	case "INVENTORY":
		v, err := inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: r.BusinessID, UserID: r.AccountID, Role: r.Role, Action: "issue", Operator: r.Operator, Approval: r.Approval, Reason: r.Reason, Capabilities: r.Capabilities, ExpiresAt: r.ExpiresAt, MaximumDuration: r.MaximumDuration})
		if err != nil {
			return "", err
		}
		device, credential = v.DeviceID, v.Token
	case "SALES":
		v, err := salesapi.Provision(ctx, tx, salesapi.GrantRequest{BusinessID: r.BusinessID, UserID: r.AccountID, Role: r.Role, Action: "issue", Operator: r.Operator, Approval: r.Approval, Reason: r.Reason, Capabilities: r.Capabilities, ExpiresAt: r.ExpiresAt, MaximumDuration: r.MaximumDuration})
		if err != nil {
			return "", err
		}
		device, credential = v.DeviceID, v.Token
	case "FIELD":
		if !slices.Contains([]string{"OWNER", "ADMIN", "FIELD_WORKER"}, r.Role) || !slices.Equal(r.Capabilities, []string{"weighing.write"}) {
			return "", ErrInvalid
		}
		device = ID()
		raw := make([]byte, 32)
		if _, e = rand.Read(raw); e != nil {
			return "", e
		}
		credential = hex.EncodeToString(raw)
		if _, e = tx.Exec(ctx, `INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,$4)`, r.BusinessID, device, r.AccountID, digest(credential)); e != nil {
			return "", e
		}
	default:
		return "", ErrInvalid
	}
	id = ID()
	nonce := make([]byte, aead.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return "", e
	}
	encrypted := aead.Seal(nonce, nonce, []byte(credential), []byte(id+":"+r.BusinessID+":"+r.AccountID+":"+r.InstallationID+":"+r.Module))
	if _, e = tx.Exec(ctx, `INSERT INTO auth_device_enrollments(id,business_id,account_id,installation_id,module,device_id,encrypted_token,capabilities,expires_at,reason,operator_reference,approval_reference) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, r.BusinessID, r.AccountID, r.InstallationID, r.Module, device, encrypted, r.Capabilities, r.ExpiresAt, r.Reason, r.Operator, r.Approval); e != nil {
		return "", dbConflict(e)
	}
	if e = audit(ctx, tx, r.AccountID, "DEVICE_ACCESS_PROVISIONED", id, r.Reason); e != nil {
		return "", e
	}
	return id, tx.Commit(ctx)
}

type Enrollment struct {
	ID           string    `json:"id"`
	BusinessID   string    `json:"business_id"`
	AccountID    string    `json:"account_id"`
	DeviceID     string    `json:"device_id"`
	Module       string    `json:"module"`
	Token        string    `json:"token"`
	Capabilities []string  `json:"capabilities"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func (s Store) DeviceAccess(ctx context.Context, token, client, csrf string, in InstallationRequest) ([]Enrollment, error) {
	if client != "ANDROID" || !validID(in.ID) || !validID(in.BusinessID) || len(in.Proof) != 64 {
		return nil, ErrInvalid
	}
	aead, e := enrollmentCipher(s.EnrollmentKey)
	if e != nil {
		return nil, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, csrf, false)
	if e != nil {
		return nil, e
	}
	var ok bool
	e = tx.QueryRow(ctx, `SELECT i.proof_hash=$3 AND a.phone_verified_at IS NOT NULL AND a.kind='TENANT' FROM auth_client_installations i JOIN auth_accounts a ON a.id=i.account_id WHERE i.id=$1 AND i.account_id=$2 FOR SHARE OF i`, in.ID, sess.Account.ID, digest(in.Proof)).Scan(&ok)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && !ok {
		return nil, ErrAccess
	}
	if e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT e.id::text,e.business_id::text,e.account_id::text,e.device_id::text,e.module,e.encrypted_token,e.capabilities,e.expires_at
 FROM auth_device_enrollments e JOIN weighing_devices d ON d.business_id=e.business_id AND d.id=e.device_id
 JOIN memberships m ON m.business_id=e.business_id AND m.user_id=e.account_id
 WHERE e.installation_id=$1 AND e.account_id=$2 AND e.business_id=$3 AND NOT d.revoked AND e.expires_at>clock_timestamp()
 AND (e.module='FIELD' OR m.role IN ('OWNER','ADMIN')) ORDER BY e.module FOR SHARE OF d,m`, in.ID, sess.Account.ID, in.BusinessID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Enrollment{}
	for rows.Next() {
		var v Enrollment
		var raw []byte
		if e = rows.Scan(&v.ID, &v.BusinessID, &v.AccountID, &v.DeviceID, &v.Module, &raw, &v.Capabilities, &v.ExpiresAt); e != nil {
			return nil, e
		}
		if len(raw) < aead.NonceSize() {
			return nil, ErrAccess
		}
		plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(v.ID+":"+v.BusinessID+":"+v.AccountID+":"+in.ID+":"+v.Module))
		if err != nil {
			return nil, ErrAccess
		}
		v.Token = string(plain)
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	liveOut := make([]Enrollment, 0, len(out))
	tables := map[string]string{"PURCHASE": "purchase_device_grants", "FINANCE": "supplier_finance_device_grants", "INVENTORY": "inventory_device_grants", "SALES": "sales_device_grants"}
	for _, v := range out {
		if v.Module != "FIELD" {
			table, known := tables[v.Module]
			if !known {
				return nil, ErrAccess
			}
			var live bool
			e = tx.QueryRow(ctx, "SELECT revoked_at IS NULL AND expires_at>clock_timestamp() AND user_id=$3 FROM "+table+" WHERE business_id=$1 AND device_id=$2 FOR SHARE", v.BusinessID, v.DeviceID, v.AccountID).Scan(&live)
			if errors.Is(e, pgx.ErrNoRows) {
				continue
			}
			if e != nil {
				return nil, e
			}
			if !live {
				continue
			}
		}
		liveOut = append(liveOut, v)
	}
	out = liveOut
	// Existing module capability endpoints remain the authority for grant revocation
	// and scope; never cache a bearer until that endpoint verifies it on Android.
	if e = audit(ctx, tx, sess.Account.ID, "DEVICE_ACCESS_RECOVERED", in.ID, "Same installation proof; original module identities only"); e != nil {
		return nil, e
	}
	for _, v := range out {
		var live bool
		if e = tx.QueryRow(ctx, `SELECT $1::timestamptz>clock_timestamp()`, v.ExpiresAt).Scan(&live); e != nil {
			return nil, e
		}
		if !live {
			return nil, ErrAccess
		}
	}
	if e = finish(ctx, tx, sess); e != nil {
		return nil, e
	}
	return out, nil
}
