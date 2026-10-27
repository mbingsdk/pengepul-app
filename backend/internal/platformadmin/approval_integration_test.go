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

func approvalIdentity(t *testing.T, p *pgxpool.Pool) string {
	t.Helper()
	id := newID()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	_, e = ApprovalProvision(t.Context(), tx, ApprovalGrantRequest{Action: "register", PrincipalID: id, Subject: "fixture:" + id, DisplayName: "Verified operator", RegisteredBy: "fixture custodian", Evidence: "disposable verified identity"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return id
}
func approvalGrant(t *testing.T, p *pgxpool.Pool, id, scope string, ttl time.Duration) Credential {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	c, e := ApprovalProvision(t.Context(), tx, ApprovalGrantRequest{Action: "issue", PrincipalID: id, Scope: scope, RegisteredBy: "fixture custodian", Evidence: "disposable capability", ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return c
}
func approvalRevoke(t *testing.T, p *pgxpool.Pool, id string) {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = ApprovalProvision(t.Context(), tx, ApprovalGrantRequest{Action: "revoke", GrantID: id, RegisteredBy: "fixture custodian", Evidence: "revoke fixture"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
}
func proposalFixture(business string) ProposalRequest {
	return ProposalRequest{newID(), business, Active, 1, "Reviewed onboarding proposal", time.Now().UTC().Add(10 * time.Minute).Truncate(time.Microsecond)}
}
func decisionFixture(p ProposalRequest, receipt ApprovalReceipt, kind string) DecisionRequest {
	return DecisionRequest{newID(), p.BusinessID, kind, receipt.RequestDigest, "Independent reviewed decision"}
}
func approvalCount(t *testing.T, p *pgxpool.Pool, query string, want int) {
	t.Helper()
	var n int
	if e := p.QueryRow(t.Context(), query).Scan(&n); e != nil || n != want {
		t.Fatal(query, n, want, e)
	}
}

func TestApprovalHTTPAuthorityReplayIsolationAndNoExecution(t *testing.T) {
	ctx := t.Context()
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	other := historyTenant(t, p)
	proposer := approvalIdentity(t, p)
	reviewer := approvalIdentity(t, p)
	stranger := approvalIdentity(t, p)
	a := approvalGrant(t, p, proposer, ProposeScope, 50*time.Minute)
	b := approvalGrant(t, p, reviewer, DecideScope, 50*time.Minute)
	self := approvalGrant(t, p, proposer, DecideScope, 50*time.Minute)
	foreign := approvalGrant(t, p, stranger, ProposeScope, 50*time.Minute)
	mux := http.NewServeMux()
	ApprovalService{s}.Register(mux)
	request := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		raw := ""
		if body != nil {
			data, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			raw = string(data)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(method, path, w.Code, w.Body.String(), status)
		}
		if status != 200 {
			var failure map[string]string
			if e := json.Unmarshal(w.Body.Bytes(), &failure); e != nil || len(failure) != 1 || failure["code"] == "" {
				t.Fatal("unsafe error", w.Body.String())
			}
		}
		return w.Body.Bytes()
	}
	root := "/v1/platform/approvals"
	request("GET", root, "", nil, 401)
	m1 := issue(t, p, time.Minute)
	request("GET", root, m1.Token, nil, 401)
	request("GET", root, approvalPrefix+strings.Repeat("a", 64), nil, 403)
	r := proposalFixture(business)
	request("POST", root, b.Token, r, 403)
	var created ApprovalReceipt
	raw := request("POST", root, a.Token, r, 200)
	if e := json.Unmarshal(raw, &created); e != nil {
		t.Fatal(e)
	}
	if created.OperationID != r.OperationID || created.ProposalID != r.OperationID || created.ExecutionEnabled || created.PrincipalID != proposer {
		t.Fatal(created)
	}
	if string(request("POST", root, a.Token, r, 200)) != string(raw) {
		t.Fatal("receipt changed on replay")
	}
	changed := r
	changed.Reason = "changed review"
	request("POST", root, a.Token, changed, 409)
	changed = r
	changed.BusinessID = other
	request("POST", root, a.Token, changed, 409)
	request("GET", root+"/"+r.OperationID, foreign.Token, nil, 404)
	request("GET", root+"/"+r.OperationID, b.Token, nil, 200)
	d := decisionFixture(r, created, "APPROVE")
	request("POST", root+"/"+r.OperationID+"/decisions", a.Token, d, 403)
	request("POST", root+"/"+r.OperationID+"/decisions", self.Token, d, 403)
	cross := d
	cross.BusinessID = other
	request("POST", root+"/"+r.OperationID+"/decisions", b.Token, cross, 404)
	decisionRaw := request("POST", root+"/"+r.OperationID+"/decisions", b.Token, d, 200)
	if string(request("POST", root+"/"+r.OperationID+"/decisions", b.Token, d, 200)) != string(decisionRaw) {
		t.Fatal("decision replay changed")
	}
	changedD := d
	changedD.Decision = "REJECT"
	request("POST", root+"/"+r.OperationID+"/decisions", b.Token, changedD, 409)
	changedD = d
	changedD.OperationID = newID()
	request("POST", root+"/"+r.OperationID+"/decisions", b.Token, changedD, 409)
	receiptPage, e := s.ReadApprovalReceipt(ctx, b.Token, d.OperationID)
	if e != nil || receiptPage.Receipt.Kind != "APPROVE" || receiptPage.Receipt.ExecutionEnabled {
		t.Fatal(receiptPage, e)
	}
	request("GET", "/v1/platform/approval-operations/"+d.OperationID, a.Token, nil, 404)
	next := proposalFixture(other)
	second, e := s.Propose(ctx, a.Token, next)
	if e != nil {
		t.Fatal(e)
	}
	reject := decisionFixture(next, second, "REJECT")
	if _, e = s.Decide(ctx, b.Token, next.OperationID, reject); e != nil {
		t.Fatal(e)
	}
	reject.OperationID = newID()
	reject.Decision = "APPROVE"
	if _, e = s.Decide(ctx, b.Token, next.OperationID, reject); !errors.Is(e, ErrApprovalState) {
		t.Fatal("rejection reopened", e)
	}
	first, e := s.Approvals(ctx, b.Token, ApprovalQuery{Limit: 1})
	if e != nil || len(first.Proposals) != 1 || first.NextCursor == "" {
		t.Fatal(first, e)
	}
	last, e := s.Approvals(ctx, b.Token, ApprovalQuery{Limit: 1, Cursor: first.NextCursor})
	if e != nil || len(last.Proposals) != 1 || last.NextCursor != "" || first.Proposals[0].ID == last.Proposals[0].ID {
		t.Fatal(last, e)
	}
	if _, e = s.Approvals(ctx, a.Token, ApprovalQuery{Limit: 1, Cursor: first.NextCursor}); !errors.Is(e, ErrRequest) {
		t.Fatal("cross actor cursor", e)
	}
	if _, e = s.Approvals(ctx, b.Token, ApprovalQuery{Limit: 1, BusinessID: other, Cursor: first.NextCursor}); !errors.Is(e, ErrRequest) {
		t.Fatal("cross filter cursor", e)
	}
	for _, statement := range []string{`UPDATE platform_lifecycle_decisions SET reason='tampered'`, `DELETE FROM platform_lifecycle_decisions`, `TRUNCATE platform_lifecycle_decisions`, `UPDATE platform_approval_operations SET request_hash=decode(repeat('ab',32),'hex')`} {
		if _, e := p.Exec(ctx, statement); e == nil {
			t.Fatal("immutable evidence changed", statement)
		}
	}
	// Revocation invalidates usefulness, never rewrites an accepted decision.
	approvalRevoke(t, p, a.GrantID)
	page, e := s.Approvals(ctx, b.Token, ApprovalQuery{ID: r.OperationID, Limit: 25})
	if e != nil || page.Proposals[0].State != "REVOKED" || page.Proposals[0].Decision.Kind != "APPROVE" || page.Proposals[0].CanDecide {
		t.Fatal(page, e)
	}
	recovered, e := s.ReadApprovalReceipt(ctx, b.Token, d.OperationID)
	if e != nil || !reflect.DeepEqual(recovered.Receipt, receiptPage.Receipt) {
		t.Fatal("historical receipt changed", e)
	}
	request("GET", root, a.Token, nil, 403)
	approvalRevoke(t, p, b.GrantID)
	request("GET", root, b.Token, nil, 403)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 4)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE action='operation.accept'`, 4)
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE revision<>1 OR status<>'UNSET'`, 0)
	for _, table := range []string{"supplier_financial_cutovers", "inventory_cutovers", "customer_receivable_cutovers", "supplier_finance_operations", "inventory_movements", "sales_finals"} {
		approvalCount(t, p, "SELECT count(*) FROM "+table, 0)
	}
}

func TestApprovalConcurrentDuplicateAndCompetingDecisions(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	a := approvalGrant(t, p, approvalIdentity(t, p), ProposeScope, 50*time.Minute)
	b := approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 50*time.Minute)
	c := approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 50*time.Minute)
	r := proposalFixture(business)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	type result struct {
		receipt ApprovalReceipt
		err     error
	}
	done := make(chan result, 4)
	start := make(chan struct{})
	for range 4 {
		go func() { <-start; receipt, e := s.Propose(ctx, a.Token, r); done <- result{receipt, e} }()
	}
	close(start)
	var receipt ApprovalReceipt
	for i := 0; i < 4; i++ {
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		if i == 0 {
			receipt = got.receipt
		} else if !reflect.DeepEqual(receipt, got.receipt) {
			t.Fatal("duplicate receipt mismatch")
		}
	}
	approve := decisionFixture(r, receipt, "APPROVE")
	reject := decisionFixture(r, receipt, "REJECT")
	go func() { out, e := s.Decide(ctx, b.Token, r.OperationID, approve); done <- result{out, e} }()
	go func() { out, e := s.Decide(ctx, c.Token, r.OperationID, reject); done <- result{out, e} }()
	successes, conflicts := 0, 0
	for range 2 {
		got := <-done
		if got.err == nil {
			successes++
		} else if errors.Is(got.err, ErrApprovalState) {
			conflicts++
		} else {
			t.Fatal(got.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal(successes, conflicts)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_lifecycle_proposals`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_lifecycle_decisions`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 2)
}

func TestApprovalDatabaseGuardsAtomicityAndExpiry(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	ctx := t.Context()
	business := historyTenant(t, p)
	person := approvalIdentity(t, p)
	a := approvalGrant(t, p, person, ProposeScope, 50*time.Minute)
	self := approvalGrant(t, p, person, DecideScope, 50*time.Minute)
	r := proposalFixture(business)
	receipt, e := s.Propose(ctx, a.Token, r)
	if e != nil {
		t.Fatal(e)
	}
	// Direct SQL cannot bypass the distinct-principal rule with a second grant.
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	op := newID()
	if _, e = tx.Exec(ctx, `INSERT INTO platform_approval_operations(operation_id,business_id,principal_id,grant_id,scope,kind,request_hash) VALUES($1,$2,$3,$4,$5,'APPROVE',decode(repeat('ab',32),'hex'))`, op, business, person, self.GrantID, DecideScope); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_lifecycle_decisions(operation_id,business_id,proposal_id,proposal_digest,reason) VALUES($1,$2,$3,decode($4,'hex'),'self')`, op, business, r.OperationID, receipt.RequestDigest); e == nil {
		t.Fatal("database allowed self approval")
	}
	_ = tx.Rollback(ctx)
	for _, table := range []string{"platform_approval_principals", "platform_approval_grants", "platform_approval_operations", "platform_lifecycle_proposals", "platform_approval_audit"} {
		for _, statement := range []string{"DELETE FROM " + table, "TRUNCATE " + table} {
			if _, e = p.Exec(ctx, statement); e == nil {
				t.Fatal("mutated evidence", statement)
			}
		}
	}
	// Audit failure must roll back both proposal and its operation receipt.
	if _, e = p.Exec(ctx, `CREATE FUNCTION reject_approval_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN RAISE EXCEPTION 'private audit error'; END IF;RETURN NEW;END $$; CREATE TRIGGER reject_approval_audit BEFORE INSERT ON platform_approval_audit FOR EACH ROW EXECUTE FUNCTION reject_approval_audit()`); e != nil {
		t.Fatal(e)
	}
	failed := proposalFixture(business)
	out, e := s.Propose(ctx, a.Token, failed)
	if e == nil || out.OperationID != "" {
		t.Fatal("partial response", out, e)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 1)
	if _, e = p.Exec(ctx, `DROP TRIGGER reject_approval_audit ON platform_approval_audit`); e != nil {
		t.Fatal(e)
	}
	// Deferred guard rejects a receipt that lacks its evidence/audit, even direct SQL.
	tx, e = p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `INSERT INTO platform_approval_operations(operation_id,business_id,principal_id,grant_id,scope,kind,request_hash) VALUES($1,$2,$3,$4,$5,'PROPOSE',decode(repeat('ab',32),'hex'))`, newID(), business, person, a.GrantID, ProposeScope); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e == nil {
		t.Fatal("orphan receipt committed")
	}
	// Proposal expiry is server time; no status transition follows expiry.
	short := proposalFixture(business)
	short.ExpiresAt = time.Now().UTC().Add(150 * time.Millisecond).Truncate(time.Microsecond)
	shortReceipt, e := s.Propose(ctx, a.Token, short)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exec(ctx, `SELECT pg_sleep(0.2)`); e != nil {
		t.Fatal(e)
	}
	b := approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 50*time.Minute)
	if _, e = s.Decide(ctx, b.Token, short.OperationID, decisionFixture(short, shortReceipt, "APPROVE")); !errors.Is(e, ErrApprovalState) {
		t.Fatal("expired proposal accepted", e)
	}
	page, e := s.Approvals(ctx, b.Token, ApprovalQuery{ID: short.OperationID, Limit: 1})
	if e != nil || page.Proposals[0].State != "EXPIRED" || page.Proposals[0].CanDecide {
		t.Fatal(page, e)
	}
	stale := proposalFixture(business)
	stale.ExpectedRevision = 2
	if _, e = s.Propose(ctx, a.Token, stale); !errors.Is(e, ErrStaleProposal) {
		t.Fatal(e)
	}
}

func TestApprovalMigrationAndIdentityUniqueness(t *testing.T) {
	p := directoryDB(t, "000017")
	migrate := func(direction string) error {
		t.Helper()
		b, e := os.ReadFile("../../migrations/000018_platform_approvals." + direction + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		_, e = p.Exec(t.Context(), string(b))
		return e
	}
	for _, direction := range []string{"up", "down", "up"} {
		if e := migrate(direction); e != nil {
			t.Fatal(direction, e)
		}
	}
	id := approvalIdentity(t, p)
	if _, e := p.Exec(t.Context(), `INSERT INTO platform_approval_principals(id,subject,display_name,registered_by,identity_evidence) SELECT $1,subject,'alias','custodian','test' FROM platform_approval_principals WHERE id=$2`, newID(), id); e == nil {
		t.Fatal("same subject registered twice")
	}
	if e := migrate("down"); e == nil {
		t.Fatal("rollback discarded identity")
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_principals`, 1)
}

func TestApprovalRevocationDuringDecisionWait(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	a := approvalGrant(t, p, approvalIdentity(t, p), ProposeScope, 50*time.Minute)
	b := approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 50*time.Minute)
	r := proposalFixture(business)
	receipt, e := s.Propose(t.Context(), a.Token, r)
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
	var blocker int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); e != nil {
		t.Fatal(e)
	}
	if _, e = ApprovalProvision(ctx, tx, ApprovalGrantRequest{Action: "revoke", GrantID: a.GrantID, RegisteredBy: "fixture custodian", Evidence: "concurrent revoke"}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := s.Decide(ctx, b.Token, r.OperationID, decisionFixture(r, receipt, "APPROVE"))
		done <- e
	}()
	for {
		var blocked bool
		if e = p.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, blocker).Scan(&blocked); e != nil {
			t.Fatal(e)
		}
		if blocked {
			break
		}
		select {
		case e := <-done:
			t.Fatal("decision bypassed revocation", e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if !errors.Is(e, ErrApprovalState) {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_lifecycle_decisions`, 0)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 1)
}
func TestApprovalExpiryDuringAuditRollsBack(t *testing.T) {
	for _, mode := range []string{"approver", "proposal"} {
		t.Run(mode, func(t *testing.T) {
			p := directoryDB(t)
			s := Store{p}
			business := historyTenant(t, p)
			a := approvalGrant(t, p, approvalIdentity(t, p), ProposeScope, 50*time.Minute)
			who := approvalIdentity(t, p)
			ttl := 50 * time.Minute
			if mode == "approver" {
				ttl = 250 * time.Millisecond
			}
			b := approvalGrant(t, p, who, DecideScope, ttl)
			r := proposalFixture(business)
			if mode == "proposal" {
				r.ExpiresAt = time.Now().UTC().Add(250 * time.Millisecond).Truncate(time.Microsecond)
			}
			receipt, e := s.Propose(t.Context(), a.Token, r)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = p.Exec(t.Context(), `CREATE FUNCTION delay_decision_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN PERFORM pg_sleep(0.35); END IF;RETURN NEW;END $$; CREATE TRIGGER delay_decision_audit BEFORE INSERT ON platform_approval_audit FOR EACH ROW EXECUTE FUNCTION delay_decision_audit()`); e != nil {
				t.Fatal(e)
			}
			out, e := s.Decide(t.Context(), b.Token, r.OperationID, decisionFixture(r, receipt, "APPROVE"))
			if e == nil || out.OperationID != "" {
				t.Fatal("expired decision exposed receipt", out, e)
			}
			approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 1)
			approvalCount(t, p, `SELECT count(*) FROM platform_lifecycle_decisions`, 0)
			approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE action='operation.accept'`, 1)
		})
	}
}
