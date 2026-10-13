//go:build integration

package purchase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/supplierledger"
	"lame.local/backend/internal/weighing"
)

var financeScopes = []string{"finance.read", "payment.record", "advance.record", "advance.apply"}

func financeGrant(t *testing.T, f *apiFixture, user, role string, scopes []string, ttl time.Duration) supplierfinance.Credential {
	t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := supplierfinance.Provision(ctx, tx, supplierfinance.GrantRequest{BusinessID: ident(1), UserID: user, Role: role, Action: "issue", Operator: "test-operator", Approval: "disposable-finance-approval", Reason: "test only", Capabilities: scopes, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return c
}
func financeOp(c supplierfinance.Credential, kind supplierledger.Kind, amount int64) supplierfinance.Operation {
	return supplierfinance.Operation{BusinessID: ident(1), DeviceID: c.DeviceID, OperationID: weighing.NewID(), SourceID: weighing.NewID(), SupplierID: ident(3), Kind: kind, Amount: amount, Reason: "Confirmed test record", OccurredAt: time.Now().UTC()}
}
func financeSend(t *testing.T, f *apiFixture, c supplierfinance.Credential, op supplierfinance.Operation, code string) supplierfinance.Receipt {
	t.Helper()
	status, raw := f.request("POST", "/v1/supplier-finance/operations", c.Token, op)
	expectFinance(t, status, raw, code)
	var out supplierfinance.Receipt
	if code == "" {
		if e := json.Unmarshal(raw, &out); e != nil {
			t.Fatal(e)
		}
	}
	return out
}
func expectFinance(t *testing.T, status int, raw []byte, code string) {
	t.Helper()
	if code == "" {
		if status != 200 {
			t.Fatalf("expected success got %d %s", status, raw)
		}
		return
	}
	var body struct{ Error struct{ Code string } }
	_ = json.Unmarshal(raw, &body)
	want := 422
	switch code {
	case "UNAUTHORIZED":
		want = 401
	case "FORBIDDEN":
		want = 403
	case "NOT_FOUND":
		want = 404
	case "FINANCE_INACTIVE", "OPERATION_REUSED", "SOURCE_ALREADY_RECORDED", "INSUFFICIENT_ADVANCE_OR_PAYABLE":
		want = 409
	}
	if body.Error.Code != code || status != want {
		t.Fatalf("expected %d %s got %d %s", want, code, status, raw)
	}
}
func activeFinance(t *testing.T) (*apiFixture, supplierfinance.Credential) {
	t.Helper()
	f := newAPI(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.Backfill, nil))
	return f, financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Hour/2)
}

func TestSupplierFinanceExplicitAuthorizationAndInactiveCutover(t *testing.T) {
	f := newAPI(t)
	c := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Hour/2)
	op := financeOp(c, supplierledger.Payment, 10)
	for _, token := range []string{f.fieldToken, f.token} {
		status, raw := f.request("POST", "/v1/supplier-finance/operations", token, op)
		expectFinance(t, status, raw, "FORBIDDEN")
	}
	financeSend(t, f, c, op, "FINANCE_INACTIVE")
	status, raw := f.request("GET", "/v1/supplier-finance/suppliers/"+ident(3)+"/position", c.Token, nil)
	expectFinance(t, status, raw, "FINANCE_INACTIVE")
	status, raw = f.request("GET", "/v1/supplier-finance/capabilities", c.Token, nil)
	expectFinance(t, status, raw, "")
	if !bytes.Contains(raw, []byte(`"cutover_state":"DISABLED"`)) {
		t.Fatal(string(raw))
	}
	ledgerCount(t, f, "supplier_financial_cutovers", 0)
	ledgerCount(t, f, "supplier_finance_operations", 0)
	ledgerCount(t, f, "supplier_financial_effects", 0)
	status, raw = f.request("POST", "/v1/supplier-finance/cutover", c.Token, map[string]any{})
	if status != 404 {
		t.Fatal(status, string(raw))
	}
	// An existing purchase or field credential cannot receive its first grant.
	for _, device := range []string{f.owner.DeviceID, ident(20)} {
		expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO supplier_finance_device_grants(business_id,device_id,user_id,issued_role,capabilities,expires_at,operator_reference,approval_reference)
  SELECT business_id,id,user_id,'OWNER',ARRAY['payment.record'],now()+interval '1 hour','test','test' FROM weighing_devices WHERE id='%s'`, device))
	}
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	_, e = supplierfinance.Provision(ctx, tx, supplierfinance.GrantRequest{BusinessID: ident(1), UserID: ident(21), Role: "OWNER", Action: "issue", Operator: "test", Approval: "test", Reason: "test", Capabilities: financeScopes, ExpiresAt: time.Now().Add(time.Minute), MaximumDuration: time.Hour})
	if e == nil {
		t.Fatal("FIELD_WORKER promoted by finance provisioning")
	}
}

func TestSupplierFinanceLifecycleReceiptsAdjustmentsAndHistory(t *testing.T) {
	f, c := activeFinance(t)
	_, base, segment := ledgerExample(t, f)
	original := canonicalVersion(t, f, base.VersionID)
	payment := financeOp(c, supplierledger.Payment, 2000000)
	paid := financeSend(t, f, c, payment, "")
	if paid.Position.Payable != 6659700 {
		t.Fatal(paid)
	}
	advance := financeOp(c, supplierledger.Advance, 1000000)
	financeSend(t, f, c, advance, "")
	apply := financeOp(c, supplierledger.AdvanceApplication, 600000)
	apply.AdvanceKind = supplierledger.Advance
	apply.AdvanceSourceID = advance.SourceID
	financeSend(t, f, c, apply, "")
	ledgerPosition(t, f, supplierledger.Position{Payable: 6059700, AvailableAdvance: 400000, Net: 5659700})
	_, adjusted := ledgerPriceAdjustment(t, f, base, segment, 9000)
	ledgerPosition(t, f, supplierledger.Position{Payable: 7142100, AvailableAdvance: 400000, Net: 6742100})
	full := financeOp(c, supplierledger.Payment, 7142100)
	financeSend(t, f, c, full, "")
	ledgerPosition(t, f, supplierledger.Position{Payable: 0, AvailableAdvance: 400000, Net: -400000})
	ledgerPriceAdjustment(t, f, adjusted, segment, 8000)
	ledgerPosition(t, f, supplierledger.Position{Payable: -1082400, AvailableAdvance: 400000, Net: -1482400})
	if canonicalVersion(t, f, base.VersionID) != original {
		t.Fatal("original purchase changed")
	}
	if replay := financeSend(t, f, c, payment, ""); !reflect.DeepEqual(replay, paid) {
		t.Fatal("receipt replay changed after adjustments")
	}
	status, raw := f.request("GET", "/v1/supplier-finance/operations/"+payment.OperationID, c.Token, nil)
	expectFinance(t, status, raw, "")
	var recovered supplierfinance.Receipt
	_ = json.Unmarshal(raw, &recovered)
	if !reflect.DeepEqual(recovered, paid) {
		t.Fatal("receipt lookup changed")
	}
	status, raw = f.request("GET", "/v1/supplier-finance/suppliers/"+ident(3)+"/position", c.Token, nil)
	expectFinance(t, status, raw, "")
	var balance struct{ Position supplierfinance.Position }
	_ = json.Unmarshal(raw, &balance)
	if balance.Position != (supplierfinance.Position{Payable: -1082400, AvailableAdvance: 400000, Net: -1482400}) {
		t.Fatal(balance)
	}
	changed := payment
	changed.Amount++
	financeSend(t, f, c, changed, "OPERATION_REUSED")
	changed = payment
	changed.OperationID = weighing.NewID()
	financeSend(t, f, c, changed, "SOURCE_ALREADY_RECORDED")
	changed = apply
	changed.OperationID = weighing.NewID()
	changed.SourceID = weighing.NewID()
	changed.Amount = 1
	financeSend(t, f, c, changed, "INSUFFICIENT_ADVANCE_OR_PAYABLE")
	// Keyset history contains every source once, including signed adjustments.
	after := ""
	seen := map[string]bool{}
	total := 0
	for {
		status, raw = f.request("GET", "/v1/supplier-finance/suppliers/"+ident(3)+"/history?limit=2&after="+after, c.Token, nil)
		expectFinance(t, status, raw, "")
		var page struct {
			Items []struct {
				SourceID string `json:"source_id"`
				Kind     string `json:"kind"`
			}
			Next string `json:"next_cursor"`
		}
		if e := json.Unmarshal(raw, &page); e != nil {
			t.Fatal(e)
		}
		for _, item := range page.Items {
			key := item.Kind + item.SourceID
			if seen[key] {
				t.Fatal("duplicate page item")
			}
			seen[key] = true
			total++
		}
		after = page.Next
		if after == "" {
			break
		}
		if total > 20 {
			t.Fatal("pagination loop")
		}
	}
	if total != 7 {
		t.Fatal("history count", total)
	}
	ledgerCount(t, f, "supplier_finance_operations", 4)
	for _, table := range []string{"supplier_finance_operations", "supplier_finance_security_events", "supplier_financial_effects", "supplier_ledger_entries"} {
		expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
		expectConstraint(t, f.pool, "DELETE FROM "+table)
		expectConstraint(t, f.pool, "TRUNCATE "+table+" CASCADE")
	}
	down, e := os.ReadFile("../../migrations/000008_supplier_finance_api.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	expectConstraint(t, f.pool, string(down))
}

func TestSupplierFinanceCapabilityRevocationExpiryAndRecovery(t *testing.T) {
	f, c := activeFinance(t)
	reader := financeGrant(t, f, f.owner.UserID, "OWNER", []string{supplierfinance.Read}, time.Minute)
	financeSend(t, f, reader, financeOp(reader, supplierledger.Payment, 1), "FORBIDDEN")
	writer := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"advance.record"}, time.Minute)
	expectConstraint(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET capabilities=ARRAY['payment.record'] WHERE device_id='%s'`, writer.DeviceID))
	expectConstraint(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET expires_at=expires_at+interval '1 hour' WHERE device_id='%s'`, writer.DeviceID))
	advance := financeOp(writer, supplierledger.Advance, 50)
	accepted := financeSend(t, f, writer, advance, "")
	status, raw := f.request("GET", "/v1/supplier-finance/suppliers/"+ident(3)+"/history", writer.Token, nil)
	expectFinance(t, status, raw, "FORBIDDEN")
	status, raw = f.request("GET", "/v1/supplier-finance/operations/"+advance.OperationID, writer.Token, nil)
	expectFinance(t, status, raw, "")
	financeSend(t, f, writer, financeOp(writer, supplierledger.Payment, 1), "FORBIDDEN")
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	_, e = supplierfinance.Provision(ctx, tx, supplierfinance.GrantRequest{BusinessID: ident(1), DeviceID: writer.DeviceID, Action: "revoke", Operator: "test", Approval: "test", Reason: "recovery test"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	financeSend(t, f, writer, advance, "FORBIDDEN")
	status, raw = f.request("GET", "/v1/supplier-finance/operations/"+advance.OperationID, reader.Token, nil)
	expectFinance(t, status, raw, "")
	var recovered supplierfinance.Receipt
	_ = json.Unmarshal(raw, &recovered)
	if !reflect.DeepEqual(accepted, recovered) {
		t.Fatal("independent reader recovery")
	}
	expectConstraint(t, f.pool, fmt.Sprintf(`UPDATE supplier_finance_device_grants SET revoked_at=NULL WHERE device_id='%s'`, writer.DeviceID))
	expiring := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, 250*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	financeSend(t, f, expiring, financeOp(expiring, supplierledger.Payment, 1), "FORBIDDEN")
	// Role restoration must not resurrect a previously revoked grant.
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE memberships SET role='FIELD_WORKER' WHERE user_id='%s'; UPDATE memberships SET role='OWNER' WHERE user_id='%s'`, f.owner.UserID, f.owner.UserID))
	financeSend(t, f, c, financeOp(c, supplierledger.Payment, 1), "FORBIDDEN")
	admin := f.grant("ADMIN", "")
	adminFinance := financeGrant(t, f, admin.UserID, "ADMIN", financeScopes, time.Minute)
	financeSend(t, f, adminFinance, financeOp(adminFinance, supplierledger.Payment, 1), "")
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE weighing_devices SET revoked=true WHERE id='%s'`, adminFinance.DeviceID))
	financeSend(t, f, adminFinance, financeOp(adminFinance, supplierledger.Payment, 1), "UNAUTHORIZED")
}

func TestSupplierFinanceConcurrentDuplicatesAndAdvanceConsumption(t *testing.T) {
	f, c := activeFinance(t)
	ledgerExample(t, f)
	advance := financeOp(c, supplierledger.Advance, 1000)
	const n = 12
	var wg sync.WaitGroup
	results := make(chan []byte, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, raw := f.request("POST", "/v1/supplier-finance/operations", c.Token, advance)
			expectFinance(t, status, raw, "")
			results <- raw
		}()
	}
	wg.Wait()
	close(results)
	var first supplierfinance.Receipt
	for raw := range results {
		var r supplierfinance.Receipt
		_ = json.Unmarshal(raw, &r)
		if first.Operation.OperationID == "" {
			first = r
		}
		if !reflect.DeepEqual(first, r) {
			t.Fatal("duplicate receipt differs")
		}
	}
	ledgerCount(t, f, "supplier_finance_operations", 1)
	statuses := make(chan int, 2)
	for range 2 {
		op := financeOp(c, supplierledger.AdvanceApplication, 700)
		op.AdvanceKind = supplierledger.Advance
		op.AdvanceSourceID = advance.SourceID
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, raw := f.request("POST", "/v1/supplier-finance/operations", c.Token, op)
			if status != 200 {
				expectFinance(t, status, raw, "INSUFFICIENT_ADVANCE_OR_PAYABLE")
			}
			statuses <- status
		}()
	}
	wg.Wait()
	close(statuses)
	successes := 0
	for s := range statuses {
		if s == 200 {
			successes++
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
	ledgerPosition(t, f, supplierledger.Position{Payable: 8659000, AvailableAdvance: 300, Net: 8658700})
	ledgerCount(t, f, "supplier_finance_operations", 2)
	// Same stable source with different transport IDs cannot post twice either.
	payment := financeOp(c, supplierledger.Payment, 10)
	statuses = make(chan int, 2)
	for range 2 {
		op := payment
		op.OperationID = weighing.NewID()
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, raw := f.request("POST", "/v1/supplier-finance/operations", c.Token, op)
			if status != 200 {
				expectFinance(t, status, raw, "SOURCE_ALREADY_RECORDED")
			}
			statuses <- status
		}()
	}
	wg.Wait()
	close(statuses)
	successes = 0
	for s := range statuses {
		if s == 200 {
			successes++
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
	ledgerCount(t, f, "supplier_finance_operations", 3)
}

func TestSupplierFinanceTenantIsolationAndOpeningAdvance(t *testing.T) {
	f := newAPI(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: 1000, Advance: 500, Reason: "approved test opening"}}))
	c := financeGrant(t, f, f.owner.UserID, "OWNER", financeScopes, time.Minute)
	op := financeOp(c, supplierledger.AdvanceApplication, 200)
	op.AdvanceKind = supplierledger.OpeningPosition
	op.AdvanceSourceID = ident(3)
	financeSend(t, f, c, op, "")
	ledgerPosition(t, f, supplierledger.Position{Payable: 800, AvailableAdvance: 300, Net: 500})
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign'); INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES('%s','%s','SUPPLIER','foreign supplier',1,now(),now())`, ident(800), ident(800), ident(801)))
	foreign := financeOp(c, supplierledger.Payment, 1)
	foreign.BusinessID = ident(800)
	financeSend(t, f, c, foreign, "FORBIDDEN")
	foreign.BusinessID = ident(1)
	foreign.SupplierID = ident(801)
	financeSend(t, f, c, foreign, "NOT_FOUND")
	for _, tail := range []string{"position", "history"} {
		status, raw := f.request("GET", "/v1/supplier-finance/suppliers/"+ident(801)+"/"+tail, c.Token, nil)
		expectFinance(t, status, raw, "NOT_FOUND")
	}
	// A second supplier in this tenant cannot spend the first supplier's opening.
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES('%s','%s','SUPPLIER','second supplier',1,now(),now())`, ident(1), ident(802)))
	other := op
	other.OperationID = weighing.NewID()
	other.SourceID = weighing.NewID()
	other.SupplierID = ident(802)
	financeSend(t, f, c, other, "NOT_FOUND")
	ledgerCount(t, f, "supplier_finance_operations", 1)
}

func TestSupplierFinanceCheckedOverflowAndStrictAmounts(t *testing.T) {
	f, c := activeFinance(t)
	financeSend(t, f, c, financeOp(c, supplierledger.Payment, math.MaxInt64), "")
	financeSend(t, f, c, financeOp(c, supplierledger.Payment, 1), "") // MinInt64 credit is representable.
	ledgerPosition(t, f, supplierledger.Position{Payable: math.MinInt64, Net: math.MinInt64})
	financeSend(t, f, c, financeOp(c, supplierledger.Payment, 1), "AMOUNT_OVERFLOW")
	financeSend(t, f, c, financeOp(c, supplierledger.Advance, 1), "AMOUNT_OVERFLOW") // net would underflow
	ledgerCount(t, f, "supplier_finance_operations", 2)
	ledgerCount(t, f, "supplier_financial_effects", 2)
	for _, amount := range []string{"0", "-1", "null", "1.5", "1e3", `"10"`, "9223372036854775808"} {
		op := financeOp(c, supplierledger.Payment, 123)
		encoded, _ := json.Marshal(op)
		raw := strings.Replace(string(encoded), `"amount_rupiah":123`, `"amount_rupiah":`+amount, 1)
		req, e := http.NewRequest("POST", f.server.URL+"/v1/supplier-finance/operations", strings.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		expectFinance(t, res.StatusCode, body, "INVALID_REQUEST")
	}
	ledgerCount(t, f, "supplier_finance_operations", 2)
}

func TestSupplierFinanceCommittedRequestWithDroppedResponse(t *testing.T) {
	f, c := activeFinance(t)
	mux := http.NewServeMux()
	supplierfinance.Service{Pool: f.pool}.Register(mux)
	committed := make(chan []byte, 1)
	dropped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, r)
		committed <- recorder.Body.Bytes()
		conn, _, e := w.(http.Hijacker).Hijack()
		if e == nil {
			conn.Close()
		}
	}))
	defer dropped.Close()
	op := financeOp(c, supplierledger.Payment, 500)
	encoded, _ := json.Marshal(op)
	req, _ := http.NewRequest("POST", dropped.URL+"/v1/supplier-finance/operations", bytes.NewReader(encoded))
	req.Header.Set("Authorization", "Bearer "+c.Token)
	response, e := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if e == nil {
		response.Body.Close()
		t.Fatal("response was not dropped")
	}
	raw := <-committed
	var original supplierfinance.Receipt
	if e = json.Unmarshal(raw, &original); e != nil || original.Operation.OperationID != op.OperationID {
		t.Fatal(string(raw), e)
	}
	if replay := financeSend(t, f, c, op, ""); !reflect.DeepEqual(original, replay) {
		t.Fatal("lost-response replay differs")
	}
	ledgerPosition(t, f, supplierledger.Position{Payable: -500, Net: -500})
	ledgerCount(t, f, "supplier_finance_operations", 1)
}

func TestSupplierFinanceReceiptFailureRollsBackPosting(t *testing.T) {
	f, c := activeFinance(t)
	execSQL(t, f.pool, `ALTER TABLE supplier_finance_operations ADD CONSTRAINT test_receipt_failure CHECK(amount_rupiah<>42)`)
	op := financeOp(c, supplierledger.Advance, 42)
	financeSend(t, f, c, op, "INVALID_STATE")
	for _, table := range []string{"supplier_finance_operations", "supplier_financial_effects", "supplier_ledger_entries"} {
		ledgerCount(t, f, table, 0)
	}
	execSQL(t, f.pool, `ALTER TABLE supplier_finance_operations DROP CONSTRAINT test_receipt_failure`)
	financeSend(t, f, c, op, "")
	ledgerPosition(t, f, supplierledger.Position{AvailableAdvance: 42, Net: -42})
}

func TestSupplierFinanceForeignReceiptAndGrantExpiryDuringLockWait(t *testing.T) {
	f, c := activeFinance(t)
	op := financeOp(c, supplierledger.Payment, 10)
	financeSend(t, f, c, op, "")
	ctx := context.Background()
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','isolated test business');INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER')`, ident(800), ident(800), f.owner.UserID))
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	foreign, e := supplierfinance.Provision(ctx, tx, supplierfinance.GrantRequest{BusinessID: ident(800), UserID: f.owner.UserID, Role: "OWNER", Action: "issue", Operator: "test", Approval: "test", Reason: "foreign test tenant", Capabilities: financeScopes, ExpiresAt: time.Now().Add(time.Minute), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	status, raw := f.request("GET", "/v1/supplier-finance/operations/"+op.OperationID, foreign.Token, nil)
	expectFinance(t, status, raw, "NOT_FOUND")
	foreignOp := op
	foreignOp.DeviceID = foreign.DeviceID
	financeSend(t, f, foreign, foreignOp, "FORBIDDEN")
	// Expiry is checked after acquiring the serialization lock using server time.
	expiring := financeGrant(t, f, f.owner.UserID, "OWNER", []string{"payment.record"}, time.Second)
	blocker, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer blocker.Rollback(ctx)
	if _, e = blocker.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, ident(1)); e != nil {
		t.Fatal(e)
	}
	outcome := make(chan struct {
		status int
		raw    []byte
	}, 1)
	go func() {
		s, b := f.request("POST", "/v1/supplier-finance/operations", expiring.Token, financeOp(expiring, supplierledger.Payment, 1))
		outcome <- struct {
			status int
			raw    []byte
		}{s, b}
	}()
	if _, e = blocker.Exec(ctx, `SELECT pg_sleep(1.1)`); e != nil {
		t.Fatal(e)
	}
	if e = blocker.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	result := <-outcome
	expectFinance(t, result.status, result.raw, "FORBIDDEN")
	ledgerCount(t, f, "supplier_finance_operations", 1)
}
