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

func billingGrant(t *testing.T, p *pgxpool.Pool, person, scope string, ttl time.Duration) Credential {
	t.Helper()
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(t.Context())
	g, e := BillingProvision(t.Context(), tx, BillingGrantRequest{Action: "issue", PrincipalID: person, Scope: scope, ExpiresAt: time.Now().Add(ttl), MaximumDuration: time.Hour, RegisteredBy: "custodian", Evidence: "disposable billing fixture"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	return g
}

func TestBillingDatabaseGuardsConcurrentIssueAndPinnedPrice(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	assignment, offer := billingAssignment(t, p, "100")
	person := approvalIdentity(t, p)
	issuer := billingGrant(t, p, person, InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, person, InvoicePaymentScope, time.Minute)
	reader := billingGrant(t, p, person, InvoiceReadScope, time.Minute)
	// A later draft cannot replace the assigned commercial snapshot.
	writer := planGrant(t, p, person, PlanWriteScope, time.Minute)
	next := offer.Draft
	price := "9999"
	next.PriceRupiah = &price
	if _, e := s.SavePlan(t.Context(), writer.Token, offer.PlanID, PlanSaveRequest{newID(), "1", "Later offer, not invoice source", next}); e != nil {
		t.Fatal(e)
	}
	type result struct {
		r BillingReceipt
		e error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for n := 0; n < 2; n++ {
		go func() {
			<-start
			r, e := s.IssueInvoice(context.Background(), issuer.Token, InvoiceIssueRequest{newID(), assignment.BusinessID, assignment.OperationID, "Concurrent issue"})
			results <- result{r, e}
		}()
	}
	close(start)
	var invoice BillingReceipt
	accepted := 0
	for n := 0; n < 2; n++ {
		r := <-results
		if r.e == nil {
			invoice = r.r
			accepted++
		} else if !errors.Is(r.e, ErrBillingState) {
			t.Fatal(r.e)
		}
	}
	if accepted != 1 || invoice.AmountRupiah != "100" {
		t.Fatal(accepted, invoice)
	}
	// Exercise database guards without the Go remainder check or business lock.
	consume := func(proof string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tx, e := p.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		a, e := billingAuthorize(ctx, tx, payer.Token, InvoicePaymentScope)
		if e != nil {
			return e
		}
		op := newID()
		if e = insertBilling(ctx, tx, a, op, "PAYMENT", assignment.BusinessID, invoice.InvoiceID, commercialHash(proof)); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO platform_saas_payments(operation_id,business_id,invoice_id,amount_rupiah,method,evidence_reference,payment_received_confirmed,reason) VALUES($1,$2,$3,75,'CASH',$4,true,'Direct DB guard fixture')`, op, assignment.BusinessID, invoice.InvoiceID, proof)
		if e != nil {
			return e
		}
		_, e = finishBilling(ctx, tx, a, op, nil)
		return e
	}
	gate := make(chan struct{})
	errs := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func() { <-gate; errs <- consume("cash:" + newID()) }()
	}
	close(gate)
	accepted = 0
	for n := 0; n < 2; n++ {
		if e := <-errs; e == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatal("DB allowed concurrent overspend or rejected both", accepted)
	}
	page, e := s.ReadBilling(t.Context(), reader.Token, BillingQuery{ID: invoice.InvoiceID, Limit: 25})
	if e != nil || page.Invoices[0].PaidRupiah != "75" || page.Invoices[0].OutstandingRupiah != "25" || page.Invoices[0].Version != "1" {
		t.Fatal(page, e)
	}
	tx, e := p.Begin(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = BillingProvision(t.Context(), tx, BillingGrantRequest{Action: "revoke", GrantID: reader.GrantID, RegisteredBy: "custodian", Evidence: "Read access revoked"}); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	page, e = s.ReadBilling(t.Context(), reader.Token, BillingQuery{Limit: 25})
	if !errors.Is(e, ErrAccess) || len(page.Invoices) != 0 {
		t.Fatal("revoked reader retained evidence", page, e)
	}
}
func billingAssignment(t *testing.T, p *pgxpool.Pool, price string) (CommercialReceipt, PlanReceipt) {
	t.Helper()
	planWriter := planGrant(t, p, approvalIdentity(t, p), PlanWriteScope, 50*time.Minute)
	command := planCommand()
	command.Draft.Code = "billing_" + strings.ReplaceAll(newID(), "-", "")
	command.Draft.PriceRupiah = &price
	command.Draft.Period = &PlanPeriod{"MONTHS", 1}
	yes := true
	command.Draft.Entitlements.Features = []PlanFeature{{"fixture", &yes}}
	command.Draft.Entitlements.Users = PlanLimit{"UNLIMITED", nil}
	command.Draft.Entitlements.Devices = PlanLimit{"UNLIMITED", nil}
	offer, e := (Store{p}).SavePlan(t.Context(), planWriter.Token, newID(), command)
	if e != nil {
		t.Fatal(e)
	}
	pub, _, _ := publishFixture(t, p, offer)
	assign := commercialGrant(t, p, approvalIdentity(t, p), SubscriptionAssignScope, 50*time.Minute)
	out, e := (Store{p}).AssignSubscription(t.Context(), assign.Token, historyTenant(t, p), SubscriptionAssignRequest{newID(), offer.PlanID, offer.Version, pub.OperationID, offer.SnapshotDigest, "Disposable initial subscription"})
	if e != nil {
		t.Fatal(e)
	}
	return out, offer
}
func billingPayment(business, amount, proof string) InvoicePaymentRequest {
	return InvoicePaymentRequest{newID(), business, amount, "BANK_TRANSFER", proof, true, "Manual actual payment, not bank verified"}
}
func TestBillingHTTPExactInvoicePartialFullReplayAndIsolation(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	assignment, offer := billingAssignment(t, p, "1005")
	person := approvalIdentity(t, p)
	reader := billingGrant(t, p, person, InvoiceReadScope, time.Minute)
	issuer := billingGrant(t, p, person, InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, person, InvoicePaymentScope, time.Minute)
	mux := http.NewServeMux()
	BillingService{s}.Register(mux)
	request := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		raw := ""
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
		if status != 200 && (strings.Contains(w.Body.String(), assignment.BusinessID) || strings.Contains(w.Body.String(), "private")) {
			t.Fatal("unsafe response")
		}
		return w.Body.Bytes()
	}
	root := "/v1/platform/invoices"
	issueBody := InvoiceIssueRequest{newID(), assignment.BusinessID, assignment.OperationID, "Explicit initial invoice"}
	for _, g := range []Credential{issue(t, p, time.Minute), planGrant(t, p, person, PlanReadScope, time.Minute), commercialGrant(t, p, person, SubscriptionAssignScope, time.Minute)} {
		request("POST", root, g.Token, issueBody, 401)
	}
	request("POST", root, reader.Token, issueBody, 403)
	request("GET", root, issuer.Token, nil, 403)
	request("GET", root, payer.Token, nil, 403)
	request("POST", root, issuer.Token, map[string]any{"operation_id": issueBody.OperationID, "business_id": assignment.BusinessID, "subscription_id": assignment.OperationID, "reason": "x", "amount_rupiah": "1"}, 400)
	foreign := issueBody
	foreign.BusinessID = historyTenant(t, p)
	request("POST", root, issuer.Token, foreign, 409)
	var candidates BillingPage
	_ = json.Unmarshal(request("GET", "/v1/platform/invoice-candidates", reader.Token, nil, 200), &candidates)
	if len(candidates.Candidates) != 1 || candidates.Candidates[0].AmountRupiah != "1005" {
		t.Fatal(candidates)
	}
	var receipt BillingReceipt
	raw := request("POST", root, issuer.Token, issueBody, 200)
	_ = json.Unmarshal(raw, &receipt)
	if string(raw) != string(request("POST", root, issuer.Token, issueBody, 200)) || receipt.AmountRupiah != "1005" || receipt.InvoiceID != issueBody.OperationID {
		t.Fatal(receipt)
	}
	changed := issueBody
	changed.Reason = "Changed intent"
	request("POST", root, issuer.Token, changed, 409)
	changed.OperationID = newID()
	request("POST", root, issuer.Token, changed, 409)
	path := root + "/" + receipt.InvoiceID
	pay := billingPayment(assignment.BusinessID, "705", "bank:fixture:partial")
	request("POST", path+"/payments", issuer.Token, pay, 403)
	noConsent := pay
	noConsent.PaymentReceivedConfirmed = false
	request("POST", path+"/payments", payer.Token, noConsent, 400)
	wrongTenant := pay
	wrongTenant.BusinessID = foreign.BusinessID
	request("POST", path+"/payments", payer.Token, wrongTenant, 404)
	var partial BillingReceipt
	raw = request("POST", path+"/payments", payer.Token, pay, 200)
	_ = json.Unmarshal(raw, &partial)
	if string(raw) != string(request("POST", path+"/payments", payer.Token, pay, 200)) {
		t.Fatal("payment replay changed")
	}
	var detail BillingPage
	_ = json.Unmarshal(request("GET", path, reader.Token, nil, 200), &detail)
	i := detail.Invoices[0]
	if i.Status != "PARTIAL" || i.PaidRupiah != "705" || i.OutstandingRupiah != "300" || i.SnapshotDigest != offer.SnapshotDigest || i.SubscriptionID != assignment.OperationID || len(detail.Payments) != 1 {
		t.Fatal(detail)
	}
	request("POST", path+"/payments", payer.Token, billingPayment(assignment.BusinessID, "301", "bank:over"), 409)
	duplicate := billingPayment(assignment.BusinessID, "1", "BANK:FIXTURE:PARTIAL")
	request("POST", path+"/payments", payer.Token, duplicate, 409)
	final := billingPayment(assignment.BusinessID, "300", "bank:fixture:full")
	request("POST", path+"/payments", payer.Token, final, 200)
	// Receipt is an immutable effect, never a current balance.
	if string(raw) != string(request("POST", path+"/payments", payer.Token, pay, 200)) {
		t.Fatal("receipt changed after later payment")
	}
	_ = json.Unmarshal(request("GET", path+"?limit=1", reader.Token, nil, 200), &detail)
	if detail.Invoices[0].Status != "PAID" || detail.Invoices[0].OutstandingRupiah != "0" || len(detail.Payments) != 1 || detail.NextCursor == "" {
		t.Fatal(detail)
	}
	page2 := request("GET", path+"?limit=1&cursor="+detail.NextCursor, reader.Token, nil, 200)
	var second BillingPage
	_ = json.Unmarshal(page2, &second)
	if len(second.Payments) != 1 || second.Payments[0].OperationID == detail.Payments[0].OperationID {
		t.Fatal(second)
	}
	request("GET", root+"?cursor="+detail.NextCursor, reader.Token, nil, 400)
	request("POST", path+"/payments", payer.Token, billingPayment(assignment.BusinessID, "1", "bank:after-full"), 409)
	renewed := billingGrant(t, p, person, InvoicePaymentScope, time.Minute)
	var recovery BillingReceiptPage
	_ = json.Unmarshal(request("GET", "/v1/platform/invoice-operations/"+partial.OperationID, renewed.Token, nil, 200), &recovery)
	if !reflect.DeepEqual(recovery.Receipt, partial) {
		t.Fatal(recovery)
	}
	other := billingGrant(t, p, approvalIdentity(t, p), InvoicePaymentScope, time.Minute)
	request("GET", "/v1/platform/invoice-operations/"+partial.OperationID, other.Token, nil, 404)
	request("GET", "/v1/platform/invoice-operations/"+partial.OperationID, issuer.Token, nil, 404)
	for _, table := range []string{"platform_saas_invoices", "platform_saas_payments", "platform_billing_operations", "platform_billing_audit"} {
		if _, e := p.Exec(t.Context(), "DELETE FROM "+table); e == nil {
			t.Fatal("mutable", table)
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_saas_invoices`, 1)
	approvalCount(t, p, `SELECT count(*) FROM platform_saas_payments`, 2)
	approvalCount(t, p, `SELECT count(*) FROM platform_billing_operations`, 3)
	approvalCount(t, p, `SELECT count(*) FROM platform_billing_audit WHERE action='operation.accept'`, 3)
	approvalCount(t, p, `SELECT (SELECT count(*) FROM platform_trial_events)+(SELECT count(*) FROM purchases)+(SELECT count(*) FROM inventory_movements)+(SELECT count(*) FROM supplier_financial_cutovers)+(SELECT count(*) FROM customer_receivable_cutovers)`, 0)
}
func TestBillingConcurrentPaymentsProofReuseAndMaxInteger(t *testing.T) {
	p := directoryDB(t)
	s := Store{p}
	a, _ := billingAssignment(t, p, "9223372036854775807")
	person := approvalIdentity(t, p)
	issuer := billingGrant(t, p, person, InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, person, InvoicePaymentScope, time.Minute)
	reader := billingGrant(t, p, person, InvoiceReadScope, time.Minute)
	issueRequest := InvoiceIssueRequest{newID(), a.BusinessID, a.OperationID, "Concurrent fixture"}
	i, e := s.IssueInvoice(t.Context(), issuer.Token, issueRequest)
	if e != nil {
		t.Fatal(e)
	}
	first := billingPayment(a.BusinessID, "9223372036854775806", "bank:max:initial")
	if _, e = s.RecordInvoicePayment(t.Context(), payer.Token, i.InvoiceID, first); e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for n := 0; n < 2; n++ {
		go func() {
			<-start
			_, e := s.RecordInvoicePayment(context.Background(), payer.Token, i.InvoiceID, billingPayment(a.BusinessID, "1", "bank:max:"+newID()))
			results <- e
		}()
	}
	close(start)
	success := 0
	for n := 0; n < 2; n++ {
		if e = <-results; e == nil {
			success++
		} else if !errors.Is(e, ErrBillingState) {
			t.Fatal(e)
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	page, e := s.ReadBilling(t.Context(), reader.Token, BillingQuery{ID: i.InvoiceID, Limit: 25})
	if e != nil || page.Invoices[0].PaidRupiah != "9223372036854775807" || page.Invoices[0].OutstandingRupiah != "0" {
		t.Fatal(page, e)
	}
	b, _ := billingAssignment(t, p, "1")
	j, e := s.IssueInvoice(t.Context(), issuer.Token, InvoiceIssueRequest{newID(), b.BusinessID, b.OperationID, "Second tenant"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RecordInvoicePayment(t.Context(), payer.Token, j.InvoiceID, billingPayment(b.BusinessID, "1", "BANK:MAX:INITIAL")); e == nil {
		t.Fatal("proof reused across tenants")
	}
	// Concurrent duplicate delivery with one stable ID accepts one immutable effect.
	same := billingPayment(b.BusinessID, "1", "bank:duplicate:once")
	receipts := make(chan BillingReceipt, 4)
	errs := make(chan error, 4)
	gate := make(chan struct{})
	for n := 0; n < 4; n++ {
		go func() {
			<-gate
			r, e := s.RecordInvoicePayment(context.Background(), payer.Token, j.InvoiceID, same)
			receipts <- r
			errs <- e
		}()
	}
	close(gate)
	var original BillingReceipt
	for n := 0; n < 4; n++ {
		r := <-receipts
		if e := <-errs; e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			original = r
		} else if !reflect.DeepEqual(original, r) {
			t.Fatal("duplicate receipts differ")
		}
	}
	approvalCount(t, p, `SELECT count(*) FROM platform_saas_payments`, 3)
}
func TestBillingMigrationZeroPriceRevocationAndAtomicRollback(t *testing.T) {
	p := directoryDB(t, "000021")
	run := func(direction string) error {
		b, e := os.ReadFile("../../migrations/000022_saas_invoice_payment." + direction + ".sql")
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
	s := Store{p}
	a, _ := billingAssignment(t, p, "0")
	person := approvalIdentity(t, p)
	issuer := billingGrant(t, p, person, InvoiceIssueScope, time.Minute)
	payer := billingGrant(t, p, person, InvoicePaymentScope, time.Minute)
	reader := billingGrant(t, p, person, InvoiceReadScope, time.Minute)
	r := InvoiceIssueRequest{newID(), a.BusinessID, a.OperationID, "Zero price, no fictitious payment"}
	i, e := s.IssueInvoice(t.Context(), issuer.Token, r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RecordInvoicePayment(t.Context(), payer.Token, i.InvoiceID, billingPayment(a.BusinessID, "1", "bank:zero")); !errors.Is(e, ErrBillingState) {
		t.Fatal(e)
	}
	page, e := s.ReadBilling(t.Context(), reader.Token, BillingQuery{ID: i.InvoiceID, Limit: 25})
	if e != nil || page.Invoices[0].Status != "PAID" || page.Invoices[0].PaidRupiah != "0" || len(page.Payments) != 0 {
		t.Fatal(page, e)
	}
	tx, _ := p.Begin(t.Context())
	_, e = BillingProvision(t.Context(), tx, BillingGrantRequest{Action: "revoke", GrantID: issuer.GrantID, RegisteredBy: "custodian", Evidence: "test revoke"})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(t.Context()); e != nil {
		t.Fatal(e)
	}
	if _, e = s.IssueInvoice(t.Context(), issuer.Token, r); !errors.Is(e, ErrAccess) {
		t.Fatal("revoked replay", e)
	}
	if e = run("down"); e == nil {
		t.Fatal("discarded billing history")
	}
	for _, mode := range []string{"issue", "payment", "expiry"} {
		t.Run(mode, func(t *testing.T) {
			db := directoryDB(t)
			store := Store{db}
			a, _ := billingAssignment(t, db, "100")
			person := approvalIdentity(t, db)
			issueGrant := billingGrant(t, db, person, InvoiceIssueScope, time.Minute)
			payGrant := billingGrant(t, db, person, InvoicePaymentScope, time.Minute)
			issueRequest := InvoiceIssueRequest{newID(), a.BusinessID, a.OperationID, "Atomic fixture"}
			var invoice BillingReceipt
			var e error
			if mode != "issue" {
				invoice, e = store.IssueInvoice(t.Context(), issueGrant.Token, issueRequest)
				if e != nil {
					t.Fatal(e)
				}
			}
			sql := `CREATE FUNCTION billing_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN RAISE EXCEPTION 'private audit failure'; END IF;RETURN NEW;END $$; CREATE TRIGGER billing_fail BEFORE INSERT ON platform_billing_audit FOR EACH ROW EXECUTE FUNCTION billing_fail()`
			if mode == "expiry" {
				payGrant = billingGrant(t, db, person, InvoicePaymentScope, 250*time.Millisecond)
				sql = `CREATE FUNCTION billing_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='operation.accept' THEN PERFORM pg_sleep(0.4); END IF;RETURN NEW;END $$; CREATE TRIGGER billing_fail BEFORE INSERT ON platform_billing_audit FOR EACH ROW EXECUTE FUNCTION billing_fail()`
			}
			if _, e = db.Exec(t.Context(), sql); e != nil {
				t.Fatal(e)
			}
			if mode == "issue" {
				_, e = store.IssueInvoice(t.Context(), issueGrant.Token, issueRequest)
				approvalCount(t, db, `SELECT count(*) FROM platform_saas_invoices`, 0)
			} else {
				_, e = store.RecordInvoicePayment(t.Context(), payGrant.Token, invoice.InvoiceID, billingPayment(a.BusinessID, "1", "bank:atomic"))
				approvalCount(t, db, `SELECT count(*) FROM platform_saas_payments`, 0)
			}
			if e == nil {
				t.Fatal("partial acceptance")
			}
		})
	}
}
