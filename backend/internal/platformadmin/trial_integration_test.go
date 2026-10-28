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

func trialGrant(t *testing.T, p *pgxpool.Pool, principal string, ttl time.Duration) Credential {
	t.Helper()
	tx, err := p.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	c, err := TrialProvision(t.Context(), tx, TrialGrantRequest{Action: "issue", PrincipalID: principal, Scope: TrialScope, RegisteredBy: "fixture custodian", Evidence: "disposable trial grant", ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}
func revokeTrial(t *testing.T, p *pgxpool.Pool, id string) {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = TrialProvision(t.Context(), tx, TrialGrantRequest{Action: "revoke", GrantID: id, RegisteredBy: "fixture custodian", Evidence: "disposable revocation"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
}

func TestTrialHTTPScopesReplayHistoryAndNoEnforcement(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	b1, b2 := historyTenant(t, p), historyTenant(t, p)
	person := approvalIdentity(t, p)
	writer := trialGrant(t, p, person, 50*time.Minute)
	reader := issue(t, p, 50*time.Minute)
	foreign := trialGrant(t, p, approvalIdentity(t, p), 50*time.Minute)
	approval := approvalGrant(t, p, person, ProposeScope, 50*time.Minute)
	mux := http.NewServeMux()
	TrialService{s}.Register(mux)
	req := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		var raw string
		if body != nil {
			b, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			raw = string(b)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String(), status)
		}
		if status != 200 && (strings.Contains(w.Body.String(), b1) || strings.Contains(w.Body.String(), "private")) {
			t.Fatal("leak")
		}
		return w.Body.Bytes()
	}
	root := "/v1/platform/tenants/" + b1 + "/trial"
	command := TrialStartRequest{newID(), 14, "Pilot explicitly authorized"}
	for _, token := range []string{reader.Token, approval.Token, strings.Repeat("a", 64), ""} {
		req("POST", root+"/start", token, command, 401)
	}
	req("POST", root+"/start", trialPrefix+strings.Repeat("a", 64), command, 403)
	req("GET", root, writer.Token, nil, 401)
	req("GET", root, approval.Token, nil, 401)
	var page TrialPage
	if e := json.Unmarshal(req("GET", root, reader.Token, nil, 200), &page); e != nil || page.Status != "NOT_STARTED" || len(page.History) != 0 {
		t.Fatal(page, e)
	}
	raw := req("POST", root+"/start", writer.Token, command, 200)
	var accepted TrialReceipt
	if e := json.Unmarshal(raw, &accepted); e != nil {
		t.Fatal(e)
	}
	if accepted.EnforcementEnabled || accepted.PrincipalID != person || accepted.EndsAt.Sub(accepted.StartedAt) != 14*24*time.Hour || accepted.GrantID != writer.GrantID {
		t.Fatal(accepted)
	}
	if string(raw) != string(req("POST", root+"/start", writer.Token, command, 200)) {
		t.Fatal("replay changed receipt")
	}
	changed := command
	changed.Reason = "Changed"
	req("POST", root+"/start", writer.Token, changed, 409)
	req("POST", "/v1/platform/tenants/"+b2+"/trial/start", writer.Token, command, 409)
	req("POST", root+"/start", foreign.Token, command, 409)
	changed = command
	changed.OperationID = newID()
	req("POST", root+"/start", writer.Token, changed, 409)
	getReceipt := "/v1/platform/trial-operations/" + command.OperationID
	req("GET", getReceipt, foreign.Token, nil, 404)
	req("GET", getReceipt, reader.Token, nil, 401)
	renewed := trialGrant(t, p, person, 50*time.Minute)
	var recovered TrialReceiptPage
	if e := json.Unmarshal(req("GET", getReceipt, renewed.Token, nil, 200), &recovered); e != nil || !reflect.DeepEqual(recovered.Receipt, accepted) {
		t.Fatal(recovered, e)
	}
	req("POST", root+"/start", renewed.Token, command, 409)
	if e := json.Unmarshal(req("GET", root, reader.Token, nil, 200), &page); e != nil || page.Status != "ACTIVE" || len(page.History) != 1 || !reflect.DeepEqual(page.History[0], accepted) {
		t.Fatal(page, e)
	}
	for _, private := range []string{"token_hash", "identity_evidence", "registered_by", "payable", "cutover"} {
		if strings.Contains(string(req("GET", root, reader.Token, nil, 200)), private) {
			t.Fatal("private metadata", private)
		}
	}
	revokeTrial(t, p, writer.GrantID)
	req("GET", getReceipt, writer.Token, nil, 403)
	if e := json.Unmarshal(req("GET", root, reader.Token, nil, 200), &page); e != nil || page.Status != "ACTIVE" {
		t.Fatal("issuer revoke changed trial", page, e)
	}
	for _, sql := range []string{`UPDATE platform_trial_events SET reason='changed'`, `DELETE FROM platform_trial_events`, `TRUNCATE platform_trial_events`, `UPDATE platform_trial_audit SET reference='changed'`, `DELETE FROM platform_trial_audit`, `TRUNCATE platform_trial_audit`, `UPDATE platform_trial_grants SET scope='platform.tenants.read'`} {
		if _, e := p.Exec(t.Context(), sql); e == nil {
			t.Fatal("mutable evidence", sql)
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_trial_events`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_trial_audit WHERE action='trial.start'`, 1)
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET' AND revision=1`, 2)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM purchases)+(SELECT count(*) FROM inventory_movements)+(SELECT count(*) FROM sales_finals)+(SELECT count(*) FROM supplier_finance_operations)+(SELECT count(*) FROM supplier_financial_cutovers)+(SELECT count(*) FROM inventory_cutovers)`, 0)
}

func TestTrialConcurrentStartAndPermanentUniqueness(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	grant := trialGrant(t, p, approvalIdentity(t, p), 50*time.Minute)
	r := TrialStartRequest{newID(), 1, "Explicit"}
	type result struct {
		receipt TrialReceipt
		err     error
	}
	results := make(chan result, 4)
	barrier := make(chan struct{})
	for range 4 {
		go func() {
			<-barrier
			out, e := s.StartTrial(t.Context(), grant.Token, business, r)
			results <- result{out, e}
		}()
	}
	close(barrier)
	var original TrialReceipt
	for range 4 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if original.OperationID == "" {
			original = got.receipt
		} else if !reflect.DeepEqual(original, got.receipt) {
			t.Fatal("duplicate receipt differs")
		}
	}
	// Separate commands racing for another business may accept only one lifetime trial.
	other := historyTenant(t, p)
	barrier = make(chan struct{})
	for range 2 {
		go func() {
			<-barrier
			out, e := s.StartTrial(t.Context(), grant.Token, other, TrialStartRequest{newID(), 1, "Concurrent candidate"})
			results <- result{out, e}
		}()
	}
	close(barrier)
	success, conflicts := 0, 0
	for range 2 {
		got := <-results
		if got.err == nil {
			success++
		} else if errors.Is(got.err, ErrTrialStarted) {
			conflicts++
		} else {
			t.Fatal(got.err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal(success, conflicts)
	}
	// Disposable fault injection simulates an elapsed day while retaining exact period.
	if _, e := p.Exec(t.Context(), `ALTER TABLE platform_trial_events DISABLE TRIGGER trial_immutable; UPDATE platform_trial_events SET started_at=started_at-interval '2 days',ends_at=ends_at-interval '2 days'; ALTER TABLE platform_trial_events ENABLE TRIGGER trial_immutable`); e != nil {
		t.Fatal(e)
	}
	reader := issue(t, p, time.Minute)
	out, e := s.ReadTrial(t.Context(), reader.Token, business)
	if e != nil || out.Status != "EXPIRED" {
		t.Fatal(out, e)
	}
	if _, e = s.StartTrial(t.Context(), grant.Token, business, TrialStartRequest{newID(), 1, "Restart forbidden"}); !errors.Is(e, ErrTrialStarted) {
		t.Fatal(e)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_trial_events`, 2)
}

func TestTrialRollbackExpiryAndDatabaseGuards(t *testing.T) {
	for _, mode := range []string{"audit failure", "writer expiry", "reader expiry"} {
		t.Run(mode, func(t *testing.T) {
			p := directoryDB(t)
			s := Store{p}
			business := historyTenant(t, p)
			ttl := time.Minute
			if mode == "writer expiry" {
				ttl = 200 * time.Millisecond
			}
			writer := trialGrant(t, p, approvalIdentity(t, p), ttl)
			body := `IF NEW.action='trial.start' THEN RAISE EXCEPTION 'private audit failure'; END IF;`
			if mode != "audit failure" {
				body = `PERFORM pg_sleep(0.3);`
			}
			if _, e := p.Exec(t.Context(), `CREATE FUNCTION trial_test_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN `+body+` RETURN NEW;END $$; CREATE TRIGGER trial_test_audit BEFORE INSERT ON platform_trial_audit FOR EACH ROW EXECUTE FUNCTION trial_test_audit()`); e != nil {
				t.Fatal(e)
			}
			if mode == "reader expiry" {
				reader := issue(t, p, 200*time.Millisecond)
				out, e := s.ReadTrial(t.Context(), reader.Token, business)
				if !errors.Is(e, ErrAccess) || out.BusinessID != "" {
					t.Fatal(out, e)
				}
			} else {
				out, e := s.StartTrial(t.Context(), writer.Token, business, TrialStartRequest{newID(), 1, "Atomic"})
				if e == nil || out.OperationID != "" {
					t.Fatal("partial receipt", out, e)
				}
			}
			approvalCount(t, p, `SELECT count(*) FROM platform_trial_events`, 0)
			approvalCount(t, p, `SELECT count(*) FROM platform_trial_audit WHERE action IN ('trial.start','trial.read')`, 0)
		})
	}
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	writer := trialGrant(t, p, approvalIdentity(t, p), time.Minute)
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = tx.Exec(t.Context(), `INSERT INTO platform_trial_events(business_id,operation_id,principal_id,grant_id,kind,duration_days,reason,request_hash,started_at,ends_at) VALUES($1,$2,$3,$4,'STARTED',1,'No audit',decode(repeat('ab',32),'hex'),'2000-01-01','2000-01-02')`, business, newID(), writer.OperatorID, writer.GrantID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e == nil {
		t.Fatal("missing audit accepted")
	}
	// Database rejects foreign principal, duration, and missing tenant independently.
	for _, query := range []struct {
		name, principal, business string
		days                      int64
	}{{"foreign principal", newID(), business, 1}, {"duration", writer.OperatorID, business, 91}, {"missing tenant", writer.OperatorID, newID(), 1}} {
		t.Run(query.name, func(t *testing.T) {
			if _, e := p.Exec(t.Context(), `INSERT INTO platform_trial_events(business_id,operation_id,principal_id,grant_id,kind,duration_days,reason,request_hash) VALUES($1,$2,$3,$4,'STARTED',$5,'Invalid',decode(repeat('ab',32),'hex'))`, query.business, newID(), query.principal, writer.GrantID, query.days); e == nil {
				t.Fatal("database accepted")
			}
		})
	}
	if _, e = s.StartTrial(t.Context(), writer.Token, business, TrialStartRequest{newID(), 1, "After rollback"}); e != nil {
		t.Fatal(e)
	}
}

func TestTrialConcurrentRevocation(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	business := historyTenant(t, p)
	writer := trialGrant(t, p, approvalIdentity(t, p), time.Minute)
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
	if _, e = TrialProvision(ctx, tx, TrialGrantRequest{Action: "revoke", GrantID: writer.GrantID, RegisteredBy: "custodian", Evidence: "disposable concurrent revoke"}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := s.StartTrial(ctx, writer.Token, business, TrialStartRequest{newID(), 1, "Should fail"})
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
			t.Fatal("bypassed revoke", e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e = <-done; !errors.Is(e, ErrAccess) {
		t.Fatal(e)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_trial_events`, 0)
}

func TestTrialMigrationUpDownReapply(t *testing.T) {
	p := directoryDB(t, "000018")
	business := historyTenant(t, p)
	run := func(direction string) error {
		b, e := os.ReadFile("../../migrations/000019_platform_trials." + direction + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		_, e = p.Exec(t.Context(), string(b))
		return e
	}
	for _, direction := range []string{"up", "down", "up"} {
		if e := run(direction); e != nil {
			t.Fatal(direction, e)
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET'`, 1)
	reader := issue(t, p, time.Minute)
	out, e := (Store{p}).ReadTrial(t.Context(), reader.Token, business)
	if e != nil || out.Status != "NOT_STARTED" {
		t.Fatal(out, e)
	}
	if e = run("down"); e == nil {
		t.Fatal("discarded immutable read audit")
	}
}
