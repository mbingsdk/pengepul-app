//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func lifecycleMigration(t *testing.T, p *pgxpool.Pool, direction string) {
	t.Helper()
	b, e := os.ReadFile("../../migrations/000016_tenant_lifecycle." + direction + ".sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exec(context.Background(), string(b)); e != nil {
		t.Fatal(e)
	}
}

func TestLifecycleBaselineMigrationPreservationAndIsolation(t *testing.T) {
	ctx := context.Background()
	p := directoryDB(t, "000015")
	old := newID()
	fresh := newID()
	grant := issue(t, p, time.Hour-time.Second)
	if _, e := p.Exec(ctx, `INSERT INTO businesses(id,name,timezone,created_at) VALUES($1,'Legacy tenant','Asia/Makassar','2020-01-01')`, old); e != nil {
		t.Fatal(e)
	}
	user, device := newID(), newID()
	if _, e := p.Exec(ctx, `INSERT INTO users(id) VALUES($1)`, user); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Exec(ctx, `INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'FIELD_WORKER')`, old, user); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Exec(ctx, `INSERT INTO weighing_devices(business_id,id,user_id,token_hash) VALUES($1,$2,$3,decode(repeat('ab',32),'hex'))`, old, device, user); e != nil {
		t.Fatal(e)
	}
	var before string
	// Only baseline records may change; identity/grants/audit and cutovers stay put.
	snapshot := `SELECT jsonb_build_object('businesses',(SELECT jsonb_agg(to_jsonb(b) ORDER BY id) FROM businesses b),
 'grants',(SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM platform_operator_grants g),
 'audit',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM platform_directory_audit a),
 'memberships',(SELECT jsonb_agg(to_jsonb(m) ORDER BY business_id,user_id) FROM memberships m),
 'devices',(SELECT jsonb_agg(to_jsonb(d) ORDER BY business_id,id) FROM weighing_devices d))::text`
	if e := p.QueryRow(ctx, snapshot).Scan(&before); e != nil {
		t.Fatal(e)
	}
	lifecycleMigration(t, p, "up")
	var after string
	if e := p.QueryRow(ctx, snapshot).Scan(&after); e != nil || before != after {
		t.Fatal("migration changed existing rows", e)
	}
	var l Lifecycle
	read := func(id string) {
		t.Helper()
		if e := p.QueryRow(ctx, `SELECT status,revision,recorded_at,origin FROM tenant_lifecycle_events WHERE business_id=$1`, id).Scan(&l.Status, &l.Revision, &l.RecordedAt, &l.Origin); e != nil {
			t.Fatal(e)
		}
	}
	read(old)
	if l.Status != Unset || l.Revision != 1 || l.Origin != "MIGRATION_000016" || l.RecordedAt.Year() <= 2020 {
		t.Fatal(l)
	}
	if _, e := p.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,'New tenant')`, fresh); e != nil {
		t.Fatal(e)
	}
	read(fresh)
	if l.Status != Unset || l.Origin != "BUSINESS_CREATED" {
		t.Fatal(l)
	}
	// Changing ordinary identity is not an implicit lifecycle approval.
	if _, e := p.Exec(ctx, `UPDATE businesses SET name='Renamed tenant' WHERE id=$1`, fresh); e != nil {
		t.Fatal(e)
	}
	read(fresh)
	if l.Status != Unset {
		t.Fatal(l)
	}
	for _, sql := range []string{
		`UPDATE tenant_lifecycle_events SET status='ACTIVE'`,
		`UPDATE tenant_lifecycle_events SET recorded_at=now()`,
		`DELETE FROM tenant_lifecycle_events`, `TRUNCATE tenant_lifecycle_events`,
	} {
		if _, e := p.Exec(ctx, sql); e == nil {
			t.Fatal("lifecycle mutated", sql)
		}
	}
	for _, status := range []string{"UNSET", "ACTIVE", "SUSPENDED", "CLOSED", "UNKNOWN"} {
		if _, e := p.Exec(ctx, `INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin) VALUES($1,2,$2,'BUSINESS_CREATED')`, old, status); e == nil {
			t.Fatal("transition accepted", status)
		}
	}
	if _, e := p.Exec(ctx, `INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin) VALUES($1,1,'UNSET','BUSINESS_CREATED')`, newID()); e == nil {
		t.Fatal("orphan lifecycle accepted")
	}
	if _, e := p.Exec(ctx, `INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin) VALUES($1,1,'UNSET','MIGRATION_000016')`, old); e == nil {
		t.Fatal("duplicate baseline accepted")
	}
	// Business insertion + baseline roll back together without leaving an orphan.
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	rolledBack := newID()
	if _, e = tx.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,'rolled back')`, rolledBack); e != nil {
		t.Fatal(e)
	}
	_ = tx.Rollback(ctx)
	var n int
	if e = p.QueryRow(ctx, `SELECT count(*) FROM tenant_lifecycle_events WHERE business_id=$1`, rolledBack).Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	page, e := (Store{p}).List(ctx, grant.Token, Query{Limit: 25})
	if e != nil || len(page.Tenants) != 2 {
		t.Fatal(page, e)
	}
	for _, tenant := range page.Tenants {
		if tenant.Lifecycle.Status != Unset {
			t.Fatal(tenant)
		}
	}
	lifecycleMigration(t, p, "down")
	if e = p.QueryRow(ctx, `SELECT count(*) FROM businesses`).Scan(&n); e != nil || n != 2 {
		t.Fatal("rollback changed identities", n, e)
	}
	lifecycleMigration(t, p, "up")
	page, e = (Store{p}).List(ctx, grant.Token, Query{Limit: 25})
	if e != nil || len(page.Tenants) != 2 {
		t.Fatal(page, e)
	}
	for _, tenant := range page.Tenants {
		if tenant.Lifecycle.Status != Unset || tenant.Lifecycle.Origin != "MIGRATION_000016" {
			t.Fatal(tenant)
		}
	}
}

func TestLifecycleHTTPFiltersAndMissingEvidenceFailClosed(t *testing.T) {
	ctx := context.Background()
	p := directoryDB(t)
	grant := issue(t, p, time.Minute)
	for _, name := range []string{"Kebun A", "Kebun B", "Other"} {
		if _, e := p.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,$2)`, newID(), name); e != nil {
			t.Fatal(e)
		}
	}
	mux := http.NewServeMux()
	Service{Store{p}}.Register(mux)
	get := func(query string, status int) Page {
		t.Helper()
		r := httptest.NewRequest("GET", "/v1/platform/tenants"+query, nil)
		r.Header.Set("Authorization", "Bearer "+grant.Token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		if status != 200 {
			var failure map[string]string
			if e := json.Unmarshal(w.Body.Bytes(), &failure); e != nil || len(failure) != 1 || failure["code"] == "" {
				t.Fatal("unsafe failure", w.Body.String())
			}
			return Page{}
		}
		var page Page
		if e := json.Unmarshal(w.Body.Bytes(), &page); e != nil {
			t.Fatal(e)
		}
		return page
	}
	first := get("?status=UNSET&q=Kebun&limit=1", 200)
	if len(first.Tenants) != 1 || first.NextCursor == "" || !first.Tenants[0].Lifecycle.valid() {
		t.Fatal(first)
	}
	second := get("?status=UNSET&q=Kebun&limit=1&cursor="+first.NextCursor, 200)
	if len(second.Tenants) != 1 || second.NextCursor != "" || first.Tenants[0].ID == second.Tenants[0].ID {
		t.Fatal(second)
	}
	get("?status=ACTIVE&q=Kebun&cursor="+first.NextCursor, 400)
	get("?q=Kebun&cursor="+first.NextCursor, 400)
	for _, status := range []string{"ACTIVE", "SUSPENDED", "CLOSED"} {
		if len(get("?status="+status, 200).Tenants) != 0 {
			t.Fatal("fabricated status", status)
		}
	}
	// Fault injection only in this disposable schema: simulate an absent initializer
	// without editing immutable history or weakening production constraints.
	if _, e := p.Exec(ctx, `ALTER TABLE businesses DISABLE TRIGGER business_lifecycle_initialization`); e != nil {
		t.Fatal(e)
	}
	missing := newID()
	if _, e := p.Exec(ctx, `INSERT INTO businesses(id,name) VALUES($1,'Missing lifecycle')`, missing); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Exec(ctx, `ALTER TABLE businesses ENABLE TRIGGER business_lifecycle_initialization`); e != nil {
		t.Fatal(e)
	}
	get("", 503)
	get("?status=ACTIVE", 503)
	// Tenant grants and cutovers are not touched by initialization or these reads.
	var n int
	for _, table := range []string{"purchase_device_grants", "inventory_movements", "supplier_finance_operations", "sales_finals", "supplier_financial_cutovers", "inventory_cutovers", "customer_receivable_cutovers"} {
		if e := p.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil || n != 0 {
			t.Fatal(table, n, e)
		}
	}
}
