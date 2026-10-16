//go:build integration

package salesapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/sales"
	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/weighing"
)

var testContext = context.Background()

func testID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func ptr[T any](x T) *T   { return &x }

type fixture struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("disposable TEST_DATABASE_URL required")
	}
	root, e := pgxpool.New(testContext, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "sales_api_test_" + strings.ToLower(rand.Text()[:16])
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e = root.Exec(testContext, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(testContext, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, e := root.Exec(testContext, "DROP SCHEMA "+quoted+" CASCADE"); e != nil {
			t.Error(e)
		}
		root.Close()
	})
	f := &fixture{t: t, pool: pool}
	paths, e := filepath.Glob("../../migrations/*.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range paths {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		f.sql(string(b))
	}
	f.sql("INSERT INTO businesses(id,name) VALUES($1,'fixture')", testID(1))
	for n, role := range map[int]string{8: "OWNER", 9: "ADMIN", 10: "FIELD_WORKER"} {
		f.sql("INSERT INTO users(id) VALUES($1)", testID(n))
		f.sql("INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,$3)", testID(1), testID(n), role)
	}
	for _, pair := range [][2]int{{4, 5}, {6, 7}} {
		f.sql("INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES($1,$2,'COMMODITY','Fixture',1,now(),now())", testID(1), testID(pair[0]))
		f.sql("INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES($1,$2,'GRADE','Grade',$3,1,now(),now())", testID(1), testID(pair[1]), testID(pair[0]))
	}
	mux := http.NewServeMux()
	Service{pool}.Register(mux)
	f.handler = mux
	return f
}
func (f *fixture) sql(q string, args ...any) {
	f.t.Helper()
	if _, e := f.pool.Exec(testContext, q, args...); e != nil {
		f.t.Fatal(e)
	}
}
func (f *fixture) count(q string, want int64, args ...any) {
	f.t.Helper()
	var got int64
	if e := f.pool.QueryRow(testContext, q, args...).Scan(&got); e != nil || got != want {
		f.t.Fatalf("%s: %d != %d: %v", q, got, want, e)
	}
}
func (f *fixture) grant(user int, role string, ttl time.Duration, scopes ...string) Credential {
	f.t.Helper()
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		f.t.Fatal(e)
	}
	defer tx.Rollback(testContext)
	var now time.Time
	if e = tx.QueryRow(testContext, "SELECT clock_timestamp()").Scan(&now); e != nil {
		f.t.Fatal(e)
	}
	c, e := Provision(testContext, tx, GrantRequest{BusinessID: testID(1), UserID: testID(user), Role: role, Action: "issue", Capabilities: scopes, ExpiresAt: now.Add(ttl), MaximumDuration: time.Hour, Operator: "test-only", Approval: "disposable fixture", Reason: "explicit test scopes"})
	if e != nil {
		f.t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		f.t.Fatal(e)
	}
	return c
}
func (f *fixture) request(method, path, token string, body any) (int, []byte) {
	var raw []byte
	if b, ok := body.([]byte); ok {
		raw = b
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, "/v1/sales/"+path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes()
}
func (f *fixture) expect(method, path string, c Credential, body any, code string) []byte {
	f.t.Helper()
	status, raw := f.request(method, path, c.Token, body)
	if code == "" {
		if status != 200 {
			f.t.Fatalf("%s: %d %s", path, status, raw)
		}
	} else {
		var out struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &out)
		if status < 400 || out.Error.Code != code {
			f.t.Fatalf("%s expected %s: %d %s", path, code, status, raw)
		}
	}
	return raw
}
func command(c Credential) Command {
	return Command{BusinessID: c.BusinessID, DeviceID: c.DeviceID, OperationID: weighing.NewID(), Reason: "confirmed fixture"}
}
func (f *fixture) prepare(c Credential) (Command, Command) {
	cust := command(c)
	cust.Customer = &Customer{ID: testID(2), Revision: ptr(int64(0)), Name: "Customer", Active: ptr(true)}
	f.expect("POST", "customers/commands", c, cust, "")
	draft := command(c)
	draft.OperationID = cust.OperationID // M1 namespaces are independent.
	draft.Draft = &Draft{ID: testID(3), Revision: ptr(int64(0)), CustomerID: testID(2), Segments: []Segment{
		{ID: testID(11), CommodityID: testID(4), GradeID: testID(5), Grams: 1, Price: ptr(int64(500))},
		{ID: testID(12), CommodityID: testID(4), GradeID: testID(5), Grams: 1, Price: ptr(int64(1500))},
		{ID: testID(13), CommodityID: testID(6), GradeID: testID(7), Grams: 1001, Price: ptr(int64(1001))},
	}}
	f.expect("POST", "drafts/commands", c, draft, "")
	return cust, draft
}
func (f *fixture) review(c Credential) Command {
	raw := f.expect("GET", "drafts/"+testID(3), c, nil, "")
	var result struct {
		Candidate struct {
			Hash string `json:"review_hash"`
		} `json:"review_candidate"`
		Draft struct {
			Revision int64 `json:"revision"`
		} `json:"draft"`
	}
	if e := json.Unmarshal(raw, &result); e != nil {
		f.t.Fatal(e)
	}
	r := command(c)
	r.Review = &Review{SaleID: testID(3), ID: weighing.NewID(), Revision: result.Draft.Revision, Hash: result.Candidate.Hash}
	f.expect("POST", "reviews", c, r, "")
	return r
}
func finalize(c Credential, r Command) Command {
	out := command(c)
	out.Finalize = &Finalize{Review: *r.Review, CustomerID: testID(2), SourceID: testID(3)}
	return out
}
func payment(c Credential, amount int64) Command {
	out := command(c)
	out.Payment = &Payment{SourceID: weighing.NewID(), CustomerID: testID(2), Amount: amount, OccurredAt: time.Date(2026, 10, 16, 1, 0, 0, 0, time.UTC)}
	return out
}

// Activation is fixture-only: no runtime code or executable exposes these inserts.
func (f *fixture) activate(grams, opening int64) {
	if grams >= 0 {
		raw := fmt.Sprintf(`[{"commodity_id":%q,"grade_id":%q,"grams":%d,"reason":"fixture count"},{"commodity_id":%q,"grade_id":%q,"grams":%d,"reason":"fixture count"}]`, testID(4), testID(5), grams, testID(6), testID(7), grams)
		f.sql(`INSERT INTO inventory_cutovers(business_id,id,policy,approved_by,operator_reference,approval_reference,reason,plan,approved_digest) SELECT $1,$2,'OPENING',$3,'fixture','owner','fixture',p,encode(sha256(convert_to(p::text,'UTF8')),'hex') FROM (SELECT inventory_plan($1,$4::jsonb) p) x`, testID(1), testID(80), testID(8), raw)
	}
	if opening >= 0 {
		raw := fmt.Sprintf(`[{"customer_id":%q,"amount_rupiah":%d,"reason":"reconciled fixture"}]`, testID(2), opening)
		f.sql(`INSERT INTO customer_receivable_cutovers(business_id,id,approved_by,operator_reference,approval_reference,reason,plan,approved_digest) SELECT $1,$2,$3,'fixture','owner','fixture',p,encode(sha256(convert_to(p::text,'UTF8')),'hex') FROM (SELECT customer_receivable_plan($1,$4::jsonb) p) x`, testID(1), testID(81), testID(8), raw)
	}
}
func (f *fixture) balance(c Credential, want int64) {
	raw := f.expect("GET", "receivables/"+testID(2), c, nil, "")
	var x struct {
		Amount int64 `json:"receivable_rupiah"`
	}
	if e := json.Unmarshal(raw, &x); e != nil || x.Amount != want {
		f.t.Fatal(string(raw), want, e)
	}
}

func TestSalesAPILifecyclePaymentsAndRecovery(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	cust, draft := f.prepare(c)
	f.expect("GET", "customers", c, nil, "")
	f.expect("GET", "customers/"+testID(2), c, nil, "")
	f.expect("GET", "receivables/"+testID(2), c, nil, "CUSTOMER_RECEIVABLE_INACTIVE")
	r := f.review(c)
	fin := finalize(c, r)
	f.expect("POST", "finalizations", c, fin, "INVENTORY_INACTIVE")
	f.activate(10000, 700)
	first := f.expect("POST", "finalizations", c, fin, "")
	replay := f.expect("POST", "finalizations", c, fin, "")
	if !bytes.Equal(first, replay) {
		t.Fatal("final receipt changed")
	}
	recovered := f.expect("GET", "receipts/FINALIZE/"+fin.OperationID, c, nil, "")
	if !bytes.Equal(first, recovered) {
		t.Fatal("response-loss receipt changed")
	}
	var original []byte
	if e := f.pool.QueryRow(testContext, "SELECT receipt FROM sales_final_receipts WHERE business_id=$1 AND operation_id=$2", testID(1), fin.OperationID).Scan(&original); e != nil {
		t.Fatal(e)
	}
	var compact bytes.Buffer
	_ = json.Compact(&compact, original)
	if !bytes.Equal(bytes.TrimSpace(first), compact.Bytes()) {
		t.Fatal("M2 receipt differs")
	}
	f.balance(c, 1705)
	p := payment(c, 705)
	paid := f.expect("POST", "payments", c, p, "")
	f.balance(c, 1000)
	if replay := f.expect("POST", "payments", c, p, ""); !bytes.Equal(replay, paid) {
		t.Fatal("payment replay changed")
	}
	if recovered := f.expect("GET", "receipts/PAYMENT/"+p.OperationID, c, nil, ""); !bytes.Equal(recovered, paid) {
		t.Fatal("payment receipt changed")
	}
	changed := p
	changed.Reason = "changed"
	f.expect("POST", "payments", c, changed, "OPERATION_REUSED")
	changed = p
	changed.OperationID = weighing.NewID()
	f.expect("POST", "payments", c, changed, "SOURCE_ALREADY_RECORDED")
	f.expect("POST", "payments", c, payment(c, 1001), "INSUFFICIENT_OUTSTANDING")
	f.expect("POST", "payments", c, payment(c, 1000), "")
	f.balance(c, 0)
	f.expect("POST", "payments", c, payment(c, 1), "INSUFFICIENT_OUTSTANDING")
	f.count("SELECT count(*) FROM customer_payment_operations", 2)
	f.count("SELECT sum(amount_rupiah)::bigint FROM customer_receivable_entries", 0)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, testID(3))
	// M1 namespace reuse is legal; same namespace/content/device replay is immutable.
	f.expect("POST", "customers/commands", c, cust, "")
	f.expect("POST", "drafts/commands", c, draft, "")
	var page struct {
		Items []struct {
			Amount    int64  `json:"amount_rupiah"`
			Kind      string `json:"kind"`
			Operation string `json:"operation_id"`
		} `json:"items"`
		Next string `json:"next_cursor"`
	}
	cursor := ""
	var sum int64
	count := 0
	for {
		path := "receivables/" + testID(2) + "/history?limit=1"
		if cursor != "" {
			path += "&after=" + cursor
		}
		raw := f.expect("GET", path, c, nil, "")
		if e := json.Unmarshal(raw, &page); e != nil {
			t.Fatal(e)
		}
		for _, item := range page.Items {
			if item.Kind == "PAYMENT" {
				f.expect("GET", "receipts/PAYMENT/"+item.Operation, c, nil, "")
			}
			if item.Kind == "SALE" && item.Operation != fin.OperationID {
				t.Fatal("history lost final receipt identity")
			}
			sum += item.Amount
			count++
		}
		cursor = page.Next
		if cursor == "" {
			break
		}
	}
	if count != 4 || sum != 0 {
		t.Fatal(count, sum)
	}
	f.expect("GET", "details/"+testID(3), c, nil, "")
	f.expect("GET", "reviews/"+r.Review.ID, c, nil, "")
	draft.Draft.Revision = ptr(int64(1))
	draft.OperationID = weighing.NewID()
	f.expect("POST", "drafts/commands", c, draft, "INVALID_STATE")
	for _, table := range []string{"customer_payment_operations", "sales_api_operations", "customer_receivable_entries"} {
		for _, q := range []string{"UPDATE " + table + " SET business_id=business_id", "DELETE FROM " + table, "TRUNCATE " + table + " CASCADE"} {
			if _, e := f.pool.Exec(testContext, q); e == nil {
				t.Fatal("mutable history", table)
			}
		}
	}
}

func TestSalesAPIScopeDeviceTenantAndRole(t *testing.T) {
	f := newFixture(t)
	owner := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	f.prepare(owner)
	f.activate(10000, 1000)
	writer := f.grant(9, "ADMIN", time.Hour, PaymentRecord)
	p := payment(writer, 100)
	receipt := f.expect("POST", "payments", writer, p, "")
	for _, key := range [][]byte{[]byte("balance"), []byte("receivable_rupiah"), []byte("position_after")} {
		if bytes.Contains(receipt, key) {
			t.Fatal("write-only balance leak")
		}
	}
	for _, path := range []string{"customers", "drafts/" + testID(3), "receivables/" + testID(2), "receivables/" + testID(2) + "/history"} {
		f.expect("GET", path, writer, nil, "FORBIDDEN")
	}
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, writer, nil, "")
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, owner, nil, "")
	other := f.grant(9, "ADMIN", time.Hour, PaymentRecord)
	bad := p
	bad.DeviceID = other.DeviceID
	f.expect("POST", "payments", other, bad, "OPERATION_REUSED")
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, other, nil, "FORBIDDEN")
	reader := f.grant(9, "ADMIN", time.Hour, Read)
	f.expect("POST", "payments", reader, payment(reader, 1), "FORBIDDEN")
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, reader, nil, "FORBIDDEN")
	r := f.review(owner)
	admin := f.grant(9, "ADMIN", time.Hour, Write)
	fin := finalize(admin, r)
	f.expect("POST", "finalizations", admin, fin, "INVALID_STATE")
	review := command(admin)
	review.Review = &Review{SaleID: testID(3), ID: weighing.NewID(), Revision: r.Review.Revision, Hash: r.Review.Hash}
	f.expect("POST", "reviews", admin, review, "")
	f.expect("POST", "finalizations", admin, finalize(admin, review), "")
	f.sql("INSERT INTO businesses(id,name) VALUES($1,'foreign')", testID(50))
	bad = payment(owner, 1)
	bad.BusinessID = testID(50)
	f.expect("POST", "payments", owner, bad, "FORBIDDEN")
	bad = payment(owner, 1)
	bad.Payment.CustomerID = testID(99)
	f.expect("POST", "payments", owner, bad, "NOT_FOUND")
	// FIELD_WORKER cannot receive a Sales grant; promotion does not issue one.
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Provision(testContext, tx, GrantRequest{BusinessID: testID(1), UserID: testID(10), Role: "FIELD_WORKER", Action: "issue", Capabilities: []string{Read}, ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
	if e == nil {
		t.Fatal("field grant accepted")
	}
	_ = tx.Rollback(testContext)
	f.sql("UPDATE memberships SET role='FIELD_WORKER' WHERE business_id=$1 AND user_id=$2", testID(1), testID(9))
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, writer, nil, "FORBIDDEN")
	f.sql("UPDATE memberships SET role='ADMIN' WHERE business_id=$1 AND user_id=$2", testID(1), testID(9))
	f.expect("POST", "payments", writer, p, "FORBIDDEN")
	f.count("SELECT count(*) FROM sales_security_events WHERE action='ROLE_CHANGED'", 4)
}

func TestSalesAPIExistingCredentialsAndRevocation(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	f.prepare(c)
	f.activate(-1, 1000)
	// Separate prior module grants never confer Sales permissions.
	for _, module := range []string{"inventory", "finance", "purchase"} {
		tx, e := f.pool.Begin(testContext)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(testContext)
		var now time.Time
		if e = tx.QueryRow(testContext, "SELECT clock_timestamp()").Scan(&now); e != nil {
			t.Fatal(e)
		}
		var token string
		switch module {
		case "inventory":
			out, err := inventoryapi.Provision(testContext, tx, inventoryapi.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", Capabilities: []string{inventoryapi.Read}, ExpiresAt: now.Add(time.Hour), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
			e = err
			token = out.Token
		case "finance":
			out, err := supplierfinance.Provision(testContext, tx, supplierfinance.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", Capabilities: []string{supplierfinance.Read}, ExpiresAt: now.Add(time.Hour), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
			e = err
			token = out.Token
		case "purchase":
			out, err := purchase.Provision(testContext, tx, purchase.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", ExpiresAt: now.Add(time.Hour), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
			e = err
			token = out.Token
		}
		if e != nil {
			t.Fatal(module, e)
		}
		if e = tx.Commit(testContext); e != nil {
			t.Fatal(e)
		}
		f.expect("GET", "capabilities", Credential{Token: token}, nil, "FORBIDDEN")
	}
	p := payment(c, 100)
	f.expect("POST", "payments", c, p, "") // payment needs no inventory activation.
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Provision(testContext, tx, GrantRequest{BusinessID: testID(1), DeviceID: c.DeviceID, Action: "revoke", Operator: "fixture", Approval: "fixture", Reason: "revoked"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	f.expect("POST", "payments", c, p, "FORBIDDEN")
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, c, nil, "FORBIDDEN")
	if _, e = f.pool.Exec(testContext, "UPDATE sales_device_grants SET revoked_at=NULL WHERE business_id=$1 AND device_id=$2", testID(1), c.DeviceID); e == nil {
		t.Fatal("revocation reversed")
	}
}

func TestSalesAPIConcurrentPayments(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	f.prepare(c)
	f.activate(-1, 1000)
	service := Service{f.pool}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		p := payment(c, 700)
		wg.Add(1)
		go func() { defer wg.Done(); _, e := service.Apply(testContext, c.Token, "PAYMENT", p); results <- e }()
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		} else {
			w := httptest.NewRecorder()
			writeError(w, e)
			if !strings.Contains(w.Body.String(), "INSUFFICIENT_OUTSTANDING") {
				t.Fatal(e)
			}
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	f.balance(c, 300)
	p := payment(c, 300)
	results = make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := service.Apply(testContext, c.Token, "PAYMENT", p); results <- e }()
	}
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal(e)
		}
	}
	f.balance(c, 0)
	f.count("SELECT count(*) FROM customer_payment_operations", 2)
}

func TestSalesAPIRollbackExpiryInactiveAndMigration(t *testing.T) {
	f := newFixture(t)
	down, e := os.ReadFile("../../migrations/000014_sales_api.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	up, e := os.ReadFile("../../migrations/000014_sales_api.up.sql")
	if e != nil {
		t.Fatal(e)
	}
	f.sql(string(down))
	f.count("SELECT count(*) FROM businesses", 1)
	f.sql(string(up))
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	f.prepare(c)
	f.expect("POST", "payments", c, payment(c, 1), "CUSTOMER_RECEIVABLE_INACTIVE")
	f.activate(10000, -1)
	r := f.review(c)
	fin := finalize(c, r)
	f.expect("POST", "finalizations", c, fin, "CUSTOMER_RECEIVABLE_INACTIVE")
	f.activate(-1, 700)
	f.sql(`CREATE FUNCTION fixture_receipt_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture receipt failure'; END $$; CREATE TRIGGER fixture_receipt_failure BEFORE INSERT ON sales_api_operations FOR EACH ROW EXECUTE FUNCTION fixture_receipt_failure()`)
	f.expect("POST", "finalizations", c, fin, "UNAVAILABLE")
	f.count("SELECT count(*) FROM sales_finals", 0)
	f.count("SELECT count(*) FROM inventory_sources WHERE kind='SALE_OUT'", 0)
	f.expect("POST", "payments", c, payment(c, 1), "UNAVAILABLE")
	f.count("SELECT count(*) FROM customer_payment_operations", 0)
	f.balance(c, 700)
	f.sql("DROP TRIGGER fixture_receipt_failure ON sales_api_operations")
	short := f.grant(8, "OWNER", time.Second, PaymentRecord)
	f.sql(`CREATE FUNCTION fixture_delay() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(1.2); RETURN NEW; END $$; CREATE TRIGGER zz_fixture_delay BEFORE INSERT ON sales_api_operations FOR EACH ROW EXECUTE FUNCTION fixture_delay()`)
	f.expect("POST", "payments", short, payment(short, 100), "FORBIDDEN")
	f.count("SELECT count(*) FROM customer_payment_operations", 0)
	f.balance(c, 700)
	f.sql("DROP TRIGGER zz_fixture_delay ON sales_api_operations")
	f.expect("POST", "payments", short, payment(short, 1), "FORBIDDEN")
	f.expect("POST", "finalizations", c, fin, "")
	f.balance(c, 1705)
	if _, e = f.pool.Exec(testContext, string(down)); e == nil {
		t.Fatal("populated audit rollback accepted")
	}
}

func TestSalesAPIStaleReadValidationAndForeignTenant(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	cust, draft := f.prepare(c)
	r := f.review(c)
	cust.OperationID = weighing.NewID()
	cust.Customer.Revision = ptr(int64(1))
	cust.Customer.Name = "changed customer"
	f.expect("POST", "customers/commands", c, cust, "")
	stale := r
	stale.OperationID = weighing.NewID()
	stale.Review = &Review{SaleID: r.Review.SaleID, ID: weighing.NewID(), Revision: 1, Hash: r.Review.Hash}
	f.expect("POST", "reviews", c, stale, "STALE_REVIEW")
	draft.OperationID = weighing.NewID()
	draft.Draft.Revision = ptr(int64(1))
	draft.Draft.Segments[0].Price = nil
	f.expect("POST", "drafts/commands", c, draft, "")
	raw := f.expect("GET", "drafts/"+testID(3), c, nil, "")
	if !bytes.Contains(raw, []byte(`"review_error":"SALE_UNPRICED"`)) {
		t.Fatal(string(raw))
	}
	f.activate(-1, 9007199254740993)
	p := payment(c, 9007199254740993)
	f.expect("POST", "payments", c, p, "")
	f.balance(c, 0)
	for _, path := range []string{"customers?limit=0", "customers?limit=1&limit=2", "customers?unknown=1", "receivables/" + testID(2) + "/history?after=bad"} {
		f.expect("GET", path, c, nil, "INVALID_REQUEST")
	}
	f.expect("POST", "payments", c, []byte(`{"amount_rupiah":1.1}`), "INVALID_REQUEST")
	f.expect("POST", "payments", c, []byte(strings.Repeat(" ", 1<<20)+"{}"), "INVALID_REQUEST")
	f.sql("INSERT INTO businesses(id,name) VALUES($1,'foreign')", testID(50))
	f.sql("INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", testID(50), testID(8))
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(testContext)
	var now time.Time
	if e = tx.QueryRow(testContext, "SELECT clock_timestamp()").Scan(&now); e != nil {
		t.Fatal(e)
	}
	foreign, e := Provision(testContext, tx, GrantRequest{BusinessID: testID(50), UserID: testID(8), Role: "OWNER", Action: "issue", Capabilities: []string{Read, ReceivableRead}, ExpiresAt: now.Add(time.Minute), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	f.expect("GET", "customers/"+testID(2), foreign, nil, "NOT_FOUND")
	f.expect("GET", "reviews/"+r.Review.ID, foreign, nil, "NOT_FOUND")
	f.expect("GET", "receipts/PAYMENT/"+p.OperationID, foreign, nil, "NOT_FOUND")
	// A direct payment row cannot bypass the audit/receipt transaction boundary.
	tx, e = f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(testContext)
	// No positive outstanding: the database itself rejects before any entry exists.
	_, e = tx.Exec(testContext, `INSERT INTO customer_payment_operations(business_id,operation_id,source_id,customer_id,device_id,actor_id,amount_rupiah,reason,occurred_at) VALUES($1,$2,$3,$4,$5,$6,1,'fixture',now())`, testID(1), weighing.NewID(), weighing.NewID(), testID(2), c.DeviceID, c.UserID)
	if e == nil {
		t.Fatal("SQL overpayment accepted")
	}
}

func TestSalesAPIMigrationPreservesM2(t *testing.T) {
	f := newFixture(t)
	store := sales.Store{Pool: f.pool}
	change := func() sales.Change {
		return sales.Change{OperationID: weighing.NewID(), ActorID: testID(8), Reason: "fixture"}
	}
	_, e := store.SaveCustomer(testContext, sales.Customer{BusinessID: testID(1), ID: testID(2), Name: "Customer", Active: true}, change())
	if e != nil {
		t.Fatal(e)
	}
	_, e = store.SaveDraft(testContext, sales.Draft{BusinessID: testID(1), ID: testID(3), CustomerID: testID(2), Segments: []sales.Segment{{ID: testID(11), CommodityID: testID(4), GradeID: testID(5), Grams: 1000, RupiahPerKg: ptr(int64(1000))}}}, change())
	if e != nil {
		t.Fatal(e)
	}
	_, _, review, e := store.Prepare(testContext, testID(1), testID(8), testID(3))
	if e != nil {
		t.Fatal(e)
	}
	rid := weighing.NewID()
	_, e = store.Review(testContext, testID(1), testID(8), testID(3), rid, 1, review.Hash())
	if e != nil {
		t.Fatal(e)
	}
	f.activate(10000, 0)
	request := sales.FinalizeRequest{BusinessID: testID(1), SaleID: testID(3), SourceID: testID(3), OperationID: weighing.NewID(), CustomerID: testID(2), ReviewID: rid, ReviewHash: review.Hash(), ActorID: testID(8), Reason: "fixture", DraftRevision: 1}
	first, e := store.Finalize(testContext, request)
	if e != nil {
		t.Fatal(e)
	}
	for _, direction := range []string{"down", "up"} {
		b, e := os.ReadFile("../../migrations/000014_sales_api." + direction + ".sql")
		if e != nil {
			t.Fatal(e)
		}
		f.sql(string(b))
	}
	replay, e := store.Finalize(testContext, request)
	if e != nil || !bytes.Equal(replay, first) {
		t.Fatal(e)
	}
	f.count("SELECT sum(amount_rupiah)::bigint FROM customer_receivable_entries", 1000)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements", 19000)
}
