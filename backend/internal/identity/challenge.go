package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"

	"github.com/jackc/pgx/v5"
)

// Delivery implementations must not log message bodies or retain OTPs after delivery.
type Delivery interface {
	Available(channel string) bool
	Send(context.Context, string, string, string) error
}
type BlockedDelivery struct{}

func (BlockedDelivery) Available(string) bool                              { return false }
func (BlockedDelivery) Send(context.Context, string, string, string) error { return ErrDelivery }

type ChallengeRequest struct {
	Purpose    string `json:"purpose"`
	Channel    string `json:"channel"`
	Contact    string `json:"contact"`
	ResourceID string `json:"resource_id,omitempty"`
}
type ChallengeResult struct {
	ID       string `json:"challenge_id"`
	Delivery string `json:"delivery"`
}

func (s Store) codeHash(id, code string) []byte {
	h := hmac.New(sha256.New, s.ChallengeKey)
	h.Write([]byte(id + ":" + code))
	return h.Sum(nil)
}
func (s Store) Challenge(ctx context.Context, in ChallengeRequest, token, client, csrf, ip string) (ChallengeResult, error) {
	out := ChallengeResult{ID: ID(), Delivery: "PENDING"}
	if len(s.ChallengeKey) != 32 {
		return out, ErrDelivery
	}
	if in.Purpose != "INVITATION" && in.ResourceID != "" {
		return out, ErrInvalid
	}
	if in.Channel != "EMAIL" && in.Channel != "WHATSAPP" {
		return out, ErrInvalid
	}
	provider := s.Provider
	if provider == nil {
		provider = BlockedDelivery{}
	}
	if !provider.Available(in.Channel) {
		out.Delivery = "BLOCKED"
	}
	if e := s.limit(ctx, "challenge-ip:"+ip, 30); e != nil {
		return out, e
	}
	if in.Purpose == "LOGIN" || in.Purpose == "RESET_PASSWORD" || in.Purpose == "REGISTER" {
		contact := in.Contact
		var e error
		if in.Channel == "EMAIL" {
			contact, e = Email(contact)
			if e != nil {
				return out, nil
			}
		} else if !Phone(contact) {
			return out, nil
		}
		if e = s.limit(ctx, "challenge-contact:"+contact, 6); e != nil {
			return out, e
		}

		in.Contact = contact
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var account, destination string
	var protectedSession Session
	switch in.Purpose {
	case "INVITATION":
		if in.Channel != "WHATSAPP" || !validID(in.ResourceID) {
			return out, ErrInvalid
		}
		e = tx.QueryRow(ctx, `SELECT a.id::text,a.phone FROM auth_owner_invitations i JOIN auth_accounts a ON a.id=i.account_id WHERE i.id=$1 AND i.expires_at>clock_timestamp() AND a.disabled_at IS NULL AND NOT EXISTS(SELECT 1 FROM auth_invitation_activations WHERE invitation_id=i.id) FOR UPDATE OF a`, in.ResourceID).Scan(&account, &destination)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, nil
		}
		if e != nil {
			return out, e
		}
	case "REGISTER":
		if in.Channel != "WHATSAPP" {
			return out, ErrInvalid
		}
		e = tx.QueryRow(ctx, `SELECT id::text,phone FROM auth_accounts WHERE phone=$1 AND kind='TENANT' AND disabled_at IS NULL FOR UPDATE`, in.Contact).Scan(&account, &destination)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, nil
		}
		if e != nil {
			return out, e
		}
	case "LOGIN", "RESET_PASSWORD":
		// A login challenge never verifies an unverified contact implicitly.
		e = tx.QueryRow(ctx, `SELECT id::text,CASE WHEN $2='EMAIL' THEN email ELSE phone END FROM auth_accounts
 WHERE disabled_at IS NULL AND (($2='EMAIL' AND email=$1 AND email_verified_at IS NOT NULL) OR ($2='WHATSAPP' AND phone=$1 AND phone_verified_at IS NOT NULL)) FOR UPDATE`, in.Contact, in.Channel).Scan(&account, &destination)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, nil
		}
		if e != nil {
			return out, e
		}
	case "VERIFY_PHONE", "VERIFY_EMAIL", "STEP_UP", "CHANGE_PHONE":
		sess, err := authorize(ctx, tx, token, client, csrf, true)
		if err != nil {
			return out, err
		}
		protectedSession = sess
		account = sess.Account.ID
		if in.Purpose == "VERIFY_EMAIL" {
			if in.Channel != "EMAIL" || sess.Account.Email == "" {
				return out, ErrInvalid
			}
			destination = sess.Account.Email
		} else {
			if in.Channel != "WHATSAPP" {
				return out, ErrInvalid
			}
			destination = sess.Account.Phone
		}
		if in.Purpose == "STEP_UP" && !sess.Account.PhoneVerified {
			return out, ErrAccess
		}
		if in.Purpose == "CHANGE_PHONE" {
			var fresh bool
			if e = tx.QueryRow(ctx, `SELECT $1::timestamptz>clock_timestamp()-interval '5 minutes'`, sess.stepUp).Scan(&fresh); e != nil || !fresh {
				return out, ErrAccess
			}
			if !Phone(in.Contact) {
				return out, ErrInvalid
			}
			destination = in.Contact
		}
	default:
		return out, ErrInvalid
	}
	var recentID string
	e = tx.QueryRow(ctx, `SELECT id::text FROM auth_challenges WHERE account_id=$1 AND purpose=$2 AND created_at>clock_timestamp()-interval '60 seconds' ORDER BY created_at DESC LIMIT 1`, account, in.Purpose).Scan(&recentID)
	if e == nil {
		out.ID = recentID
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	n, e := rand.Int(rand.Reader, big.NewInt(100000000))
	if e != nil {
		return out, e
	}
	code := fmt.Sprintf("%08d", n.Int64())
	// Superseding a code is explicit and never silently revives an expired code.
	if _, e = tx.Exec(ctx, `UPDATE auth_challenges SET consumed_at=clock_timestamp() WHERE account_id=$1 AND purpose=$2 AND consumed_at IS NULL`, account, in.Purpose); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_challenges(id,account_id,purpose,channel,destination,code_hash,expires_at,delivery,invitation_id) VALUES($1,$2,$3,$4,$5,$6,clock_timestamp()+interval '5 minutes',$7,NULLIF($8,'')::uuid)`, out.ID, account, in.Purpose, in.Channel, destination, s.codeHash(out.ID, code), out.Delivery, in.ResourceID); e != nil {
		return out, e
	}
	if e = audit(ctx, tx, account, "CHALLENGE_REQUESTED", out.ID, in.Purpose); e != nil {
		return out, e
	}
	if protectedSession.ID != "" {
		e = finish(ctx, tx, protectedSession)
	} else {
		e = tx.Commit(ctx)
	}
	if e != nil {
		return out, e
	}
	// External delivery is outside the transaction; failure cannot undo the account.
	status := "SENT"
	if out.Delivery == "BLOCKED" {
		status = "BLOCKED"
	} else if e = provider.Send(ctx, in.Channel, destination, code); e != nil {
		status = "FAILED"
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_challenges SET delivery=$2 WHERE id=$1`, out.ID, status); e != nil {
		return out, e
	}
	return out, nil // Deliberately generic across known/unknown contacts and delivery outcomes.
}

type VerifyRequest struct {
	ID       string `json:"challenge_id"`
	Code     string `json:"code"`
	Password string `json:"password,omitempty"`
}

func (s Store) Verify(ctx context.Context, in VerifyRequest, token, client, csrf, ip string) (*Session, error) {
	if !validID(in.ID) || len(in.Code) != 8 {
		return nil, ErrAccess
	}
	if e := s.limit(ctx, "verify-ip:"+ip, 40); e != nil {
		return nil, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var account, purpose, channel, destination string
	var hash []byte
	var valid bool
	e = tx.QueryRow(ctx, `SELECT account_id::text FROM auth_challenges WHERE id=$1`, in.ID).Scan(&account)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, ErrAccess
	}
	if e != nil {
		return nil, e
	}
	var disabled bool
	if e = tx.QueryRow(ctx, `SELECT disabled_at IS NOT NULL FROM auth_accounts WHERE id=$1 FOR UPDATE`, account).Scan(&disabled); e != nil {
		return nil, e
	}
	if disabled {
		return nil, ErrAccess
	}
	e = tx.QueryRow(ctx, `SELECT purpose,channel,destination,code_hash,attempts<5 AND consumed_at IS NULL AND expires_at>clock_timestamp() AND delivery='SENT' FROM auth_challenges WHERE id=$1 FOR UPDATE`, in.ID).Scan(&purpose, &channel, &destination, &hash, &valid)
	if e != nil {
		return nil, e
	}
	if !valid {
		return nil, ErrAccess
	}
	if !equalHash(hash, s.codeHash(in.ID, in.Code)) {
		if _, e = tx.Exec(ctx, `UPDATE auth_challenges SET attempts=attempts+1 WHERE id=$1`, in.ID); e != nil {
			return nil, e
		}
		if e = audit(ctx, tx, account, "CHALLENGE_DENIED", in.ID, "Incorrect code"); e != nil {
			return nil, e
		}
		if e = tx.Commit(ctx); e != nil {
			return nil, e
		}
		return nil, ErrAccess
	}
	var sess Session
	if purpose != "LOGIN" && purpose != "RESET_PASSWORD" && purpose != "INVITATION" && purpose != "REGISTER" {
		sess, e = authorize(ctx, tx, token, client, csrf, true)
		if e != nil || sess.Account.ID != account {
			return nil, ErrAccess
		}
	}
	var result *Session
	switch purpose {
	case "REGISTER", "INVITATION":
		if purpose == "INVITATION" {
			var live bool
			if e = tx.QueryRow(ctx, `SELECT i.expires_at>clock_timestamp() AND i.account_id=$2 FROM auth_owner_invitations i JOIN auth_challenges c ON c.invitation_id=i.id WHERE c.id=$1`, in.ID, account).Scan(&live); e != nil || !live {
				return nil, ErrAccess
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE auth_accounts SET phone_verified_at=COALESCE(phone_verified_at,clock_timestamp()) WHERE id=$1 AND kind='TENANT' AND phone=$2`, account, destination)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrAccess
		}
		created, err := newSession(ctx, tx, account, client, nil)
		if err != nil {
			return nil, err
		}
		result = &created
	case "VERIFY_PHONE":
		tag, err := tx.Exec(ctx, `UPDATE auth_accounts SET phone_verified_at=clock_timestamp() WHERE id=$1 AND phone=$2`, account, destination)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrAccess
		}
	case "VERIFY_EMAIL":
		if in.Password != "" {
			hash, err := HashPassword(in.Password)
			if err != nil {
				return nil, err
			}
			// Contact proof can establish an initial password, never silently replace one.
			tag, err := tx.Exec(ctx, `UPDATE auth_accounts SET password_hash=$2 WHERE id=$1 AND password_hash IS NULL`, account, hash)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrConflict
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE auth_accounts SET email_verified_at=clock_timestamp() WHERE id=$1 AND email=$2`, account, destination)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrAccess
		}
	case "CHANGE_PHONE":
		// Recheck original contact step-up at consumption, not only at challenge issuance.
		var fresh bool
		if e = tx.QueryRow(ctx, `SELECT COALESCE($1::timestamptz>clock_timestamp()-interval '5 minutes',false)`, sess.stepUp).Scan(&fresh); e != nil || !fresh {
			return nil, ErrAccess
		}
		if _, e = tx.Exec(ctx, `UPDATE auth_accounts SET phone=$2,phone_verified_at=clock_timestamp() WHERE id=$1`, account, destination); e != nil {
			return nil, ErrConflict
		}
		if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE account_id=$1`, account); e != nil {
			return nil, e
		}
	case "STEP_UP":
		var current bool
		if e = tx.QueryRow(ctx, `SELECT phone=$2 AND phone_verified_at IS NOT NULL FROM auth_accounts WHERE id=$1`, account, destination).Scan(&current); e != nil || !current {
			return nil, ErrAccess
		}
		if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET step_up_at=clock_timestamp() WHERE id=$1`, sess.ID); e != nil {
			return nil, e
		}
	case "RESET_PASSWORD":
		hash, e := HashPassword(in.Password)
		if e != nil {
			return nil, e
		}
		var eligible bool
		if e = tx.QueryRow(ctx, `SELECT email IS NOT NULL AND (($3='EMAIL' AND email=$2 AND email_verified_at IS NOT NULL) OR ($3='WHATSAPP' AND phone=$2 AND phone_verified_at IS NOT NULL)) FROM auth_accounts WHERE id=$1`, account, destination, channel).Scan(&eligible); e != nil || !eligible {
			return nil, ErrAccess
		}
		if _, e = tx.Exec(ctx, `UPDATE auth_accounts SET password_hash=$2 WHERE id=$1`, account, hash); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE account_id=$1`, account); e != nil {
			return nil, e
		}
	case "LOGIN":
		var eligible bool
		if e = tx.QueryRow(ctx, `SELECT ($3='EMAIL' AND email=$2 AND email_verified_at IS NOT NULL) OR ($3='WHATSAPP' AND phone=$2 AND phone_verified_at IS NOT NULL) FROM auth_accounts WHERE id=$1`, account, destination, channel).Scan(&eligible); e != nil || !eligible {
			return nil, ErrAccess
		}
		created, err := newSession(ctx, tx, account, client, nil)
		if err != nil {
			return nil, err
		}
		result = &created
	default:
		return nil, ErrInvalid
	}
	if _, e = tx.Exec(ctx, `UPDATE auth_challenges SET consumed_at=clock_timestamp() WHERE id=$1`, in.ID); e != nil {
		return nil, e
	}
	if e = audit(ctx, tx, account, "CHALLENGE_ACCEPTED", in.ID, purpose); e != nil {
		return nil, e
	}
	var live bool
	if e = tx.QueryRow(ctx, `SELECT expires_at>clock_timestamp() FROM auth_challenges WHERE id=$1`, in.ID).Scan(&live); e != nil {
		return nil, e
	}
	if !live {
		return nil, ErrAccess
	}
	if sess.ID != "" {
		e = finish(ctx, tx, sess)
	} else {
		e = tx.Commit(ctx)
	}
	return result, e
}
