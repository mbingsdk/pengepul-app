//go:build integration

package sales

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// All activation helpers live ONLY in integration tests, on salesDB's disposable schema.
func activateSalesInventory(t *testing.T, p *pgxpool.Pool, grams int64) {
	t.Helper()
	openings := fmt.Sprintf(`[{"commodity_id":%q,"grade_id":%q,"grams":%d,"reason":"fixture count"},{"commodity_id":%q,"grade_id":%q,"grams":%d,"reason":"fixture count"}]`, id(4), id(5), grams, id(6), id(7), grams)
	mustSQL(t, p, `INSERT INTO inventory_cutovers(business_id,id,policy,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,'OPENING',$3,'disposable test','owner fixture','fixture',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT inventory_plan($1,$4::jsonb) plan) q`, id(1), id(80), id(8), openings)
}
func activateCustomerLedger(t *testing.T, p *pgxpool.Pool, amount int64) {
	t.Helper()
	openings := fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":%d,"reason":"reconciled fixture"}]`, id(2), amount)
	mustSQL(t, p, `INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,$3,'disposable test','owner fixture','reconciled',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT customer_receivable_plan($1,$4::jsonb) plan) q`, id(1), id(81), id(8), openings)
}
func reviewedSale(t *testing.T, s Store, sale string, review, operation int) FinalizeRequest {
	t.Helper()
	d, _, r, e := s.Prepare(ctx, id(1), id(8), sale)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Review(ctx, id(1), id(8), sale, id(review), d.Revision, r.Hash()); e != nil {
		t.Fatal(e)
	}
	return FinalizeRequest{BusinessID: id(1), SaleID: sale, SourceID: sale, OperationID: id(operation), CustomerID: d.CustomerID, ReviewID: id(review), ReviewHash: r.Hash(), ActorID: id(8), Reason: "explicit sale approval", DraftRevision: d.Revision}
}
func number(t *testing.T, p *pgxpool.Pool, query string, want int64, args ...any) {
	t.Helper()
	var got int64
	if e := p.QueryRow(ctx, query, args...).Scan(&got); e != nil || got != want {
		t.Fatalf("%s got %d want %d: %v", query, got, want, e)
	}
}
func noFinalEffects(t *testing.T, p *pgxpool.Pool) {
	t.Helper()
	for _, table := range []string{"sales_finals", "sales_final_receipts"} {
		number(t, p, "SELECT count(*) FROM "+table, 0)
	}
	number(t, p, "SELECT count(*) FROM inventory_sources WHERE kind='SALE_OUT'", 0)
	number(t, p, "SELECT count(*) FROM customer_receivable_effects WHERE kind='SALE'", 0)
	number(t, p, "SELECT count(*) FROM customer_receivable_entries WHERE kind='SALE'", 0)
}

func TestSalesPostingExactReplayAndImmutable(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, c := seed(t, s)
	// Same grade in two distinct price segments, plus a second commodity/grade.
	d.Segments[1].RupiahPerKg = rate(1500)
	if _, e := s.SaveDraft(ctx, d, change(90)); e != nil {
		t.Fatal(e)
	}
	d.Revision = 2
	activateSalesInventory(t, p, 10000)
	activateCustomerLedger(t, p, 700)
	r := reviewedSale(t, s, d.ID, 91, 92)
	receipt, e := s.Finalize(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	var body struct {
		Total  int64  `json:"grand_total_rupiah"`
		Source string `json:"source_id"`
		Status string `json:"status"`
	}
	if e = json.Unmarshal(receipt, &body); e != nil || body.Total != 1005 || body.Source != d.ID || body.Status != "FINALIZED" {
		t.Fatal(string(receipt), e)
	}
	number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE business_id=$1 AND grade_id=$2", 9998, id(1), id(5))
	number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE business_id=$1 AND grade_id=$2", 8999, id(1), id(7))
	number(t, p, "SELECT count(*) FROM inventory_movements WHERE source_id=$1", 2, d.ID)
	number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, d.ID)
	if total, e := s.Receivable(ctx, id(1), id(8), c.ID); e != nil || total != 1705 {
		t.Fatal(total, e)
	}
	if replay, e := s.Finalize(ctx, r); e != nil || !bytes.Equal(replay, receipt) {
		t.Fatal(string(replay), e)
	}
	for _, mutate := range []func(*FinalizeRequest){
		func(r *FinalizeRequest) { r.OperationID = id(93) }, func(r *FinalizeRequest) { r.Reason = "changed" },
		func(r *FinalizeRequest) { r.ReviewHash = strings.Repeat("0", 64) }, func(r *FinalizeRequest) { r.CustomerID = id(99) },
		func(r *FinalizeRequest) { r.SaleID = id(99); r.SourceID = id(99) }, func(r *FinalizeRequest) { r.SourceID = id(99) },
	} {
		bad := r
		mutate(&bad)
		_, e = s.Finalize(ctx, bad)
		rejected(t, e)
	}
	number(t, p, "SELECT count(*) FROM customer_receivable_entries WHERE kind='SALE'", 1)
	_, e = s.SaveDraft(ctx, d, change(94))
	rejected(t, e)
	_, e = s.Review(ctx, id(1), id(8), d.ID, id(95), d.Revision, r.ReviewHash)
	rejected(t, e)
	c.Name = "customer renamed after final"
	if _, e = s.SaveCustomer(ctx, c, change(96)); e != nil {
		t.Fatal(e)
	}
	if state, e := s.State(ctx, id(1), id(8), d.ID); e != nil || state != "FINALIZED" {
		t.Fatal(state, e)
	}
	if replay, e := s.Finalize(ctx, r); e != nil || !bytes.Equal(replay, receipt) {
		t.Fatal(e)
	}
	for _, table := range []string{"sales_finals", "sales_final_receipts", "customer_receivable_effects", "customer_receivable_entries", "customer_receivable_cutovers"} {
		constraint(t, p, "UPDATE "+table+" SET business_id=business_id")
		constraint(t, p, "DELETE FROM "+table)
		constraint(t, p, "TRUNCATE "+table+" CASCADE")
	}
	constraint(t, p, `INSERT INTO customer_receivable_entries VALUES($1,'SALE',$2,$3,1)`, id(1), id(99), c.ID)
	constraint(t, p, `INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES($1,$2,'SALE_OUT',$3,'forged')`, id(1), id(99), id(8))
	for _, table := range []string{"supplier_financial_cutovers", "supplier_financial_effects", "supplier_ledger_entries", "purchase_versions"} {
		number(t, p, "SELECT count(*) FROM "+table, 0)
	}
}

func TestSalesPostingInactiveStaleAndAuthorization(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, c := seed(t, s)
	r := reviewedSale(t, s, d.ID, 91, 92)
	_, e := s.Finalize(ctx, r)
	rejected(t, e)
	noFinalEffects(t, p)
	if _, e = s.Receivable(ctx, id(1), id(8), c.ID); !errors.Is(e, ErrReceivableInactive) {
		t.Fatal(e)
	}
	// Ledger active alone is insufficient too.
	activateCustomerLedger(t, p, 0)
	_, e = s.Finalize(ctx, r)
	rejected(t, e)
	noFinalEffects(t, p)
	activateSalesInventory(t, p, 10000)
	mustSQL(t, p, "INSERT INTO users(id) VALUES($1),($2)", id(70), id(71))
	mustSQL(t, p, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'FIELD_WORKER'),($1,$3,'ADMIN')", id(1), id(70), id(71))
	for _, actor := range []string{id(70), id(71), id(99)} {
		bad := r
		bad.ActorID = actor
		_, e = s.Finalize(ctx, bad)
		rejected(t, e)
	} // Different reviewer also rejected.
	mustSQL(t, p, "INSERT INTO businesses(id,name) VALUES($1,'foreign')", id(50))
	mustSQL(t, p, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", id(50), id(8))
	bad := r
	bad.BusinessID = id(50)
	_, e = s.Finalize(ctx, bad)
	rejected(t, e)
	c.Name = "edited"
	if _, e = s.SaveCustomer(ctx, c, change(93)); e != nil {
		t.Fatal(e)
	}
	_, e = s.Finalize(ctx, r)
	rejected(t, e)
	r = reviewedSale(t, s, d.ID, 94, 92)
	// An older review ID cannot authorize posting even if its content matches.
	newest := reviewedSale(t, s, d.ID, 95, 92)
	_, e = s.Finalize(ctx, r)
	rejected(t, e)
	d.Segments[0].Grams = 2
	if _, e = s.SaveDraft(ctx, d, change(96)); e != nil {
		t.Fatal(e)
	}
	_, e = s.Finalize(ctx, newest)
	rejected(t, e)
	noFinalEffects(t, p)
	r = reviewedSale(t, s, d.ID, 97, 92)
	// ADMIN is allowed when they explicitly reviewed the exact snapshot themselves.
	if _, e = s.Review(ctx, id(1), id(71), d.ID, id(98), 2, r.ReviewHash); e != nil {
		t.Fatal(e)
	}
	r.ActorID = id(71)
	r.ReviewID = id(98)
	if _, e = s.Finalize(ctx, r); e != nil {
		t.Fatal(e)
	}
	mustSQL(t, p, "UPDATE memberships SET role='FIELD_WORKER' WHERE business_id=$1 AND user_id=$2", id(1), id(71))
	_, e = s.Finalize(ctx, r)
	rejected(t, e)
}

func TestSalesPostingRollbackAndOverflow(t *testing.T) {
	for _, fault := range []string{"ledger_inactive", "stock", "ledger_overflow", "ledger_failure", "receipt_failure", "missing_movement"} {
		t.Run(fault, func(t *testing.T) {
			p := salesDB(t)
			s := Store{p}
			d, _ := seed(t, s)
			r := reviewedSale(t, s, d.ID, 91, 92)
			grams := int64(10000)
			if fault == "stock" {
				grams = 1000
			}
			activateSalesInventory(t, p, grams)
			if fault != "ledger_inactive" {
				opening := int64(0)
				if fault == "ledger_overflow" {
					opening = 9223372036854775807
				}
				activateCustomerLedger(t, p, opening)
			}
			switch fault {
			case "ledger_failure":
				mustSQL(t, p, `CREATE FUNCTION fixture_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture ledger fault'; END $$; CREATE TRIGGER fixture_fail BEFORE INSERT ON customer_receivable_effects FOR EACH ROW WHEN(NEW.kind='SALE') EXECUTE FUNCTION fixture_fail()`)
			case "receipt_failure":
				mustSQL(t, p, `CREATE FUNCTION fixture_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture receipt fault'; END $$; CREATE TRIGGER fixture_fail BEFORE INSERT ON sales_final_receipts FOR EACH ROW EXECUTE FUNCTION fixture_fail()`)
			case "missing_movement":
				mustSQL(t, p, `CREATE FUNCTION fixture_skip() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$; CREATE TRIGGER fixture_skip BEFORE INSERT ON inventory_movements FOR EACH ROW EXECUTE FUNCTION fixture_skip()`)
			}
			_, e := s.Finalize(ctx, r)
			rejected(t, e)
			noFinalEffects(t, p)
			number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements", grams*2)
			if state, e := s.State(ctx, id(1), id(8), d.ID); e != nil || state != "REVIEW" {
				t.Fatal(state, e)
			}
		})
	}
}

func TestSalesPostingZeroAndExactLargeAmounts(t *testing.T) {
	for _, value := range []int64{0, 9007199254740993} {
		t.Run(fmt.Sprint(value), func(t *testing.T) {
			p := salesDB(t)
			s := Store{p}
			d, c := seed(t, s)
			d.Segments = d.Segments[:1]
			d.Segments[0].Grams = 1000
			d.Segments[0].RupiahPerKg = rate(value)
			if value == 0 {
				d.Segments[0].ZeroConfirmed = true
				d.Segments[0].ZeroReason = "explicit owner sample"
			}
			if _, e := s.SaveDraft(ctx, d, change(90)); e != nil {
				t.Fatal(e)
			}
			activateSalesInventory(t, p, 1000)
			activateCustomerLedger(t, p, 0)
			r := reviewedSale(t, s, d.ID, 91, 92)
			if _, e := s.Finalize(ctx, r); e != nil {
				t.Fatal(e)
			}
			number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE grade_id=$1", 0, id(5))
			number(t, p, "SELECT count(*) FROM customer_receivable_effects WHERE kind='SALE'", 1)
			count := int64(1)
			if value == 0 {
				count = 0
			}
			number(t, p, "SELECT count(*) FROM customer_receivable_entries WHERE kind='SALE'", count)
			if total, e := s.Receivable(ctx, id(1), id(8), c.ID); e != nil || total != value {
				t.Fatal(total, e)
			}
		})
	}
}

func TestSalesPostingConcurrentConsumptionAndReplay(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, _ := seed(t, s)
	activateSalesInventory(t, p, 1500)
	activateCustomerLedger(t, p, 0)
	r := reviewedSale(t, s, d.ID, 91, 92)
	d.ID = id(93)
	d.Revision = 0
	if _, e := s.SaveDraft(ctx, d, change(94)); e != nil {
		t.Fatal(e)
	}
	other := reviewedSale(t, s, d.ID, 95, 96)
	var wg sync.WaitGroup
	results := make(chan FinalizeRequest, 2)
	failures := make(chan error, 2)
	for _, r := range []FinalizeRequest{r, other} {
		wg.Add(1)
		go func(r FinalizeRequest) {
			defer wg.Done()
			if _, e := s.Finalize(ctx, r); e != nil {
				failures <- e
			} else {
				results <- r
			}
		}(r)
	}
	wg.Wait()
	close(results)
	close(failures)
	if len(results) != 1 || len(failures) != 1 {
		t.Fatalf("success=%d failures=%d", len(results), len(failures))
	}
	var pg *pgconn.PgError
	if e := <-failures; !errors.As(e, &pg) || pg.Code != "23514" || !strings.Contains(pg.Message, "negative inventory") {
		t.Fatalf("expected stock rejection: %v", e)
	}
	winner := <-results
	receipt, e := s.Finalize(ctx, winner)
	if e != nil {
		t.Fatal(e)
	}
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, e := s.Finalize(ctx, winner)
			if e == nil && !bytes.Equal(got, receipt) {
				e = fmt.Errorf("receipt changed")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	number(t, p, "SELECT count(*) FROM sales_finals", 1)
	number(t, p, "SELECT count(*) FROM sales_final_receipts", 1)
	number(t, p, "SELECT sum(amount_rupiah)::bigint FROM customer_receivable_entries", 1004)
	number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE grade_id=$1", 499, id(7))
}

func TestSalesPostingSQLBoundaries(t *testing.T) {
	p := salesDB(t)
	s := Store{p}
	d, _ := seed(t, s)
	activateSalesInventory(t, p, 10000)
	r := reviewedSale(t, s, d.ID, 91, 92)
	insert := `INSERT INTO sales_finals(business_id,sale_id,source_id,operation_id,customer_id,review_id,review_hash,actor_id,reason,draft_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'explicit',1)`
	// Activation and finalization may not be combined, even with valid approvals.
	tx, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	opening := fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":0,"reason":"fixture"}]`, id(2))
	_, e = tx.Exec(ctx, `INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,$3,'fixture','owner','fixture',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT customer_receivable_plan($1,$4::jsonb) plan) q`, id(1), id(81), id(8), opening)
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(ctx, insert, id(1), d.ID, d.ID, r.OperationID, d.CustomerID, r.ReviewID, r.ReviewHash, r.ActorID)
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || pg.ConstraintName != "customer_receivable_inactive" {
		t.Fatal(e)
	}
	_ = tx.Rollback(ctx)
	number(t, p, "SELECT count(*) FROM customer_receivable_cutovers", 0)
	activateCustomerLedger(t, p, 0)
	// A second fully active tenant cannot resolve the first tenant's IDs.
	mustSQL(t, p, "INSERT INTO businesses(id,name) VALUES($1,'foreign');", id(50))
	mustSQL(t, p, "INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", id(50), id(8))
	mustSQL(t, p, `INSERT INTO inventory_cutovers(business_id,id,policy,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,'OPENING',$3,'fixture','owner','fixture',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT inventory_plan($1,'[]') plan) q`, id(50), id(80), id(8))
	mustSQL(t, p, `INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,$3,'fixture','owner','fixture',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT customer_receivable_plan($1,'[]') plan) q`, id(50), id(81), id(8))
	constraint(t, p, insert, id(50), d.ID, d.ID, r.OperationID, d.CustomerID, r.ReviewID, r.ReviewHash, r.ActorID)
	if _, e = s.Receivable(ctx, id(50), id(8), d.CustomerID); e == nil {
		t.Fatal("foreign customer read as zero")
	}
	constraint(t, p, insert, id(1), d.ID, id(99), r.OperationID, d.CustomerID, r.ReviewID, r.ReviewHash, r.ActorID)
	constraint(t, p, insert, id(1), d.ID, d.ID, r.OperationID, id(99), r.ReviewID, r.ReviewHash, r.ActorID)
	constraint(t, p, insert, id(1), d.ID, d.ID, r.OperationID, d.CustomerID, r.ReviewID, strings.Repeat("0", 64), r.ActorID)
	noFinalEffects(t, p)
	if _, e = s.Finalize(ctx, r); e != nil {
		t.Fatal(e)
	}
}

func TestSalesPostingCutoverAndMigration(t *testing.T) {
	p := salesDB(t, "000013")
	s := Store{p}
	d, _ := seed(t, s)
	activateSalesInventory(t, p, 10000)
	// Rollback M2 preserves all M1 commercial snapshots and original inventory.
	down, e := os.ReadFile("../../migrations/000013_sales_posting.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	up, e := os.ReadFile("../../migrations/000013_sales_posting.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	mustSQL(t, p, string(down))
	number(t, p, "SELECT count(*) FROM sales_drafts", 1)
	number(t, p, "SELECT sum(quantity_grams)::bigint FROM inventory_movements", 20000)
	mustSQL(t, p, string(up))
	insert := `INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest)
 SELECT $1,$2,$3,'fixture','owner approval','fixture',plan,encode(sha256(convert_to(plan::text,'UTF8')),'hex') FROM (SELECT customer_receivable_plan($1,$4::jsonb) plan) q`
	for _, opening := range []string{`[]`, fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":-1,"reason":"credit policy unavailable"}]`, id(2)), fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":1.5,"reason":"fraction"}]`, id(2)), fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":0,"reason":"foreign"}]`, id(99))} {
		constraint(t, p, insert, id(1), id(81), id(8), opening)
	}
	opening := fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":0,"reason":"reconciled"}]`, id(2))
	var plan []byte
	if e = p.QueryRow(ctx, "SELECT customer_receivable_plan($1,$2::jsonb)", id(1), opening).Scan(&plan); e != nil {
		t.Fatal(e)
	}
	c, e := s.Customer(ctx, id(1), id(8), id(2))
	if e != nil {
		t.Fatal(e)
	}
	c.Name = "changed"
	if _, e = s.SaveCustomer(ctx, c, change(90)); e != nil {
		t.Fatal(e)
	}
	constraint(t, p, `INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest) VALUES($1,$2,$3,'fixture','owner','fixture',$4::jsonb,encode(sha256(convert_to(($4::jsonb)::text,'UTF8')),'hex'))`, id(1), id(81), id(8), plan)
	mustSQL(t, p, "UPDATE memberships SET role='ADMIN' WHERE business_id=$1", id(1))
	constraint(t, p, insert, id(1), id(81), id(8), opening)
	mustSQL(t, p, "UPDATE memberships SET role='OWNER' WHERE business_id=$1", id(1))
	activateCustomerLedger(t, p, 0)
	constraint(t, p, string(down))
	r := reviewedSale(t, s, d.ID, 91, 92)
	if _, e = s.Finalize(ctx, r); e != nil {
		t.Fatal(e)
	}
	constraint(t, p, string(down))
	number(t, p, "SELECT count(*) FROM sales_finals", 1)
}
