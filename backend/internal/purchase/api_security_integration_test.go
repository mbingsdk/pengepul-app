//go:build integration

package purchase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"lame.local/backend/internal/weighing"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPurchaseAPICrossTenantAndInvalidSources(t *testing.T) {
	f := newAPI(t)
	op := f.op("purchase.create", Payload{SessionID: ident(2), SourceHash: f.hash, HashVersion: "weighing-source-v1"})
	invalid := op
	invalid.Payload.SourceHash = strings.Repeat("0", 64)
	f.send(invalid, "INVALID_SOURCE")
	nonfinal := weighing.NewID()
	if _, e := f.pool.Exec(context.Background(), `INSERT INTO weighing_sessions(business_id,id,supplier_id,user_id,device_id,state,revision,started_at) VALUES($1,$2,$3,$4,$5,'DRAFT',1,now())`, ident(1), nonfinal, ident(3), ident(21), ident(20)); e != nil {
		t.Fatal(e)
	}
	invalid = op
	invalid.Payload.SessionID = nonfinal
	invalid.Payload.SourceRevision = 1
	f.send(invalid, "INVALID_SOURCE")
	f.send(op, "")
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	b := weighing.NewID()
	if _, e := f.pool.Exec(context.Background(), `INSERT INTO businesses(id,name) VALUES($1,'another tenant')`, b); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	c, e := Provision(ctx, tx, GrantRequest{BusinessID: b, Role: "OWNER", Action: "issue", Operator: "operator", Approval: "separate owner verified", Reason: "new test tenant", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/v1/purchases/sources/" + ident(2), "/v1/purchases/" + f.purchaseID, "/v1/purchases/" + f.purchaseID + "/versions/" + base.VersionID, "/v1/purchases/" + f.purchaseID + "/versions/" + base.VersionID + "/entries"} {
		status, raw := f.request("GET", path, c.Token, nil)
		if status != 404 {
			t.Fatalf("cross-tenant read %d %s", status, raw)
		}
	}
	foreign := op
	foreign.BusinessID = b
	foreign.DeviceID = c.DeviceID
	foreign.PurchaseID = weighing.NewID()
	foreign.OperationID = weighing.NewID()
	status, raw := f.request("POST", "/v1/purchases/operations", c.Token, foreign)
	if status != 404 {
		t.Fatal(status, string(raw))
	}
	status, raw = f.request("GET", "/v1/purchases", c.Token, nil)
	if status != 200 || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatal(status, string(raw))
	}
	for _, path := range []string{"/v1/purchases?limit=101", "/v1/purchases?limit=0", "/v1/purchases?after=wrong", "/v1/purchases/" + f.purchaseID + "/versions/" + base.VersionID + "/entries?limit=201"} {
		status, _ = f.request("GET", path, f.token, nil)
		if status != 422 {
			t.Fatal(path, status)
		}
	}
}

func TestPurchaseAPIGrantExpiryRenewalAndRevocationRace(t *testing.T) {
	f := newAPI(t)
	op := f.create()
	ctx := context.Background()
	// Keep expiry > issued_at while placing both in the past for a real server check.
	// Use a separately provisioned very short grant, avoiding any rewrite of issuance identity.
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	short, e := Provision(ctx, tx, GrantRequest{BusinessID: ident(1), Role: "ADMIN", Action: "issue", Operator: "operator", Approval: "owner delegation", Reason: "expiry test", ExpiresAt: time.Now().Add(time.Second), MaximumDuration: time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	// Ask PostgreSQL to advance the test past the explicit expiry; no wall-clock change.
	if _, e = f.pool.Exec(ctx, `SELECT pg_sleep(greatest(0,extract(epoch FROM ($1::timestamptz-clock_timestamp())))+0.01)`, short.ExpiresAt); e != nil {
		t.Fatal(e)
	}
	status, _ := f.request("GET", "/v1/purchases/capabilities", short.Token, nil)
	if status != 403 {
		t.Fatal("expired grant", status)
	}
	change := func(action string) {
		t.Helper()
		tx, e := f.pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		_, e = Provision(ctx, tx, GrantRequest{BusinessID: ident(1), Role: "ADMIN", DeviceID: short.DeviceID, Action: action, Operator: "operator", Approval: "renewal verified", Reason: "access review", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour})
		if e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	change("renew")
	status, _ = f.request("GET", "/v1/purchases/capabilities", short.Token, nil)
	if status != 200 {
		t.Fatal(status)
	}
	change("revoke")
	status, _ = f.request("GET", "/v1/purchases", short.Token, nil)
	if status != 403 {
		t.Fatal(status)
	}
	// Revocation commits while a replay waits on the same business lock.
	tx, e = f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, ident(1)); e != nil {
		t.Fatal(e)
	}
	result := make(chan int, 1)
	go func() { status, _ := f.request("POST", "/v1/purchases/operations", f.token, op); result <- status }()
	if _, e = tx.Exec(ctx, `UPDATE purchase_device_grants SET revoked_at=clock_timestamp() WHERE business_id=$1 AND device_id=$2`, ident(1), f.owner.DeviceID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if status = <-result; status != 403 {
		t.Fatal("receipt replay after revoke", status)
	}
}

func TestPurchaseAPIAdminWritesAndPilotPolicyFailures(t *testing.T) {
	f := newAPI(t)
	admin := f.grant("ADMIN", "")
	f.owner = admin
	f.token = admin.Token
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	f.finalize(f.review())
	for _, req := range []GrantRequest{
		{BusinessID: ident(1), Role: "OWNER", Action: "issue", Operator: "operator", Approval: "approval", Reason: "no configured duration", ExpiresAt: time.Now().Add(time.Hour)},
		{BusinessID: ident(1), Role: "OWNER", Action: "issue", Operator: "operator", Approval: "approval", Reason: "too long", ExpiresAt: time.Now().Add(48 * time.Hour), MaximumDuration: time.Hour},
		{BusinessID: ident(1), Role: "OWNER", Action: "issue", Operator: "operator", Reason: "no approval", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour},
		{BusinessID: ident(1), Role: "OWNER", Action: "renew", DeviceID: ident(20), Operator: "operator", Approval: "approval", Reason: "cannot elevate old token", ExpiresAt: time.Now().Add(time.Hour), MaximumDuration: 2 * time.Hour},
	} {
		ctx := context.Background()
		tx, e := f.pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		_, e = Provision(ctx, tx, req)
		_ = tx.Rollback(ctx)
		if e == nil {
			t.Fatal("unsafe provisioning accepted")
		}
	}
	// Even a promoted old device cannot bypass the fresh-device constraint using SQL.
	execSQL(t, f.pool, sqlIDs(`UPDATE memberships SET role='OWNER' WHERE business_id='$B' AND user_id='$U'`))
	expectConstraint(t, f.pool, sqlIDs(`INSERT INTO purchase_device_grants(business_id,device_id,user_id,issued_role,issued_at,expires_at,operator_reference,approval_reference) VALUES('$B','$D','$U','OWNER',now(),now()+interval '1 hour','operator','approval')`))
	// Updating an old device changes xmin but must not make it a fresh enrollment.
	expectConstraint(t, f.pool, sqlIDs(`UPDATE weighing_devices SET revoked=false WHERE business_id='$B' AND id='$D'; INSERT INTO purchase_device_grants(business_id,device_id,user_id,issued_role,issued_at,expires_at,operator_reference,approval_reference) VALUES('$B','$D','$U','OWNER',now(),now()+interval '1 hour','operator','approval')`))
	expectConstraint(t, f.pool, sqlIDs(`UPDATE weighing_devices SET created_at=now() WHERE business_id='$B' AND id='$D'`))
}

func TestPurchaseAPIWireRejectionAndExactIntegers(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.send(f.op("purchase.segment.create", Payload{SegmentID: ident(10), CommodityID: ident(6), GradeID: ident(7)}), "")
	for _, token := range []string{"1.5", "1e3", "-1", "\"1000\"", "9223372036854775808"} {
		code := "INVALID_AMOUNT"
		if token == "9223372036854775808" {
			code = "AMOUNT_OVERFLOW"
		}
		f.send(f.op("purchase.price.set", Payload{SegmentID: ident(10), PriceID: weighing.NewID(), Status: "FINAL", UnitPrice: json.RawMessage(token)}), code)
	}
	op := f.op("purchase.price.set", Payload{SegmentID: ident(10), PriceID: weighing.NewID(), Status: "FINAL", UnitPrice: json.RawMessage("9007199254740993")})
	f.send(op, "")
	status, raw := f.request("GET", "/v1/purchases/"+f.purchaseID, f.token, nil)
	if status != 200 || !bytes.Contains(raw, []byte("9007199254740993")) {
		t.Fatal("integer rounded in JSON", string(raw))
	}
	encoded, _ := json.Marshal(f.op("purchase.review", Payload{}))
	invalid := strings.TrimSuffix(string(encoded), "}") + `,"grand_total_rupiah":1}`
	for _, body := range []string{invalid, strings.Repeat(" ", 33<<10) + string(encoded), string(encoded) + " {}"} {
		req, _ := http.NewRequest("POST", f.server.URL+"/v1/purchases/operations", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+f.token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 422 {
			t.Fatal(resp.StatusCode)
		}
	}
}

func TestPurchaseAPIPriceAdjustmentAndLateReviewInvalidation(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	adj := weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "PRICE", Reason: "renegotiated price"}), "")
	// Split one existing grade into a new negotiated segment in the replacement only.
	seg := weighing.NewID()
	f.send(f.op("purchase.adjustment.segment.create", Payload{AdjustmentID: adj, SegmentID: seg, CommodityID: ident(6), GradeID: ident(7)}), "")
	f.send(f.op("purchase.adjustment.entries.assign", Payload{AdjustmentID: adj, SegmentID: seg, EntryIDs: []string{ident(5)}}), "")
	f.send(f.op("purchase.adjustment.price.set", Payload{AdjustmentID: adj, SegmentID: seg, PriceID: weighing.NewID(), Status: "FINAL", UnitPrice: json.RawMessage("2000")}), "")
	review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
	applied := f.send(f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()}), "")
	if *applied.Delta != 1000 {
		t.Fatal(applied)
	}
	staleAdj := weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: staleAdj, BaseVersionID: applied.VersionID, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "WEIGHING", Reason: "review then correction"}), "")
	review = f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: staleAdj, BaseVersionID: applied.VersionID}), "")
	f.correction(40000, false)
	f.send(f.op("purchase.adjustment.apply", Payload{AdjustmentID: staleAdj, BaseVersionID: applied.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()}), "SOURCE_CHANGED")
	f.send(f.op("purchase.adjustment.cancel", Payload{AdjustmentID: staleAdj, Reason: "new source needs fresh proposal"}), "")
	expectConstraint(t, f.pool, fmt.Sprintf(`UPDATE purchase_adjustments SET reason='rewrite' WHERE id='%s'`, adj))
	var n int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_versions`).Scan(&n)
	if n != 2 {
		t.Fatal(n)
	}
}

func TestPurchaseAPIWeighingProtocolStillAcceptsLateCorrections(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	f.finalize(f.review())
	op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: weighing.NewID(), SessionID: ident(2), BaseRevision: 7, Kind: "entry.correct", OccurredAt: time.Now().UTC(), Payload: weighing.Payload{EntryID: ident(4), CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: 49000, NetWeightGrams: 49000, Status: "ACTIVE", Reason: "field weighing correction"}}
	status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
	if status != 200 {
		t.Fatal(status, string(raw))
	}
	again, raw2 := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
	if again != 200 || !bytes.Equal(raw, raw2) {
		t.Fatal("Phase 1A replay changed", again, string(raw2))
	}
	status, raw = f.request("GET", "/v1/purchases/"+f.purchaseID, f.token, nil)
	if status != 200 || !bytes.Contains(raw, []byte(`"source_changed":true`)) {
		t.Fatal("missing late-source flag", string(raw))
	}
}

func TestPurchaseAPISourceDependencyScope(t *testing.T) {
	f := newAPI(t)
	dependency := weighing.NewID()
	payload := Payload{SessionID: ident(2), SourceHash: f.hash, HashVersion: "weighing-source-v1", Dependency: &dependency}
	f.send(f.op("purchase.create", payload), "DEPENDENCY_PENDING")
	// A same-tenant receipt at the same revision still needs the right source.
	result, err := json.Marshal(weighing.Receipt{OperationID: dependency, EntityID: ident(999), Revision: f.sourceRevision})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(context.Background(), `INSERT INTO weighing_operations(business_id,operation_id,device_id,request_hash,result) VALUES($1,$2,$3,$4,$5)`, ident(1), dependency, ident(20), make([]byte, 32), result)
	if err != nil {
		t.Fatal(err)
	}
	f.send(f.op("purchase.create", payload), "INVALID_SOURCE")
	op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: weighing.NewID(), SessionID: ident(2), BaseRevision: f.sourceRevision, Kind: "entry.correct", OccurredAt: time.Now().UTC(), Payload: weighing.Payload{EntryID: ident(4), CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: 49000, NetWeightGrams: 49000, Status: "ACTIVE", Reason: "source dependency"}}
	status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
	if status != 200 {
		t.Fatal(status, string(raw))
	}
	f.sourceRevision++
	f.hash = f.currentHash()
	payload.SourceHash = f.hash
	payload.Dependency = &op.OperationID
	f.send(f.op("purchase.create", payload), "")
}

func TestPurchaseAPIAllCanceledAdjustmentAndCanceledDraftRefresh(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.send(f.op("purchase.cancel", Payload{Reason: "pause"}), "")
	f.correction(49200, false)
	f.send(f.op("purchase.reopen", Payload{Reason: "resume after correction"}), "")
	source := weighing.NewID()
	f.send(f.op("purchase.source.refresh", Payload{SourceID: source, HashVersion: "weighing-source-v1", SourceHash: f.hash, DiffAcknowledged: true}), "")
	f.sourceID = source
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	f.correction(49200, true)
	op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: weighing.NewID(), SessionID: ident(2), BaseRevision: f.sourceRevision, Kind: "entry.correct", OccurredAt: time.Now().UTC(), Payload: weighing.Payload{EntryID: ident(5), CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: 1000, NetWeightGrams: 1000, Status: "CANCELED", Reason: "cancel remaining entry"}}
	status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
	if status != 200 {
		t.Fatal(status, string(raw))
	}
	f.sourceRevision++
	f.hash = f.currentHash()
	adj := weighing.NewID()
	source = weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceID: source, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "WEIGHING", Reason: "all entries canceled"}), "")
	f.sourceID = source
	review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
	applied := f.send(f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()}), "")
	if *applied.Total != 0 || *applied.Delta != -*base.Total {
		t.Fatal(applied)
	}
	var entries int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM weighing_entries`).Scan(&entries)
	if entries != 2 {
		t.Fatal("originals mutated")
	}
}
