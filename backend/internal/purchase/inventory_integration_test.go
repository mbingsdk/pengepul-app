//go:build integration

package purchase

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"

	"lame.local/backend/internal/inventory"
	"lame.local/backend/internal/weighing"
)

func inventoryApproval(t *testing.T, f *apiFixture, grams int64) inventory.Approval {
	t.Helper()
	openings := []inventory.OpeningInput{{CommodityID: ident(6), GradeID: ident(7), Grams: grams, Reason: "test physical count"}}
	p, e := inventory.DryRun(context.Background(), f.pool, ident(1), openings)
	if e != nil {
		t.Fatal(e)
	}
	return inventory.Approval{BusinessID: ident(1), CutoverID: weighing.NewID(), OwnerID: f.owner.UserID, Operator: "fixture-only", Reference: "disposable-owner-review", Reason: "test opening", Plan: p}
}
func inventoryActivate(t *testing.T, f *apiFixture, grams int64) {
	t.Helper()
	if e := inventory.Activate(context.Background(), f.pool, inventoryApproval(t, f, grams)); e != nil {
		t.Fatal(e)
	}
}
func inventoryStock(t *testing.T, f *apiFixture, grade string, want int64) {
	t.Helper()
	got, e := inventory.ReadStock(context.Background(), f.pool, ident(1))
	if e != nil || got[inventory.Dimension{CommodityID: ident(6), GradeID: grade}] != want {
		t.Fatal(got, want, e)
	}
}
func inventoryReplay(t *testing.T, f *apiFixture, version, want string) {
	t.Helper()
	tx, e := f.pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	got, e := inventory.PostPurchase(context.Background(), tx, ident(1), version)
	if e != nil || got != want {
		t.Fatal(got, e)
	}
	if e = tx.Commit(context.Background()); e != nil {
		t.Fatal(e)
	}
}

func TestInventoryPurchaseExactQuantityReplayAndPriceOnly(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 0)
	op, base, segment := ledgerExample(t, f) // 23 packages, two prices for the same physical grade.
	canonical := canonicalVersion(t, f, base.VersionID)
	inventoryStock(t, f, ident(7), 1083400)
	ledgerCount(t, f, "inventory_movements", 1)
	f.send(op, "")
	inventoryReplay(t, f, base.VersionID, "ALREADY_POSTED")
	_, price := ledgerPriceAdjustment(t, f, base, segment, 9000)
	inventoryReplay(t, f, price.VersionID, "ALREADY_POSTED")
	inventoryStock(t, f, ident(7), 1083400)
	ledgerCount(t, f, "inventory_movements", 1)
	ledgerCount(t, f, "inventory_sources", 3)
	if canonicalVersion(t, f, base.VersionID) != canonical {
		t.Fatal("purchase changed")
	}
	ledgerCount(t, f, "supplier_financial_cutovers", 0)
	ledgerCount(t, f, "supplier_financial_effects", 0)
	for _, table := range []string{"inventory_cutovers", "inventory_sources", "inventory_movements"} {
		expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
		expectConstraint(t, f.pool, "DELETE FROM "+table)
		expectConstraint(t, f.pool, "TRUNCATE "+table+" CASCADE")
	}
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_movements VALUES('%s','%s','%s','%s',1)`, ident(1), price.VersionID, ident(6), ident(7)))
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES('%s','%s','SORT_IN','%s','not enabled')`, ident(1), weighing.NewID(), f.owner.UserID))
}

func inventoryCorrection(t *testing.T, f *apiFixture, entry, grade string, grams int64, canceled bool) {
	t.Helper()
	ctx := context.Background()
	tx, e := f.pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT id FROM businesses WHERE id=$1 FOR UPDATE`, ident(1)); e != nil {
		t.Fatal(e)
	}
	status := "ACTIVE"
	if canceled {
		status = "CANCELED"
	}
	f.sourceRevision++
	_, e = tx.Exec(ctx, `INSERT INTO weighing_corrections(business_id,id,session_id,entry_id,commodity_id,grade_id,gross_weight_grams,tare_weight_grams,net_weight_grams,status,reason,user_id,device_id,captured_at,revision) VALUES($1,$2,$3,$4,$5,$6,$7,0,$7,$8,'test physical correction',$9,$10,now(),$11)`, ident(1), weighing.NewID(), ident(2), entry, ident(6), grade, grams, status, ident(21), ident(20), f.sourceRevision)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(ctx, `UPDATE weighing_sessions SET revision=$3 WHERE business_id=$1 AND id=$2`, ident(1), ident(2), f.sourceRevision); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	f.hash = f.currentHash()
}
func inventoryAdjustment(t *testing.T, f *apiFixture, base Receipt, newGrade string) Operation {
	t.Helper()
	adj := weighing.NewID()
	f.sourceID = weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "WEIGHING", Reason: "physical correction"}), "")
	if newGrade != "" {
		segment := weighing.NewID()
		f.send(f.op("purchase.adjustment.segment.create", Payload{AdjustmentID: adj, SegmentID: segment, CommodityID: ident(6), GradeID: newGrade}), "")
		f.send(f.op("purchase.adjustment.entries.assign", Payload{AdjustmentID: adj, SegmentID: segment, EntryIDs: []string{ident(4)}}), "")
		f.send(f.op("purchase.adjustment.price.set", Payload{AdjustmentID: adj, SegmentID: segment, PriceID: weighing.NewID(), Status: "FINAL", UnitPrice: []byte("1000")}), "")
	}
	review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
	return f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
}
func TestInventoryWeightGradeAndCanceledPackages(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 0)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	canonical := canonicalVersion(t, f, base.VersionID)
	original := base.VersionID
	inventoryCorrection(t, f, ident(4), ident(7), 48000, false)
	inventoryStock(t, f, ident(7), 50200) // Raw weighing correction has no inventory effect.
	base = f.send(inventoryAdjustment(t, f, base, ""), "")
	inventoryStock(t, f, ident(7), 49000)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO weighing_catalog(business_id,id,kind,name,parent_id,revision,created_at,updated_at) VALUES('%s','%s','GRADE','Corrected grade','%s',1,now(),now())`, ident(1), ident(800), ident(6)))
	inventoryCorrection(t, f, ident(4), ident(800), 47000, false)
	base = f.send(inventoryAdjustment(t, f, base, ident(800)), "")
	inventoryStock(t, f, ident(7), 1000)
	inventoryStock(t, f, ident(800), 47000)
	inventoryCorrection(t, f, ident(4), ident(800), 47000, true)
	op := inventoryAdjustment(t, f, base, "")
	base = f.send(op, "")
	f.send(op, "")
	inventoryStock(t, f, ident(800), 0)
	inventoryCorrection(t, f, ident(5), ident(7), 1000, true)
	base = f.send(inventoryAdjustment(t, f, base, ""), "")
	inventoryStock(t, f, ident(7), 0)
	inventoryReplay(t, f, base.VersionID, "ALREADY_POSTED")
	ledgerCount(t, f, "inventory_movements", 6)
	if canonicalVersion(t, f, original) != canonical {
		t.Fatal("base mutation")
	}
}

func TestInventoryDisabledOpeningExclusionAndStaleApproval(t *testing.T) {
	f := newAPI(t)
	stale := inventoryApproval(t, f, 100)
	_, base, segment := ledgerExample(t, f)
	inventoryReplay(t, f, base.VersionID, "DISABLED")
	ledgerCount(t, f, "inventory_sources", 0)
	if _, e := inventory.ReadStock(context.Background(), f.pool, ident(1)); !errors.Is(e, inventory.ErrInactive) {
		t.Fatal(e)
	}
	if e := inventory.Activate(context.Background(), f.pool, stale); e == nil {
		t.Fatal("stale history accepted")
	}
	inventoryActivate(t, f, 100)
	inventoryReplay(t, f, base.VersionID, "EXCLUDED")
	inventoryStock(t, f, ident(7), 100)
	ledgerCount(t, f, "inventory_excluded_versions", 1)
	ledgerPriceAdjustment(t, f, base, segment, 9000)
	inventoryStock(t, f, ident(7), 100)
	for _, statement := range []string{"UPDATE inventory_excluded_versions SET business_id=business_id", "DELETE FROM inventory_excluded_versions", "TRUNCATE inventory_excluded_versions CASCADE"} {
		expectConstraint(t, f.pool, statement)
	}
	if e := inventory.Activate(context.Background(), f.pool, stale); e == nil {
		t.Fatal("second activation")
	}
	down, e := os.ReadFile("../../migrations/000009_inventory_foundation.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	expectConstraint(t, f.pool, string(down))
}

func TestInventoryHistoricalWeighingCorrectionBlocked(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	inventoryActivate(t, f, 100)
	f.correction(48000, false)
	op := inventoryAdjustment(t, f, base, "")
	status, _ := f.request("POST", "/v1/purchases/operations", f.token, op)
	if status < 400 {
		t.Fatal("unapproved historical physical correction accepted")
	}
	inventoryStock(t, f, ident(7), 100)
	ledgerCount(t, f, "purchase_versions", 1)
	ledgerCount(t, f, "inventory_sources", 1)
}

func TestInventoryTenancyOverflowAndAtomicPurchase(t *testing.T) {
	f, _ := activeFinance(t)
	a := inventoryApproval(t, f, math.MaxInt64)
	wrong := a
	wrong.OwnerID = ident(21)
	if e := inventory.Activate(context.Background(), f.pool, wrong); e == nil {
		t.Fatal("field approval")
	}
	wrong = a
	wrong.BusinessID = ident(800)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','foreign')`, ident(800)))
	if e := inventory.Activate(context.Background(), f.pool, wrong); e == nil {
		t.Fatal("foreign plan")
	}
	if _, e := inventory.DryRun(context.Background(), f.pool, ident(800), []inventory.OpeningInput{{CommodityID: ident(6), GradeID: ident(7), Grams: 1, Reason: "foreign"}}); e == nil {
		t.Fatal("foreign dimension")
	}
	if e := inventory.Activate(context.Background(), f.pool, a); e != nil {
		t.Fatal(e)
	}
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	review := f.review()
	op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	status, _ := f.request("POST", "/v1/purchases/operations", f.token, op)
	if status < 400 {
		t.Fatal("stock overflow accepted")
	}
	ledgerCount(t, f, "purchase_versions", 0)
	ledgerCount(t, f, "supplier_financial_effects", 0)
	ledgerCount(t, f, "inventory_sources", 1)
	inventoryStock(t, f, ident(7), math.MaxInt64)
	var receipts int
	if e := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_operations WHERE business_id=$1 AND operation_id=$2`, ident(1), op.OperationID).Scan(&receipts); e != nil || receipts != 0 {
		t.Fatal(receipts, e)
	}
	if _, e := inventory.ReadStock(context.Background(), f.pool, ident(800)); !errors.Is(e, inventory.ErrInactive) {
		t.Fatal(e)
	}
	tx, e := f.pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	if _, e = inventory.PostPurchase(context.Background(), tx, ident(800), op.Payload.VersionID); e == nil {
		t.Fatal("foreign source")
	}
}

func TestInventoryConcurrentFinalizationAndReplay(t *testing.T) {
	f := newAPI(t)
	inventoryActivate(t, f, 0)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	review := f.review()
	op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, raw := f.request("POST", "/v1/purchases/operations", f.token, op)
			if s != 200 {
				t.Errorf("%d %s", s, raw)
			}
		}()
	}
	wg.Wait()
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); inventoryReplay(t, f, op.Payload.VersionID, "ALREADY_POSTED") }()
	}
	wg.Wait()
	ledgerCount(t, f, "purchase_versions", 1)
	ledgerCount(t, f, "inventory_movements", 1)
	inventoryStock(t, f, ident(7), 50200)
}

func TestInventoryMigrationPreservesExistingHistory(t *testing.T) {
	f := newAPI(t)
	_, base, _ := ledgerExample(t, f)
	canonical := canonicalVersion(t, f, base.VersionID)
	migration(t, f.pool, "000011_inventory_operations.down.sql")
	migration(t, f.pool, "000010_inventory_read_api.down.sql")
	migration(t, f.pool, "000009_inventory_foundation.down.sql")
	migration(t, f.pool, "000009_inventory_foundation.up.sql")
	migration(t, f.pool, "000010_inventory_read_api.up.sql")
	migration(t, f.pool, "000011_inventory_operations.up.sql")
	if canonicalVersion(t, f, base.VersionID) != canonical {
		t.Fatal("migration rewrote purchase")
	}
	inventoryReplay(t, f, base.VersionID, "DISABLED")
	ledgerCount(t, f, "inventory_cutovers", 0)
}

func TestInventoryCutoverRacesFinalization(t *testing.T) {
	for range 3 {
		f := newAPI(t)
		f.create()
		f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
		review := f.review()
		approval := inventoryApproval(t, f, 0)
		op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
		ready := make(chan struct{})
		activation := make(chan error, 1)
		posted := make(chan int, 1)
		go func() { <-ready; activation <- inventory.Activate(context.Background(), f.pool, approval) }()
		go func() { <-ready; s, _ := f.request("POST", "/v1/purchases/operations", f.token, op); posted <- s }()
		close(ready)
		err := <-activation
		if status := <-posted; status != 200 {
			t.Fatal("finalization", status)
		}
		if err == nil {
			inventoryStock(t, f, ident(7), 50200)
			ledgerCount(t, f, "inventory_movements", 1)
		} else {
			// Finalization won: reviewed empty history is stale; no partial activation.
			ledgerCount(t, f, "inventory_cutovers", 0)
			ledgerCount(t, f, "inventory_movements", 0)
			inventoryReplay(t, f, op.Payload.VersionID, "DISABLED")
		}
	}
}

func TestInventoryOpeningReviewRejectsUnsafeInput(t *testing.T) {
	f := newAPI(t)
	ctx := context.Background()
	opening := inventory.OpeningInput{CommodityID: ident(6), GradeID: ident(7), Grams: 1, Reason: "test count"}
	if _, e := inventory.DryRun(ctx, f.pool, ident(1), []inventory.OpeningInput{opening, opening}); !errors.Is(e, inventory.ErrQuantity) {
		t.Fatal("duplicate opening", e)
	}
	a := inventoryApproval(t, f, 1)
	a.Plan.Digest = fmt.Sprintf("%064d", 0)
	if e := inventory.Activate(ctx, f.pool, a); e == nil {
		t.Fatal("unreviewed digest")
	}
	// Even recomputing a digest cannot turn fractional opening grams into integers.
	var canonical string
	if e := f.pool.QueryRow(ctx, `SELECT inventory_plan($1,jsonb_build_array(jsonb_build_object('commodity_id',$2::text,'grade_id',$3::text,'grams',1.5,'reason','fraction')))::text`, ident(1), ident(6), ident(7)).Scan(&canonical); e != nil {
		t.Fatal(e)
	}
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO inventory_cutovers(business_id,id,policy,approved_by,operator_reference,approval_reference,reason,plan,approved_digest) VALUES('%s','%s','OPENING','%s','test','test','test','%s',encode(sha256(convert_to(('%s'::jsonb)::text,'UTF8')),'hex'))`, ident(1), weighing.NewID(), f.owner.UserID, canonical, canonical))
	ledgerCount(t, f, "inventory_cutovers", 0)
	ledgerCount(t, f, "inventory_sources", 0)
}
