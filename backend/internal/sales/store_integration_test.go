//go:build integration

package sales

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ctx = context.Background()

func salesDB(t *testing.T, through ...string) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL required")
	}
	root, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "sales_test_" + strings.ToLower(rand.Text()[:16])
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e = root.Exec(ctx, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	config, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, config)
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
	for _, p := range paths {
		if len(through) > 0 && filepath.Base(p)[:6] > through[0] {
			continue
		}
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(b)); e != nil {
			t.Fatalf("%s: %v", p, e)
		}
	}
	mustSQL(t, pool, "INSERT INTO businesses(id,name) VALUES($1,'fixture')", id(1))
	mustSQL(t, pool, "INSERT INTO users(id) VALUES($1)", id(8))
	mustSQL(t, pool, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", id(1), id(8))
	for _, pair := range [][2]int{{4, 5}, {6, 7}} {
		mustSQL(t, pool, "INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES($1,$2,'COMMODITY','Fixture',1,now(),now())", id(1), id(pair[0]))
		mustSQL(t, pool, "INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES($1,$2,'GRADE','Grade',$3,1,now(),now())", id(1), id(pair[1]), id(pair[0]))
	}
	return pool
}
func mustSQL(t *testing.T, p *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	_, e := p.Exec(ctx, sql, args...)
	if e != nil {
		t.Fatal(e)
	}
}
func rejected(t *testing.T, e error) {
	t.Helper()
	if e == nil {
		t.Fatal("unexpected success")
	}
}
func constraint(t *testing.T, p *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	_, e := p.Exec(ctx, sql, args...)
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || !(strings.HasPrefix(pg.Code, "23") || pg.Code == "42501" || pg.Code == "22003") {
		t.Fatalf("expected constraint: %v", e)
	}
}
func change(n int) Change { return Change{id(n), id(8), "fixture approval"} }
func seed(t *testing.T, s Store) (Draft, Customer) {
	t.Helper()
	d, c := example()
	c.Revision = 0
	if _, e := s.SaveCustomer(ctx, c, change(20)); e != nil {
		t.Fatal(e)
	}
	c.Revision = 1
	d.Revision = 0
	if _, e := s.SaveDraft(ctx, d, change(21)); e != nil {
		t.Fatal(e)
	}
	d.Revision = 1
	return d, c
}
func TestSalesReviewImmutableInvalidationAndNoEffects(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, c := seed(t, s)
	_, _, r, e := s.Prepare(ctx, id(1), id(8), d.ID)
	if e != nil || r.Total() != 1004 {
		t.Fatal(r, e)
	}
	accepted, e := s.Review(ctx, id(1), id(8), d.ID, id(22), 1, r.Hash())
	if e != nil || accepted != r {
		t.Fatal(e)
	}
	if state, e := s.State(ctx, id(1), id(8), d.ID); e != nil || state != "REVIEW" {
		t.Fatal(state, e)
	}
	if replay, e := s.Review(ctx, id(1), id(8), d.ID, id(22), 1, r.Hash()); e != nil || replay != accepted {
		t.Fatal(e)
	}
	d.Segments[0].Grams = 2
	if _, e = s.SaveDraft(ctx, d, change(23)); e != nil {
		t.Fatal(e)
	}
	if state, e := s.State(ctx, id(1), id(8), d.ID); e != nil || state != "DRAFT" {
		t.Fatal(state, e)
	}
	_, e = s.Review(ctx, id(1), id(8), d.ID, id(24), 1, r.Hash())
	if !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	_, _, next, e := s.Prepare(ctx, id(1), id(8), d.ID)
	if e != nil || next.Hash() == r.Hash() {
		t.Fatal(e)
	}
	c.Name = "changed customer"
	if _, e = s.SaveCustomer(ctx, c, change(25)); e != nil {
		t.Fatal(e)
	}
	_, e = s.Review(ctx, id(1), id(8), d.ID, id(26), 2, next.Hash())
	if !errors.Is(e, ErrStale) {
		t.Fatal(e)
	}
	var original string
	if e = p.QueryRow(ctx, "SELECT canonical FROM sales_reviews WHERE business_id=$1 AND id=$2", id(1), id(22)).Scan(&original); e != nil || original != r.Canonical() {
		t.Fatal(e)
	}
	for _, table := range []string{"sales_customers", "sales_customer_versions", "sales", "sales_drafts", "sales_draft_segments", "sales_reviews"} {
		constraint(t, p, "UPDATE "+table+" SET business_id=business_id")
		constraint(t, p, "DELETE FROM "+table)
		constraint(t, p, "TRUNCATE "+table+" CASCADE")
	}
	constraint(t, p, "INSERT INTO sales_draft_segments SELECT business_id,sale_id,draft_revision,$1,commodity_id,grade_id,grams,rupiah_per_kg,zero_confirmed,zero_reason FROM sales_draft_segments LIMIT 1", id(99))
	for _, table := range []string{"inventory_cutovers", "inventory_sources", "inventory_movements", "supplier_financial_cutovers", "supplier_financial_effects", "supplier_ledger_entries", "purchase_versions"} {
		var count int
		if e = p.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != 0 {
			t.Fatal(table, count, e)
		}
	}
}
func TestSalesTenancyDuplicateIdentityAndMissingCustomer(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, c := seed(t, s)
	c.Revision = 0
	if receipt, e := s.SaveCustomer(ctx, c, change(20)); e != nil || receipt.Revision != 1 {
		t.Fatal(e)
	}
	c.Name = "different"
	_, e := s.SaveCustomer(ctx, c, change(20))
	if !errors.Is(e, ErrReused) {
		t.Fatal(e)
	}
	_, e = s.SaveCustomer(ctx, c, change(30))
	rejected(t, e)
	d.Revision = 0
	if receipt, e := s.SaveDraft(ctx, d, change(21)); e != nil || receipt.Revision != 1 {
		t.Fatal(e)
	}
	d.Segments[0].Grams++
	_, e = s.SaveDraft(ctx, d, change(21))
	if !errors.Is(e, ErrReused) {
		t.Fatal(e)
	}
	_, e = s.SaveDraft(ctx, d, change(31))
	rejected(t, e)
	mustSQL(t, p, "INSERT INTO businesses(id,name) VALUES($1,'foreign')", id(50))
	mustSQL(t, p, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", id(50), id(8))
	_, e = s.Customer(ctx, id(50), id(8), c.ID)
	if !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	foreign := c
	foreign.BusinessID = id(50)
	foreign.ID = id(51)
	if _, e = s.SaveCustomer(ctx, foreign, change(32)); e != nil {
		t.Fatal(e)
	}
	d.ID = id(52)
	d.CustomerID = foreign.ID
	_, e = s.SaveDraft(ctx, d, change(33))
	rejected(t, e)
	d.CustomerID = id(98)
	_, e = s.SaveDraft(ctx, d, change(34))
	rejected(t, e)
	d.CustomerID = c.ID
	d.Segments[0].GradeID = id(98)
	_, e = s.SaveDraft(ctx, d, change(35))
	rejected(t, e)
	// A supplier UUID does not confer customer identity; separate customer creation is required.
	mustSQL(t, p, "INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES($1,$2,'SUPPLIER','Supplier',1,now(),now())", id(1), id(90))
	d.CustomerID = id(90)
	_, e = s.SaveDraft(ctx, d, change(36))
	rejected(t, e)
	c.Revision = 1
	c.Active = false
	if _, e = s.SaveCustomer(ctx, c, change(37)); e != nil {
		t.Fatal(e)
	}
	d.CustomerID = c.ID
	d.Segments[0].GradeID = id(5)
	_, e = s.SaveDraft(ctx, d, change(38))
	rejected(t, e)
	mustSQL(t, p, "UPDATE memberships SET role='FIELD_WORKER' WHERE business_id=$1", id(1))
	_, e = s.Customer(ctx, id(1), id(8), c.ID)
	rejected(t, e)
	_, e = s.SaveDraft(ctx, d, change(39))
	rejected(t, e)
}
func TestSalesSQLReviewIntegrityAndOverflow(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, _ := seed(t, s)
	_, _, r, e := s.Prepare(ctx, id(1), id(8), d.ID)
	if e != nil {
		t.Fatal(e)
	}
	sql := `INSERT INTO sales_reviews(business_id,id,sale_id,draft_revision,customer_id,customer_revision,actor_id,canonical,review_hash,subtotal_rupiah,grand_total_rupiah) VALUES($1,$2,$3,1,$4,1,$5,$6,$7,$8,$8)`
	constraint(t, p, sql, id(1), id(22), d.ID, d.CustomerID, id(8), r.Canonical(), r.Hash(), r.Total()+1)
	constraint(t, p, sql, id(1), id(22), d.ID, d.CustomerID, id(8), r.Canonical()+"forged", r.Hash(), r.Total())
	d.Segments[0].RupiahPerKg = nil
	if _, e = s.SaveDraft(ctx, d, change(40)); e != nil {
		t.Fatal(e)
	}
	_, _, _, e = s.Prepare(ctx, id(1), id(8), d.ID)
	if !errors.Is(e, ErrUnpriced) {
		t.Fatal(e)
	}
	_, e = p.Exec(ctx, "SELECT * FROM sales_review_document($1,$2,2)", id(1), d.ID)
	rejected(t, e)
	// Zero price and dimension guards apply independently to SQL inserts in a new draft.
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, "INSERT INTO sales_drafts(business_id,sale_id,revision,customer_id,operation_id,actor_id,reason,request_hash) VALUES($1,$2,3,$3,$4,$5,'test',$6)", id(1), d.ID, d.CustomerID, id(41), id(8), strings.Repeat("0", 64))
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(ctx, "INSERT INTO sales_draft_segments VALUES($1,$2,3,$3,$4,$5,1,0,false,'')", id(1), d.ID, id(99), id(4), id(5))
	rejected(t, e)
	_ = tx.Rollback(ctx)
	d.Revision = 2
	d.Segments = d.Segments[:1]
	d.Segments[0].Grams = 9223372036854775807
	d.Segments[0].RupiahPerKg = rate(1001)
	if _, e = s.SaveDraft(ctx, d, change(42)); e != nil {
		t.Fatal(e)
	}
	_, e = p.Exec(ctx, "SELECT * FROM sales_review_document($1,$2,3)", id(1), d.ID)
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || pg.Code != "22003" {
		t.Fatal(e)
	}
}
func TestSalesConcurrentRevisionAndReplay(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, _ := seed(t, s)
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.SaveDraft(ctx, d, change(60)); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	d.Revision = 2
	errs = make(chan error, 2)
	for _, n := range []int{61, 62} {
		wg.Add(1)
		go func(n int) { defer wg.Done(); _, e := s.SaveDraft(ctx, d, change(n)); errs <- e }(n)
	}
	wg.Wait()
	close(errs)
	success, fail := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else {
			var pg *pgconn.PgError
			if !errors.As(e, &pg) || pg.Code != "23514" {
				t.Fatal(e)
			}
			fail++
		}
	}
	if success != 1 || fail != 1 {
		t.Fatal(success, fail)
	}
	var count int
	if e := p.QueryRow(ctx, "SELECT count(*) FROM sales_drafts").Scan(&count); e != nil || count != 3 {
		t.Fatal(count, e)
	}
}
func TestSalesMigrationRollbackAndReapply(t *testing.T) {
	p := salesDB(t, "000012")
	down, e := os.ReadFile("../../migrations/000012_sales_foundation.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	mustSQL(t, p, string(down))
	up, e := os.ReadFile("../../migrations/000012_sales_foundation.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	mustSQL(t, p, string(up))
	var name string
	if e = p.QueryRow(ctx, "SELECT name FROM businesses WHERE id=$1", id(1)).Scan(&name); e != nil || name != "fixture" {
		t.Fatal(name, e)
	}
	seed(t, Store{p})
	constraint(t, p, string(down))
}

func TestSalesReviewedZeroAndExactLimits(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, _ := seed(t, s)
	d.Segments = d.Segments[:1]
	d.Segments[0].RupiahPerKg = rate(0)
	d.Segments[0].ZeroConfirmed = true
	d.Segments[0].ZeroReason = "Sample | disetujui\noleh pemilik"
	if _, e := s.SaveDraft(ctx, d, change(70)); e != nil {
		t.Fatal(e)
	}
	_, _, r, e := s.Prepare(ctx, id(1), id(8), d.ID)
	if e != nil || r.Total() != 0 {
		t.Fatal(r, e)
	}
	if _, e = s.Review(ctx, id(1), id(8), d.ID, id(71), 2, r.Hash()); e != nil {
		t.Fatal(e)
	}
	_, e = s.Review(ctx, id(1), id(8), d.ID, id(71), 2, strings.Repeat("0", 64))
	if !errors.Is(e, ErrReused) {
		t.Fatal(e)
	}
	d.Revision = 2
	d.Segments[0].Grams = 9007199254740993
	d.Segments[0].RupiahPerKg = rate(1000)
	d.Segments[0].ZeroConfirmed = false
	d.Segments[0].ZeroReason = ""
	if _, e = s.SaveDraft(ctx, d, change(72)); e != nil {
		t.Fatal(e)
	}
	_, _, r, e = s.Prepare(ctx, id(1), id(8), d.ID)
	if e != nil || r.Total() != 9007199254740993 {
		t.Fatal(r, e)
	}
	if _, e = s.Review(ctx, id(1), id(8), d.ID, id(73), 3, r.Hash()); e != nil {
		t.Fatal(e)
	}
	// Each individual amount fits, but the persisted grand total would overflow.
	d.Revision = 3
	d.Segments[0].Grams = 1000
	d.Segments[0].RupiahPerKg = rate(9223372036854775807)
	extra := d.Segments[0]
	extra.ID = id(74)
	extra.Grams = 1
	d.Segments = append(d.Segments, extra)
	if _, e = s.SaveDraft(ctx, d, change(75)); e != nil {
		t.Fatal(e)
	}
	_, e = p.Exec(ctx, "SELECT * FROM sales_review_document($1,$2,4)", id(1), d.ID)
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || pg.Code != "22003" {
		t.Fatal(e)
	}
}
