//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func entitlementGrant(t *testing.T, p *pgxpool.Pool, ttl time.Duration) Credential {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	g, e := EntitlementProvision(t.Context(), tx, EntitlementGrantRequest{Action: "issue", PrincipalID: approvalIdentity(t, p), Scope: EntitlementReadScope, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour, RegisteredBy: "custodian", Evidence: "disposable preview fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return g
}
func entitlementAssignment(t *testing.T, p *pgxpool.Pool) (CommercialReceipt, PlanReceipt, Credential) {
	t.Helper()
	writer := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, time.Minute)
	command := planCommand()
	price := "1005"
	zero := "0"
	cap := "9223372036854775807"
	yes, no := true, false
	command.Draft.Code = "preview_" + strings.ReplaceAll(newID(), "-", "")
	command.Draft.PriceRupiah = &price
	command.Draft.Period = &PlanPeriod{"MONTHS", 1}
	command.Draft.Entitlements = PlanEntitlements{Features: []PlanFeature{{"included", &yes}, {"excluded", &no}}, Users: PlanLimit{"CAPPED", &zero}, Devices: PlanLimit{"UNLIMITED", nil}, Usage: []PlanUsage{{"capacity", "GRAM", "PER_PERIOD", PlanLimit{"CAPPED", &cap}}}}
	offer, e := (Store{p}).SavePlan(t.Context(), writer.Token, newID(), command)
	if e != nil {
		t.Fatal(e)
	}
	pub, _, _ := publishFixture(t, p, offer)
	assign := commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute)
	out, e := (Store{p}).AssignSubscription(t.Context(), assign.Token, historyTenant(t, p), SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, pub.OperationID, offer.SnapshotDigest, "Preview disposable assignment"})
	if e != nil {
		t.Fatal(e)
	}
	return out, offer, writer
}
func TestEntitlementSaaSAcceptanceExactSnapshotPartialExpiryAndReplay(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	assignment, offer, writer := entitlementAssignment(t, p)
	reader := entitlementGrant(t, p, time.Minute)
	trialGrant := trialGrant(t, p, approvalIdentity(t, p), time.Minute)
	trialCommand := TrialStartRequest{newID(), 14, "Explicit disposable trial"}
	trial, e := s.StartTrial(t.Context(), trialGrant.Token, assignment.BusinessID, trialCommand)
	if e != nil {
		t.Fatal(e)
	}
	issuer := billingGrant(t, p, approvalIdentity(t, p), InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, approvalIdentity(t, p), InvoicePaymentScope, time.Minute)
	next := offer.Draft
	nextPrice := "9999"
	next.PriceRupiah = &nextPrice
	next.Entitlements = PlanEntitlements{Features: []PlanFeature{}, Users: PlanLimit{Mode: "UNSPECIFIED"}, Devices: PlanLimit{Mode: "UNSPECIFIED"}, Usage: []PlanUsage{}}
	if _, e = s.SavePlan(t.Context(), writer.Token, offer.PlanID, PlanSaveRequest{newID(), "1", "New draft is not subscribed offer", next}); e != nil {
		t.Fatal(e)
	}
	issue := InvoiceIssueRequest{newID(), assignment.BusinessID, assignment.OperationID, "Explicit invoice"}
	invoice, e := s.IssueInvoice(t.Context(), issuer.Token, issue)
	if e != nil {
		t.Fatal(e)
	}
	payment := billingPayment(assignment.BusinessID, "705", "bank:preview:partial")
	receipt, e := s.RecordInvoicePayment(t.Context(), payer.Token, invoice.InvoiceID, payment)
	if e != nil {
		t.Fatal(e)
	}
	check := func(want string) EntitlementPreview {
		t.Helper()
		out, e := s.EntitlementPreview(t.Context(), reader.Token, assignment.BusinessID)
		if e != nil {
			t.Fatal(e)
		}
		r := out.Entitlement
		if out.EnforcementEnabled || r.State != "RESOLVED" || r.AccessDecision != "NOT_EVALUATED" || r.Offer.Version != "1" || r.Offer.SnapshotDigest != offer.SnapshotDigest || r.Offer.PriceRupiah != "1005" || r.Users.Mode != "CAPPED" || r.Users.Value == nil || *r.Users.Value != "0" || r.Devices.Mode != "UNLIMITED" || len(r.Usage) != 1 || *r.Usage[0].Limit.Value != "9223372036854775807" || r.Usage[0].Limit.Used != nil || r.Usage[0].Limit.Remaining != nil || r.Usage[0].Limit.Exceeded != nil || r.Usage[0].Limit.MeasurementStatus != "NOT_MEASURED" || out.Invoice.Status != want {
			t.Fatal(out)
		}
		if r.Features[0].Availability != "NOT_INCLUDED" || r.Features[1].Availability != "INCLUDED" {
			t.Fatal(r.Features)
		}
		return out
	}
	out := check("PARTIAL")
	if out.Subscription.Status != "ACTIVE" || out.Trial.Status != "ACTIVE" || out.Payments.TotalRupiah != "705" || out.Payments.Count != "1" || *out.Invoice.OutstandingRupiah != "300" || !out.Subscription.StartedAt.Equal(*assignment.StartedAt) || !out.Subscription.EndsAt.Equal(*assignment.EndsAt) {
		t.Fatal(out)
	}
	if r, e := s.RecordInvoicePayment(t.Context(), payer.Token, invoice.InvoiceID, payment); e != nil || r.OperationID != receipt.OperationID {
		t.Fatal(r, e)
	}
	if r, e := s.IssueInvoice(t.Context(), issuer.Token, issue); e != nil || r.OperationID != invoice.OperationID {
		t.Fatal(r, e)
	}
	if r, e := s.StartTrial(t.Context(), trialGrant.Token, assignment.BusinessID, trialCommand); e != nil || r.OperationID != trial.OperationID {
		t.Fatal(r, e)
	}
	check("PARTIAL")
	if _, e = s.RecordInvoicePayment(t.Context(), payer.Token, invoice.InvoiceID, billingPayment(assignment.BusinessID, "300", "bank:preview:full")); e != nil {
		t.Fatal(e)
	}
	out = check("PAID")
	if out.Payments.TotalRupiah != "1005" || out.Payments.Count != "2" || *out.Invoice.OutstandingRupiah != "0" {
		t.Fatal(out)
	}
	// Disposable-only elapsed-time fault injection; production history stays immutable.
	if _, e = p.Exec(t.Context(), `ALTER TABLE platform_tenant_subscriptions DISABLE TRIGGER commercial_immutable; UPDATE platform_tenant_subscriptions SET started_at=started_at-interval '2 months',ends_at=ends_at-interval '2 months'; ALTER TABLE platform_tenant_subscriptions ENABLE TRIGGER commercial_immutable; ALTER TABLE platform_saas_invoices DISABLE TRIGGER billing_immutable; UPDATE platform_saas_invoices SET started_at=started_at-interval '2 months',ends_at=ends_at-interval '2 months'; ALTER TABLE platform_saas_invoices ENABLE TRIGGER billing_immutable; ALTER TABLE platform_trial_events DISABLE TRIGGER trial_immutable; UPDATE platform_trial_events SET started_at=started_at-interval '30 days',ends_at=ends_at-interval '30 days'; ALTER TABLE platform_trial_events ENABLE TRIGGER trial_immutable`); e != nil {
		t.Fatal(e)
	}
	out = check("PAID")
	if out.Subscription.Status != "EXPIRED" || out.Trial.Status != "EXPIRED" || out.Entitlement.State != "RESOLVED" {
		t.Fatal(out)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_saas_invoices`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_saas_payments`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_billing_operations`, 3)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM purchases)+(SELECT count(*) FROM inventory_movements)+(SELECT count(*) FROM supplier_financial_cutovers)+(SELECT count(*) FROM inventory_cutovers)+(SELECT count(*) FROM customer_receivable_cutovers)`, 0)
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status<>'UNSET'`, 0)
}
func TestEntitlementAuthorizationIsolationUnknownAndNoWrites(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	other := historyTenant(t, p)
	reader := entitlementGrant(t, p, time.Minute)
	mux := http.NewServeMux()
	EntitlementService{s}.Register(mux)
	path := "/v1/platform/tenants/" + business + "/entitlement-preview"
	request := func(method, path, token, body string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String(), status)
		}
		return w.Body.Bytes()
	}
	for _, token := range []string{"", issue(t, p, time.Minute).Token, planGrant(t, p, approvalIdentity(t, p), PlanReadScope, time.Minute).Token, commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute).Token, billingGrant(t, p, approvalIdentity(t, p), InvoiceReadScope, time.Minute).Token} {
		request("GET", path, token, "", 401)
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		request(method, path, reader.Token, "{}", 405)
	}
	request("GET", path+"?activate=true", reader.Token, "", 400)
	request("GET", path, reader.Token, "{}", 400)
	var out EntitlementPreview
	raw := request("GET", path, reader.Token, "", 200)
	_ = json.Unmarshal(raw, &out)
	if out.BusinessID != business || out.Subscription.Status != "NOT_ASSIGNED" || out.Entitlement.State != "UNKNOWN" || out.Entitlement.Users.Mode != "UNKNOWN" || out.Trial.Status != "NOT_STARTED" || out.Invoice.Status != "NOT_ISSUED" || out.Payments.Count != "0" {
		t.Fatal(out)
	}
	// Trial-only never invents a plan/entitlement, nor does another tenant's data.
	trialGrant := trialGrant(t, p, approvalIdentity(t, p), time.Minute)
	if _, e := s.StartTrial(t.Context(), trialGrant.Token, business, TrialStartRequest{newID(), 1, "Trial only"}); e != nil {
		t.Fatal(e)
	}
	raw = request("GET", path, reader.Token, "", 200)
	_ = json.Unmarshal(raw, &out)
	if out.Trial.Status != "ACTIVE" || out.Entitlement.State != "UNKNOWN" || out.Entitlement.Offer != nil {
		t.Fatal(out)
	}
	separate, e := s.EntitlementPreview(t.Context(), reader.Token, other)
	if e != nil || separate.Trial.Status != "NOT_STARTED" || separate.BusinessID != other {
		t.Fatal(separate, e)
	}
	for _, secret := range []string{"token_hash", "request_digest", "evidence_reference", "principal_id", "grant_id", "supplier", "cutover"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("unsafe projection", secret)
		}
	}
	request("GET", "/v1/platform/tenants/"+newID()+"/entitlement-preview", reader.Token, "", 404)
	if _, e = p.Exec(t.Context(), `DELETE FROM platform_entitlement_audit`); e == nil {
		t.Fatal("mutable audit")
	}
	tx, _ := p.Begin(t.Context())
	if _, e = EntitlementProvision(t.Context(), tx, EntitlementGrantRequest{Action: "revoke", GrantID: reader.GrantID, RegisteredBy: "custodian", Evidence: "Revoke preview"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	request("GET", path, reader.Token, "", 403)
}

func TestEntitlementSnapshotDuringConcurrentPayment(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	assignment, _, _ := entitlementAssignment(t, p)
	reader := entitlementGrant(t, p, time.Minute)
	issuer := billingGrant(t, p, approvalIdentity(t, p), InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, approvalIdentity(t, p), InvoicePaymentScope, time.Minute)
	invoice, e := s.IssueInvoice(t.Context(), issuer.Token, InvoiceIssueRequest{newID(), assignment.BusinessID, assignment.OperationID, "Snapshot fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exec(t.Context(), `CREATE FUNCTION preview_gate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='preview.read' THEN PERFORM pg_advisory_xact_lock(710001);END IF;RETURN NEW;END $$; CREATE TRIGGER preview_gate BEFORE INSERT ON platform_entitlement_audit FOR EACH ROW EXECUTE FUNCTION preview_gate()`); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	gate, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer gate.Rollback(ctx)
	var pid int
	if e = gate.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		t.Fatal(e)
	}
	if _, e = gate.Exec(ctx, `SELECT pg_advisory_xact_lock(710001)`); e != nil {
		t.Fatal(e)
	}
	type result struct {
		out EntitlementPreview
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, e := s.EntitlementPreview(ctx, reader.Token, assignment.BusinessID)
		done <- result{out, e}
	}()
	for {
		var blocked bool
		if e = p.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); e != nil {
			t.Fatal(e)
		}
		if blocked {
			break
		}
		select {
		case r := <-done:
			t.Fatal("preview did not reach audit gate", r)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	payment, e := s.RecordInvoicePayment(ctx, payer.Token, invoice.InvoiceID, billingPayment(assignment.BusinessID, "705", "bank:concurrent-preview"))
	if e != nil {
		t.Fatal(e)
	}
	if e = gate.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	r := <-done
	if r.err != nil || r.out.Invoice.Status != "UNPAID" || r.out.Payments.Count != "0" || r.out.Payments.TotalRupiah != "0" || *r.out.Invoice.OutstandingRupiah != "1005" || !r.out.ObservedAt.Before(payment.RecordedAt) {
		t.Fatal("mixed snapshot", r)
	}
	next, e := s.EntitlementPreview(ctx, reader.Token, assignment.BusinessID)
	if e != nil || next.Invoice.Status != "PARTIAL" || next.Payments.Count != "1" || next.Payments.TotalRupiah != "705" || *next.Invoice.OutstandingRupiah != "300" {
		t.Fatal(next, e)
	}
}
func TestEntitlementMigrationExpiryRevocationAndUnknownTime(t *testing.T) {
	p := directoryDB(t, "000022")
	run := func(d string) error {
		b, e := os.ReadFile("../../migrations/000023_entitlement_preview." + d + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		_, e = p.Exec(t.Context(), string(b))
		return e
	}
	for _, d := range []string{"up", "down", "up"} {
		if e := run(d); e != nil {
			t.Fatal(e)
		}
	}
	s := Store{p}
	a, _, _ := entitlementAssignment(t, p)
	reader := entitlementGrant(t, p, time.Minute)
	if _, e := p.Exec(t.Context(), `ALTER TABLE platform_tenant_subscriptions DISABLE TRIGGER commercial_immutable; UPDATE platform_tenant_subscriptions SET started_at=started_at+interval '2 months',ends_at=ends_at+interval '2 months'; ALTER TABLE platform_tenant_subscriptions ENABLE TRIGGER commercial_immutable`); e != nil {
		t.Fatal(e)
	}
	out, e := s.EntitlementPreview(t.Context(), reader.Token, a.BusinessID)
	if e != nil || out.Subscription.Status != "UNKNOWN" || out.Entitlement.State != "UNKNOWN" || out.Entitlement.Users.Mode != "UNKNOWN" || out.Entitlement.Offer != nil {
		t.Fatal(out, e)
	}
	if e = run("down"); e == nil {
		t.Fatal("discarded preview audit")
	}
	for _, mode := range []string{"audit failure", "expiry", "revocation wait"} {
		t.Run(mode, func(t *testing.T) {
			db := directoryDB(t)
			store := Store{db}
			business := historyTenant(t, db)
			ttl := time.Minute
			if mode == "expiry" {
				ttl = 250 * time.Millisecond
			}
			g := entitlementGrant(t, db, ttl)
			if mode == "revocation wait" {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				tx, e := db.Begin(ctx)
				if e != nil {
					t.Fatal(e)
				}
				defer tx.Rollback(ctx)
				var pid int
				if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
					t.Fatal(e)
				}
				if _, e = EntitlementProvision(ctx, tx, EntitlementGrantRequest{Action: "revoke", GrantID: g.GrantID, RegisteredBy: "custodian", Evidence: "Concurrent revoke"}); e != nil {
					t.Fatal(e)
				}
				type result struct {
					out EntitlementPreview
					err error
				}
				done := make(chan result, 1)
				go func() { out, e := store.EntitlementPreview(ctx, g.Token, business); done <- result{out, e} }()
				for {
					var blocked bool
					if e = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); e != nil {
						t.Fatal(e)
					}
					if blocked {
						break
					}
					select {
					case r := <-done:
						t.Fatal("revoke lock bypassed", r)
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(5 * time.Millisecond):
					}
				}
				if e = tx.Commit(ctx); e != nil {
					t.Fatal(e)
				}
				r := <-done
				if r.err == nil || r.out.BusinessID != "" {
					t.Fatal("revoked read leaked", r)
				}
				if _, e = store.EntitlementPreview(ctx, g.Token, business); !errors.Is(e, ErrAccess) {
					t.Fatal(e)
				}
			} else {
				body := "RAISE EXCEPTION 'private preview audit failure';"
				if mode == "expiry" {
					body = "PERFORM pg_sleep(0.4);"
				}
				if _, e := db.Exec(t.Context(), `CREATE FUNCTION preview_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='preview.read' THEN `+body+` END IF;RETURN NEW;END $$; CREATE TRIGGER preview_fail BEFORE INSERT ON platform_entitlement_audit FOR EACH ROW EXECUTE FUNCTION preview_fail()`); e != nil {
					t.Fatal(e)
				}
				out, e := store.EntitlementPreview(t.Context(), g.Token, business)
				if e == nil || out.BusinessID != "" {
					t.Fatal("partial preview", out, e)
				}
				if mode == "expiry" && !errors.Is(e, ErrAccess) {
					t.Fatal(e)
				}
			}
			approvalCount(t, db, `SELECT count(*) FROM platform_entitlement_audit WHERE action='preview.read'`, 0)
		})
	}
}
