package identity

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool          *pgxpool.Pool
	Provider      Delivery
	ChallengeKey  []byte
	EnrollmentKey []byte
}
type Account struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Name          string   `json:"name"`
	Email         string   `json:"email"`
	Phone         string   `json:"phone"`
	EmailVerified bool     `json:"email_verified"`
	PhoneVerified bool     `json:"phone_verified"`
	Permissions   []string `json:"permissions"`
}
type Session struct {
	Account Account   `json:"account"`
	ID      string    `json:"session_id"`
	Expires time.Time `json:"expires_at"`
	CSRF    string    `json:"csrf,omitempty"`
	Token   string    `json:"-"`
	client  string
	stepUp  *time.Time
}

func audit(ctx context.Context, tx pgx.Tx, account, action, target, reason string) error {
	_, e := tx.Exec(ctx, `INSERT INTO auth_security_events(account_id,action,target_id,reason) VALUES(NULLIF($1,'')::uuid,$2,NULLIF($3,'')::uuid,$4)`, account, action, target, reason)
	return e
}
func operator(ctx context.Context, tx pgx.Tx) error {
	var ok bool
	e := tx.QueryRow(ctx, `SELECT r.rolsuper OR pg_has_role(current_user,c.relowner,'USAGE') FROM pg_roles r JOIN pg_class c ON c.oid='auth_accounts'::regclass WHERE r.rolname=current_user`).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return ErrAccess
	}
	return nil
}

// Bootstrap is deliberately reachable only through the database-operator CLI.
func (s Store) Bootstrap(ctx context.Context, email, phone, password string) (string, error) {
	email, e := Email(email)
	if e != nil || !Phone(phone) {
		return "", ErrInvalid
	}
	hash, e := HashPassword(password)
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
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(18271,1)`); e != nil {
		return "", e
	}
	var n int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM auth_accounts WHERE kind='PLATFORM_OWNER'`).Scan(&n); e != nil {
		return "", e
	}
	if n != 0 {
		return "", ErrConflict
	}
	id := ID()
	if _, e = tx.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, id); e != nil {
		return "", e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO auth_accounts(id,kind,name,email,phone,password_hash) VALUES($1,'PLATFORM_OWNER','Pemilik Platform',$2,$3,$4)`, id, email, phone, hash); e != nil {
		return "", e
	}
	for _, scope := range []string{"platform.tenants.read", "platform.tenants.create", "platform.owners.invite", "platform.applications.review"} {
		if _, e = tx.Exec(ctx, `INSERT INTO auth_permissions(account_id,permission) VALUES($1,$2)`, id, scope); e != nil {
			return "", e
		}
	}
	if e = audit(ctx, tx, id, "PLATFORM_OWNER_BOOTSTRAPPED", id, "Database operator bootstrap; contacts still require independent verification; onboarding permissions only"); e != nil {
		return "", e
	}
	return id, tx.Commit(ctx)
}
func (s Store) BootstrapStatus(ctx context.Context) (Account, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Account{}, e
	}
	defer tx.Rollback(ctx)
	if e = operator(ctx, tx); e != nil {
		return Account{}, e
	}
	var a Account
	e = tx.QueryRow(ctx, `SELECT id::text,kind,name,COALESCE(email,''),phone,email_verified_at IS NOT NULL,phone_verified_at IS NOT NULL FROM auth_accounts WHERE kind='PLATFORM_OWNER'`).Scan(&a.ID, &a.Kind, &a.Name, &a.Email, &a.Phone, &a.EmailVerified, &a.PhoneVerified)
	return a, e
}
func (s Store) Disable(ctx context.Context, id, reason string) error {
	if !validID(id) || len(strings.TrimSpace(reason)) < 8 || len(reason) > 500 {
		return ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = operator(ctx, tx); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE auth_accounts SET disabled_at=COALESCE(disabled_at,clock_timestamp()) WHERE id=$1`, id)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalid
	}
	if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE account_id=$1`, id); e != nil {
		return e
	}
	if e = audit(ctx, tx, id, "ACCOUNT_DISABLED", id, reason); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// Fixed database windows work across processes; rejected attempts do not roll back the counter.
func (s Store) limit(ctx context.Context, key string, max int) error {
	var count int
	e := s.Pool.QueryRow(ctx, `INSERT INTO auth_rate_limits(key_hash,attempts) VALUES($1,1)
 ON CONFLICT(key_hash) DO UPDATE SET
 attempts=CASE WHEN auth_rate_limits.window_started_at<clock_timestamp()-interval '10 minutes' THEN 1 ELSE LEAST(auth_rate_limits.attempts+1,1000000) END,
 window_started_at=CASE WHEN auth_rate_limits.window_started_at<clock_timestamp()-interval '10 minutes' THEN clock_timestamp() ELSE auth_rate_limits.window_started_at END RETURNING attempts`, digest(key)).Scan(&count)
	if e != nil {
		return e
	}
	if count > max {
		return ErrLimited
	}
	return nil
}

const dummyHash = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (s Store) Login(ctx context.Context, email, password, client, ip string) (Session, error) {
	if client != "WEB" && client != "ANDROID" {
		return Session{}, ErrInvalid
	}
	if e := s.limit(ctx, "login-ip:"+ip, 40); e != nil {
		return Session{}, e
	}
	normalized, e := Email(email)
	if e != nil {
		normalized = "invalid"
	}
	if e = s.limit(ctx, "login-email:"+normalized, 10); e != nil {
		return Session{}, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Session{}, e
	}
	defer tx.Rollback(ctx)
	var id, hash, kind string
	var disabled, verified bool
	e = tx.QueryRow(ctx, `SELECT id::text,COALESCE(password_hash,''),kind,disabled_at IS NOT NULL,email_verified_at IS NOT NULL FROM auth_accounts WHERE email=$1 FOR UPDATE`, normalized).Scan(&id, &hash, &kind, &disabled, &verified)
	if errors.Is(e, pgx.ErrNoRows) {
		hash = dummyHash
	} else if e != nil {
		return Session{}, e
	}
	hasPassword := hash != ""
	if !hasPassword {
		hash = dummyHash
	}
	valid := CheckPassword(password, hash) && hasPassword
	// Bootstrap can sign in only to verify contacts; tenant password login needs verified email.
	if !valid || id == "" || disabled || (kind != "PLATFORM_OWNER" && !verified) {
		if e = audit(ctx, tx, "", "LOGIN_DENIED", "", "Invalid credentials or account state"); e != nil {
			return Session{}, e
		}
		if e = tx.Commit(ctx); e != nil {
			return Session{}, e
		}
		return Session{}, ErrAccess
	}
	out, e := newSession(ctx, tx, id, client, nil)
	if e != nil {
		return Session{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Session{}, e
	}
	return out, nil
}
func newSession(ctx context.Context, tx pgx.Tx, account, client string, stepUp *time.Time) (Session, error) {
	out := Session{ID: ID(), Token: secret(), client: client}
	out.Account.ID = account
	out.CSRF = csrfToken(out.Token)
	e := tx.QueryRow(ctx, `INSERT INTO auth_sessions(id,account_id,token_hash,csrf_hash,client,created_at,expires_at,step_up_at)
 VALUES($1,$2,$3,$4,$5,statement_timestamp(),statement_timestamp()+interval '8 hours',$6) RETURNING expires_at`, out.ID, account, digest(out.Token), digest(out.CSRF), client, stepUp).Scan(&out.Expires)
	if e != nil {
		return Session{}, e
	}
	if e = loadAccount(ctx, tx, &out.Account); e != nil {
		return Session{}, e
	}
	if e = audit(ctx, tx, account, "SESSION_CREATED", out.ID, "Authenticated session; no module grants issued"); e != nil {
		return Session{}, e
	}
	return out, nil
}
func loadAccount(ctx context.Context, tx pgx.Tx, a *Account) error {
	e := tx.QueryRow(ctx, `SELECT kind,name,COALESCE(email,''),phone,email_verified_at IS NOT NULL,phone_verified_at IS NOT NULL FROM auth_accounts WHERE id=$1 AND disabled_at IS NULL FOR SHARE`, a.ID).Scan(&a.Kind, &a.Name, &a.Email, &a.Phone, &a.EmailVerified, &a.PhoneVerified)
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrAccess
	}
	if e != nil {
		return e
	}
	a.Permissions = []string{}
	rows, e := tx.Query(ctx, `SELECT permission FROM auth_permissions WHERE account_id=$1 AND revoked_at IS NULL ORDER BY permission FOR SHARE`, a.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var scope string
		if e = rows.Scan(&scope); e != nil {
			return e
		}
		a.Permissions = append(a.Permissions, scope)
	}
	return rows.Err()
}
func authorize(ctx context.Context, tx pgx.Tx, token, client, csrf string, write bool) (Session, error) {
	var out Session
	if len(token) != 43 {
		return out, ErrAccess
	}
	e := tx.QueryRow(ctx, `SELECT account_id::text FROM auth_sessions WHERE token_hash=$1`, digest(token)).Scan(&out.Account.ID)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, ErrAccess
	}
	if e != nil {
		return out, e
	}
	if write {
		if _, e = tx.Exec(ctx, `SELECT id FROM auth_accounts WHERE id=$1 FOR UPDATE`, out.Account.ID); e != nil {
			return Session{}, e
		}
	}
	if e = loadAccount(ctx, tx, &out.Account); e != nil {
		return Session{}, e
	}
	var csrfHash []byte
	e = tx.QueryRow(ctx, `SELECT id::text,expires_at,csrf_hash,step_up_at FROM auth_sessions WHERE token_hash=$1 AND client=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, digest(token), client).Scan(&out.ID, &out.Expires, &csrfHash, &out.stepUp)
	if errors.Is(e, pgx.ErrNoRows) {
		return Session{}, ErrAccess
	}
	if e != nil {
		return Session{}, e
	}
	if write && client == "WEB" && !equalHash(csrfHash, digest(csrf)) {
		return Session{}, ErrAccess
	}
	out.client = client
	out.CSRF = csrfToken(token)
	return out, nil
}
func finish(ctx context.Context, tx pgx.Tx, session Session) error {
	var live bool
	if e := tx.QueryRow(ctx, `SELECT $1::timestamptz>clock_timestamp()`, session.Expires).Scan(&live); e != nil {
		return e
	}
	if !live {
		return ErrAccess
	}
	return tx.Commit(ctx)
}
func (s Store) Current(ctx context.Context, token, client string) (Session, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Session{}, e
	}
	defer tx.Rollback(ctx)
	out, e := authorize(ctx, tx, token, client, "", false)
	if e != nil {
		return Session{}, e
	}
	return out, finish(ctx, tx, out)
}
func (s Store) End(ctx context.Context, token, client, csrf string, all bool) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, csrf, true)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=COALESCE(revoked_at,clock_timestamp()) WHERE id=$1 OR ($2 AND account_id=$3)`, sess.ID, all, sess.Account.ID); e != nil {
		return e
	}
	if e = audit(ctx, tx, sess.Account.ID, "SESSION_REVOKED", sess.ID, "Explicit logout/revoke; local offline intent is preserved"); e != nil {
		return e
	}
	return finish(ctx, tx, sess)
}

// Rotation does not extend the original absolute deadline or grant fresh step-up.
func (s Store) Rotate(ctx context.Context, token, client, csrf string) (Session, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return Session{}, e
	}
	defer tx.Rollback(ctx)
	sess, e := authorize(ctx, tx, token, client, csrf, true)
	if e != nil {
		return Session{}, e
	}
	// Serialize rotation after the account read; concurrent rotations of one session conflict.
	tag, e := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=clock_timestamp() WHERE id=$1 AND revoked_at IS NULL`, sess.ID)
	if e != nil {
		return Session{}, e
	}
	if tag.RowsAffected() != 1 {
		return Session{}, ErrAccess
	}
	out, e := newSession(ctx, tx, sess.Account.ID, client, sess.stepUp)
	if e != nil {
		return Session{}, e
	}
	out.Expires = sess.Expires
	if _, e = tx.Exec(ctx, `UPDATE auth_sessions SET expires_at=$2 WHERE id=$1`, out.ID, out.Expires); e != nil {
		return Session{}, e
	}
	return out, finish(ctx, tx, sess)
}
