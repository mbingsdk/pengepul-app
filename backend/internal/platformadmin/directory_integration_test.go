//go:build integration

package platformadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func directoryDB(t *testing.T, through ...string) *pgxpool.Pool {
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
	schema := "platform_test_" + strings.ToLower(rand.Text()[:16])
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
	for _, path := range paths {
		if len(through) > 0 && filepath.Base(path)[:6] > through[0] {
			continue
		}
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(b)); e != nil {
			t.Fatalf("%s: %v", path, e)
		}
	}
	return pool
}

func TestExpiryDuringReadRollsBackAudit(t *testing.T) {
	p := directoryDB(t)
	ctx := context.Background()
	// Controlled storage delay proves the final check, not a scheduling guess.
	_, e := p.Exec(ctx, `CREATE FUNCTION delay_platform_read() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.action='directory.read' THEN PERFORM pg_sleep(0.3); END IF; RETURN NEW; END $$;
 CREATE TRIGGER delay_read BEFORE INSERT ON platform_directory_audit FOR EACH ROW EXECUTE FUNCTION delay_platform_read()`)
	if e != nil {
		t.Fatal(e)
	}
	c := issue(t, p, 200*time.Millisecond)
	page, e := (Store{p}).List(ctx, c.Token, Query{Limit: 25})
	if !errors.Is(e, ErrAccess) || len(page.Tenants) != 0 || !page.ObservedAt.IsZero() {
		t.Fatal("expired read exposed data", e)
	}
	var count int
	if e = p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='directory.read'`).Scan(&count); e != nil || count != 0 {
		t.Fatal("denied read audit did not roll back", count, e)
	}
}
func issue(t *testing.T, p *pgxpool.Pool, ttl time.Duration) Credential {
	t.Helper()
	ctx := context.Background()
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := Provision(ctx, tx, GrantRequest{Action: "issue", OperatorID: newID(), OperatorReference: "fixture operator", ApprovedBy: "fixture approver", Approval: "disposable test", Reason: "directory verification", Scope: Scope, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return c
}
func TestDirectoryAuthorizationPaginationAndAudit(t *testing.T) {
	ctx := context.Background()
	p := directoryDB(t)
	credential := issue(t, p, time.Hour-time.Second)
	for i, name := range []string{"Kebun A", "Kebun B", "Tani %_ literal", "<script>unsafe</script>"} {
		_, e := p.Exec(ctx, `INSERT INTO businesses(id,name,timezone) VALUES($1,$2,'Asia/Makassar')`, fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), name)
		if e != nil {
			t.Fatal(e)
		}
	}
	mux := http.NewServeMux()
	Service{Store{p}}.Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	request := func(token, query string, status int) Page {
		t.Helper()
		r, _ := http.NewRequest("GET", server.URL+"/v1/platform/tenants"+query, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		res, e := server.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatal("status", res.StatusCode, status)
		}
		var raw map[string]json.RawMessage
		if e = json.NewDecoder(res.Body).Decode(&raw); e != nil {
			t.Fatal(e)
		}
		if status != 200 {
			if len(raw) != 1 || raw["code"] == nil {
				t.Fatal("denial leaked", raw)
			}
			return Page{}
		}
		for k := range raw {
			if k != "tenants" && k != "next_cursor" && k != "observed_at" && k != "access_expires_at" {
				t.Fatal("unsafe field", k)
			}
		}
		var rows []map[string]json.RawMessage
		_ = json.Unmarshal(raw["tenants"], &rows)
		for _, row := range rows {
			if len(row) != 5 {
				t.Fatal("unexpected tenant fields", row)
			}
			for _, k := range []string{"id", "name", "timezone", "created_at", "lifecycle"} {
				if row[k] == nil {
					t.Fatal("missing identity", k)
				}
			}
			var lifecycle map[string]json.RawMessage
			if e = json.Unmarshal(row["lifecycle"], &lifecycle); e != nil || len(lifecycle) != 4 {
				t.Fatal("unsafe lifecycle fields", lifecycle, e)
			}
			for _, k := range []string{"status", "revision", "recorded_at", "origin"} {
				if lifecycle[k] == nil {
					t.Fatal("missing lifecycle field", k)
				}
			}
		}
		b, _ := json.Marshal(raw)
		var page Page
		_ = json.Unmarshal(b, &page)
		return page
	}
	request("", "", 401)
	request(strings.Repeat("a", 64), "", 401)
	// A real tenant device hash remains unusable, even behind the platform prefix.
	tenantToken := strings.Repeat("b", 64)
	h := sha256.Sum256([]byte(tenantToken))
	u := newID()
	if _, e := p.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, u); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Exec(ctx, `INSERT INTO memberships(business_id,user_id,role) VALUES('00000000-0000-4000-8000-000000000001',$1,'OWNER')`, u); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Exec(ctx, `INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES('00000000-0000-4000-8000-000000000001',$1,$2,$3)`, newID(), u, h[:]); e != nil {
		t.Fatal(e)
	}
	request(tenantToken, "", 401)
	request(tokenPrefix+tenantToken, "", 403)
	first := request(credential.Token, "?limit=2", 200)
	if len(first.Tenants) != 2 || first.NextCursor == "" {
		t.Fatal(first)
	}
	second := request(credential.Token, "?limit=2&cursor="+first.NextCursor, 200)
	if len(second.Tenants) != 2 || second.NextCursor != "" || second.Tenants[0].ID <= first.Tenants[1].ID {
		t.Fatal(second)
	}
	filtered := request(credential.Token, "?q=keBuN&limit=1", 200)
	if len(filtered.Tenants) != 1 || filtered.Tenants[0].Name != "Kebun A" {
		t.Fatal(filtered)
	}
	request(credential.Token, "?q=other&cursor="+filtered.NextCursor, 400)
	literal := request(credential.Token, "?q=%25_", 200)
	if len(literal.Tenants) != 1 || literal.Tenants[0].Name != "Tani %_ literal" {
		t.Fatal(literal)
	}
	if len(request(credential.Token, "?q=absent", 200).Tenants) != 0 {
		t.Fatal("not empty")
	}
	expiring := issue(t, p, 100*time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	request(expiring.Token, "", 403)
	tx, _ := p.Begin(ctx)
	defer tx.Rollback(ctx)
	if _, e := Provision(ctx, tx, GrantRequest{Action: "revoke", GrantID: credential.GrantID, OperatorReference: "operator", ApprovedBy: "approver", Approval: "revoke fixture", Reason: "finished"}); e != nil {
		t.Fatal(e)
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	request(credential.Token, "", 403)
	var count int
	if e := p.QueryRow(ctx, `SELECT count(*) FROM platform_directory_audit WHERE action='directory.read'`).Scan(&count); e != nil || count != 5 {
		t.Fatal("read audit", count, e)
	}
	for _, sql := range []string{`UPDATE platform_operator_grants SET scope='finance.read'`, `UPDATE platform_operator_grants SET revoked_at=NULL`, `DELETE FROM platform_directory_audit`, `TRUNCATE platform_directory_audit`} {
		if _, e := p.Exec(ctx, sql); e == nil {
			t.Fatal("immutable authorization changed", sql)
		}
	}
	for _, scope := range []string{"finance.read", "inventory.read", "sales.read", "purchase"} {
		tx, _ := p.Begin(ctx)
		_, e := Provision(ctx, tx, GrantRequest{Action: "issue", OperatorID: newID(), OperatorReference: "operator", ApprovedBy: "approver", Approval: "test", Reason: "test", Scope: scope, ExpiresAt: time.Now().Add(time.Minute), MaximumDuration: time.Hour})
		_ = tx.Rollback(ctx)
		if e == nil {
			t.Fatal("foreign scope accepted", scope)
		}
	}
	// No transactional sources created; only pre-existing tenant identity and our audit.
	for _, table := range []string{"sales_finals", "supplier_finance_operations", "inventory_movements", "purchases"} {
		if e := p.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != 0 {
			t.Fatal("business effects", table, count, e)
		}
	}
}
func TestPlatformMigrationRollbackReapplyAndGrantConstraints(t *testing.T) {
	// Test M1 rollback before trial audit adds a dependent FK in 000019.
	// Newer migration rollback/reapply is verified in its own fixture.
	p := directoryDB(t, "000018")
	ctx := context.Background()
	for _, suffix := range []string{"down", "up"} {
		b, e := os.ReadFile("../../migrations/000015_platform_directory." + suffix + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, string(b)); e != nil {
			t.Fatal(e)
		}
	}
	c := issue(t, p, time.Minute)
	for _, query := range []string{`UPDATE platform_operator_grants SET expires_at=expires_at+interval '1 hour'`, `DELETE FROM platform_operator_grants`, `TRUNCATE platform_operator_grants CASCADE`} {
		if _, e := p.Exec(ctx, query); e == nil {
			t.Fatal("immutable grant changed")
		}
	}
	for _, pair := range [][2]string{{"OWNER", Scope}, {"PLATFORM_ADMIN", "finance.read"}} {
		h := sha256.Sum256([]byte(rand.Text()))
		if _, e := p.Exec(ctx, `INSERT INTO platform_operator_grants(id,operator_id,operator_reference,token_hash,role,scope,expires_at) VALUES($1,$2,'fixture',$3,$4,$5,clock_timestamp()+interval '1 hour')`, newID(), newID(), h[:], pair[0], pair[1]); e == nil {
			t.Fatal("foreign role/scope accepted")
		}
	}
	if _, e := (Store{p}).List(ctx, c.Token, Query{Limit: 25}); e != nil {
		t.Fatal(e)
	}
}
