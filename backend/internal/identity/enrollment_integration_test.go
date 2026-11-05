//go:build integration

package identity

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"lame.local/backend/internal/weighing"
)

func enrollmentFixture(t *testing.T) (Store, Session, InstallationRequest) {
	t.Helper()
	ctx := context.Background()
	s, m, _ := authFixture(t)
	s.EnrollmentKey = []byte("01234567890123456789012345678901")
	op := verifiedOperator(t, s, m)
	owner := applicant(t, s, m, "+628123450029")
	application, e := s.ApplyBusiness(ctx, owner.Token, "ANDROID", "", ApplyBusiness{ID(), "Enrollment disposable", "Asia/Makassar"})
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := s.DecideApplication(ctx, op.Token, "WEB", op.CSRF, DecideApplication{ID(), application.ApplicationID, "APPROVED", "Disposable enrollment acceptance"})
	if e != nil {
		t.Fatal(e)
	}
	install := InstallationRequest{ID: ID(), Proof: strings.Repeat("ab", 32)}
	if e = s.RegisterInstallation(ctx, owner.Token, "ANDROID", "", install); e != nil {
		t.Fatal(e)
	}
	install.BusinessID = receipt.BusinessID
	return s, owner, install
}

func grantFor(owner Session, install InstallationRequest, module string, caps ...string) EnrollmentGrant {
	return EnrollmentGrant{BusinessID: install.BusinessID, AccountID: owner.Account.ID, InstallationID: install.ID, Module: module, Role: "OWNER", Operator: "disposable test operator", Approval: "explicit test approval", Reason: "Disposable independent access", Capabilities: caps, ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour}
}

func TestEnrollmentIndependentRecoveryIsolationAndRevocation(t *testing.T) {
	ctx := context.Background()
	s, owner, in := enrollmentFixture(t)
	read := func() []Enrollment {
		t.Helper()
		v, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", in)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	if len(read()) != 0 {
		t.Fatal("login implicitly granted a module")
	}
	bad := in
	bad.Proof = strings.Repeat("cd", 32)
	if _, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", bad); !errors.Is(e, ErrAccess) {
		t.Fatal("foreign installation proof", e)
	}
	bad = in
	bad.BusinessID = ID()
	if v, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", bad); e != nil || len(v) != 0 {
		t.Fatal("tenant isolation", e)
	}
	for _, c := range []struct{ module, cap string }{{"FIELD", "weighing.write"}, {"PURCHASE", "purchase.manage"}, {"FINANCE", "finance.read"}, {"INVENTORY", "inventory.read"}, {"SALES", "sales.read"}} {
		t.Run(c.module, func(t *testing.T) {
			if _, e := s.ProvisionAccountDevice(ctx, grantFor(owner, in, c.module, c.cap)); e != nil {
				t.Fatal(e)
			}
		})
	}
	first := read()
	if len(first) != 5 {
		t.Fatal("independent grants count", len(first))
	}
	results := make(chan []Enrollment, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() { v, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", in); results <- v; errs <- e }()
	}
	for range 2 {
		if e := <-errs; e != nil {
			t.Fatal(e)
		}
		v := <-results
		if len(v) != len(first) {
			t.Fatal("recovery lost modules")
		}
		for i := range v {
			if v[i].ID != first[i].ID || v[i].DeviceID != first[i].DeviceID || v[i].Token != first[i].Token {
				t.Fatal("recovery replaced identity or credential")
			}
		}
	}
	if _, e := s.ProvisionAccountDevice(ctx, grantFor(owner, in, "FIELD", "weighing.write")); !errors.Is(e, ErrConflict) {
		t.Fatal("duplicate provision", e)
	}
	var devices int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM weighing_devices WHERE business_id=$1`, in.BusinessID).Scan(&devices); e != nil || devices != 5 {
		t.Fatal("failed provisioning leaked device", devices, e)
	}
	svc := weighing.Service{Pool: s.Pool}
	for _, v := range first {
		_, e := svc.Authenticate(ctx, v.Token)
		if (v.Module == "FIELD" || v.Module == "PURCHASE") != (e == nil) {
			t.Fatal("field module boundary", v.Module, e)
		}
		if v.Module != "FIELD" {
			op := weighing.Operation{OperationID: ID(), BusinessID: v.BusinessID, DeviceID: v.DeviceID, EntityID: ID(), Kind: "catalog.save", OccurredAt: time.Now().UTC(), Payload: weighing.Payload{Kind: "SUPPLIER", Name: "Must not write", Active: true}}
			if _, e = svc.Apply(ctx, weighing.Scope{BusinessID: v.BusinessID, UserID: v.AccountID, DeviceID: v.DeviceID}, op); e == nil {
				t.Fatal("non-FIELD enrollment wrote weighing", v.Module)
			}
		}
	}
	for _, query := range []string{`UPDATE auth_device_enrollments SET reason='rewrite history'`, `DELETE FROM auth_client_installations`, `TRUNCATE auth_device_enrollments`} {
		if _, e := s.Pool.Exec(ctx, query); e == nil {
			t.Fatal("mutable enrollment history")
		}
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id=$1`, in.BusinessID); e != nil {
		t.Fatal(e)
	}
	if len(read()) != 4 {
		t.Fatal("revoked grant recovered")
	}
	if e := s.Disable(ctx, owner.Account.ID, "Controlled acceptance account shutdown"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", in); e == nil {
		t.Fatal("disabled account recovered")
	}
	for _, v := range first {
		if _, e := svc.Authenticate(ctx, v.Token); e == nil {
			t.Fatal("disabled account token active")
		}
	}
}

func TestEnrollmentFieldRoleExpiryAndMigration(t *testing.T) {
	ctx := context.Background()
	s, owner, in := enrollmentFixture(t)
	// Fixture membership is deliberately FIELD_WORKER; provisioning still uses the
	// production operator boundary, which must reject every financial capability.
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET role='FIELD_WORKER' WHERE business_id=$1 AND user_id=$2`, in.BusinessID, owner.Account.ID); e != nil {
		t.Fatal(e)
	}
	denied := grantFor(owner, in, "FINANCE", "payment.record")
	denied.Role = "FIELD_WORKER"
	if _, e := s.ProvisionAccountDevice(ctx, denied); e == nil {
		t.Fatal("field worker gained finance")
	}
	field := grantFor(owner, in, "FIELD", "weighing.write")
	field.Role = "FIELD_WORKER"
	field.ExpiresAt = time.Now().Add(2 * time.Second)
	if _, e := s.ProvisionAccountDevice(ctx, field); e != nil {
		t.Fatal(e)
	}
	v, e := s.DeviceAccess(ctx, owner.Token, "ANDROID", "", in)
	if e != nil || len(v) != 1 {
		t.Fatal("field enrollment", e)
	}
	svc := weighing.Service{Pool: s.Pool}
	if _, e = svc.Authenticate(ctx, v[0].Token); e != nil {
		t.Fatal(e)
	}
	scope := weighing.Scope{BusinessID: v[0].BusinessID, UserID: v[0].AccountID, DeviceID: v[0].DeviceID}
	op := weighing.Operation{OperationID: ID(), BusinessID: scope.BusinessID, DeviceID: scope.DeviceID, EntityID: ID(), Kind: "catalog.save", OccurredAt: time.Now().UTC(), Payload: weighing.Payload{Kind: "SUPPLIER", Name: "Disposable supplier", Active: true}}
	r, e := svc.Apply(ctx, scope, op)
	if e != nil {
		t.Fatal(e)
	}
	if retry, e := svc.Apply(ctx, scope, op); e != nil || retry != r {
		t.Fatal("field receipt recovery", e)
	}
	// Wait for the real server clock boundary, not a mutation of immutable grants.
	time.Sleep(time.Until(field.ExpiresAt) + 20*time.Millisecond)
	if _, e = svc.Authenticate(ctx, v[0].Token); e == nil {
		t.Fatal("expired field token accepted")
	}
	if _, e = svc.Apply(ctx, scope, op); e == nil {
		t.Fatal("expired field grant recovered receipt")
	}
	if v, e = s.DeviceAccess(ctx, owner.Token, "ANDROID", "", in); e != nil || len(v) != 0 {
		t.Fatal("expired grant recovered", e)
	}
	for _, direction := range []string{"down", "up"} {
		b, e := os.ReadFile("../../migrations/000026_auth_device_enrollment." + direction + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.Pool.Exec(ctx, string(b)); e != nil {
			t.Fatal(direction, e)
		}
	}
	var revoked bool
	if e = s.Pool.QueryRow(ctx, `SELECT revoked FROM weighing_devices WHERE business_id=$1`, in.BusinessID).Scan(&revoked); e != nil || !revoked {
		t.Fatal("rollback resurrected enrollment", e)
	}
	if _, e = s.Current(ctx, owner.Token, "ANDROID"); e != nil {
		t.Fatal("migration lost account/session", e)
	}
}
