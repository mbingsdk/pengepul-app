//go:build integration

package salesapi

import (
	"testing"
	"time"

	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/weighing"
)

func TestOwnerOperationsSalesReviewAndReceivableIsolation(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	r := ownerops.Request{BusinessID: testID(1), TrustedActorID: testID(8), SalesToken: c.Token}
	read := func() ownerops.Overview {
		t.Helper()
		o, e := (ownerops.Store{Pool: f.pool}).Read(testContext, r)
		if e != nil {
			t.Fatal(e)
		}
		return o
	}
	cust, draft := f.prepare(c)
	o := read()
	if o.Sales.Status != ownerops.Available || o.CustomerReceivables.Status != ownerops.Inactive || o.CustomerReceivables.Data != nil || len(o.NeedsAttention) != 1 || o.NeedsAttention[0].Code != "SALE_UNFINALIZED" {
		t.Fatal(o)
	}
	firstReview := f.review(c)
	o = read()
	if (*o.Sales.Data)[0].State != "REVIEW" || (*o.Sales.Data)[0].ReviewStale {
		t.Fatal(o)
	}
	cust.OperationID = weighing.NewID()
	cust.Customer.Revision = ptr(int64(1))
	cust.Customer.Name = "changed customer"
	f.expect("POST", "customers/commands", c, cust, "")
	o = read()
	a := (*o.Sales.Data)[0]
	if !a.ReviewStale || a.State != "DRAFT" || a.SourceRevision != 1 || a.CurrentSourceRevision != 2 || o.NeedsAttention[0].Code != "SALE_REVIEW_STALE" {
		t.Fatal(o)
	}
	f.review(c)
	if (*read().Sales.Data)[0].ReviewStale {
		t.Fatal("fresh review stale")
	}
	draft.OperationID = weighing.NewID()
	draft.Draft.Revision = ptr(int64(1))
	draft.Draft.Segments[0].Grams = 2
	f.expect("POST", "drafts/commands", c, draft, "")
	if !(*read().Sales.Data)[0].ReviewStale {
		t.Fatal("changed draft not stale")
	}
	// Write-only, commercial-only and receivable-only are separate projections.
	for _, scope := range []string{Write, PaymentRecord, Read, ReceivableRead} {
		grant := f.grant(8, "OWNER", time.Hour, scope)
		r.SalesToken = grant.Token
		o = read()
		if scope != Read && (o.Sales.Status != ownerops.AccessRequired || o.Sales.Data != nil || len(o.NeedsAttention) != 0) {
			t.Fatal("commercial leak", scope, o)
		}
		if scope != ReceivableRead && (o.CustomerReceivables.Status != ownerops.AccessRequired || o.CustomerReceivables.Data != nil) {
			t.Fatal("receivable leak", scope, o)
		}
	}
	r.SalesToken = c.Token
	// Existing foreign records exist, but this actor's independent tenant grant
	// must not return them, even when entity identifiers are reused elsewhere.
	f.sql("INSERT INTO businesses(id,name) VALUES($1,'foreign')", testID(50))
	f.sql("INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')", testID(50), testID(8))
	r.BusinessID = testID(50)
	o = read()
	if o.Sales.Status != ownerops.AccessRequired || o.Sales.Data != nil {
		t.Fatal("foreign bearer leaked")
	}
	r.BusinessID = testID(1)
	f.expect("GET", "reviews/"+firstReview.Review.ID, c, nil, "") // immutable original remains retrievable.
}

func TestOwnerOperationsBalancesUseLedgerNotReceipt(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	r := ownerops.Request{BusinessID: testID(1), TrustedActorID: testID(8), SalesToken: c.Token}
	read := func() ownerops.Overview {
		t.Helper()
		o, e := (ownerops.Store{Pool: f.pool}).Read(testContext, r)
		if e != nil {
			t.Fatal(e)
		}
		return o
	}
	customer, _ := f.prepare(c)
	review := f.review(c)
	f.activate(10000, 700)
	fin := finalize(c, review)
	f.expect("POST", "finalizations", c, fin, "")
	o := read()
	if (*o.CustomerReceivables.Data)[0].Rupiah != 1705 || *(*o.Sales.Data)[0].FinalRupiah != 1005 || len(o.NeedsAttention) != 0 || !o.CustomerReceivables.ObservedAt.Equal(*o.Sales.ObservedAt) {
		t.Fatal(o)
	}
	f.expect("POST", "payments", c, payment(c, 705), "")
	if (*read().CustomerReceivables.Data)[0].Rupiah != 1000 {
		t.Fatal("receipt treated as balance")
	}
	p := payment(c, 1000)
	f.expect("POST", "payments", c, p, "")
	f.expect("POST", "payments", c, p, "")
	o = read()
	if o.CustomerReceivables.Status != ownerops.Available || (*o.CustomerReceivables.Data)[0].Rupiah != 0 || *(*o.Sales.Data)[0].FinalRupiah != 1005 {
		t.Fatal(o)
	}
	customer.OperationID = weighing.NewID()
	customer.Customer.Revision = ptr(int64(1))
	customer.Customer.Name = "renamed after final"
	f.expect("POST", "customers/commands", c, customer, "")
	if len(read().NeedsAttention) != 0 {
		t.Fatal("final sale retroactively stale")
	}
	f.count("SELECT count(*) FROM customer_payment_operations", 2)
	f.count("SELECT count(*) FROM customer_receivable_effects", 4)
	f.count("SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1", -1003, testID(3))
}
