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

func historyMigration(t *testing.T, p *pgxpool.Pool, direction string) error {
	t.Helper()
	b, err := os.ReadFile("../../migrations/000017_lifecycle_history_audit." + direction + ".sql")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Exec(context.Background(), string(b))
	return err
}
func historyTenant(t *testing.T, p *pgxpool.Pool) string {
	t.Helper()
	id := newID()
	if _, err := p.Exec(context.Background(), `INSERT INTO businesses(id,name) VALUES($1,'History fixture')`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestHistoryAPIIsolationAuditAndMigration(t *testing.T) {
	ctx := context.Background()
	p := directoryDB(t, "000016")
	grant := issue(t, p, time.Minute)
	id := historyTenant(t, p)
	other := historyTenant(t, p)
	var recorded time.Time
	if err := p.QueryRow(ctx, `SELECT recorded_at FROM tenant_lifecycle_events WHERE business_id=$1`, id).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	for _, direction := range []string{"up", "down", "up"} {
		if err := historyMigration(t, p, direction); err != nil {
			t.Fatal(direction, err)
		}
	}
	mux := http.NewServeMux()
	Service{Store{p}}.Register(mux)
	get := func(token, business, query string, status int) HistoryPage {
		t.Helper()
		r := httptest.NewRequest("GET", "/v1/platform/tenants/"+business+"/lifecycle-history"+query, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if status != 200 {
			if len(raw) != 1 || raw["code"] == nil {
				t.Fatal("unsafe error", raw)
			}
			return HistoryPage{}
		}
		for key := range raw {
			if key != "business_id" && key != "events" && key != "next_cursor" && key != "observed_at" && key != "access_expires_at" {
				t.Fatal("unsafe field", key)
			}
		}
		var events []map[string]json.RawMessage
		if err := json.Unmarshal(raw["events"], &events); err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if len(event) != 4 || event["status"] == nil || event["revision"] == nil || event["recorded_at"] == nil || event["origin"] == nil {
				t.Fatal("unsafe event", event)
			}
		}
		var page HistoryPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	get("", id, "", 401)
	get(strings.Repeat("b", 64), id, "", 401)
	get(tokenPrefix+strings.Repeat("b", 64), id, "", 403)
	get(tokenPrefix+strings.Repeat("b", 64), newID(), "", 403)
	first := get(grant.Token, id, "?limit=1", 200)
	if first.BusinessID != id || len(first.Events) != 1 || first.NextCursor != "" || first.Events[0].Status != Unset || !first.Events[0].RecordedAt.Equal(recorded) || !first.AccessExpiresAt.After(first.ObservedAt) {
		t.Fatal(first)
	}
	terminal := get(grant.Token, id, "?limit=1&cursor="+nextHistoryCursor(id, 1), 200)
	if len(terminal.Events) != 0 || terminal.NextCursor != "" || terminal.BusinessID != id {
		t.Fatal(terminal)
	}
	get(grant.Token, other, "?cursor="+nextHistoryCursor(id, 1), 400)
	second := get(grant.Token, other, "", 200)
	if second.BusinessID != other || len(second.Events) != 1 {
		t.Fatal(second)
	}
	get(grant.Token, newID(), "", 404)
	var count int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='lifecycle.read' AND grant_id=$1 AND business_id=$2`, grant.GrantID, id).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='lifecycle.read'`).Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	for _, query := range []string{
		`UPDATE platform_directory_audit SET reason='rewrite' WHERE action='lifecycle.read'`,
		`DELETE FROM platform_directory_audit WHERE action='lifecycle.read'`,
		`TRUNCATE platform_directory_audit`,
		`INSERT INTO platform_directory_audit(grant_id,action,operator_reference,approval_reference,reason) SELECT id,'lifecycle.read','a','b','c' FROM platform_operator_grants LIMIT 1`,
		`INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin) SELECT id,2,'ACTIVE','BUSINESS_CREATED' FROM businesses LIMIT 1`,
	} {
		if _, err := p.Exec(ctx, query); err == nil {
			t.Fatal("integrity bypass", query)
		}
	}
	if err := historyMigration(t, p, "down"); err == nil {
		t.Fatal("rollback discarded audit")
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='lifecycle.read'`).Scan(&count); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	// Missing baseline is corruption, even when the requested page is exhausted.
	if _, err := p.Exec(ctx, `ALTER TABLE businesses DISABLE TRIGGER business_lifecycle_initialization`); err != nil {
		t.Fatal(err)
	}
	missing := historyTenant(t, p)
	if _, err := p.Exec(ctx, `ALTER TABLE businesses ENABLE TRIGGER business_lifecycle_initialization`); err != nil {
		t.Fatal(err)
	}
	get(grant.Token, missing, "", 503)
	get(grant.Token, missing, "?cursor="+nextHistoryCursor(missing, 1), 503)
	// Explicit revoke is only fixture cleanup; no lifecycle operation revokes a grant.
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = Provision(ctx, tx, GrantRequest{Action: "revoke", GrantID: grant.GrantID, OperatorReference: "fixture", ApprovedBy: "approver", Approval: "test", Reason: "finished"}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	get(grant.Token, id, "", 403)
	get(grant.Token, newID(), "", 403)
}

func TestHistoryExpiryAndAuditFailureReleaseNoData(t *testing.T) {
	for _, mode := range []string{"expiry", "audit failure"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			p := directoryDB(t)
			id := historyTenant(t, p)
			body := `RAISE EXCEPTION 'private storage failure';`
			ttl := time.Minute
			if mode == "expiry" {
				body = `PERFORM pg_sleep(0.3);`
				ttl = 200 * time.Millisecond
			}
			_, err := p.Exec(ctx, `CREATE FUNCTION history_audit_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='lifecycle.read' THEN `+body+` END IF; RETURN NEW; END $$;
 CREATE TRIGGER history_test BEFORE INSERT ON platform_directory_audit FOR EACH ROW EXECUTE FUNCTION history_audit_test()`)
			if err != nil {
				t.Fatal(err)
			}
			grant := issue(t, p, ttl)
			page, err := (Store{p}).History(ctx, grant.Token, HistoryQuery{BusinessID: id, Limit: 25})
			if err == nil || len(page.Events) != 0 || page.BusinessID != "" || !page.ObservedAt.IsZero() {
				t.Fatal("released data", page, err)
			}
			if mode == "expiry" && !errors.Is(err, ErrAccess) {
				t.Fatal(err)
			}
			var count int
			if err = p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='lifecycle.read'`).Scan(&count); err != nil || count != 0 {
				t.Fatal(count, err)
			}
		})
	}
}

func TestHistoryWaitsForConcurrentRevocation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := directoryDB(t)
	id := historyTenant(t, p)
	grant := issue(t, p, time.Minute)
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var blocker int
	if err = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
		t.Fatal(err)
	}
	if _, err = Provision(ctx, tx, GrantRequest{Action: "revoke", GrantID: grant.GrantID, OperatorReference: "fixture", ApprovedBy: "approver", Approval: "test", Reason: "concurrent revoke"}); err != nil {
		t.Fatal(err)
	}
	type result struct {
		page HistoryPage
		err  error
	}
	done := make(chan result, 1)
	go func() {
		page, err := (Store{p}).History(ctx, grant.Token, HistoryQuery{BusinessID: id, Limit: 25})
		done <- result{page, err}
	}()
	// Observe an actual database lock wait instead of guessing goroutine timing.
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
			t.Fatal("read bypassed revocation lock", got.err)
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
		if !errors.Is(got.err, ErrAccess) || got.page.BusinessID != "" || len(got.page.Events) != 0 {
			t.Fatal(got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var count int
	if err = p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='lifecycle.read'`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
