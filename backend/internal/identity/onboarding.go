package identity

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type CreateTenant struct {
	OperationID      string `json:"operation_id"`
	Name             string `json:"name"`
	Timezone         string `json:"timezone"`
	OwnerName        string `json:"owner_name"`
	Phone            string `json:"phone"`
	Email            string `json:"email"`
	ActivationMethod string `json:"activation_method"`
	Reason           string `json:"reason"`
}
type OnboardingReceipt struct {
	OperationID   string    `json:"operation_id"`
	BusinessID    string    `json:"business_id,omitempty"`
	AccountID     string    `json:"account_id,omitempty"`
	InvitationID  string    `json:"invitation_id,omitempty"`
	ApplicationID string    `json:"application_id,omitempty"`
	Status        string    `json:"status"`
	RecordedAt    time.Time `json:"recorded_at"`
}

func textValid(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func timezoneValid(v string) bool {
	if len(v) > 80 || v == "Local" || v == "" {
		return false
	}
	_, e := time.LoadLocation(v)
	return e == nil
}
func dbConflict(e error) error {
	var p *pgconn.PgError
	if errors.As(e, &p) && p.Code == "23505" {
		return ErrConflict
	}
	return e
}
func platformWrite(ctx context.Context, tx pgx.Tx, token, client, csrf string, scopes ...string) (Session, error) {
	sess, e := authorize(ctx, tx, token, client, csrf, true)
	if e != nil {
		return Session{}, e
	}
	if sess.Account.Kind != "PLATFORM_OWNER" || !sess.Account.PhoneVerified || !sess.Account.EmailVerified {
		return Session{}, ErrAccess
	}
	for _, scope := range scopes {
		if !slices.Contains(sess.Account.Permissions, scope) {
			return Session{}, ErrAccess
		}
	}
	var fresh bool
	if e = tx.QueryRow(ctx, `SELECT COALESCE($1::timestamptz>clock_timestamp()-interval '5 minutes',false)`, sess.stepUp).Scan(&fresh); e != nil {
		return Session{}, e
	}
	if !fresh {
		return Session{}, ErrStepUp
	}
	return sess, nil
}

var ErrStepUp = errors.New("fresh contact verification required")

func (s Store) OnboardingReceipt(ctx context.Context, token, client, id string) (OnboardingReceipt, error) {
	var empty OnboardingReceipt
	if !validID(id) {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return empty, e
	}
	var kind string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT kind,result FROM auth_onboarding_operations WHERE operation_id=$1 AND actor_id=$2`, id, sess.Account.ID).Scan(&kind, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	scopes := map[string][]string{"CREATE_TENANT": {"platform.tenants.create", "platform.owners.invite"}, "RESEND_INVITATION": {"platform.owners.invite"}, "DECIDE": {"platform.applications.review"}}
	for _, scope := range scopes[kind] {
		if sess.Account.Kind != "PLATFORM_OWNER" || !slices.Contains(sess.Account.Permissions, scope) {
			return empty, ErrAccess
		}
	}
	var out OnboardingReceipt
	if e = json.Unmarshal(raw, &out); e != nil {
		return empty, e
	}
	if e = finish(ctx, tx, sess); e != nil {
		return empty, e
	}
	return out, nil
}

var ErrNotFound = errors.New("operation not found for this account")

func finishPlatformWrite(ctx context.Context, tx pgx.Tx, sess Session) error {
	var fresh bool
	if e := tx.QueryRow(ctx, `SELECT COALESCE($1::timestamptz>clock_timestamp()-interval '5 minutes',false)`, sess.stepUp).Scan(&fresh); e != nil {
		return e
	}
	if !fresh {
		return ErrStepUp
	}
	return finish(ctx, tx, sess)
}

// The caller holds the actor account lock. A globally unique operation ID also
// rejects accidental cross-actor reuse; failed transactions never leave a receipt.
func replay(ctx context.Context, tx pgx.Tx, actor, id, kind string, in any) (OnboardingReceipt, []byte, bool, error) {
	var out OnboardingReceipt
	b, e := json.Marshal(in)
	if e != nil {
		return out, nil, false, e
	}
	hash := digest(string(b))
	var oldActor, oldKind string
	var oldHash, result []byte
	e = tx.QueryRow(ctx, `SELECT actor_id::text,kind,payload_hash,result FROM auth_onboarding_operations WHERE operation_id=$1`, id).Scan(&oldActor, &oldKind, &oldHash, &result)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, hash, false, nil
	}
	if e != nil {
		return out, nil, false, e
	}
	if oldActor != actor || oldKind != kind || !equalHash(hash, oldHash) {
		return out, nil, false, ErrConflict
	}
	e = json.Unmarshal(result, &out)
	return out, hash, true, e
}
func record(ctx context.Context, tx pgx.Tx, sess Session, kind string, hash []byte, out *OnboardingReceipt) error {
	if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.RecordedAt); e != nil {
		return e
	}
	// PostgreSQL may use the connection's local zone; persisted and replayed
	// receipts use one UTC representation, independent of host configuration.
	out.RecordedAt = out.RecordedAt.UTC()
	b, e := json.Marshal(out)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_onboarding_operations(operation_id,actor_id,kind,payload_hash,business_id,result) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6)`, out.OperationID, sess.Account.ID, kind, hash, out.BusinessID, b); e != nil {
		return dbConflict(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO auth_security_events(account_id,business_id,action,target_id,reason) VALUES($1,NULLIF($2,'')::uuid,$3,$4,'Explicit onboarding operation; no module access or cutover')`, sess.Account.ID, out.BusinessID, kind, out.OperationID)
	return e
}
func (s Store) CreateTenant(ctx context.Context, token, client, csrf string, in CreateTenant) (OnboardingReceipt, error) {
	var empty OnboardingReceipt
	if !validID(in.OperationID) || !textValid(in.Name, 1, 160) || !textValid(in.OwnerName, 1, 160) || !textValid(in.Reason, 8, 500) || !Phone(in.Phone) || !timezoneValid(in.Timezone) {
		return empty, ErrInvalid
	}
	if in.Email != "" {
		var e error
		in.Email, e = Email(in.Email)
		if e != nil {
			return empty, e
		}
	}
	if in.ActivationMethod != "WHATSAPP_OTP" && in.ActivationMethod != "EMAIL_PASSWORD" || in.ActivationMethod == "EMAIL_PASSWORD" && in.Email == "" {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := platformWrite(ctx, tx, token, client, csrf, "platform.tenants.create", "platform.owners.invite")
	if e != nil {
		return empty, e
	}
	out, hash, found, e := replay(ctx, tx, sess.Account.ID, in.OperationID, "CREATE_TENANT", in)
	if e != nil {
		return empty, e
	}
	if found {
		return out, finishPlatformWrite(ctx, tx, sess)
	}
	out = OnboardingReceipt{OperationID: in.OperationID, BusinessID: ID(), AccountID: ID(), InvitationID: ID(), Status: "INVITED"}
	if _, e = tx.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, out.AccountID); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_accounts(id,kind,name,phone,email) VALUES($1,'TENANT',$2,$3,NULLIF($4,''))`, out.AccountID, in.OwnerName, in.Phone, in.Email); e != nil {
		return empty, dbConflict(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO businesses(id,name,timezone) VALUES($1,$2,$3)`, out.BusinessID, in.Name, in.Timezone); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_owner_invitations(id,business_id,account_id,invited_by,activation_method,reason) VALUES($1,$2,$3,$4,$5,$6)`, out.InvitationID, out.BusinessID, out.AccountID, sess.Account.ID, in.ActivationMethod, in.Reason); e != nil {
		return empty, e
	}
	if e = record(ctx, tx, sess, "CREATE_TENANT", hash, &out); e != nil {
		return empty, e
	}
	if e = finishPlatformWrite(ctx, tx, sess); e != nil {
		return empty, e
	}
	return out, nil
}

type Invitation struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	AccountID  string    `json:"account_id"`
	Name       string    `json:"owner_name"`
	Phone      string    `json:"phone"`
	Email      string    `json:"email"`
	Method     string    `json:"activation_method"`
	Status     string    `json:"status"`
	Delivery   string    `json:"delivery"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func (s Store) Invitations(ctx context.Context, token, client, business string) ([]Invitation, error) {
	if !validID(business) {
		return nil, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return nil, e
	}
	if sess.Account.Kind != "PLATFORM_OWNER" || !slices.Contains(sess.Account.Permissions, "platform.tenants.read") {
		return nil, ErrAccess
	}
	rows, e := tx.Query(ctx, `SELECT i.id::text,i.business_id::text,i.account_id::text,a.name,a.phone,COALESCE(a.email,''),i.activation_method,
 CASE WHEN x.invitation_id IS NOT NULL THEN 'ACTIVATED' WHEN i.expires_at<=clock_timestamp() THEN 'EXPIRED' ELSE 'INVITED' END,
 COALESCE((SELECT delivery FROM auth_challenges c WHERE c.invitation_id=i.id ORDER BY c.created_at DESC LIMIT 1),'NOT_SENT'),i.expires_at
 FROM auth_owner_invitations i JOIN auth_accounts a ON a.id=i.account_id LEFT JOIN auth_invitation_activations x ON x.invitation_id=i.id
 WHERE i.business_id=$1 ORDER BY i.created_at,i.id`, business)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Invitation{}
	for rows.Next() {
		var v Invitation
		if e = rows.Scan(&v.ID, &v.BusinessID, &v.AccountID, &v.Name, &v.Phone, &v.Email, &v.Method, &v.Status, &v.Delivery, &v.ExpiresAt); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if e = audit(ctx, tx, sess.Account.ID, "INVITATIONS_READ", business, "Explicit platform directory permission"); e != nil {
		return nil, e
	}
	if e = finish(ctx, tx, sess); e != nil {
		return nil, e
	}
	return out, nil
}

type ResendInvitation struct {
	OperationID  string `json:"operation_id"`
	InvitationID string `json:"invitation_id"`
	Reason       string `json:"reason"`
}

func (s Store) ResendInvitation(ctx context.Context, token, client, csrf string, in ResendInvitation) (OnboardingReceipt, error) {
	var empty OnboardingReceipt
	if !validID(in.OperationID) || !validID(in.InvitationID) || !textValid(in.Reason, 8, 500) {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := platformWrite(ctx, tx, token, client, csrf, "platform.owners.invite")
	if e != nil {
		return empty, e
	}
	out, hash, found, e := replay(ctx, tx, sess.Account.ID, in.OperationID, "RESEND_INVITATION", in)
	if e != nil {
		return empty, e
	}
	if !found {
		out = OnboardingReceipt{OperationID: in.OperationID, InvitationID: in.InvitationID, Status: "INVITATION_DELIVERY_REQUESTED"}
		e = tx.QueryRow(ctx, `SELECT business_id::text,account_id::text FROM auth_owner_invitations WHERE id=$1 AND expires_at>clock_timestamp() AND NOT EXISTS(SELECT 1 FROM auth_invitation_activations WHERE invitation_id=$1)`, in.InvitationID).Scan(&out.BusinessID, &out.AccountID)
		if errors.Is(e, pgx.ErrNoRows) {
			return empty, ErrConflict
		}
		if e != nil {
			return empty, e
		}
		if e = record(ctx, tx, sess, "RESEND_INVITATION", hash, &out); e != nil {
			return empty, e
		}
		if e = audit(ctx, tx, sess.Account.ID, "INVITATION_RESEND", in.InvitationID, in.Reason); e != nil {
			return empty, e
		}
	}
	if e = finishPlatformWrite(ctx, tx, sess); e != nil {
		return empty, e
	}
	// Receipt records intent, not successful delivery. Retry can recover this intent.
	_, e = s.Challenge(ctx, ChallengeRequest{Purpose: "INVITATION", Channel: "WHATSAPP", ResourceID: in.InvitationID}, "", client, "", "invitation:"+sess.Account.ID)
	if e != nil && !errors.Is(e, ErrLimited) {
		return out, e
	}
	return out, nil
}

type ApplyBusiness struct {
	OperationID string `json:"operation_id"`
	Name        string `json:"name"`
	Timezone    string `json:"timezone"`
}

func (s Store) ApplyBusiness(ctx context.Context, token, client, csrf string, in ApplyBusiness) (OnboardingReceipt, error) {
	var empty OnboardingReceipt
	if !validID(in.OperationID) || !textValid(in.Name, 1, 160) || !timezoneValid(in.Timezone) {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, csrf, true)
	if e != nil {
		return empty, e
	}
	if sess.Account.Kind != "TENANT" || !sess.Account.PhoneVerified || sess.Account.Email != "" && !sess.Account.EmailVerified {
		return empty, ErrAccess
	}
	out, hash, found, e := replay(ctx, tx, sess.Account.ID, in.OperationID, "APPLY", in)
	if e != nil {
		return empty, e
	}
	if found {
		return out, finish(ctx, tx, sess)
	}
	out = OnboardingReceipt{OperationID: in.OperationID, ApplicationID: ID(), AccountID: sess.Account.ID, Status: "PENDING"}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_business_applications(id,account_id,business_name,timezone) VALUES($1,$2,$3,$4)`, out.ApplicationID, sess.Account.ID, in.Name, in.Timezone); e != nil {
		return empty, dbConflict(e)
	}
	if e = record(ctx, tx, sess, "APPLY", hash, &out); e != nil {
		return empty, e
	}
	if e = finish(ctx, tx, sess); e != nil {
		return empty, e
	}
	return out, nil
}

type DecideApplication struct {
	OperationID   string `json:"operation_id"`
	ApplicationID string `json:"application_id"`
	Decision      string `json:"decision"`
	Reason        string `json:"reason"`
}

func (s Store) DecideApplication(ctx context.Context, token, client, csrf string, in DecideApplication) (OnboardingReceipt, error) {
	var empty OnboardingReceipt
	if !validID(in.OperationID) || !validID(in.ApplicationID) || !textValid(in.Reason, 8, 500) || (in.Decision != "APPROVED" && in.Decision != "REJECTED") {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	scopes := []string{"platform.applications.review"}
	if in.Decision == "APPROVED" {
		scopes = append(scopes, "platform.tenants.create", "platform.owners.invite")
	}
	sess, e := platformWrite(ctx, tx, token, client, csrf, scopes...)
	if e != nil {
		return empty, e
	}
	out, hash, found, e := replay(ctx, tx, sess.Account.ID, in.OperationID, "DECIDE", in)
	if e != nil {
		return empty, e
	}
	if found {
		return out, finishPlatformWrite(ctx, tx, sess)
	}
	var account, name, zone string
	e = tx.QueryRow(ctx, `SELECT account_id::text,business_name,timezone FROM auth_business_applications WHERE id=$1 FOR UPDATE`, in.ApplicationID).Scan(&account, &name, &zone)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrInvalid
	}
	if e != nil {
		return empty, e
	}
	var decided bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_application_decisions WHERE application_id=$1)`, in.ApplicationID).Scan(&decided); e != nil {
		return empty, e
	}
	if decided {
		return empty, ErrConflict
	}
	var eligible bool
	if e = tx.QueryRow(ctx, `SELECT kind='TENANT' AND disabled_at IS NULL AND phone_verified_at IS NOT NULL AND (email IS NULL OR email_verified_at IS NOT NULL) FROM auth_accounts WHERE id=$1 FOR SHARE`, account).Scan(&eligible); e != nil {
		return empty, e
	}
	if !eligible {
		return empty, ErrAccess
	}
	out = OnboardingReceipt{OperationID: in.OperationID, ApplicationID: in.ApplicationID, AccountID: account, Status: in.Decision}
	if in.Decision == "APPROVED" {
		out.BusinessID = ID()
		if _, e = tx.Exec(ctx, `INSERT INTO businesses(id,name,timezone) VALUES($1,$2,$3)`, out.BusinessID, name, zone); e != nil {
			return empty, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')`, out.BusinessID, account); e != nil {
			return empty, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_application_decisions(application_id,operator_id,decision,reason,business_id) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid)`, in.ApplicationID, sess.Account.ID, in.Decision, in.Reason, out.BusinessID); e != nil {
		return empty, dbConflict(e)
	}
	if e = record(ctx, tx, sess, "DECIDE", hash, &out); e != nil {
		return empty, e
	}
	if e = finishPlatformWrite(ctx, tx, sess); e != nil {
		return empty, e
	}
	return out, nil
}

type Application struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"account_id"`
	Name        string    `json:"name"`
	OwnerName   string    `json:"owner_name"`
	Timezone    string    `json:"timezone"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	BusinessID  string    `json:"business_id"`
	SubmittedAt time.Time `json:"submitted_at"`
}
type ApplicationPage struct {
	Items      []Application `json:"items"`
	NextCursor string        `json:"next_cursor"`
}

func (s Store) Applications(ctx context.Context, token, client, cursor string, platform bool) (ApplicationPage, error) {
	empty := ApplicationPage{Items: []Application{}}
	if cursor != "" && !validID(cursor) {
		return empty, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return empty, e
	}
	if platform && (sess.Account.Kind != "PLATFORM_OWNER" || !slices.Contains(sess.Account.Permissions, "platform.applications.review")) {
		return empty, ErrAccess
	}
	rows, e := tx.Query(ctx, `SELECT a.id::text,a.account_id::text,a.business_name,u.name,a.timezone,COALESCE(d.decision,'PENDING'),COALESCE(d.reason,''),COALESCE(d.business_id::text,''),a.submitted_at
 FROM auth_business_applications a JOIN auth_accounts u ON u.id=a.account_id LEFT JOIN auth_application_decisions d ON d.application_id=a.id
 WHERE ($1 OR a.account_id=$2) AND (NULLIF($3,'')::uuid IS NULL OR a.id>NULLIF($3,'')::uuid) ORDER BY a.id LIMIT 26`, platform, sess.Account.ID, cursor)
	if e != nil {
		return empty, e
	}
	defer rows.Close()
	out := empty
	for rows.Next() {
		var a Application
		if e = rows.Scan(&a.ID, &a.AccountID, &a.Name, &a.OwnerName, &a.Timezone, &a.Status, &a.Reason, &a.BusinessID, &a.SubmittedAt); e != nil {
			return empty, e
		}
		out.Items = append(out.Items, a)
	}
	if e = rows.Err(); e != nil {
		return empty, e
	}
	rows.Close()
	if len(out.Items) > 25 {
		out.Items = out.Items[:25]
		out.NextCursor = out.Items[24].ID
	}
	if e = audit(ctx, tx, sess.Account.ID, "APPLICATIONS_READ", "", "Authorized application status view"); e != nil {
		return empty, e
	}
	if e = finish(ctx, tx, sess); e != nil {
		return empty, e
	}
	return out, nil
}
