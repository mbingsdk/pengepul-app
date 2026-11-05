package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Registration can reserve an unverified identity but cannot create membership.
// A repeated phone request sends proof only to that phone, never updates its identity.
type RegisterRequest struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
}

func (s Store) RegisterAccount(ctx context.Context, in RegisterRequest, client, ip string) (ChallengeResult, error) {
	empty := ChallengeResult{ID: ID(), Delivery: "PENDING"}
	if !textValid(in.Name, 1, 160) || !Phone(in.Phone) {
		return empty, ErrInvalid
	}
	if in.Email != "" {
		var e error
		in.Email, e = Email(in.Email)
		if e != nil {
			return empty, e
		}
	}
	if e := s.limit(ctx, "register:"+ip, 6); e != nil {
		return empty, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	// Serialize normalized contacts across invitations and public registration.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,18272))`, in.Phone); e != nil {
		return empty, e
	}
	var id string
	e = tx.QueryRow(ctx, `SELECT id::text FROM auth_accounts WHERE phone=$1`, in.Phone).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		id = ID()
		if _, e = tx.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, id); e != nil {
			return empty, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO auth_accounts(id,kind,name,phone,email) VALUES($1,'TENANT',$2,$3,NULLIF($4,''))`, id, in.Name, in.Phone, in.Email); e != nil {
			// Do not disclose whether an email is already claimed.
			if errors.Is(dbConflict(e), ErrConflict) {
				if s.Provider == nil || !s.Provider.Available("WHATSAPP") {
					empty.Delivery = "BLOCKED"
				}
				return empty, nil
			}
			return empty, e
		}
		if e = audit(ctx, tx, id, "REGISTRATION_STARTED", id, "Contact proof pending; no membership or operational access"); e != nil {
			return empty, e
		}
	} else if e != nil {
		return empty, e
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return s.Challenge(ctx, ChallengeRequest{Purpose: "REGISTER", Channel: "WHATSAPP", Contact: in.Phone}, "", client, "", ip)
}

type ActivateInvitation struct {
	InvitationID string `json:"invitation_id"`
}

func (s Store) ActivateInvitation(ctx context.Context, token, client, csrf string, in ActivateInvitation) error {
	if !validID(in.InvitationID) {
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
	var business, method string
	var live, activated bool
	e = tx.QueryRow(ctx, `SELECT business_id::text,activation_method,expires_at>clock_timestamp(),EXISTS(SELECT 1 FROM auth_invitation_activations WHERE invitation_id=i.id)
 FROM auth_owner_invitations i WHERE id=$1 AND account_id=$2 FOR UPDATE`, in.InvitationID, sess.Account.ID).Scan(&business, &method, &live, &activated)
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrAccess
	}
	if e != nil {
		return e
	}
	if activated {
		return finish(ctx, tx, sess)
	}
	if !live {
		return ErrConflict
	}
	if method == "EMAIL_PASSWORD" {
		var ready bool
		if e = tx.QueryRow(ctx, `SELECT email_verified_at IS NOT NULL AND password_hash IS NOT NULL FROM auth_accounts WHERE id=$1`, sess.Account.ID).Scan(&ready); e != nil {
			return e
		}
		if !ready {
			return ErrAccess
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')`, business, sess.Account.ID); e != nil {
		return dbConflict(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_invitation_activations(invitation_id,business_id,account_id) VALUES($1,$2,$3)`, in.InvitationID, business, sess.Account.ID); e != nil {
		return e
	}
	if e = audit(ctx, tx, sess.Account.ID, "INVITATION_ACTIVATED", in.InvitationID, "Verified owner; independent module authorization still required"); e != nil {
		return e
	}
	return finish(ctx, tx, sess)
}

type Membership struct {
	BusinessID string `json:"business_id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
}

type MyInvitation struct {
	ID         string `json:"id"`
	BusinessID string `json:"business_id"`
	Name       string `json:"name"`
	Method     string `json:"activation_method"`
	Status     string `json:"status"`
	ExpiresAt  string `json:"expires_at"`
}

func (s Store) MyInvitations(ctx context.Context, token, client string) ([]MyInvitation, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return nil, e
	}
	if sess.Account.Kind != "TENANT" || !sess.Account.PhoneVerified {
		return nil, ErrAccess
	}
	rows, e := tx.Query(ctx, `SELECT i.id::text,i.business_id::text,b.name,i.activation_method,
 CASE WHEN x.invitation_id IS NOT NULL THEN 'ACTIVATED' WHEN i.expires_at<=clock_timestamp() THEN 'EXPIRED' ELSE 'INVITED' END,
 to_char(i.expires_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
 FROM auth_owner_invitations i JOIN businesses b ON b.id=i.business_id LEFT JOIN auth_invitation_activations x ON x.invitation_id=i.id WHERE i.account_id=$1 ORDER BY i.created_at LIMIT 100`, sess.Account.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MyInvitation{}
	for rows.Next() {
		var v MyInvitation
		if e = rows.Scan(&v.ID, &v.BusinessID, &v.Name, &v.Method, &v.Status, &v.ExpiresAt); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if e = finish(ctx, tx, sess); e != nil {
		return nil, e
	}
	return out, nil
}

func (s Store) Memberships(ctx context.Context, token, client string) ([]Membership, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return nil, e
	}
	if sess.Account.Kind != "TENANT" || !sess.Account.PhoneVerified {
		return nil, ErrAccess
	}
	rows, e := tx.Query(ctx, `SELECT m.business_id::text,b.name,m.role FROM memberships m JOIN businesses b ON b.id=m.business_id WHERE user_id=$1 ORDER BY m.business_id`, sess.Account.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Membership{}
	for rows.Next() {
		var m Membership
		if e = rows.Scan(&m.BusinessID, &m.Name, &m.Role); e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if e = finish(ctx, tx, sess); e != nil {
		return nil, e
	}
	return out, nil
}
