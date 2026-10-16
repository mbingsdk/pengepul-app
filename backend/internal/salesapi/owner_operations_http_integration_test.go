//go:build integration

package salesapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/weighing"
)

func TestOwnerOverviewHTTPSalesAttentionAndReceivableScopes(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	mux := http.NewServeMux()
	ownerops.Service{Store: ownerops.Store{Pool: f.pool}}.Register(mux)
	read := func(token, query string) ownerops.Overview {
		t.Helper()
		r := httptest.NewRequest("GET", "/v1/owner/overview"+query, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
		var out ownerops.Overview
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	cust, draft := f.prepare(c)
	review := f.review(c)
	cust.OperationID = weighing.NewID()
	cust.Customer.Revision = ptr(int64(1))
	cust.Customer.Name = "changed"
	f.expect("POST", "customers/commands", c, cust, "")
	draft.OperationID = weighing.NewID()
	draft.Draft.ID = testID(40)
	f.expect("POST", "drafts/commands", c, draft, "")
	o := read(c.Token, "")
	if o.CustomerReceivables.Status != ownerops.Inactive || o.CustomerReceivables.Data != nil || len(o.NeedsAttention) != 2 || o.NeedsAttention[0].Code != "SALE_REVIEW_STALE" || o.NeedsAttention[0].VersionID != review.Review.ID || o.NeedsAttention[1].Code != "SALE_UNFINALIZED" {
		t.Fatal(o)
	}
	o = read(c.Token, "?source=SALE&code=SALE_UNFINALIZED")
	if len(o.NeedsAttention) != 1 || o.NeedsAttention[0].ID != testID(40) || len(*o.Sales.Data) != 2 {
		t.Fatal(o)
	}
	commercial := f.grant(8, "OWNER", time.Hour, Read)
	receivable := f.grant(8, "OWNER", time.Hour, ReceivableRead)
	writer := f.grant(8, "OWNER", time.Hour, Write, PaymentRecord)
	o = read(commercial.Token, "")
	if o.CustomerReceivables.Status != ownerops.AccessRequired || o.CustomerReceivables.ObservedAt != nil || o.CustomerReceivables.Data != nil || len(o.NeedsAttention) != 2 {
		t.Fatal("scope leak", o)
	}
	o = read(writer.Token, "")
	if o.Sales.Status != ownerops.AccessRequired || o.CustomerReceivables.Status != ownerops.AccessRequired || len(o.NeedsAttention) != 0 {
		t.Fatal("writer read", o)
	}
	f.activate(-1, 700)
	o = read(receivable.Token, "")
	if o.Sales.Status != ownerops.AccessRequired || o.Sales.Data != nil || len(o.NeedsAttention) != 0 || (*o.CustomerReceivables.Data)[0].Rupiah != 700 {
		t.Fatal(o)
	}
	f.expect("POST", "payments", c, payment(c, 700), "")
	o = read(receivable.Token, "")
	if o.CustomerReceivables.Status != ownerops.Available || o.CustomerReceivables.Data == nil || (*o.CustomerReceivables.Data)[0].Rupiah != 0 || o.Inventory.Status != ownerops.AccessRequired {
		t.Fatal("zero differs from unavailable", o)
	}
	// The source revisions and current balance are from one observed snapshot.
	o = read(c.Token, "")
	if !o.Sales.ObservedAt.Equal(*o.CustomerReceivables.ObservedAt) || !o.ObservedAt.Equal(*o.Sales.ObservedAt) || o.Snapshot == "" {
		t.Fatal(o)
	}
}
