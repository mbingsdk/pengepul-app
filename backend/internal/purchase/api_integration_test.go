//go:build integration

package purchase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/weighing"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type apiFixture struct {
	t                          *testing.T
	pool                       *pgxpool.Pool
	server                     *httptest.Server
	owner                      Credential
	token, fieldToken          string
	revision, sourceRevision   int64
	sourceID, purchaseID, hash string
}

func newAPI(t *testing.T) *apiFixture {
	t.Helper()
	pool := purchaseDB(t)
	migration(t, pool, "000006_purchase_api.up.sql")
	migration(t, pool, "000007_supplier_ledger.up.sql")
	migration(t, pool, "000008_supplier_finance_api.up.sql")
	migration(t, pool, "000009_inventory_foundation.up.sql")
	migration(t, pool, "000010_inventory_read_api.up.sql")
	migration(t, pool, "000011_inventory_operations.up.sql")
	seedWeighing(t, pool)
	execSQL(t, pool, sqlIDs(`UPDATE memberships SET role='FIELD_WORKER' WHERE business_id='$B' AND user_id='$U'`))
	field := strings.Repeat("synthetic-field-", 4)
	sum := sha256.Sum256([]byte(field))
	if _, e := pool.Exec(context.Background(), `UPDATE weighing_devices SET token_hash=$1 WHERE business_id=$2 AND id=$3`, sum[:], ident(1), ident(20)); e != nil {
		t.Fatal(e)
	}
	f := &apiFixture{t: t, pool: pool, fieldToken: field, sourceID: ident(30), purchaseID: ident(9), sourceRevision: 7}
	f.owner = f.grant("OWNER", "")
	f.token = f.owner.Token
	mux := http.NewServeMux()
	Service{pool}.Register(mux)
	supplierfinance.Service{Pool: pool}.Register(mux)
	inventoryapi.Service{Pool: pool}.Register(mux)
	weighing.Service{Pool: pool}.Register(mux)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	f.hash = f.currentHash()
	return f
}
func (f *apiFixture) grant(role, user string) Credential {
	f.t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := Provision(ctx, tx, GrantRequest{BusinessID: ident(1), UserID: user, Role: role, Action: "issue", Operator: "test-operator", Approval: "verified-test-owner", Reason: "test pilot", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour})
	if e != nil {
		f.t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		f.t.Fatal(e)
	}
	return c
}
func (f *apiFixture) currentHash() string {
	f.t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	s, e := liveSource(ctx, tx, ident(1), ident(2))
	if e != nil {
		f.t.Fatal(e)
	}
	return s.Hash()
}
func (f *apiFixture) op(kind string, p Payload) Operation {
	if p.SourceID == "" {
		p.SourceID = f.sourceID
	}
	if p.SourceRevision == 0 {
		p.SourceRevision = f.sourceRevision
	}
	return Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: f.owner.DeviceID, PurchaseID: f.purchaseID, BaseRevision: f.revision, Kind: kind, OccurredAt: time.Now().UTC(), Payload: p}
}
func (f *apiFixture) request(method, path, token string, body any) (int, []byte) {
	f.t.Helper()
	var encoded []byte
	var e error
	if body != nil {
		encoded, e = json.Marshal(body)
		if e != nil {
			f.t.Fatal(e)
		}
	}
	req, e := http.NewRequest(method, f.server.URL+path, bytes.NewReader(encoded))
	if e != nil {
		f.t.Fatal(e)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, e := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if e != nil {
		f.t.Fatal(e)
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(response.Body)
	if e != nil {
		f.t.Fatal(e)
	}
	return response.StatusCode, raw
}
func (f *apiFixture) send(op Operation, code string) Receipt {
	f.t.Helper()
	status, raw := f.request("POST", "/v1/purchases/operations", f.token, op)
	if code != "" {
		var body struct{ Error struct{ Code string } }
		_ = json.Unmarshal(raw, &body)
		if status < 400 || body.Error.Code != code {
			f.t.Fatalf("%s expected %s got %d %s", op.Kind, code, status, raw)
		}
		return Receipt{}
	}
	if status != 200 {
		f.t.Fatalf("%s: %d %s", op.Kind, status, raw)
	}
	var receipt Receipt
	if e := json.Unmarshal(raw, &receipt); e != nil {
		f.t.Fatal(e)
	}
	f.revision = receipt.Revision
	return receipt
}
func (f *apiFixture) create() Operation {
	op := f.op("purchase.create", Payload{SessionID: ident(2), SourceHash: f.hash, HashVersion: "weighing-source-v1"})
	f.send(op, "")
	return op
}
func (f *apiFixture) line(seg string, entries []string, price string, status string) {
	f.send(f.op("purchase.segment.create", Payload{SegmentID: seg, CommodityID: ident(6), GradeID: ident(7)}), "")
	f.send(f.op("purchase.entries.assign", Payload{SegmentID: seg, EntryIDs: entries}), "")
	f.send(f.op("purchase.price.set", Payload{SegmentID: seg, PriceID: weighing.NewID(), Status: status, UnitPrice: json.RawMessage(price)}), "")
}
func (f *apiFixture) review() Receipt { return f.send(f.op("purchase.review", Payload{}), "") }
func (f *apiFixture) finalize(review Receipt) (Operation, Receipt) {
	op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	return op, f.send(op, "")
}
func (f *apiFixture) correction(grams int64, canceled bool) {
	f.t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, ident(1)); e != nil {
		f.t.Fatal(e)
	}
	status := "ACTIVE"
	if canceled {
		status = "CANCELED"
	}
	f.sourceRevision++
	_, e = tx.Exec(ctx, `INSERT INTO weighing_corrections(business_id,id,session_id,entry_id,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,status,reason,user_id,device_id,captured_at,revision) VALUES($1,$2,$3,$4,$5,$6,$7,0,$7,$8,'late correction',$9,$10,now(),$11)`, ident(1), weighing.NewID(), ident(2), ident(4), ident(6), ident(7), grams, status, ident(21), ident(20), f.sourceRevision)
	if e != nil {
		f.t.Fatal(e)
	}
	_, e = tx.Exec(ctx, `UPDATE weighing_sessions SET revision=$3 WHERE business_id=$1 AND id=$2`, ident(1), ident(2), f.sourceRevision)
	if e != nil {
		f.t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		f.t.Fatal(e)
	}
	f.hash = f.currentHash()
}
func TestPurchaseAPIBaseLifecycleAndLostResponse(t *testing.T) {
	f := newAPI(t)
	create := f.create()
	f.send(f.op("purchase.review", Payload{}), "ASSIGNMENT_INCOMPLETE")
	f.line(ident(10), []string{ident(4)}, "8000", "FINAL")
	f.line(ident(11), []string{ident(5)}, "500", "FINAL")
	review := f.review()
	if review.Total == nil || *review.Total != 394100 {
		t.Fatal(review)
	}
	finalize, accepted := f.finalize(review)
	for _, op := range []Operation{create, finalize} {
		status, raw := f.request("POST", "/v1/purchases/operations", f.token, op)
		if status != 200 {
			t.Fatalf("replay: %d %s", status, raw)
		}
		var receipt Receipt
		_ = json.Unmarshal(raw, &receipt)
		if op.Kind == "purchase.finalize" && receipt != accepted { // Pointers compared below by JSON instead.
			want, _ := json.Marshal(accepted)
			var one, two any
			_ = json.Unmarshal(want, &one)
			_ = json.Unmarshal(raw, &two)
			if fmt.Sprint(one) != fmt.Sprint(two) {
				t.Fatalf("changed receipt: %s", raw)
			}
		}
	}
	reused := finalize
	reused.Payload.ReviewDigest = strings.Repeat("a", 64)
	f.send(reused, "OPERATION_REUSED")
	duplicate := create
	duplicate.OperationID = weighing.NewID()
	duplicate.PurchaseID = weighing.NewID()
	f.send(duplicate, "PURCHASE_ALREADY_EXISTS")
	f.send(f.op("purchase.cancel", Payload{Reason: "cannot cancel finalized"}), "INVALID_STATE")
	f.send(f.op("purchase.price.set", Payload{SegmentID: ident(10), PriceID: weighing.NewID(), Status: "FINAL", UnitPrice: json.RawMessage("5")}), "INVALID_STATE")
	for _, path := range []string{"/v1/purchases/capabilities", "/v1/purchases?limit=1", "/v1/purchases/" + f.purchaseID, "/v1/purchases/" + f.purchaseID + "/versions/" + accepted.VersionID, "/v1/purchases/" + f.purchaseID + "/versions/" + accepted.VersionID + "/entries?limit=1"} {
		status, raw := f.request("GET", path, f.token, nil)
		if status != 200 {
			t.Fatalf("read %s: %d %s", path, status, raw)
		}
	}
	f.correction(50200, false)
	status, raw := f.request("POST", "/v1/purchases/operations", f.token, finalize)
	if status != 200 {
		t.Fatalf("lost response after source changed %s", raw)
	}
	var count int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_versions`).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
func TestPurchaseAPIPricingReviewRefreshAndRollback(t *testing.T) {
	f := newAPI(t)
	f.create()
	seg := ident(10)
	f.send(f.op("purchase.cancel", Payload{Reason: "pause"}), "")
	f.send(f.op("purchase.reopen", Payload{Reason: "continue same purchase"}), "")
	f.line(seg, []string{ident(4), ident(5)}, "null", "PROVISIONAL")
	f.send(f.op("purchase.review", Payload{}), "PRICE_INCOMPLETE")
	var prior string
	_ = f.pool.QueryRow(context.Background(), `SELECT price_version_id::text FROM purchase_draft_lines`).Scan(&prior)
	next := weighing.NewID()
	f.send(f.op("purchase.price.set", Payload{SegmentID: seg, PriceID: next, Predecessor: &prior, Reason: "estimate", Status: "PROVISIONAL", UnitPrice: json.RawMessage("8000")}), "")
	review := f.review()
	f.send(f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()}), "INVALID_STATE")
	zero := f.op("purchase.price.set", Payload{SegmentID: seg, PriceID: weighing.NewID(), Predecessor: &next, Reason: "free by agreement", Status: "FINAL", UnitPrice: json.RawMessage("0")})
	f.send(zero, "INVALID_STATE")
	zero.Payload.ZeroConfirmed = true
	f.send(zero, "")
	f.correction(49000, false)
	stale := f.op("purchase.review", Payload{SourceRevision: 7})
	f.send(stale, "SOURCE_CHANGED")
	source := weighing.NewID()
	f.send(f.op("purchase.source.refresh", Payload{SourceID: source, HashVersion: "weighing-source-v1", SourceHash: f.hash, DiffAcknowledged: true}), "")
	f.sourceID = source
	f.send(f.op("purchase.review", Payload{}), "ASSIGNMENT_INCOMPLETE")
	f.send(f.op("purchase.entries.assign", Payload{SegmentID: seg, EntryIDs: []string{ident(4), ident(5)}}), "")
	before := f.revision
	f.send(f.op("purchase.entries.assign", Payload{SegmentID: seg, EntryIDs: []string{ident(4), weighing.NewID()}}), "INVALID_STATE")
	var revision int64
	_ = f.pool.QueryRow(context.Background(), `SELECT revision FROM purchases`).Scan(&revision)
	if revision != before {
		t.Fatal("partial assignment transaction")
	}
	review = f.review()
	if *review.Total != 0 {
		t.Fatal(review)
	}
	f.finalize(review)
	expectConstraint(t, f.pool, `UPDATE purchase_price_versions SET unit_price_rupiah_per_kg=1`)
	expectConstraint(t, f.pool, `DELETE FROM purchase_versions`)
	expectConstraint(t, f.pool, `UPDATE purchase_entry_assignments SET segment_id=segment_id`)
}
func TestPurchaseAPIAdjustmentPositiveNegativeZero(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	previous := *base.Total
	for _, grams := range []int64{50000, 48000, 48000} {
		f.correction(grams, false)
		source := weighing.NewID()
		adj := weighing.NewID()
		f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceID: source, HashVersion: "weighing-source-v1", SourceHash: f.hash, AdjustmentKind: "WEIGHING", Reason: "late weighing correction"}), "")
		f.sourceID = source
		if grams == 50000 {
			f.send(f.op("purchase.adjustment.cancel", Payload{AdjustmentID: adj, Reason: "replace proposal while preserving its source"}), "")
			adj = weighing.NewID()
			f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceID: source, HashVersion: "weighing-source-v1", SourceHash: f.hash, AdjustmentKind: "WEIGHING", Reason: "new proposal using existing source"}), "")
		}
		review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
		op := f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
		applied := f.send(op, "")
		if applied.Delta == nil || *applied.Delta != grams+1000-previous {
			t.Fatal("delta", applied)
		}
		previous = *applied.Total
		f.send(op, "")
		op.OperationID = weighing.NewID()
		op.BaseRevision = f.revision
		f.send(op, "INVALID_STATE")
		base = applied
	}
	var count int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_versions`).Scan(&count)
	if count != 4 {
		t.Fatal("duplicate adjustment", count)
	}
}
func TestPurchaseAPIAuthorizationAndProvisioning(t *testing.T) {
	f := newAPI(t)
	status, _ := f.request("GET", "/v1/purchases/capabilities", f.fieldToken, nil)
	if status != 403 {
		t.Fatal(status)
	}
	execSQL(t, f.pool, sqlIDs(`UPDATE memberships SET role='OWNER' WHERE business_id='$B' AND user_id='$U'`))
	status, _ = f.request("GET", "/v1/purchases/capabilities", f.fieldToken, nil)
	if status != 403 {
		t.Fatal("legacy token gained financial access", status)
	}
	execSQL(t, f.pool, sqlIDs(`UPDATE memberships SET role='FIELD_WORKER' WHERE business_id='$B' AND user_id='$U'`))
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Provision(ctx, tx, GrantRequest{BusinessID: ident(1), UserID: ident(21), Role: "OWNER", Action: "issue", Operator: "operator", Approval: "approval", Reason: "cannot promote", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour})
	_ = tx.Rollback(ctx)
	if e == nil {
		t.Fatal("field promotion accepted")
	}
	admin := f.grant("ADMIN", "")
	status, _ = f.request("GET", "/v1/purchases/capabilities", admin.Token, nil)
	if status != 200 {
		t.Fatal(status)
	}
	f.create()
	op := f.op("purchase.cancel", Payload{Reason: "other device"})
	op.DeviceID = admin.DeviceID
	status, raw := f.request("POST", "/v1/purchases/operations", admin.Token, op)
	if status != 403 || !bytes.Contains(raw, []byte("DEVICE_NOT_OWNER")) {
		t.Fatal(status, string(raw))
	}
	op = f.op("purchase.cancel", Payload{Reason: "wrong business"})
	op.BusinessID = weighing.NewID()
	f.send(op, "FORBIDDEN")
	execSQL(t, f.pool, fmt.Sprintf(`UPDATE memberships SET role='FIELD_WORKER' WHERE business_id='%s' AND user_id='%s'; UPDATE memberships SET role='OWNER' WHERE business_id='%s' AND user_id='%s'`, ident(1), f.owner.UserID, ident(1), f.owner.UserID))
	status, _ = f.request("GET", "/v1/purchases", f.token, nil)
	if status != 403 {
		t.Fatal("grant restored by role change", status)
	}
	if _, e = f.pool.Exec(ctx, `UPDATE weighing_devices SET revoked=true WHERE business_id=$1 AND id=$2`, ident(1), f.owner.DeviceID); e != nil {
		t.Fatal(e)
	}
	status, _ = f.request("GET", "/v1/purchases", f.token, nil)
	if status != 401 {
		t.Fatal(status)
	}
}
func TestPurchaseAPIConcurrentFinalizeAndOverflow(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, fmt.Sprint(int64(math.MaxInt64)), "FINAL")
	before := f.revision
	f.send(f.op("purchase.review", Payload{}), "AMOUNT_OVERFLOW")
	if f.revision != before {
		t.Fatal("overflow wrote revision")
	}
	var prior string
	_ = f.pool.QueryRow(context.Background(), `SELECT price_version_id::text FROM purchase_draft_lines`).Scan(&prior)
	f.send(f.op("purchase.price.set", Payload{SegmentID: ident(10), PriceID: weighing.NewID(), Predecessor: &prior, Status: "FINAL", UnitPrice: json.RawMessage("1000"), Reason: "correct estimate"}), "")
	review := f.review()
	op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	other := op
	other.OperationID = weighing.NewID()
	other.Payload.VersionID = weighing.NewID()
	results := make(chan int, 2)
	var wg sync.WaitGroup
	for _, request := range []Operation{op, other} {
		wg.Add(1)
		go func(request Operation) {
			defer wg.Done()
			status, _ := f.request("POST", "/v1/purchases/operations", f.token, request)
			results <- status
		}(request)
	}
	wg.Wait()
	close(results)
	statuses := map[int]int{}
	for status := range results {
		statuses[status]++
	}
	if statuses[200] != 1 || statuses[409] != 1 {
		t.Fatal(statuses)
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_versions`).Scan(&n)
	if n != 1 {
		t.Fatal(n)
	}
}
func TestPurchaseAPIMigrationRollback(t *testing.T) {
	f := newAPI(t)
	f.create()
	migration(t, f.pool, "000011_inventory_operations.down.sql")
	migration(t, f.pool, "000010_inventory_read_api.down.sql")
	migration(t, f.pool, "000009_inventory_foundation.down.sql")
	migration(t, f.pool, "000008_supplier_finance_api.down.sql")
	migration(t, f.pool, "000007_supplier_ledger.down.sql")
	migration(t, f.pool, "000006_purchase_api.down.sql")
	var n int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM weighing_entries`).Scan(&n); e != nil || n != 2 {
		t.Fatal(e, n)
	}
	migration(t, f.pool, "000006_purchase_api.up.sql")
	migration(t, f.pool, "000007_supplier_ledger.up.sql")
	migration(t, f.pool, "000008_supplier_finance_api.up.sql")
	migration(t, f.pool, "000009_inventory_foundation.up.sql")
	migration(t, f.pool, "000010_inventory_read_api.up.sql")
	migration(t, f.pool, "000011_inventory_operations.up.sql")
}

func TestPurchaseAPICommittedRequestWithDroppedHTTPResponse(t *testing.T) {
	f := newAPI(t)
	mux := http.NewServeMux()
	Service{f.pool}.Register(mux)
	committed := make(chan []byte, 1)
	dropped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, r)
		committed <- append([]byte(nil), recorder.Body.Bytes()...)
		connection, _, e := w.(http.Hijacker).Hijack()
		if e == nil {
			_ = connection.Close()
		}
	}))
	defer dropped.Close()
	op := f.op("purchase.create", Payload{SessionID: ident(2), SourceHash: f.hash, HashVersion: "weighing-source-v1"})
	payload, _ := json.Marshal(op)
	req, _ := http.NewRequest("POST", dropped.URL+"/v1/purchases/operations", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+f.token)
	response, e := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if response != nil {
		_ = response.Body.Close()
	}
	if e == nil {
		t.Fatal("expected dropped response")
	}
	original := <-committed
	status, retried := f.request("POST", "/v1/purchases/operations", f.token, op)
	if status != 200 || !bytes.Equal(original, retried) {
		t.Fatalf("lost response replay differed: %d %s", status, retried)
	}
	var n int
	if e = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_operations`).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate command", n, e)
	}
}
