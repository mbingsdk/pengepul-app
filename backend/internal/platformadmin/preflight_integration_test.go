//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func preflightFixture(t *testing.T) (*pgxpool.Pool, Credential, Credential, ProposalRequest) {
	t.Helper()
	p := directoryDB(t)
	s := Store{p}
	a := approvalGrant(t, p, approvalIdentity(t, p), ProposeScope, 50*time.Minute)
	b := approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 50*time.Minute)
	r := proposalFixture(historyTenant(t, p))
	receipt, err := s.Propose(t.Context(), a.Token, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Decide(t.Context(), b.Token, r.OperationID, decisionFixture(r, receipt, "APPROVE")); err != nil {
		t.Fatal(err)
	}
	return p, a, b, r
}

func TestPreflightHTTPIsolationAndNoExecution(t *testing.T) {
	p, a, b, r := preflightFixture(t)
	s := Store{p}
	mux := http.NewServeMux()
	ApprovalService{s}.Register(mux)
	other := approvalGrant(t, p, approvalIdentity(t, p), ProposeScope, 50*time.Minute)
	m1 := issue(t, p, time.Minute)
	for _, tc := range []struct {
		name, method, token, path, body string
		status                          int
	}{
		{"approved", "GET", b.Token, "", "", 200},
		{"own", "GET", a.Token, "", "", 200},
		{"foreign author", "GET", other.Token, "", "", 404},
		{"directory", "GET", m1.Token, "", "", 401},
		{"tenant credential", "GET", strings.Repeat("a", 64), "", "", 401},
		{"missing", "GET", "", "", "", 401},
		{"unknown grant", "GET", approvalPrefix + strings.Repeat("a", 64), "", "", 403},
		{"write prohibited", "POST", b.Token, "", "{}", 405},
		{"query prohibited", "GET", b.Token, "?business_id=" + newID(), "", 400},
		{"get body prohibited", "GET", b.Token, "", "{}", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/v1/platform/approvals/"+r.OperationID+"/preflight"+tc.path, strings.NewReader(tc.body))
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(w.Code, w.Body.String())
			}
			if tc.status == 200 {
				var report PreflightReport
				if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				if report.Status != "BLOCKED" || report.ExecutionEnabled || report.BusinessID != r.BusinessID || report.ProposalID != r.OperationID {
					t.Fatal(report)
				}
				preflightCheck(t, report.Checks, "APPROVED_DECISION", "PASS")
				preflightCheck(t, report.Checks, "EVIDENCE_INTEGRITY", "PASS")
				conflict := "PASS"
				if tc.token == a.Token {
					conflict = "UNKNOWN"
				}
				preflightCheck(t, report.Checks, "CONFLICTING_PROPOSALS", conflict)
				for _, private := range []string{"token_hash", "identity_evidence", "payable", "receivable", "cutover", "balance", "Verified operator"} {
					if strings.Contains(w.Body.String(), private) {
						t.Fatal("private data leaked", private)
					}
				}
			} else if strings.Contains(w.Body.String(), r.BusinessID) || strings.Contains(w.Body.String(), r.OperationID) {
				t.Fatal("identity leaked")
			}
		})
	}
	// Another pending candidate at the same revision blocks the approver; it does
	// not expose another principal's work to the proposer, even as a count/boolean.
	second := proposalFixture(r.BusinessID)
	if _, err := s.Propose(t.Context(), other.Token, second); err != nil {
		t.Fatal(err)
	}
	out, err := s.Preflight(t.Context(), b.Token, r.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	preflightCheck(t, out.Checks, "CONFLICTING_PROPOSALS", "BLOCKED")
	out, err = s.Preflight(t.Context(), a.Token, r.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	preflightCheck(t, out.Checks, "CONFLICTING_PROPOSALS", "UNKNOWN")
	approvalRevoke(t, p, a.GrantID)
	out, err = s.Preflight(t.Context(), b.Token, r.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	preflightCheck(t, out.Checks, "PROPOSER_AUTHORITY", "BLOCKED")
	if _, err = s.Preflight(t.Context(), a.Token, r.OperationID); err != ErrAccess {
		t.Fatal(err)
	}
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET' AND revision=1`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 3)
	approvalCount(t, p, `SELECT count(*) FROM platform_lifecycle_decisions`, 1)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM purchases)+(SELECT count(*) FROM sales_finals)+(SELECT count(*) FROM supplier_finance_operations)+(SELECT count(*) FROM inventory_movements)`, 0)
}

func TestPreflightCorruptionAndAuditFailureFailClosed(t *testing.T) {
	p, _, b, r := preflightFixture(t)
	s := Store{p}
	// Fault injection in this disposable schema only: no lifecycle gate is removed.
	if _, err := p.Exec(t.Context(), `ALTER TABLE platform_lifecycle_proposals DISABLE TRIGGER approval_immutable; UPDATE platform_lifecycle_proposals SET expected_revision=2; ALTER TABLE platform_lifecycle_proposals ENABLE TRIGGER approval_immutable`); err != nil {
		t.Fatal(err)
	}
	out, err := s.Preflight(t.Context(), b.Token, r.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	preflightCheck(t, out.Checks, "CURRENT_REVISION", "BLOCKED")
	preflightCheck(t, out.Checks, "EVIDENCE_INTEGRITY", "BLOCKED")
	if _, err = p.Exec(t.Context(), `ALTER TABLE tenant_lifecycle_events DISABLE TRIGGER USER; DELETE FROM tenant_lifecycle_events; ALTER TABLE tenant_lifecycle_events ENABLE TRIGGER USER`); err != nil {
		t.Fatal(err)
	}
	out, err = s.Preflight(t.Context(), b.Token, r.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	preflightCheck(t, out.Checks, "LIFECYCLE_BASELINE", "UNKNOWN")
	if _, err = p.Exec(t.Context(), `CREATE FUNCTION preflight_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'private preflight audit failure'; END $$; CREATE TRIGGER preflight_failure BEFORE INSERT ON platform_approval_audit FOR EACH ROW EXECUTE FUNCTION preflight_audit_failure()`); err != nil {
		t.Fatal(err)
	}
	out, err = s.Preflight(t.Context(), b.Token, r.OperationID)
	if err == nil || out.ProposalID != "" || len(out.Checks) > 0 {
		t.Fatal("partial report", out, err)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE reference LIKE 'lifecycle.preflight%'`, 2)
}

func TestPreflightConcurrentRevocationAndReads(t *testing.T) {
	p, a, b, r := preflightFixture(t)
	s := Store{p}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var blocker int
	if err = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	if _, err = ApprovalProvision(ctx, tx, ApprovalGrantRequest{Action: "revoke", GrantID: a.GrantID, RegisteredBy: "custodian", Evidence: "disposable concurrent test"}); err != nil {
		t.Fatal(err)
	}
	type result struct {
		report PreflightReport
		err    error
	}
	done := make(chan result, 1)
	go func() { report, err := s.Preflight(ctx, b.Token, r.OperationID); done <- result{report, err} }()
	for {
		var blocked bool
		if err = p.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, blocker).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case got := <-done:
			t.Fatal("revocation bypassed", got)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err == nil || got.report.ProposalID != "" {
			t.Fatal("stale report released", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE reference LIKE 'lifecycle.preflight%'`, 0)
	// A fresh read observes the revocation; parallel readers cannot mutate approval.
	results := make(chan result, 2)
	for range 2 {
		go func() { out, err := s.Preflight(ctx, b.Token, r.OperationID); results <- result{out, err} }()
	}
	for range 2 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		preflightCheck(t, got.report.Checks, "PROPOSER_AUTHORITY", "BLOCKED")
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE reference LIKE 'lifecycle.preflight%'`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_approval_operations`, 2)
}

func TestPreflightExpiryDuringAudit(t *testing.T) {
	for _, mode := range []string{"caller", "source"} {
		t.Run(mode, func(t *testing.T) {
			p, a, b, r := preflightFixture(t)
			s := Store{p}
			token := b.Token
			if mode == "caller" {
				token = approvalGrant(t, p, approvalIdentity(t, p), DecideScope, 200*time.Millisecond).Token
			} else {
				// Expire an already approved source grant during observation, without
				// relaxing a production guard or waiting for its original 50-minute TTL.
				if _, err := p.Exec(t.Context(), `ALTER TABLE platform_approval_grants DISABLE TRIGGER approval_immutable`); err != nil {
					t.Fatal(err)
				}
				if _, err := p.Exec(t.Context(), `UPDATE platform_approval_grants SET expires_at=clock_timestamp()+interval '200 milliseconds' WHERE id=$1`, a.GrantID); err != nil {
					t.Fatal(err)
				}
				if _, err := p.Exec(t.Context(), `ALTER TABLE platform_approval_grants ENABLE TRIGGER approval_immutable`); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := p.Exec(t.Context(), `CREATE FUNCTION preflight_delay() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reference LIKE 'lifecycle.preflight%' THEN PERFORM pg_sleep(0.3);END IF;RETURN NEW;END $$; CREATE TRIGGER preflight_delay BEFORE INSERT ON platform_approval_audit FOR EACH ROW EXECUTE FUNCTION preflight_delay()`); err != nil {
				t.Fatal(err)
			}
			out, err := s.Preflight(t.Context(), token, r.OperationID)
			if mode == "caller" {
				if err != ErrAccess || out.ProposalID != "" {
					t.Fatal(out, err)
				}
				approvalCount(t, p, `SELECT count(*) FROM platform_approval_audit WHERE reference LIKE 'lifecycle.preflight%'`, 0)
			} else {
				if err != nil {
					t.Fatal(err)
				}
				preflightCheck(t, out.Checks, "PROPOSER_AUTHORITY", "BLOCKED")
			}
		})
	}
}
