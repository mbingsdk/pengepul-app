//go:build integration

package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"os"
	"strings"
	"testing"
)

func verifiedOperator(t *testing.T, s Store, m *mailbox) Session {
	t.Helper()
	ctx := context.Background()
	sess := login(t, s)
	for _, p := range []string{"VERIFY_PHONE", "VERIFY_EMAIL", "STEP_UP"} {
		channel := "WHATSAPP"
		if p == "VERIFY_EMAIL" {
			channel = "EMAIL"
		}
		c, e := s.Challenge(ctx, ChallengeRequest{Purpose: p, Channel: channel}, sess.Token, "WEB", sess.CSRF, "operator")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, sess.Token, "WEB", sess.CSRF, "operator"); e != nil {
			t.Fatal(e)
		}
	}
	return sess
}
func tenantInput() CreateTenant {
	return CreateTenant{OperationID: ID(), Name: "Usaha disposable", Timezone: "Asia/Makassar", OwnerName: "Pemilik uji", Phone: "+628123450001", ActivationMethod: "WHATSAPP_OTP", Reason: "Explicit disposable acceptance"}
}
func assertNoOperationalEffects(t *testing.T, s Store, business string) {
	t.Helper()
	ctx := context.Background()
	var state string
	if e := s.Pool.QueryRow(ctx, `SELECT status FROM tenant_lifecycle_events WHERE business_id=$1`, business).Scan(&state); e != nil {
		// Schema name is verified by the query below in tests; never hide an absent table.
		t.Fatal(e)
	}
	if state != "UNSET" {
		t.Fatal("automatic lifecycle", state)
	}
	for _, table := range []string{"weighing_devices", "supplier_financial_effects", "inventory_movements", "customer_receivable_effects"} {
		var n int
		if e := s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE business_id=$1", business).Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n != 0 {
			t.Fatal("operational effect", table, n)
		}
	}
}
func TestOnboardingCreateReplayActivationAndIsolation(t *testing.T) {
	ctx := context.Background()
	s, m, _ := authFixture(t)
	op := verifiedOperator(t, s, m)
	in := tenantInput()
	results := make(chan OnboardingReceipt, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() { out, e := s.CreateTenant(ctx, op.Token, "WEB", op.CSRF, in); results <- out; errs <- e }()
	}
	for range 2 {
		if e := <-errs; e != nil {
			t.Fatal(e)
		}
	}
	a, b := <-results, <-results
	if a != b {
		t.Fatal("duplicate changed receipt")
	}
	var n int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE business_id=$1`, a.BusinessID).Scan(&n); e != nil || n != 0 {
		t.Fatal("unverified owner active", e)
	}
	changed := in
	changed.Name = "changed"
	if _, e := s.CreateTenant(ctx, op.Token, "WEB", op.CSRF, changed); !errors.Is(e, ErrConflict) {
		t.Fatal("payload reuse", e)
	}
	fresh := in
	fresh.OperationID = ID()
	if _, e := s.CreateTenant(ctx, op.Token, "WEB", op.CSRF, fresh); !errors.Is(e, ErrConflict) {
		t.Fatal("identity duplicate", e)
	}
	c, e := s.Challenge(ctx, ChallengeRequest{Purpose: "INVITATION", Channel: "WHATSAPP", ResourceID: a.InvitationID}, "", "ANDROID", "", "invited")
	if e != nil {
		t.Fatal(e)
	}
	owner, e := s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, "", "ANDROID", "", "invited")
	if e != nil || owner == nil {
		t.Fatal(e)
	}
	if _, e = s.CreateTenant(ctx, owner.Token, "ANDROID", "", tenantInput()); !errors.Is(e, ErrAccess) {
		t.Fatal("tenant elevated", e)
	}
	if _, e = s.Invitations(ctx, owner.Token, "ANDROID", a.BusinessID); !errors.Is(e, ErrAccess) {
		t.Fatal("tenant directory leak", e)
	}
	for range 2 {
		if e = s.ActivateInvitation(ctx, owner.Token, "ANDROID", "", ActivateInvitation{a.InvitationID}); e != nil {
			t.Fatal(e)
		}
	}
	members, e := s.Memberships(ctx, owner.Token, "ANDROID")
	if e != nil || len(members) != 1 || members[0].BusinessID != a.BusinessID || members[0].Role != "OWNER" {
		t.Fatal("membership", members, e)
	}
	invites, e := s.Invitations(ctx, op.Token, "WEB", a.BusinessID)
	if e != nil || len(invites) != 1 || invites[0].Status != "ACTIVATED" {
		t.Fatal("status", e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_onboarding_operations WHERE operation_id=$1`, in.OperationID).Scan(&n); e != nil || n != 1 {
		t.Fatal("receipt count", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_owner_invitations SET reason='rewrite history'`); e == nil {
		t.Fatal("mutable invitation")
	}
	if _, e = s.Pool.Exec(ctx, `DELETE FROM auth_onboarding_operations`); e == nil {
		t.Fatal("mutable receipt")
	}
	assertNoOperationalEffects(t, s, a.BusinessID)
}
func applicant(t *testing.T, s Store, m *mailbox, phone string) Session {
	t.Helper()
	ctx := context.Background()
	c, e := s.RegisterAccount(ctx, RegisterRequest{Name: "Calon pemilik", Phone: phone}, "ANDROID", phone)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last()}, "", "ANDROID", "", phone)
	if e != nil || v == nil {
		t.Fatal(e)
	}
	return *v
}
func TestApplicationsApprovalReplayPermissionsAndTenantIsolation(t *testing.T) {
	ctx := context.Background()
	s, m, id := authFixture(t)
	op := verifiedOperator(t, s, m)
	owner := applicant(t, s, m, "+628123450002")
	other := applicant(t, s, m, "+628123450003")
	in := ApplyBusiness{ID(), "Usaha diajukan", "Asia/Makassar"}
	a, e := s.ApplyBusiness(ctx, owner.Token, "ANDROID", "", in)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.ApplyBusiness(ctx, owner.Token, "ANDROID", "", in)
	if e != nil || a != b {
		t.Fatal("apply replay", e)
	}
	in.OperationID = ID()
	if _, e = s.ApplyBusiness(ctx, owner.Token, "ANDROID", "", in); !errors.Is(e, ErrConflict) {
		t.Fatal("second application", e)
	}
	page, e := s.Applications(ctx, other.Token, "ANDROID", "", false)
	if e != nil || len(page.Items) != 0 {
		t.Fatal("foreign application leak", e)
	}
	if _, e = s.Applications(ctx, owner.Token, "ANDROID", "", true); !errors.Is(e, ErrAccess) {
		t.Fatal("platform permission", e)
	}
	decision := DecideApplication{ID(), a.ApplicationID, "APPROVED", "Verified disposable owner application"}
	out := make(chan OnboardingReceipt, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() { v, e := s.DecideApplication(ctx, op.Token, "WEB", op.CSRF, decision); out <- v; errs <- e }()
	}
	for range 2 {
		if e = <-errs; e != nil {
			t.Fatal(e)
		}
	}
	x, y := <-out, <-out
	if x != y || x.BusinessID == "" {
		t.Fatal("approval replay")
	}
	decision.OperationID = ID()
	decision.Decision = "REJECTED"
	if _, e = s.DecideApplication(ctx, op.Token, "WEB", op.CSRF, decision); !errors.Is(e, ErrConflict) {
		t.Fatal("decision rewrite", e)
	}
	page, e = s.Applications(ctx, owner.Token, "ANDROID", "", false)
	if e != nil || len(page.Items) != 1 || page.Items[0].Status != "APPROVED" || page.Items[0].BusinessID != x.BusinessID {
		t.Fatal("own result", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE auth_permissions SET revoked_at=clock_timestamp() WHERE account_id=$1 AND permission='platform.owners.invite'`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CreateTenant(ctx, op.Token, "WEB", op.CSRF, tenantInput()); !errors.Is(e, ErrAccess) {
		t.Fatal("revocation", e)
	}
	assertNoOperationalEffects(t, s, x.BusinessID)
}
func TestOnboardingHTTPOriginStepUpAndExpiry(t *testing.T) {
	ctx := context.Background()
	s, _, _ := authFixture(t)
	sess := login(t, s)
	h := &HTTP{Store: s, Origin: "https://admin.example.test", slots: make(chan struct{}, 4)}
	mux := http.NewServeMux()
	h.Register(mux)
	b, _ := json.Marshal(tenantInput())
	req := httptest.NewRequest("POST", "/v1/auth/platform/tenants", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", h.Origin)
	req.Header.Set("X-CSRF-Token", sess.CSRF)
	req.AddCookie(&http.Cookie{Name: h.cookieName(), Value: sess.Token})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatal("unverified write", w.Code, w.Body.String())
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE auth_accounts SET phone_verified_at=clock_timestamp(),email_verified_at=clock_timestamp() WHERE id=$1`, sess.Account.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.CreateTenant(ctx, sess.Token, "WEB", sess.CSRF, tenantInput()); !errors.Is(e, ErrStepUp) {
		t.Fatal("missing stepup", e)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE auth_sessions SET step_up_at=clock_timestamp()-interval '6 minutes' WHERE id=$1`, sess.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.CreateTenant(ctx, sess.Token, "WEB", sess.CSRF, tenantInput()); !errors.Is(e, ErrStepUp) {
		t.Fatal("old stepup", e)
	}
}

func TestInvitationEmailProofExpiryAndWrongCodes(t *testing.T) {
	ctx := context.Background()
	s, m, _ := authFixture(t)
	op := verifiedOperator(t, s, m)
	in := tenantInput()
	in.Email = "invited@example.test"
	in.ActivationMethod = "EMAIL_PASSWORD"
	receipt, e := s.CreateTenant(ctx, op.Token, "WEB", op.CSRF, in)
	if e != nil {
		t.Fatal(e)
	}
	request := ChallengeRequest{Purpose: "INVITATION", Channel: "WHATSAPP", ResourceID: receipt.InvitationID}
	c, e := s.Challenge(ctx, request, "", "ANDROID", "", "invited")
	if e != nil {
		t.Fatal(e)
	}
	original := m.last()
	for range 5 {
		if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: "xxxxxxxx"}, "", "ANDROID", "", "invited"); !errors.Is(e, ErrAccess) {
			t.Fatal("wrong code", e)
		}
	}
	if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: original}, "", "ANDROID", "", "invited"); !errors.Is(e, ErrAccess) {
		t.Fatal("attempt limit", e)
	}
	// A second independently issued registration proof uses the same account, not another identity.
	owner := applicant(t, s, m, in.Phone)
	if owner.Account.ID != receipt.AccountID {
		t.Fatal("registration split identity")
	}
	if e = s.ActivateInvitation(ctx, owner.Token, "ANDROID", "", ActivateInvitation{receipt.InvitationID}); !errors.Is(e, ErrAccess) {
		t.Fatal("email/password bypass", e)
	}
	c, e = s.Challenge(ctx, ChallengeRequest{Purpose: "VERIFY_EMAIL", Channel: "EMAIL"}, owner.Token, "ANDROID", "", "invited")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Verify(ctx, VerifyRequest{ID: c.ID, Code: m.last(), Password: testPassword}, owner.Token, "ANDROID", "", "invited"); e != nil {
		t.Fatal(e)
	}
	if e = s.ActivateInvitation(ctx, owner.Token, "ANDROID", "", ActivateInvitation{receipt.InvitationID}); e != nil {
		t.Fatal(e)
	}
	emailSession, e := s.Login(ctx, in.Email, testPassword, "ANDROID", "invited-email")
	if e != nil || emailSession.Account.ID != owner.Account.ID {
		t.Fatal("email identity mismatch", e)
	}
	recovered, e := s.OnboardingReceipt(ctx, op.Token, "WEB", in.OperationID)
	if e != nil || recovered != receipt {
		t.Fatal("response-loss recovery", e)
	}
	if _, e = s.OnboardingReceipt(ctx, owner.Token, "ANDROID", in.OperationID); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign receipt", e)
	}
	expiredBusiness, expiredInvite := ID(), ID()
	if _, e = s.Pool.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,'Expired disposable invitation')`, expiredBusiness); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `INSERT INTO auth_owner_invitations(id,business_id,account_id,invited_by,activation_method,reason,created_at,expires_at) VALUES($1,$2,$3,$4,'WHATSAPP_OTP','Expired fixture only',statement_timestamp()-interval '8 days',statement_timestamp()-interval '1 day')`, expiredInvite, expiredBusiness, owner.Account.ID, op.Account.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.ActivateInvitation(ctx, owner.Token, "ANDROID", "", ActivateInvitation{expiredInvite}); !errors.Is(e, ErrConflict) {
		t.Fatal("expired activated", e)
	}
	if _, e = s.ResendInvitation(ctx, op.Token, "WEB", op.CSRF, ResendInvitation{ID(), expiredInvite, "Explicit resend request"}); !errors.Is(e, ErrConflict) {
		t.Fatal("expired revived", e)
	}
}

func TestOnboardingMigrationPreservesIdentity(t *testing.T) {
	ctx := context.Background()
	s, _, id := authFixture(t)
	session := login(t, s)
	for _, direction := range []string{"down", "up"} {
		b, e := os.ReadFile("../../migrations/000025_auth_onboarding." + direction + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pool.Exec(ctx, string(b)); e != nil {
			t.Fatal(e)
		}
		current, e := s.Current(ctx, session.Token, "WEB")
		if e != nil || current.Account.ID != id {
			t.Fatal("identity/session lost", e)
		}
	}
}
