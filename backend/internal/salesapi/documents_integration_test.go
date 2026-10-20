//go:build integration

package salesapi

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/documents"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/supplierledger"
	"lame.local/backend/internal/weighing"
)

// Reuse the existing disposable Sales API fixture/migrations and real source
// services. No new database harness or production activation path.
func documentRead(t *testing.T, f *fixture, r documents.Request, want error) documents.Document {
	t.Helper()
	d, e := (documents.Store{Pool: f.pool}).Read(testContext, r)
	if !errors.Is(e, want) {
		t.Fatalf("document %s: want %v got %v", r.Kind, want, e)
	}
	if e != nil && (d.Canonical() != "" || d.Digest() != "") {
		t.Fatal("partial document escaped")
	}
	// M2 extends the same source scenarios over real HTTP; keep every M1
	// canonical, authorization, history and all-table no-write assertion.
	documentHTTPRead(t, f, r, d, want)
	return d
}
func documentFingerprint(t *testing.T, f *fixture) string {
	t.Helper()
	rows, e := f.pool.Query(testContext, `SELECT tablename FROM pg_tables WHERE schemaname=current_schema() ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	var names []string
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			t.Fatal(e)
		}
		names = append(names, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		t.Fatal(e)
	}
	var out strings.Builder
	for _, n := range names {
		var v string
		if e = f.pool.QueryRow(testContext, `SELECT md5(coalesce(string_agg(to_jsonb(t)::text,',' ORDER BY to_jsonb(t)::text),'')) FROM `+pgx.Identifier{n}.Sanitize()+` t`).Scan(&v); e != nil {
			t.Fatal(e)
		}
		out.WriteString(n + v)
	}
	return out.String()
}

func TestDocumentsSalePaymentHistoryAndAuthorization(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", time.Hour, Read, CustomerWrite, Write, ReceivableRead, PaymentRecord)
	cust, draft := f.prepare(c)
	r := documents.Request{BusinessID: testID(1), TrustedActorID: testID(8), Kind: documents.SaleFinal, SourceID: testID(3), Token: c.Token}
	documentRead(t, f, r, documents.ErrNotFound) // draft
	review := f.review(c)
	documentRead(t, f, r, documents.ErrNotFound) // reviewed is not finalized
	f.activate(10000, 700)
	final := finalize(c, review)
	f.expect("POST", "finalizations", c, final, "")
	before := documentFingerprint(t, f)
	sale := documentRead(t, f, r, nil)
	out := sale.Content()
	if out.Source.ID != testID(3) || out.Source.VersionID != review.Review.ID || out.Source.OperationID != final.OperationID || out.ActorID != testID(8) || out.Party.Revision != 1 || *out.Party.Name != "Customer" || out.Commercial.GrandTotalRupiah != 1005 || out.Commercial.TotalGrams != 1003 || len(out.Commercial.Items) != 3 {
		t.Fatal(out)
	}
	if out.Commercial.Items[0].SubtotalRupiah != 1 || out.Commercial.Items[1].SubtotalRupiah != 2 || out.Commercial.Items[2].SubtotalRupiah != 1002 || out.Commercial.Items[0].CommodityName != nil {
		t.Fatal("source rounding/labels", out)
	}
	if before != documentFingerprint(t, f) {
		t.Fatal("projection wrote source data")
	}
	// Catalog edits and a new immutable customer revision cannot rewrite history.
	cust.OperationID = weighing.NewID()
	cust.Customer.Revision = ptr(int64(1))
	cust.Customer.Name = "New name"
	cust.Customer.Address = "New address"
	f.expect("POST", "customers/commands", c, cust, "")
	f.sql(`UPDATE weighing_catalog SET name='New label',revision=revision+1,updated_at=now() WHERE business_id=$1`, testID(1))
	pay := payment(c, 705)
	pay.Payment.OccurredAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	f.expect("POST", "payments", c, pay, "")
	f.expect("POST", "payments", c, pay, "")
	pr := r
	pr.Kind = documents.CustomerPayment
	pr.SourceID = pay.Payment.SourceID
	before = documentFingerprint(t, f)
	paymentDoc := documentRead(t, f, pr, nil)
	p := paymentDoc.Content()
	if *p.PaymentRupiah != 705 || p.Source.OperationID != pay.OperationID || p.Source.ID != pay.Payment.SourceID || p.Party.ID != testID(2) || p.Party.Name != nil || p.OccurredAt != "2000-01-01T00:00:00Z" || p.AcceptedAt == p.OccurredAt || p.Commercial != nil {
		t.Fatal(p)
	}
	if documentRead(t, f, r, nil).Canonical() != sale.Canonical() || documentRead(t, f, pr, nil).Digest() != paymentDoc.Digest() || before != documentFingerprint(t, f) {
		t.Fatal("unstable or mutating projection")
	}
	f.expect("POST", "payments", c, payment(c, 1000), "")
	f.balance(c, 0)
	if documentRead(t, f, r, nil).Digest() != sale.Digest() || documentRead(t, f, pr, nil).Canonical() != paymentDoc.Canonical() {
		t.Fatal("later settlement rewrote document")
	}
	f.count(`SELECT count(*) FROM customer_payment_operations`, 2)
	f.count(`SELECT sum(quantity_grams)::bigint FROM inventory_movements WHERE source_id=$1`, -1003, testID(3))
	// Independent read scopes: write-only receipt rights are NOT document rights.
	for _, tc := range []struct {
		scope  string
		kind   documents.Kind
		source string
		want   error
	}{
		{Read, documents.CustomerPayment, pay.Payment.SourceID, documents.ErrForbidden},
		{ReceivableRead, documents.SaleFinal, testID(3), documents.ErrForbidden},
		{Write, documents.SaleFinal, testID(3), documents.ErrForbidden},
		{PaymentRecord, documents.CustomerPayment, pay.Payment.SourceID, documents.ErrForbidden},
		{Read, documents.SaleFinal, testID(3), nil},
		{ReceivableRead, documents.CustomerPayment, pay.Payment.SourceID, nil},
	} {
		g := f.grant(8, "OWNER", time.Hour, tc.scope)
		q := r
		q.Kind = tc.kind
		q.SourceID = tc.source
		q.Token = g.Token
		documentRead(t, f, q, tc.want)
	}
	admin := f.grant(9, "ADMIN", time.Hour, Read)
	q := r
	q.TrustedActorID = testID(9)
	q.Token = admin.Token
	if documentRead(t, f, q, nil).Digest() != sale.Digest() {
		t.Fatal("reader affected canonical")
	}
	q.TrustedActorID = testID(8)
	documentRead(t, f, q, documents.ErrForbidden)
	q = r
	q.TrustedActorID = testID(10)
	documentRead(t, f, q, documents.ErrForbidden)
	q = r
	q.SourceID = draft.OperationID
	documentRead(t, f, q, documents.ErrNotFound)
	q = r
	q.SourceID = "malformed"
	documentRead(t, f, q, documents.ErrInvalid)
	q = r
	q.Token = "unknown"
	documentRead(t, f, q, documents.ErrForbidden)
	// An authorized second business still cannot read the first business's ID.
	f.sql(`INSERT INTO businesses(id,name) VALUES($1,'Other fixture')`, testID(400))
	f.sql(`INSERT INTO memberships(business_id,user_id,role) VALUES($1,$2,'OWNER')`, testID(400), testID(8))
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	other, e := Provision(testContext, tx, GrantRequest{BusinessID: testID(400), UserID: testID(8), Role: "OWNER", Action: "issue", Capabilities: []string{Read}, ExpiresAt: time.Now().Add(time.Hour / 2), MaximumDuration: time.Hour, Operator: "test", Approval: "test", Reason: "fixture"})
	if e != nil {
		tx.Rollback(testContext)
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	q = r
	q.BusinessID = testID(400)
	documentRead(t, f, q, documents.ErrForbidden)
	q.Token = other.Token
	documentRead(t, f, q, documents.ErrNotFound)
	f.sql(`UPDATE sales_device_grants SET revoked_at=clock_timestamp() WHERE business_id=$1 AND device_id=$2`, testID(1), c.DeviceID)
	documentRead(t, f, r, documents.ErrForbidden)
}

func TestDocumentsPurchaseVersionsAndSupplierPayment(t *testing.T) {
	f := newFixture(t)
	tx, e := f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	c, e := purchase.Provision(testContext, tx, purchase.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", ExpiresAt: time.Now().Add(time.Hour / 2), MaximumDuration: time.Hour, Operator: "test", Approval: "test", Reason: "fixture"})
	if e != nil {
		tx.Rollback(testContext)
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	f.sql(`INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES($1,$2,'SUPPLIER','Supplier historical',1,now(),now())`, testID(1), testID(301))
	f.sql(`INSERT INTO weighing_sessions(business_id,id,supplier_id,user_id,device_id,state,revision,started_at) VALUES($1,$2,$3,$4,$5,'IN_PROGRESS',1,now())`, testID(1), testID(302), testID(301), testID(8), c.DeviceID)
	entries := []purchase.Entry{}
	for i, grams := range []int64{1, 1000} {
		f.sql(`INSERT INTO weighing_entries(business_id,id,session_id,sequence_number,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,user_id,device_id,captured_at,revision) VALUES($1,$2,$3,$4,$5,$6,$7,0,$7,$8,$9,now(),$10)`, testID(1), testID(303+i), testID(302), i+1, testID(4), testID(5), grams, testID(8), c.DeviceID, i+2)
		entries = append(entries, purchase.Entry{ID: testID(303 + i), Sequence: int64(i + 1), CommodityID: testID(4), GradeID: testID(5), Gross: grams, Net: grams, Status: "ACTIVE"})
	}
	f.sql(`UPDATE weighing_sessions SET state='FINALIZED',revision=4,finalized_at=now() WHERE business_id=$1 AND id=$2`, testID(1), testID(302))
	source, e := purchase.NewSource(purchase.SourceInput{BusinessID: testID(1), SessionID: testID(302), SupplierID: testID(301), Revision: 4, Finalized: true, ExpectedEntries: 2, Entries: entries})
	if e != nil {
		t.Fatal(e)
	}
	revision := int64(0)
	send := func(kind string, p purchase.Payload) purchase.Receipt {
		t.Helper()
		p.SourceID = testID(306)
		p.SourceRevision = 4
		op := purchase.Operation{BusinessID: testID(1), DeviceID: c.DeviceID, PurchaseID: testID(305), OperationID: weighing.NewID(), BaseRevision: revision, Kind: kind, OccurredAt: time.Now().UTC(), Payload: p}
		r, e := (purchase.Service{Pool: f.pool}).Apply(testContext, c.Token, op)
		if e != nil {
			t.Fatal(kind, e)
		}
		revision = r.Revision
		return r
	}
	send("purchase.create", purchase.Payload{SessionID: testID(302), SourceHash: source.Hash(), HashVersion: "weighing-source-v1"})
	r := documents.Request{BusinessID: testID(1), TrustedActorID: testID(8), Kind: documents.PurchaseFinal, SourceID: testID(305), VersionID: testID(310), Token: c.Token}
	documentRead(t, f, r, documents.ErrNotFound)
	for i, price := range []string{"500", "0"} {
		send("purchase.segment.create", purchase.Payload{SegmentID: testID(307 + i), CommodityID: testID(4), GradeID: testID(5)})
		send("purchase.entries.assign", purchase.Payload{SegmentID: testID(307 + i), EntryIDs: []string{testID(303 + i)}})
		send("purchase.price.set", purchase.Payload{SegmentID: testID(307 + i), PriceID: testID(320 + i), Status: "FINAL", UnitPrice: json.RawMessage(price), ZeroConfirmed: i == 1, Reason: "Sample confirmed"})
	}
	review := send("purchase.review", purchase.Payload{})
	documentRead(t, f, r, documents.ErrNotFound)
	final := send("purchase.finalize", purchase.Payload{VersionID: r.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: purchase.RoundingPolicy})
	before := documentFingerprint(t, f)
	original := documentRead(t, f, r, nil)
	o := original.Content()
	if o.Commercial.GrandTotalRupiah != 1 || o.Commercial.TotalGrams != 1001 || *o.Party.Name != "Supplier historical" || o.Source.OperationID != final.OperationID || o.Source.WeighingVersionID != testID(306) || o.Source.SessionID != testID(302) || o.Source.SourceHash != source.Hash() || !o.Commercial.Items[1].ZeroConfirmed || o.Commercial.Items[1].PriceReason != "Sample confirmed" {
		t.Fatal(o)
	}
	if before != documentFingerprint(t, f) {
		t.Fatal("projection effects")
	}
	f.count(`SELECT count(*) FROM supplier_financial_cutovers`, 0)
	f.count(`SELECT count(*) FROM inventory_cutovers`, 0)
	f.sql(`UPDATE weighing_catalog SET name='Current changed',revision=revision+1,updated_at=now() WHERE business_id=$1`, testID(1))
	adj := testID(311)
	send("purchase.adjustment.create", purchase.Payload{AdjustmentID: adj, BaseVersionID: r.VersionID, SourceHash: source.Hash(), HashVersion: "weighing-source-v1", AdjustmentKind: "PRICE", Reason: "negotiated correction"})
	send("purchase.adjustment.price.set", purchase.Payload{AdjustmentID: adj, SegmentID: testID(307), PriceID: testID(322), Predecessor: ptr(testID(320)), Status: "FINAL", UnitPrice: json.RawMessage("1500"), Reason: "negotiated correction"})
	review = send("purchase.adjustment.review", purchase.Payload{AdjustmentID: adj, BaseVersionID: r.VersionID})
	q := r
	q.VersionID = testID(312)
	documentRead(t, f, q, documents.ErrNotFound)
	send("purchase.adjustment.apply", purchase.Payload{AdjustmentID: adj, BaseVersionID: r.VersionID, VersionID: q.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: purchase.RoundingPolicy})
	before = documentFingerprint(t, f)
	adjusted := documentRead(t, f, q, nil).Content()
	if adjusted.Commercial.GrandTotalRupiah != 2 || *adjusted.Commercial.DeltaRupiah != 1 || adjusted.Source.PriorVersionID != r.VersionID || adjusted.Source.AdjustmentKind != "PRICE" || *adjusted.Party.Name != "Supplier historical" {
		t.Fatal(adjusted)
	}
	if documentRead(t, f, r, nil).Canonical() != original.Canonical() || before != documentFingerprint(t, f) {
		t.Fatal("original replaced or read wrote")
	}
	// Explicitly approved fixture-only cutover, never triggered by documents.
	plan, e := supplierledger.DryRun(testContext, f.pool, testID(1), supplierledger.Backfill, nil)
	if e != nil {
		t.Fatal(e)
	}
	e = supplierledger.Activate(testContext, f.pool, supplierledger.Approval{BusinessID: testID(1), CutoverID: weighing.NewID(), Digest: plan.Digest, OwnerID: testID(8), Operator: "fixture", Reference: "fixture", Reason: "fixture", Policy: supplierledger.Backfill})
	if e != nil {
		t.Fatal(e)
	}
	tx, e = f.pool.Begin(testContext)
	if e != nil {
		t.Fatal(e)
	}
	fin, e := supplierfinance.Provision(testContext, tx, supplierfinance.GrantRequest{BusinessID: testID(1), UserID: testID(8), Role: "OWNER", Action: "issue", Capabilities: []string{"finance.read", "payment.record", "advance.record"}, ExpiresAt: time.Now().Add(time.Hour / 2), MaximumDuration: time.Hour, Operator: "fixture", Approval: "fixture", Reason: "fixture"})
	if e != nil {
		tx.Rollback(testContext)
		t.Fatal(e)
	}
	if e = tx.Commit(testContext); e != nil {
		t.Fatal(e)
	}
	op := supplierfinance.Operation{BusinessID: testID(1), DeviceID: fin.DeviceID, OperationID: weighing.NewID(), SourceID: weighing.NewID(), SupplierID: testID(301), Kind: supplierledger.Payment, Amount: 1, Reason: "Recorded only", OccurredAt: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
	receipt, e := (supplierfinance.Service{Pool: f.pool}).Apply(testContext, fin.Token, op)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = (supplierfinance.Service{Pool: f.pool}).Apply(testContext, fin.Token, op); e != nil {
		t.Fatal(e)
	}
	pr := r
	pr.Kind = documents.SupplierPayment
	pr.VersionID = ""
	pr.SourceID = op.SourceID
	documentRead(t, f, pr, documents.ErrForbidden) // purchase grant never becomes Finance
	pr.Token = fin.Token
	before = documentFingerprint(t, f)
	pd := documentRead(t, f, pr, nil)
	p := pd.Content()
	if *p.PaymentRupiah != 1 || p.Source.OperationID != op.OperationID || p.ActorID != receipt.ActorID || p.Party.Name != nil || p.OccurredAt != "2000-01-01T00:00:00Z" || strings.Contains(pd.Canonical(), "position") {
		t.Fatal(p)
	}
	q = r
	q.Token = fin.Token
	documentRead(t, f, q, documents.ErrForbidden)
	q = r
	q.VersionID = testID(999)
	documentRead(t, f, q, documents.ErrNotFound)
	if before != documentFingerprint(t, f) {
		t.Fatal("document created audit/ledger/stock")
	}
	op.Kind = supplierledger.Advance
	op.SourceID = weighing.NewID()
	op.OperationID = weighing.NewID()
	if _, e = (supplierfinance.Service{Pool: f.pool}).Apply(testContext, fin.Token, op); e != nil {
		t.Fatal(e)
	}
	pr.SourceID = op.SourceID
	documentRead(t, f, pr, documents.ErrNotFound)
	pr.SourceID = p.Source.ID
	if documentRead(t, f, pr, nil).Digest() != pd.Digest() {
		t.Fatal("later finance changed payment document")
	}
	// Unknown/pending source IDs never become a payment document.
	pr.SourceID = testID(999)
	documentRead(t, f, pr, documents.ErrNotFound)
	f.sql(`UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp() WHERE business_id=$1 AND device_id=$2`, testID(1), fin.DeviceID)
	pr.SourceID = p.Source.ID
	documentRead(t, f, pr, documents.ErrForbidden)
}

func TestDocumentsExpiredGrant(t *testing.T) {
	f := newFixture(t)
	c := f.grant(8, "OWNER", 100*time.Millisecond, Read)
	// Wait using database clock, not host clock assumptions. Only this grant's
	// timeout is exercised; no business source is read without authorization.
	var expired bool
	for !expired {
		if e := f.pool.QueryRow(testContext, `SELECT clock_timestamp()>=expires_at FROM sales_device_grants WHERE business_id=$1 AND device_id=$2`, testID(1), c.DeviceID).Scan(&expired); e != nil {
			t.Fatal(e)
		}
		if !expired {
			time.Sleep(10 * time.Millisecond)
		}
	}
	documentRead(t, f, documents.Request{BusinessID: testID(1), TrustedActorID: testID(8), Kind: documents.SaleFinal, SourceID: testID(3), Token: c.Token}, documents.ErrForbidden)
}
