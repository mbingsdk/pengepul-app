//go:build integration

package purchase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"lame.local/backend/internal/inventory"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/weighing"
)

func inventoryWriter(t *testing.T, f *apiFixture, b, user, role string, scopes []string, ttl time.Duration) inventoryapi.Credential {
	t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: b, UserID: user, Role: role, Action: "issue", Capabilities: scopes, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour, Operator: "test-only", Approval: "disposable fixture", Reason: "test inventory writes"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return c
}
func inventoryWriteFixture(t *testing.T, grams int64) (*apiFixture, inventoryapi.Credential) {
	f := newAPI(t)
	execSQL(t, f.pool, sqlIDs(`INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES('$B','00000000-0000-4000-8000-000000000800','GRADE','Output A','$COM',1,now(),now()),('$B','00000000-0000-4000-8000-000000000801','GRADE','Output B','$COM',1,now(),now())`))
	inventoryActivate(t, f, grams)
	return f, inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Sort, inventoryapi.Shrinkage}, time.Minute)
}
func inventoryOp(c inventoryapi.Credential, kind string, input, loss int64, outputs ...inventory.Output) inventoryapi.Operation {
	if outputs == nil {
		outputs = []inventory.Output{}
	}
	return inventoryapi.Operation{BusinessID: c.BusinessID, DeviceID: c.DeviceID, OperationID: weighing.NewID(), SourceID: weighing.NewID(), Transformation: inventory.Transformation{Kind: kind, CommodityID: ident(6), SourceGradeID: ident(7), Input: input, Loss: loss, Outputs: outputs, Reason: "test physical operation"}}
}
func inventorySend(t *testing.T, f *apiFixture, c inventoryapi.Credential, o inventoryapi.Operation, code string) inventoryapi.Receipt {
	t.Helper()
	status, raw := f.request("POST", "/v1/inventory/operations", c.Token, o)
	if status == 500 {
		_, cause := (inventoryapi.Service{Pool: f.pool}).Apply(context.Background(), c.Token, o)
		t.Fatalf("HTTP 500; scoped service diagnostic: %v", cause)
	}
	if code == "INSUFFICIENT_STOCK" || code == "INVENTORY_INACTIVE" {
		if status != 409 || !bytes.Contains(raw, []byte(`"code":"`+code+`"`)) {
			t.Fatalf("expected %s got %d %s", code, status, raw)
		}
	} else {
		expectFinance(t, status, raw, code)
	}
	var r inventoryapi.Receipt
	if code == "" {
		if e := json.Unmarshal(raw, &r); e != nil {
			t.Fatal(e)
		}
	}
	return r
}
func TestInventoryOperationsMassBalanceAndShrinkage(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	o := inventoryOp(c, "SORT", 1000, 50, inventory.Output{GradeID: ident(801), Grams: 350}, inventory.Output{GradeID: ident(800), Grams: 600})
	first := inventorySend(t, f, c, o, "")
	o.Outputs[0], o.Outputs[1] = o.Outputs[1], o.Outputs[0]
	if replay := inventorySend(t, f, c, o, ""); !reflect.DeepEqual(first, replay) {
		t.Fatal("sort output ordering changed receipt")
	}
	inventoryStock(t, f, ident(7), 0)
	inventoryStock(t, f, ident(800), 600)
	inventoryStock(t, f, ident(801), 350)
	if first.ActorID != c.UserID || first.AcceptedAt.IsZero() || first.Operation.Loss != 50 || first.Operation.Outputs[0].GradeID != ident(800) {
		t.Fatal(first)
	}
	next := inventoryOp(c, "SORT", 600, 0, inventory.Output{GradeID: ident(800), Grams: 100}, inventory.Output{GradeID: ident(801), Grams: 500})
	next.SourceGradeID = ident(800)
	inventorySend(t, f, c, next, "")
	shrink := inventoryOp(c, "SHRINKAGE", 50, 50)
	shrink.SourceGradeID = ident(801)
	inventorySend(t, f, c, shrink, "")
	inventoryStock(t, f, ident(800), 100)
	inventoryStock(t, f, ident(801), 800)
	ledgerCount(t, f, "inventory_operations", 3)
	ledgerCount(t, f, "inventory_operation_audit", 3)
	ledgerCount(t, f, "inventory_movements", 7)
	ledgerCount(t, f, "supplier_ledger_entries", 0)
	ledgerCount(t, f, "supplier_financial_effects", 0)
	// Original writer can recover receipt, but write-only scope cannot read balances.
	raw := stockGet(t, f, c.Token, "operations/"+o.OperationID, "")
	var recovered inventoryapi.Receipt
	_ = json.Unmarshal(raw, &recovered)
	if !reflect.DeepEqual(first, recovered) {
		t.Fatal("receipt changed after further operations")
	}
	stockGet(t, f, c.Token, "stocks", "FORBIDDEN")
	stockGet(t, f, c.Token, "movements", "FORBIDDEN")
	for _, table := range []string{"inventory_operations", "inventory_operation_audit", "inventory_sources", "inventory_movements"} {
		expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
		expectConstraint(t, f.pool, "DELETE FROM "+table)
		expectConstraint(t, f.pool, "TRUNCATE "+table+" CASCADE")
	}
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_movements VALUES('%s','%s','%s','%s',1)`, ident(1), o.SourceID, ident(6), ident(7)))
}
func TestInventoryOperationsValidationAndAvailability(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	for _, tc := range []struct {
		name string
		op   inventoryapi.Operation
		code string
	}{
		{"unexplained loss", inventoryOp(c, "SORT", 100, 19, inventory.Output{GradeID: ident(800), Grams: 80}), "INVALID_QUANTITY"},
		{"duplicate grade", inventoryOp(c, "SORT", 100, 0, inventory.Output{GradeID: ident(800), Grams: 50}, inventory.Output{GradeID: ident(800), Grams: 50}), "INVALID_QUANTITY"},
		{"zero input", inventoryOp(c, "SHRINKAGE", 0, 0), "INVALID_QUANTITY"},
		{"negative loss", inventoryOp(c, "SORT", 100, -1, inventory.Output{GradeID: ident(800), Grams: 101}), "INVALID_QUANTITY"},
		{"overflow", inventoryOp(c, "SORT", math.MaxInt64, 1, inventory.Output{GradeID: ident(800), Grams: math.MaxInt64}), "QUANTITY_OVERFLOW"},
		{"insufficient", inventoryOp(c, "SHRINKAGE", 1001, 1001), "INSUFFICIENT_STOCK"},
		{"gross before net", inventoryOp(c, "SORT", 1001, 0, inventory.Output{GradeID: ident(7), Grams: 1001}), "INSUFFICIENT_STOCK"},
		{"wrong dimension", inventoryOp(c, "SORT", 100, 0, inventory.Output{GradeID: ident(3), Grams: 100}), "NOT_FOUND"},
	} {
		t.Run(tc.name, func(t *testing.T) { inventorySend(t, f, c, tc.op, tc.code) })
	}
	valid := inventoryOp(c, "SORT", 100, 0, inventory.Output{GradeID: ident(800), Grams: 100})
	for _, key := range []string{"shrinkage_grams", "input_grams", "outputs"} {
		raw, _ := json.Marshal(valid)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		delete(body, key)
		s, r := f.request("POST", "/v1/inventory/operations", c.Token, body)
		expectFinance(t, s, r, "INVALID_REQUEST")
		body[key] = nil
		s, r = f.request("POST", "/v1/inventory/operations", c.Token, body)
		expectFinance(t, s, r, "INVALID_REQUEST")
	}
	ledgerCount(t, f, "inventory_operations", 0)
	ledgerCount(t, f, "inventory_operation_audit", 0)
	ledgerCount(t, f, "inventory_sources", 1)
	inventoryStock(t, f, ident(7), 1000)
}
func TestInventoryOperationsReplayAndResponseLoss(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	o := inventoryOp(c, "SHRINKAGE", 100, 100)
	mux := http.NewServeMux()
	inventoryapi.Service{Pool: f.pool}.Register(mux)
	drop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sink := httptest.NewRecorder()
		mux.ServeHTTP(sink, r)
		if sink.Code != 200 {
			t.Errorf("pre-drop response %d %s", sink.Code, sink.Body.String())
		}
		conn, _, e := w.(http.Hijacker).Hijack()
		if e != nil {
			t.Error(e)
			return
		}
		_ = conn.Close()
	}))
	defer drop.Close()
	body, _ := json.Marshal(o)
	req, _ := http.NewRequest("POST", drop.URL+"/v1/inventory/operations", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.Token)
	response, e := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if e == nil {
		response.Body.Close()
		t.Fatal("response not lost")
	}
	raw := stockGet(t, f, c.Token, "operations/"+o.OperationID, "")
	var original inventoryapi.Receipt
	_ = json.Unmarshal(raw, &original)
	if again := inventorySend(t, f, c, o, ""); !reflect.DeepEqual(original, again) {
		t.Fatal("replay changed receipt")
	}
	changed := o
	changed.Reason = "changed"
	inventorySend(t, f, c, changed, "OPERATION_REUSED")
	changed = o
	changed.OperationID = weighing.NewID()
	inventorySend(t, f, c, changed, "SOURCE_ALREADY_RECORDED")
	inventoryStock(t, f, ident(7), 900)
	ledgerCount(t, f, "inventory_operations", 1)
	ledgerCount(t, f, "inventory_operation_audit", 1)
}
func TestInventoryOperationsConcurrentConsumption(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	op := inventoryOp(c, "SHRINKAGE", 100, 100)
	type result struct {
		status int
		raw    []byte
	}
	results := make(chan result, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, r := f.request("POST", "/v1/inventory/operations", c.Token, op)
			results <- result{s, r}
		}()
	}
	wg.Wait()
	close(results)
	var receipt []byte
	for r := range results {
		expectFinance(t, r.status, r.raw, "")
		if receipt != nil && !bytes.Equal(receipt, r.raw) {
			t.Fatal("duplicate receipt differs")
		}
		receipt = r.raw
	}
	results = make(chan result, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o := inventoryOp(c, "SORT", 600, 100, inventory.Output{GradeID: ident(800), Grams: 500})
			s, r := f.request("POST", "/v1/inventory/operations", c.Token, o)
			results <- result{s, r}
		}()
	}
	wg.Wait()
	close(results)
	accepted, rejected := 0, 0
	for r := range results {
		if r.status == 200 {
			accepted++
		} else if r.status == 409 && bytes.Contains(r.raw, []byte("INSUFFICIENT_STOCK")) {
			rejected++
		} else {
			t.Fatal(r.status, string(r.raw))
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatal(accepted, rejected)
	}
	inventoryStock(t, f, ident(7), 300)
	inventoryStock(t, f, ident(800), 500)
	ledgerCount(t, f, "inventory_operations", 2)
}
func TestInventoryOperationsAuthorizationAndInactive(t *testing.T) {
	f := newAPI(t)
	reader := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	writer := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Shrinkage}, time.Minute)
	o := inventoryOp(writer, "SHRINKAGE", 1, 1)
	inventorySend(t, f, writer, o, "INVENTORY_INACTIVE")
	finance := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Minute)
	for _, token := range []string{reader.Token, f.token, f.fieldToken, finance.Token} {
		c := writer
		c.Token = token
		inventorySend(t, f, c, o, "FORBIDDEN")
	}
	ledgerCount(t, f, "inventory_cutovers", 0)
	inventoryActivate(t, f, 100)
	inventorySend(t, f, writer, inventoryOp(writer, "SORT", 1, 0, inventory.Output{GradeID: ident(7), Grams: 1}), "FORBIDDEN")
	accepted := inventorySend(t, f, writer, o, "")
	other := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Shrinkage}, time.Minute)
	stockGet(t, f, other.Token, "operations/"+o.OperationID, "FORBIDDEN")
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	_, e = inventoryapi.Provision(ctx, tx, inventoryapi.GrantRequest{BusinessID: ident(1), DeviceID: writer.DeviceID, Action: "revoke", Operator: "test", Approval: "test", Reason: "test revoke"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	inventorySend(t, f, writer, o, "FORBIDDEN")
	var recovered inventoryapi.Receipt
	_ = json.Unmarshal(stockGet(t, f, reader.Token, "operations/"+o.OperationID, ""), &recovered)
	if !reflect.DeepEqual(accepted, recovered) {
		t.Fatal("independent read recovery differs")
	}
	expiring := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Shrinkage}, 100*time.Millisecond)
	time.Sleep(150 * time.Millisecond)
	inventorySend(t, f, expiring, inventoryOp(expiring, "SHRINKAGE", 1, 1), "FORBIDDEN")
	admin := f.grant("ADMIN", "")
	adminWriter := inventoryWriter(t, f, ident(1), admin.UserID, "ADMIN", []string{inventoryapi.Shrinkage}, time.Minute)
	inventorySend(t, f, adminWriter, inventoryOp(adminWriter, "SHRINKAGE", 1, 1), "")
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE memberships SET role='FIELD_WORKER' WHERE business_id='%s' AND user_id='%s'; UPDATE memberships SET role='ADMIN' WHERE business_id='%s' AND user_id='%s'`, ident(1), admin.UserID, ident(1), admin.UserID))
	inventorySend(t, f, adminWriter, inventoryOp(adminWriter, "SHRINKAGE", 1, 1), "FORBIDDEN")
}
func TestInventoryOperationsTenantIsolation(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	o := inventoryOp(c, "SHRINKAGE", 1, 1)
	inventorySend(t, f, c, o, "")
	b := ident(900)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign');INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, b, b, f.owner.UserID))
	foreign := inventoryWriter(t, f, b, f.owner.UserID, "OWNER", []string{inventoryapi.Read, inventoryapi.Shrinkage}, time.Minute)
	p, e := inventory.DryRun(context.Background(), f.pool, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = inventory.Activate(context.Background(), f.pool, inventory.Approval{BusinessID: b, CutoverID: weighing.NewID(), OwnerID: f.owner.UserID, Operator: "test", Reference: "test", Reason: "test empty", Plan: p}); e != nil {
		t.Fatal(e)
	}
	inventorySend(t, f, foreign, o, "FORBIDDEN")
	stockGet(t, f, foreign.Token, "operations/"+o.OperationID, "NOT_FOUND")
	foreignOp := inventoryOp(foreign, "SHRINKAGE", 1, 1)
	inventorySend(t, f, foreign, foreignOp, "NOT_FOUND")
	inventoryStock(t, f, ident(7), 999)
	ledgerCount(t, f, "inventory_operations", 1)
}

// Bypass Go validation to prove PostgreSQL independently enforces the contract.
func rawInventoryInsert(f *apiFixture, c inventoryapi.Credential, o inventoryapi.Operation) error {
	outputs, _ := json.Marshal(o.Outputs)
	_, e := f.pool.Exec(context.Background(), `INSERT INTO inventory_operations(business_id,operation_id,source_id,device_id,actor_id,kind,commodity_id,source_grade_id,input_grams,shrinkage_grams,outputs,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, o.BusinessID, o.OperationID, o.SourceID, o.DeviceID, c.UserID, o.Kind, o.CommodityID, o.SourceGradeID, o.Input, o.Loss, outputs, o.Reason)
	return e
}
func TestInventoryOperationsDatabaseGuardsAndRollback(t *testing.T) {
	f, c := inventoryWriteFixture(t, 1000)
	blankReason := inventoryOp(c, "SHRINKAGE", 1, 1)
	blankReason.Reason = "\t\n "
	for _, o := range []inventoryapi.Operation{
		blankReason,
		inventoryOp(c, "SORT", 100, 10, inventory.Output{GradeID: ident(800), Grams: 89}),
		inventoryOp(c, "SORT", 100, 0, inventory.Output{GradeID: ident(800), Grams: 50}, inventory.Output{GradeID: ident(800), Grams: 50}),
		inventoryOp(c, "SORT", 100, 0, inventory.Output{GradeID: ident(3), Grams: 100}),
		inventoryOp(c, "SORT", 1001, 0, inventory.Output{GradeID: ident(7), Grams: 1001}),
		inventoryOp(c, "SHRINKAGE", 1, 0),
		inventoryOp(c, "SORT", math.MaxInt64, 1, inventory.Output{GradeID: ident(800), Grams: math.MaxInt64}),
	} {
		e := rawInventoryInsert(f, c, o)
		var pg *pgconn.PgError
		if !errors.As(e, &pg) || (pg.Code != "23514" && pg.Code != "23503" && pg.Code != "22003") {
			t.Fatalf("expected domain constraint, got %v", e)
		}
	}
	reader := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	e := rawInventoryInsert(f, reader, inventoryOp(reader, "SHRINKAGE", 1, 1))
	var pg *pgconn.PgError
	if !errors.As(e, &pg) || pg.Code != "42501" {
		t.Fatalf("expected database authorization denial, got %v", e)
	}
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES('%s','%s','SORT','%s','forged')`, ident(1), weighing.NewID(), c.UserID))
	// Failure after source/movements were generated must roll back the receipt too.
	execSQL(t, f.pool, `CREATE FUNCTION reject_test_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected audit failure' USING ERRCODE='23514'; END $$; CREATE TRIGGER reject_test_audit BEFORE INSERT ON inventory_operation_audit FOR EACH ROW EXECUTE FUNCTION reject_test_audit()`)
	o := inventoryOp(c, "SHRINKAGE", 10, 10)
	inventorySend(t, f, c, o, "INVALID_STATE")
	ledgerCount(t, f, "inventory_operations", 0)
	ledgerCount(t, f, "inventory_operation_audit", 0)
	ledgerCount(t, f, "inventory_sources", 1)
	inventoryStock(t, f, ident(7), 1000)
	execSQL(t, f.pool, `DROP TRIGGER reject_test_audit ON inventory_operation_audit;DROP FUNCTION reject_test_audit()`)
	inventorySend(t, f, c, o, "") // same IDs remain safe after a definite rollback.
}
func TestInventoryOperationsDestinationOverflow(t *testing.T) {
	f := newAPI(t)
	execSQL(t, f.pool, sqlIDs(`INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES('$B','00000000-0000-4000-8000-000000000800','GRADE','Output','$COM',1,now(),now())`))
	ctx := context.Background()
	p, e := inventory.DryRun(ctx, f.pool, ident(1), []inventory.OpeningInput{{CommodityID: ident(6), GradeID: ident(7), Grams: 1, Reason: "test"}, {CommodityID: ident(6), GradeID: ident(800), Grams: math.MaxInt64, Reason: "test"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = inventory.Activate(ctx, f.pool, inventory.Approval{BusinessID: ident(1), CutoverID: weighing.NewID(), OwnerID: f.owner.UserID, Operator: "test", Reference: "test", Reason: "test overflow", Plan: p}); e != nil {
		t.Fatal(e)
	}
	c := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Sort}, time.Minute)
	inventorySend(t, f, c, inventoryOp(c, "SORT", 1, 0, inventory.Output{GradeID: ident(800), Grams: 1}), "QUANTITY_OVERFLOW")
	ledgerCount(t, f, "inventory_operations", 0)
	ledgerCount(t, f, "inventory_sources", 1)
	inventoryStock(t, f, ident(7), 1)
	inventoryStock(t, f, ident(800), math.MaxInt64)
}
func TestInventoryOperationsMigrationPreservation(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 10)
	reader := stockGrant(t, f, ident(1), f.owner.UserID, "OWNER", time.Minute)
	migration(t, f.pool, "000011_inventory_operations.down.sql")
	migration(t, f.pool, "000011_inventory_operations.up.sql")
	inventoryStock(t, f, ident(7), 10)
	stockGet(t, f, reader.Token, "stocks", "")
	c := inventoryWriter(t, f, ident(1), f.owner.UserID, "OWNER", []string{inventoryapi.Shrinkage}, time.Minute)
	down, e := os.ReadFile("../../migrations/000011_inventory_operations.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	expectConstraint(t, f.pool, string(down))
	inventorySend(t, f, c, inventoryOp(c, "SHRINKAGE", 1, 1), "")
	expectConstraint(t, f.pool, string(down))
	inventoryStock(t, f, ident(7), 9)
}
