//go:build integration

package identity

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/platformadmin"
)

type mailbox struct {
	mu    sync.Mutex
	code  string
	calls int
}

func (*mailbox) Available(string) bool { return true }
func (m *mailbox) Send(_ context.Context, _, _, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.code = code
	m.calls++
	return nil
}
func (m *mailbox) last() string { m.mu.Lock(); defer m.mu.Unlock(); return m.code }
func authDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("disposable TEST_DATABASE_URL required")
	}
	root, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "auth_test_" + strings.ToLower(rand.Text()[:16])
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e = root.Exec(ctx, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, e := root.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); e != nil {
			t.Error(e)
		}
		root.Close()
	})
	paths, e := filepath.Glob("../../migrations/*.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range paths {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(b)); e != nil {
			t.Fatalf("%s: %v", p, e)
		}
	}
	return pool
}

const testPassword = "acceptance-only passphrase 729461"

func authFixture(t *testing.T) (Store, *mailbox, string) {
	t.Helper()
	m := &mailbox{}
	s := Store{Pool: authDB(t), Provider: m, ChallengeKey: []byte("01234567890123456789012345678901")}
	id, e := s.Bootstrap(context.Background(), "owner@example.test", "+628123456789", testPassword)
	if e != nil {
		t.Fatal(e)
	}
	return s, m, id
}
func login(t *testing.T, s Store) Session {
	t.Helper()
	v, e := s.Login(context.Background(), "OWNER@example.test", testPassword, "WEB", "test")
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestBootstrapConcurrentSessionAndAudit(t *testing.T) {
	ctx := context.Background()
	s := Store{Pool: authDB(t)}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, e := s.Bootstrap(ctx, "owner@example.test", "+628123456789", testPassword); results <- e }()
	}
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, ErrConflict)) || (b == nil && errors.Is(a, ErrConflict))) {
		t.Fatalf("bootstrap race: %v %v", a, b)
	}
	sess := login(t, s)
	if sess.Account.Kind != "PLATFORM_OWNER" || sess.Account.PhoneVerified || sess.Account.EmailVerified {
		t.Fatal("bootstrap elevated contact verification")
	}
	if _, e := s.Current(ctx, sess.Token, "ANDROID"); !errors.Is(e, ErrAccess) {
		t.Fatal("wrong client accepted", e)
	}
	if e := s.End(ctx, sess.Token, "WEB", "wrong", false); !errors.Is(e, ErrAccess) {
		t.Fatal("CSRF bypass", e)
	}
	next, e := s.Rotate(ctx, sess.Token, "WEB", sess.CSRF)
	if e != nil {
		t.Fatal(e)
	}
	if next.Token == sess.Token || !next.Expires.Equal(sess.Expires) {
		t.Fatal("rotation token/deadline")
	}
	if _, e = s.Current(ctx, sess.Token, "WEB"); !errors.Is(e, ErrAccess) {
		t.Fatal("old session live", e)
	}
	if e = s.End(ctx, next.Token, "WEB", next.CSRF, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Current(ctx, next.Token, "WEB"); !errors.Is(e, ErrAccess) {
		t.Fatal("revocation ignored", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_security_events SET reason='rewrite'`); e == nil {
		t.Fatal("mutable audit")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_accounts SET kind='TENANT'`); e == nil {
		t.Fatal("mutable owner identity")
	}
	if e = s.Disable(ctx, sess.Account.ID, "Verified incident test"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Login(ctx, "owner@example.test", testPassword, "WEB", "test"); !errors.Is(e, ErrAccess) {
		t.Fatal("disabled login", e)
	}
	if _, e = s.Bootstrap(ctx, "second@example.test", "+628987654321", testPassword); !errors.Is(e, ErrConflict) {
		t.Fatal("disabled owner replaced", e)
	}
}
func TestChallengeVerificationResetExpiryAndRateLimits(t *testing.T) {
	ctx := context.Background()
	s, m, id := authFixture(t)
	sess := login(t, s)
	verify := func(purpose, channel string) {
		t.Helper()
		c, e := s.Challenge(ctx, ChallengeRequest{Purpose: purpose, Channel: channel}, sess.Token, "WEB", sess.CSRF, "test")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, sess.Token, "WEB", sess.CSRF, "test"); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, sess.Token, "WEB", sess.CSRF, "test"); !errors.Is(e, ErrAccess) {
			t.Fatal("OTP replay accepted", e)
		}
	}
	verify("VERIFY_PHONE", "WHATSAPP")
	verify("VERIFY_EMAIL", "EMAIL")
	current, e := s.Current(ctx, sess.Token, "WEB")
	if e != nil || !current.Account.PhoneVerified || !current.Account.EmailVerified {
		t.Fatal("verification missing", e)
	}
	c, e := s.Challenge(ctx, ChallengeRequest{Purpose: "RESET_PASSWORD", Channel: "EMAIL", Contact: "owner@example.test"}, "", "WEB", "", "test")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: "xxxxxxxx", Password: testPassword}, "", "WEB", "", "test"); !errors.Is(e, ErrAccess) {
		t.Fatal("wrong OTP")
	}
	var attempts int
	if e = s.Pool.QueryRow(ctx, `SELECT attempts FROM auth_challenges WHERE id=$1`, c.ID).Scan(&attempts); e != nil || attempts != 1 {
		t.Fatal("attempt rolled back", e)
	}
	freshPassword := testPassword + " changed"
	if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last(), Password: freshPassword}, "", "WEB", "", "test"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Current(ctx, sess.Token, "WEB"); !errors.Is(e, ErrAccess) {
		t.Fatal("reset did not revoke", e)
	}
	if _, e = s.Login(ctx, "owner@example.test", freshPassword, "WEB", "reset-test"); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 11; i++ {
		_, e = s.Login(ctx, "unknown@example.test", "incorrect", "WEB", "limit-test")
	}
	if !errors.Is(e, ErrLimited) {
		t.Fatal("rate limit absent", e)
	}
	c, e = s.Challenge(ctx, ChallengeRequest{Purpose: "LOGIN", Channel: "WHATSAPP", Contact: "+628123456789"}, "", "ANDROID", "", "expiry-test")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_challenges SET created_at=clock_timestamp()-interval '10 minutes',expires_at=clock_timestamp()-interval '5 minutes' WHERE id=$1`, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, "", "ANDROID", "", "expiry-test"); !errors.Is(e, ErrAccess) {
		t.Fatal("expired code accepted", e)
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE user_id=$1`, id).Scan(&n); e != nil || n != 0 {
		t.Fatal("platform owner became tenant", e)
	}
}
func TestHTTPCookieOriginIsolationAndMigration(t *testing.T) {
	ctx := context.Background()
	s, _, id := authFixture(t)
	h := &HTTP{Store: s, Origin: "https://admin.example.test", slots: make(chan struct{}, 4)}
	mux := http.NewServeMux()
	h.Register(mux)
	request := func(method, path, body, origin string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-CSRF-Token", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	body := fmt.Sprintf(`{"email":"owner@example.test","password":%q}`, testPassword)
	if w := request("POST", "/v1/auth/login", body, "https://evil.test", nil, ""); w.Code != 401 {
		t.Fatal("origin accepted", w.Code)
	}
	w := request("POST", "/v1/auth/login", body, h.Origin, nil, "")
	if w.Code != 200 {
		t.Fatal("login", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie policy")
	}
	if strings.Contains(w.Body.String(), cookies[0].Value) {
		t.Fatal("cookie exposed in JSON")
	}
	var sess Session
	if e := json.Unmarshal(w.Body.Bytes(), &sess); e != nil {
		t.Fatal(e)
	}
	if w = request("POST", "/v1/auth/logout", "{}", h.Origin, cookies[0], ""); w.Code != 401 {
		t.Fatal("missing csrf accepted")
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,'Disposable identity only')`, ID()); e != nil {
		t.Fatal(e)
	}
	page, e := s.Directory(ctx, cookies[0].Value, "WEB", platformadmin.Query{Limit: 1})
	if e != nil || len(page.Tenants) != 1 || page.Tenants[0].Lifecycle.Status != "UNSET" {
		t.Fatal("directory", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_permissions SET revoked_at=clock_timestamp() WHERE account_id=$1 AND permission='platform.tenants.read'`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Directory(ctx, cookies[0].Value, "WEB", platformadmin.Query{Limit: 1}); !errors.Is(e, ErrAccess) {
		t.Fatal("permission revocation ignored", e)
	}
	if w = request("POST", "/v1/auth/logout", "{}", h.Origin, cookies[0], sess.CSRF); w.Code != 200 {
		t.Fatal("logout", w.Code)
	}
	down26, e := os.ReadFile("../../migrations/000026_auth_device_enrollment.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(down26)); e != nil {
		t.Fatal(e)
	}
	down25, e := os.ReadFile("../../migrations/000025_auth_onboarding.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(down25)); e != nil {
		t.Fatal(e)
	}
	down, e := os.ReadFile("../../migrations/000024_auth_identity.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(down)); e != nil {
		t.Fatal(e)
	}
	up, e := os.ReadFile("../../migrations/000024_auth_identity.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(up)); e != nil {
		t.Fatal(e)
	}
	up25, e := os.ReadFile("../../migrations/000025_auth_onboarding.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(up25)); e != nil {
		t.Fatal(e)
	}
	up26, e := os.ReadFile("../../migrations/000026_auth_device_enrollment.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, string(up26)); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM businesses`).Scan(&count); e != nil || count != 1 {
		t.Fatal("legacy business lost", e)
	}
}
func TestExpiryAndConcurrentRotation(t *testing.T) {
	ctx := context.Background()
	s, _, _ := authFixture(t)
	session := login(t, s)
	result := make(chan error, 2)
	for range 2 {
		go func() { _, e := s.Rotate(ctx, session.Token, "WEB", session.CSRF); result <- e }()
	}
	a, b := <-result, <-result
	if !((a == nil && errors.Is(b, ErrAccess)) || (b == nil && errors.Is(a, ErrAccess))) {
		t.Fatalf("rotation race %v %v", a, b)
	}
	second := login(t, s)
	if _, e := s.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=created_at+interval '1 millisecond' WHERE id=$1`, second.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Current(ctx, second.Token, "WEB"); !errors.Is(e, ErrAccess) {
		t.Fatal("expired session", e)
	}
}
