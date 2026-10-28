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

func planGrant(t *testing.T, p *pgxpool.Pool, person, scope string, ttl time.Duration) Credential {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	c, e := PlanProvision(t.Context(), tx, PlanGrantRequest{Action: "issue", PrincipalID: person, Scope: scope, RegisteredBy: "fixture custodian", Evidence: "disposable plan authority", ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return c
}
func planCommand() PlanSaveRequest {
	return PlanSaveRequest{newID(), "0", "Explicit draft fixture", emptyPlanDraft()}
}
func TestPlanHTTPScopesExactMoneyVersionHistoryAndReplay(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	person := approvalIdentity(t, p)
	reader := planGrant(t, p, person, PlanReadScope, 50*time.Minute)
	writer := planGrant(t, p, person, PlanWriteScope, 50*time.Minute)
	other := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, time.Minute)
	mux := http.NewServeMux()
	PlanService{s}.Register(mux)
	req := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		var raw string
		if body != nil {
			b, _ := json.Marshal(body)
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
		if status != 200 && strings.Contains(w.Body.String(), "private") {
			t.Fatal("leak")
		}
		return w.Body.Bytes()
	}
	root := "/v1/platform/plans"
	id := newID()
	command := planCommand()
	price := "9007199254740993"
	command.Draft.PriceRupiah = &price
	directory := issue(t, p, time.Minute)
	trial := trialGrant(t, p, person, time.Minute)
	for _, token := range []string{directory.Token, trial.Token, strings.Repeat("a", 64), ""} {
		req("GET", root, token, nil, 401)
	}
	req("GET", root, writer.Token, nil, 403)
	req("POST", root+"/"+id+"/drafts", reader.Token, command, 403)
	var receipt PlanReceipt
	if e := json.Unmarshal(req("POST", root+"/"+id+"/drafts", writer.Token, command, 200), &receipt); e != nil || receipt.Version != "1" || receipt.PublicationEnabled || receipt.Draft.PriceRupiah == nil || *receipt.Draft.PriceRupiah != price {
		t.Fatal(receipt, e)
	}
	var replay PlanReceipt
	_ = json.Unmarshal(req("POST", root+"/"+id+"/drafts", writer.Token, command, 200), &replay)
	if !reflect.DeepEqual(replay, receipt) {
		t.Fatal("receipt replay changed")
	}
	changed := command
	changed.Reason = "Changed"
	req("POST", root+"/"+id+"/drafts", writer.Token, changed, 409)
	req("POST", root+"/"+newID()+"/drafts", writer.Token, command, 409)
	req("GET", "/v1/platform/plan-operations/"+command.OperationID, reader.Token, nil, 403)
	req("GET", "/v1/platform/plan-operations/"+command.OperationID, other.Token, nil, 404)
	renewed := planGrant(t, p, person, PlanWriteScope, time.Minute)
	var recovered PlanReceiptPage
	_ = json.Unmarshal(req("GET", "/v1/platform/plan-operations/"+command.OperationID, renewed.Token, nil, 200), &recovered)
	if !reflect.DeepEqual(recovered.Receipt, receipt) {
		t.Fatal(recovered)
	}
	changed = command
	changed.OperationID = newID()
	changed.ExpectedVersion = "1"
	changed.Draft.Name = "Revised disposable draft"
	max := "9223372036854775807"
	changed.Draft.PriceRupiah = &max
	changed.Draft.Entitlements.Devices = PlanLimit{"CAPPED", &max}
	req("POST", root+"/"+id+"/drafts", writer.Token, changed, 200)
	var history PlanPage
	_ = json.Unmarshal(req("GET", root+"/"+id+"/versions?limit=1", reader.Token, nil, 200), &history)
	if len(history.Plans) != 1 || history.Plans[0].Version != "1" || history.NextCursor == "" {
		t.Fatal(history)
	}
	var next PlanPage
	_ = json.Unmarshal(req("GET", root+"/"+id+"/versions?limit=1&cursor="+history.NextCursor, reader.Token, nil, 200), &next)
	if len(next.Plans) != 1 || next.Plans[0].Version != "2" || next.NextCursor != "" {
		t.Fatal(next)
	}
	req("GET", root+"/"+newID()+"/versions?cursor="+history.NextCursor, reader.Token, nil, 400)
	var old PlanPage
	_ = json.Unmarshal(req("GET", root+"/"+id+"/versions/1", reader.Token, nil, 200), &old)
	if !reflect.DeepEqual(old.Plans[0], receipt.PlanVersion) {
		t.Fatal("history mutated")
	}
	var list PlanPage
	raw := req("GET", root+"?q=Revised&status=DRAFT", reader.Token, nil, 200)
	_ = json.Unmarshal(raw, &list)
	if len(list.Plans) != 1 || list.Plans[0].Version != "2" {
		t.Fatal(list)
	}
	for _, private := range []string{"token_hash", "identity_evidence", "request_digest", "grant_id"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("private read field", private)
		}
	}
	// No publication handler is registered; this is the router's ordinary 404.
	missing := httptest.NewRecorder()
	mux.ServeHTTP(missing, httptest.NewRequest("POST", root+"/"+id+"/publish", nil))
	if missing.Code != 404 {
		t.Fatal("publication route exists", missing.Code)
	}
	for _, query := range []string{`UPDATE platform_plan_versions SET name='tampered'`, `DELETE FROM platform_plan_versions`, `TRUNCATE platform_plan_versions`, `UPDATE platform_plans SET code='changed'`, `DELETE FROM platform_plan_audit`, `TRUNCATE platform_plan_audit`} {
		if _, e := p.Exec(t.Context(), query); e == nil {
			t.Fatal("mutable catalog", query)
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_audit WHERE action='plan.save'`, 2)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM platform_trial_events)+(SELECT count(*) FROM purchases)+(SELECT count(*) FROM sales_finals)+(SELECT count(*) FROM inventory_movements)`, 0)
	// Independent read revocation cannot change accepted snapshots.
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = PlanProvision(t.Context(), tx, PlanGrantRequest{Action: "revoke", GrantID: reader.GrantID, RegisteredBy: "custodian", Evidence: "disposable reader revoke"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	req("GET", root, reader.Token, nil, 403)
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions`, 2)
}
func TestPlanDatabaseEntitlementAndPublicationGuards(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	grant := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, time.Minute)
	id := newID()
	r := planCommand()
	if _, e := s.SavePlan(t.Context(), grant.Token, id, r); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ name, raw string }{{"null mode", `{"mode":null,"value":null}`}, {"missing mode", `{"value":"0"}`}, {"overflow", `{"mode":"CAPPED","value":"9223372036854775808"}`}, {"numeric value", `{"mode":"CAPPED","value":1}`}, {"unlimited not zero", `{"mode":"UNLIMITED","value":"0"}`}} {
		t.Run(tc.name, func(t *testing.T) {
			var valid bool
			if e := p.QueryRow(t.Context(), `SELECT platform_plan_limit_valid($1::jsonb)`, tc.raw).Scan(&valid); e != nil || valid {
				t.Fatal(valid, e)
			}
		})
	}
	for _, ent := range []string{`{"features":[{"code":"a","available":null}],"users":{"mode":"UNSPECIFIED","value":null},"devices":{"mode":"UNLIMITED","value":null},"usage":[]}`, `{"features":[],"users":{"mode":"UNSPECIFIED","value":null},"devices":{"mode":"UNLIMITED","value":null},"usage":[{"code":"x","unit":null,"window":"PER_PERIOD","limit":{"mode":"UNLIMITED","value":null}}]}`} {
		var valid bool
		if e := p.QueryRow(t.Context(), `SELECT platform_plan_entitlements_valid($1::jsonb)`, ent).Scan(&valid); e != nil || valid {
			t.Fatal(valid, e)
		}
	}
	for _, status := range []string{"PUBLISHED", "ARCHIVED"} {
		if _, e := p.Exec(t.Context(), `INSERT INTO platform_plan_versions(plan_id,version,previous_version,operation_id,principal_id,grant_id,scope,code,name,description,status,entitlements,reason,request_hash,snapshot_hash) SELECT plan_id,2,1,$1,principal_id,grant_id,scope,code,name,description,$2,entitlements,'forbidden',request_hash,snapshot_hash FROM platform_plan_versions WHERE plan_id=$3`, newID(), status, id); e == nil {
			t.Fatal("publication bypass", status)
		}
	}
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	if _, e = tx.Exec(t.Context(), `INSERT INTO platform_plan_versions(plan_id,version,previous_version,operation_id,principal_id,grant_id,scope,code,name,description,status,entitlements,reason,request_hash,snapshot_hash) SELECT plan_id,2,1,$1,principal_id,grant_id,scope,code,name,description,status,entitlements,'no audit',request_hash,snapshot_hash FROM platform_plan_versions WHERE plan_id=$2`, newID(), id); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e == nil {
		t.Fatal("unreceipted version committed")
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions`, 1)
}
func TestPlanConcurrentReplayAndStaleDraft(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	writer := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, time.Minute)
	id := newID()
	r := planCommand()
	type result struct {
		receipt PlanReceipt
		err     error
	}
	results := make(chan result, 4)
	barrier := make(chan struct{})
	for range 4 {
		go func() { <-barrier; out, e := s.SavePlan(t.Context(), writer.Token, id, r); results <- result{out, e} }()
	}
	close(barrier)
	var first PlanReceipt
	for range 4 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if first.PlanID == "" {
			first = got.receipt
		} else if !reflect.DeepEqual(first, got.receipt) {
			t.Fatal("replay changed")
		}
	}
	barrier = make(chan struct{})
	for range 2 {
		go func() {
			<-barrier
			q := r
			q.OperationID = newID()
			q.ExpectedVersion = "1"
			out, e := s.SavePlan(t.Context(), writer.Token, id, q)
			results <- result{out, e}
		}()
	}
	close(barrier)
	accepted, conflict := 0, 0
	for range 2 {
		got := <-results
		if got.err == nil {
			accepted++
		} else if errors.Is(got.err, ErrPlanStale) {
			conflict++
		} else {
			t.Fatal(got.err)
		}
	}
	if accepted != 1 || conflict != 1 {
		t.Fatal(accepted, conflict)
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_plan_audit WHERE action='plan.save'`, 2)
}
func TestPlanAuditRollbackAndExpiry(t *testing.T) {
	for _, mode := range []string{"write audit failure", "write expiry", "read expiry"} {
		t.Run(mode, func(t *testing.T) {
			p := directoryDB(t)
			s := Store{p}
			scope := PlanWriteScope
			ttl := time.Minute
			if mode != "write audit failure" {
				ttl = 200 * time.Millisecond
			}
			if mode == "read expiry" {
				scope = PlanReadScope
			}
			grant := planGrant(t, p, approvalIdentity(t, p), scope, ttl)
			body := `RAISE EXCEPTION 'private audit failure';`
			if mode != "write audit failure" {
				body = `PERFORM pg_sleep(0.3);`
			}
			if _, e := p.Exec(t.Context(), `CREATE FUNCTION plan_test_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN `+body+` RETURN NEW;END $$; CREATE TRIGGER plan_test_audit BEFORE INSERT ON platform_plan_audit FOR EACH ROW EXECUTE FUNCTION plan_test_audit()`); e != nil {
				t.Fatal(e)
			}
			if scope == PlanWriteScope {
				out, e := s.SavePlan(t.Context(), grant.Token, newID(), planCommand())
				if e == nil || out.PlanID != "" {
					t.Fatal("partial receipt", out, e)
				}
			} else {
				out, e := s.Plans(t.Context(), grant.Token, PlanQuery{Limit: 25})
				if !errors.Is(e, ErrAccess) || len(out.Plans) > 0 || !out.ObservedAt.IsZero() {
					t.Fatal(out, e)
				}
			}
			approvalCount(t, p, `SELECT count(*) FROM platform_plans`, 0)
			approvalCount(t, p, `SELECT count(*) FROM platform_plan_versions`, 0)
			approvalCount(t, p, `SELECT count(*) FROM platform_plan_audit WHERE action IN ('plan.save','plan.read')`, 0)
		})
	}
}
func TestPlanRevocationDuringWriteWait(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	writer := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, time.Minute)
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
	if _, e = PlanProvision(ctx, tx, PlanGrantRequest{Action: "revoke", GrantID: writer.GrantID, RegisteredBy: "custodian", Evidence: "disposable revoke"}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { _, e := s.SavePlan(ctx, writer.Token, newID(), planCommand()); done <- e }()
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
			t.Fatal("revocation bypass", e)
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
	approvalCount(t, p, `SELECT count(*) FROM platform_plans`, 0)
}
func TestPlanMigrationUpDownReapply(t *testing.T) {
	p := directoryDB(t, "000019")
	historyTenant(t, p)
	run := func(direction string) error {
		b, e := os.ReadFile("../../migrations/000020_platform_plans." + direction + ".sql")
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
	approvalCount(t, p, `SELECT count(*) FROM platform_plans`, 0)
	approvalCount(t, p, `SELECT count(*) FROM tenant_lifecycle_events WHERE status='UNSET'`, 1)
	_ = planGrant(t, p, approvalIdentity(t, p), PlanReadScope, time.Minute)
	if e := run("down"); e == nil {
		t.Fatal("discarded authorization history")
	}
}
