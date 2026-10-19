//go:build integration

package salesapi

import (
	"encoding/json"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/ownerops"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOwnerDailySalesPaymentsReconciliation(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	f.prepare(c)
	r := f.review(c)
	f.activate(10000, 700)
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	stock, e := inventoryapi.Provision(testContext, tx, inventoryapi.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", Operator: "test", Approval: "test", Reason: "disposable", Capabilities: []string{"inventory.read"}, ExpiresAt: time.Now().Add(time.Hour / 2), MaximumDuration: time.Hour})
	if e != nil {
		tx.Rollback(testContext)
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	final := finalize(c, r)
	f.expect("POST", "finalizations", c, final, "")
	f.expect("POST", "finalizations", c, final, "")
	pay := payment(c, 705)
	pay.Payment.OccurredAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	f.expect("POST", "payments", c, pay, "")
	pay = payment(c, 1000)
	f.expect("POST", "payments", c, pay, "")
	f.expect("POST", "payments", c, pay, "")
	loc, _ := time.LoadLocation("Asia/Makassar")
	date := time.Now().In(loc).Format("2006-01-02")
	mux := http.NewServeMux()
	ownerops.Service{Store: ownerops.Store{Pool: f.pool}}.Register(mux)
	req := httptest.NewRequest("GET", "/v1/owner/daily-report?date="+date, nil)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("X-Lame-Inventory-Authorization", "Bearer "+stock.Token)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var o ownerops.DailyReport
	if e = json.Unmarshal(w.Body.Bytes(), &o); e != nil {
		t.Fatal(e)
	}
	sale := o.Sections["sales"].Data
	paid := o.Sections["customer_receivables"].Data
	if len(sale.Events) != 1 || sale.Totals[0].Count != 1 || *sale.Totals[0].Rupiah != 1005 || len(paid.Events) != 2 || *paid.Totals[0].Rupiah != 1705 || paid.Totals[0].Count != 2 {
		t.Fatal(o)
	}
	var grams int64
	var count int
	for _, e := range o.Sections["inventory"].Data.Events {
		if e.EventKind == "SALE_OUT" {
			grams += *e.Grams
			count++
			if e.OperationID != final.OperationID || e.ActorID != testID(8) {
				t.Fatal(e)
			}
		}
	}
	if grams != -1003 || count != 2 {
		t.Fatal(grams, count)
	}
	if len(o.NeedsAttention) != 0 || o.Sections["supplier_finance"].Data != nil {
		t.Fatal(o)
	}
	reader := f.grant(8, "OWNER", time.Hour, ReceivableRead)
	req.Header.Set("Authorization", "Bearer "+reader.Token)
	req.Header.Del("X-Lame-Inventory-Authorization")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &o)
	if w.Code != 200 || o.Sections["sales"].Data != nil || o.Sections["inventory"].Data != nil || len(o.NeedsAttention) != 0 || *o.Sections["customer_receivables"].Data.Totals[0].Rupiah != 1705 {
		t.Fatal(w.Body.String())
	}
}
