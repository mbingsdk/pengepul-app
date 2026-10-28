//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func commercialGrant(t *testing.T, p *pgxpool.Pool, person, scope string, ttl time.Duration) Credential {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	c, e := CommercialProvision(t.Context(), tx, CommercialGrantRequest{Action: "issue", PrincipalID: person, Scope: scope, RegisteredBy: "custodian", Evidence: "disposable commercial fixture", ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return c
}
func commercialPlan(t *testing.T, p *pgxpool.Pool, price string) (PlanReceipt, Credential, PlanSaveRequest) {
	t.Helper()
	writer := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, 50*time.Minute)
	r := planCommand()
	r.Draft.PriceRupiah = &price
	r.Draft.Period = &PlanPeriod{"MONTHS", 1}
	yes := true
	r.Draft.Entitlements.Features = []PlanFeature{{"fixture", &yes}}
	r.Draft.Entitlements.Users = PlanLimit{"UNLIMITED", nil}
	r.Draft.Entitlements.Devices = PlanLimit{"UNLIMITED", nil}
	out, e := (Store{p}).SavePlan(t.Context(), writer.Token, newID(), r)
	if e != nil {
		t.Fatal(e)
	}
	return out, writer, r
}
func proposalRequest(p PlanReceipt, zero bool) PublicationProposalRequest {
	return PublicationProposalRequest{newID(), p.PlanID, p.Version, p.SnapshotDigest, CommercialPolicy, zero, time.Now().UTC().Add(10 * time.Minute).Truncate(time.Microsecond), "Independent commercial review"}
}
func approvalRequest(p PlanReceipt, zero bool) PublicationApprovalRequest {
	return PublicationApprovalRequest{newID(), p.SnapshotDigest, CommercialPolicy, zero, "Exact offer approved"}
}
func revokeCommercial(t *testing.T, p *pgxpool.Pool, id string) {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = CommercialProvision(t.Context(), tx, CommercialGrantRequest{Action: "revoke", GrantID: id, RegisteredBy: "custodian", Evidence: "disposable revoke"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
}
func publishFixture(t *testing.T, p *pgxpool.Pool, offer PlanReceipt) (CommercialReceipt, Credential, Credential) {
	t.Helper()
	s := Store{p}
	a := commercialGrant(t, p, approvalIdentity(t, p), PublicationProposeScope, 50*time.Minute)
	b := commercialGrant(t, p, approvalIdentity(t, p), PublicationApproveScope, 50*time.Minute)
	proposal, e := s.ProposePublication(t.Context(), a.Token, proposalRequest(offer, true))
	if e != nil {
		t.Fatal(e)
	}
	published, e := s.ApprovePublication(t.Context(), b.Token, proposal.OperationID, approvalRequest(offer, true))
	if e != nil {
		t.Fatal(e)
	}
	return published, a, b
}
func TestCommercialIndependentApprovalPinnedSubscriptionAndCompatibility(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	offer, writer, save := commercialPlan(t, p, "0")
	aPerson, bPerson := approvalIdentity(t, p), approvalIdentity(t, p)
	a := commercialGrant(t, p, aPerson, PublicationProposeScope, 50*time.Minute)
	b := commercialGrant(t, p, bPerson, PublicationApproveScope, 50*time.Minute)
	self := commercialGrant(t, p, aPerson, PublicationApproveScope, 50*time.Minute)
	reader := planGrant(t, p, bPerson, PlanReadScope, time.Minute)
	directory := issue(t, p, time.Minute)
	assign := commercialGrant(t, p, bPerson, SubscriptionAssignScope, 50*time.Minute)
	business := historyTenant(t, p)
	mux := http.NewServeMux()
	CommercialService{s}.Register(mux)
	req := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		var raw string
		if body != nil {
			v, _ := json.Marshal(body)
			raw = string(v)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String(), status)
		}
		if status != 200 && (strings.Contains(w.Body.String(), offer.PlanID) || strings.Contains(w.Body.String(), business)) {
			t.Fatal("error leaked identifiers")
		}
		return w.Body.Bytes()
	}
	propose := proposalRequest(offer, false)
	root := "/v1/platform/publication-proposals"
	req("POST", root, a.Token, propose, 400)
	propose.ZeroPriceConfirmed = true
	lifecycle := approvalGrant(t, p, aPerson, DecideScope, time.Minute)
	for _, token := range []string{lifecycle.Token, writer.Token, directory.Token, strings.Repeat("a", 64)} {
		req("POST", root, token, propose, 401)
	}
	var proposed CommercialReceipt
	raw := req("POST", root, a.Token, propose, 200)
	_ = json.Unmarshal(raw, &proposed)
	if string(raw) != string(req("POST", root, a.Token, propose, 200)) {
		t.Fatal("proposal replay differs")
	}
	approve := approvalRequest(offer, true)
	path := root + "/" + proposed.OperationID + "/approve"
	req("POST", path, self.Token, approve, 403)
	approve.ZeroPriceConfirmed = false
	req("POST", path, b.Token, approve, 400)
	approve.ZeroPriceConfirmed = true
	wrong := approve
	wrong.SnapshotDigest = strings.Repeat("a", 64)
	req("POST", path, b.Token, wrong, 409)
	var published CommercialReceipt
	raw = req("POST", path, b.Token, approve, 200)
	_ = json.Unmarshal(raw, &published)
	if published.PrincipalID == proposed.PrincipalID || published.Kind != "PUBLISH" || published.EnforcementEnabled {
		t.Fatal(published)
	}
	if string(raw) != string(req("POST", path, b.Token, approve, 200)) {
		t.Fatal("publication replay changed")
	}
	// Old M7 immutable save receipts remain byte-for-byte domain-identical.
	old, e := s.SavePlan(t.Context(), writer.Token, offer.PlanID, save)
	if e != nil || !reflect.DeepEqual(old, offer) {
		t.Fatal(old, e)
	}
	latest, e := s.Plans(t.Context(), reader.Token, PlanQuery{ID: offer.PlanID, Limit: 25})
	if e != nil || latest.Plans[0].Status != "PUBLISHED" || latest.Plans[0].Publication.OperationID != published.OperationID {
		t.Fatal(latest, e)
	}
	save.OperationID = newID()
	save.ExpectedVersion = "1"
	save.Draft.Name = "Later draft, not replacement offer"
	if _, e = s.SavePlan(t.Context(), writer.Token, offer.PlanID, save); e != nil {
		t.Fatal(e)
	}
	var offers PublicationPage
	_ = json.Unmarshal(req("GET", "/v1/platform/published-plans", reader.Token, nil, 200), &offers)
	if len(offers.Offers) != 1 || offers.Offers[0].Version != "1" {
		t.Fatal(offers)
	}
	assignBody := SubscriptionAssignRequest{newID(), offer.PlanID, "1", published.OperationID, offer.SnapshotDigest, "Explicit initial assignment"}
	subpath := "/v1/platform/tenants/" + business + "/subscription"
	draftBody := assignBody
	draftBody.Version = "2"
	req("POST", subpath, assign.Token, draftBody, 409)
	req("POST", subpath, directory.Token, assignBody, 401)
	req("POST", subpath, a.Token, assignBody, 403)
	revokeCommercial(t, p, a.GrantID)
	revokeCommercial(t, p, b.GrantID) // accepted offer survives issuer revocation
	var assigned CommercialReceipt
	raw = req("POST", subpath, assign.Token, assignBody, 200)
	_ = json.Unmarshal(raw, &assigned)
	if assigned.PlanID != offer.PlanID || assigned.Version != "1" || assigned.StartedAt == nil || assigned.EndsAt == nil || assigned.EnforcementEnabled {
		t.Fatal(assigned)
	}
	end, e := subscriptionEnd(*assigned.StartedAt, *offer.Draft.Period)
	if e != nil || !end.Equal(*assigned.EndsAt) {
		t.Fatal(end, e)
	}
	if string(raw) != string(req("POST", subpath, assign.Token, assignBody, 200)) {
		t.Fatal("assignment replay changed")
	}
	changed := assignBody
	changed.OperationID = newID()
	req("POST", subpath, assign.Token, changed, 409)
	req("POST", "/v1/platform/tenants/"+historyTenant(t, p)+"/subscription", assign.Token, assignBody, 409)
	renewed := commercialGrant(t, p, bPerson, SubscriptionAssignScope, time.Minute)
	var recovered CommercialReceiptPage
	_ = json.Unmarshal(req("GET", "/v1/platform/commercial-operations/"+assigned.OperationID, renewed.Token, nil, 200), &recovered)
	if !reflect.DeepEqual(recovered.Receipt, assigned) {
		t.Fatal("receipt recovery mismatch")
	}
	var sub SubscriptionPage
	_ = json.Unmarshal(req("GET", subpath, directory.Token, nil, 200), &sub)
	if sub.Status != "ACTIVE" || sub.Offer.Version != "1" || len(sub.History) != 1 {
		t.Fatal(sub)
	}
	req("GET", subpath, assign.Token, nil, 401)
	for _, table := range []string{"platform_commercial_operations", "platform_plan_publication_proposals", "platform_plan_publications", "platform_tenant_subscriptions", "platform_commercial_audit"} {
		if _, e = p.Exec(t.Context(), "DELETE FROM "+table); e == nil {
			t.Fatal("mutable history", table)
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions WHERE status='DRAFT'`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_publications`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_tenant_subscriptions`, 1)
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET'`, 2)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM platform_trial_events)+(SELECT count(*) FROM purchases)+(SELECT count(*) FROM inventory_movements)+(SELECT count(*) FROM supplier_financial_cutovers)+(SELECT count(*) FROM customer_receivable_cutovers)`, 0)
}
func TestCommercialConcurrentPublicationAndAssignment(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	offer, _, _ := commercialPlan(t, p, "9007199254740993")
	a := commercialGrant(t, p, approvalIdentity(t, p), PublicationProposeScope, time.Minute)
	b := commercialGrant(t, p, approvalIdentity(t, p), PublicationApproveScope, time.Minute)
	proposal := proposalRequest(offer, false)
	proposal.ExpiresAt = time.Now().UTC().Add(30 * time.Second).Truncate(time.Microsecond)
	pr, e := s.ProposePublication(t.Context(), a.Token, proposal)
	if e != nil {
		t.Fatal(e)
	}
	type result struct {
		receipt CommercialReceipt
		err     error
	}
	results := make(chan result, 4)
	barrier := make(chan struct{})
	approval := approvalRequest(offer, false)
	for range 4 {
		go func() {
			<-barrier
			r, e := s.ApprovePublication(t.Context(), b.Token, pr.OperationID, approval)
			results <- result{r, e}
		}()
	}
	close(barrier)
	var published CommercialReceipt
	for range 4 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if published.OperationID == "" {
			published = got.receipt
		} else if !reflect.DeepEqual(published, got.receipt) {
			t.Fatal("duplicate publication")
		}
	}
	business := historyTenant(t, p)
	assign := commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute)
	barrier = make(chan struct{})
	for range 2 {
		go func() {
			<-barrier
			r, e := s.AssignSubscription(t.Context(), assign.Token, business, SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, published.OperationID, offer.SnapshotDigest, "Competing initial assignment"})
			results <- result{r, e}
		}()
	}
	close(barrier)
	ok, conflicts := 0, 0
	for range 2 {
		got := <-results
		if got.err == nil {
			ok++
		} else if errors.Is(got.err, ErrCommercialState) {
			conflicts++
		} else {
			t.Fatal(got.err)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatal(ok, conflicts)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_publications`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_tenant_subscriptions`, 1)
}
func TestCommercialSQLPeriodParityAndMigration(t *testing.T) {
	p := directoryDB(t, "000020")
	run := func(direction string) error {
		b, e := os.ReadFile("../../migrations/000021_plan_publication_subscription." + direction + ".sql")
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
	for _, raw := range []string{"2024-01-31T23:59:59.123456Z", "2025-01-31T23:59:59Z", "2024-02-29T03:05:00Z", "2026-03-08T06:30:00Z"} {
		for _, period := range []PlanPeriod{{"MONTHS", 1}, {"MONTHS", 12}, {"DAYS", 1}, {"DAYS", 3660}} {
			start, _ := time.Parse(time.RFC3339Nano, raw)
			want, e := subscriptionEnd(start, period)
			if e != nil {
				t.Fatal(e)
			}
			var got time.Time
			if e = p.QueryRow(t.Context(), `SELECT platform_subscription_end($1,$2,$3)`, start, period.Unit, period.Count).Scan(&got); e != nil || !got.Equal(want) {
				t.Fatal(got, want, e)
			}
		}
	}
	_ = commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute)
	if e := run("down"); e == nil {
		t.Fatal("discarded commercial authorization")
	}
}
func TestCommercialRevocationAndAuditRollback(t *testing.T) {
	for _, mode := range []string{"proposer revoked", "proposal expired", "approval audit failure", "assign audit failure"} {
		t.Run(mode, func(t *testing.T) {
			p := directoryDB(t)
			s := Store{p}
			offer, _, _ := commercialPlan(t, p, "1")
			a := commercialGrant(t, p, approvalIdentity(t, p), PublicationProposeScope, time.Minute)
			b := commercialGrant(t, p, approvalIdentity(t, p), PublicationApproveScope, time.Minute)
			proposal := proposalRequest(offer, false)
			proposal.ExpiresAt = time.Now().UTC().Add(30 * time.Second).Truncate(time.Microsecond)
			pr, e := s.ProposePublication(t.Context(), a.Token, proposal)
			if e != nil {
				t.Fatal(e)
			}
			if mode == "proposer revoked" {
				revokeCommercial(t, p, a.GrantID)
			}
			if mode == "proposal expired" {
				if _, e = p.Exec(t.Context(), `ALTER TABLE platform_plan_publication_proposals DISABLE TRIGGER commercial_immutable; UPDATE platform_plan_publication_proposals SET expires_at=clock_timestamp()-interval '1 second'; ALTER TABLE platform_plan_publication_proposals ENABLE TRIGGER commercial_immutable`); e != nil {
					t.Fatal(e)
				}
			}
			if mode == "approval audit failure" {
				if _, e = p.Exec(t.Context(), `CREATE FUNCTION commercial_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN RAISE EXCEPTION 'private audit failure';END IF;RETURN NEW;END $$; CREATE TRIGGER commercial_fail BEFORE INSERT ON platform_commercial_audit FOR EACH ROW EXECUTE FUNCTION commercial_fail()`); e != nil {
					t.Fatal(e)
				}
			}
			published, e := s.ApprovePublication(t.Context(), b.Token, pr.OperationID, approvalRequest(offer, false))
			if mode != "assign audit failure" {
				if e == nil || published.OperationID != "" {
					t.Fatal("invalid approval accepted", published, e)
				}
				approvalCount(t, p, `SELECT count(*) FROM platform_plan_publications`, 0)
			} else {
				if e != nil {
					t.Fatal(e)
				}
				assign := commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute)
				business := historyTenant(t, p)
				if _, e = p.Exec(t.Context(), `CREATE FUNCTION commercial_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN RAISE EXCEPTION 'private audit failure';END IF;RETURN NEW;END $$; CREATE TRIGGER commercial_fail BEFORE INSERT ON platform_commercial_audit FOR EACH ROW EXECUTE FUNCTION commercial_fail()`); e != nil {
					t.Fatal(e)
				}
				out, e := s.AssignSubscription(t.Context(), assign.Token, business, SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, published.OperationID, offer.SnapshotDigest, "Should roll back"})
				if e == nil || out.OperationID != "" {
					t.Fatal(out, e)
				}
				approvalCount(t, p, `SELECT count(*) FROM platform_tenant_subscriptions`, 0)
			}
		})
	}
}

func TestCommercialSourceRevokeDuringApprovalWait(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	offer, _, _ := commercialPlan(t, p, "1")
	a := commercialGrant(t, p, approvalIdentity(t, p), PublicationProposeScope, time.Minute)
	b := commercialGrant(t, p, approvalIdentity(t, p), PublicationApproveScope, time.Minute)
	proposal := proposalRequest(offer, false)
	proposal.ExpiresAt = time.Now().UTC().Add(30 * time.Second).Truncate(time.Microsecond)
	pr, e := s.ProposePublication(t.Context(), a.Token, proposal)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	var pid int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		t.Fatal(e)
	}
	if _, e = CommercialProvision(ctx, tx, CommercialGrantRequest{Action: "revoke", GrantID: a.GrantID, RegisteredBy: "custodian", Evidence: "disposable concurrent revoke"}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := s.ApprovePublication(ctx, b.Token, pr.OperationID, approvalRequest(offer, false))
		done <- e
	}()
	for {
		var waiting bool
		if e = p.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		select {
		case e := <-done:
			t.Fatal("source revoke bypassed", e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e = <-done; !errors.Is(e, ErrCommercialState) {
		t.Fatal(e)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_publications`, 0)
	approvalCount(t, p, `SELECT count(*) FROM platform_commercial_operations`, 1)
}

func TestCommercialDatabaseSeparationAndExpiry(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	offer, _, _ := commercialPlan(t, p, "1")
	person := approvalIdentity(t, p)
	a := commercialGrant(t, p, person, PublicationProposeScope, time.Minute)
	self := commercialGrant(t, p, person, PublicationApproveScope, time.Minute)
	proposal := proposalRequest(offer, false)
	proposal.ExpiresAt = time.Now().UTC().Add(30 * time.Second).Truncate(time.Microsecond)
	pr, e := s.ProposePublication(t.Context(), a.Token, proposal)
	if e != nil {
		t.Fatal(e)
	}
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	op := newID()
	access := approvalAccess{grant: self.GrantID, principal: person, scope: PublicationApproveScope}
	if e = insertCommercial(t.Context(), tx, access, op, "PUBLISH", offer.PlanID, offer.Version, offer.SnapshotDigest, "", commercialHash("forged")); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(t.Context(), `INSERT INTO platform_plan_publications(operation_id,proposal_id,plan_id,version,snapshot_hash,policy,zero_price_confirmed,reason) SELECT $1,$2,plan_id,version,snapshot_hash,'M8_V1',false,'Forged self approval' FROM platform_commercial_operations WHERE operation_id=$2`, op, pr.OperationID); e == nil {
		t.Fatal("database allowed self approval")
	}
	_ = tx.Rollback(t.Context())
	b := commercialGrant(t, p, approvalIdentity(t, p), PublicationApproveScope, 250*time.Millisecond)
	if _, e = p.Exec(t.Context(), `CREATE FUNCTION commercial_delay() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN PERFORM pg_sleep(0.4);END IF;RETURN NEW;END $$; CREATE TRIGGER commercial_delay BEFORE INSERT ON platform_commercial_audit FOR EACH ROW EXECUTE FUNCTION commercial_delay()`); e != nil {
		t.Fatal(e)
	}
	out, e := s.ApprovePublication(t.Context(), b.Token, pr.OperationID, approvalRequest(offer, false))
	if e == nil || out.OperationID != "" {
		t.Fatal("expired approval released receipt", out, e)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_publications`, 0)
	approvalCount(t, p, `SELECT count(*) FROM platform_commercial_operations`, 1)
}

func TestCommercialSubscriptionPreservesTrialAndExpiry(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	reader := issue(t, p, time.Minute)
	tw := trialGrant(t, p, approvalIdentity(t, p), time.Minute)
	trial, e := s.StartTrial(t.Context(), tw.Token, business, TrialStartRequest{newID(), 14, "Existing independent trial"})
	if e != nil {
		t.Fatal(e)
	}
	offer, _, _ := commercialPlan(t, p, "9223372036854775807")
	published, _, _ := publishFixture(t, p, offer)
	assign := commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, time.Minute)
	r, e := s.AssignSubscription(t.Context(), assign.Token, business, SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, published.OperationID, offer.SnapshotDigest, "Independent subscription"})
	if e != nil {
		t.Fatal(e)
	}
	before, e := s.ReadTrial(t.Context(), reader.Token, business)
	if e != nil || before.Status != "ACTIVE" || !reflect.DeepEqual(before.History[0], trial) {
		t.Fatal(before, e)
	}
	// Disposable clock-position fixture for expired history; no production edit path.
	if _, e = p.Exec(t.Context(), `ALTER TABLE platform_tenant_subscriptions DISABLE TRIGGER commercial_immutable; UPDATE platform_tenant_subscriptions SET started_at=started_at-interval '2 years',ends_at=ends_at-interval '2 years'; ALTER TABLE platform_tenant_subscriptions ENABLE TRIGGER commercial_immutable`); e != nil {
		t.Fatal(e)
	}
	page, e := s.Subscription(t.Context(), reader.Token, business)
	if e != nil || page.Status != "EXPIRED" || page.Offer.Draft.PriceRupiah == nil || *page.Offer.Draft.PriceRupiah != "9223372036854775807" || page.EnforcementEnabled {
		t.Fatal(page, e)
	}
	if _, e = s.AssignSubscription(t.Context(), assign.Token, business, SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, published.OperationID, offer.SnapshotDigest, "Forbidden renewal"}); !errors.Is(e, ErrCommercialState) {
		t.Fatal(e)
	}
	final, e := s.ReadTrial(t.Context(), reader.Token, business)
	if e != nil || !reflect.DeepEqual(final.History, before.History) {
		t.Fatal(final, e)
	}
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET'`, 1)
	if r.StartedAt == nil || r.EndsAt == nil {
		t.Fatal("missing server interval")
	}
}
