//go:build integration

package purchase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	"lame.local/backend/internal/supplierledger"
	"lame.local/backend/internal/weighing"
)

func ledgerApproval(t *testing.T, f *apiFixture, policy supplierledger.Policy, openings []supplierledger.OpeningInput) supplierledger.Approval {
	t.Helper()
	r, err := supplierledger.DryRun(context.Background(), f.pool, ident(1), policy, openings)
	if err != nil {
		t.Fatal(err)
	}
	return supplierledger.Approval{BusinessID: ident(1), CutoverID: weighing.NewID(), Digest: r.Digest, OwnerID: f.owner.UserID, Operator: "test-only-operator", Reference: "disposable-owner-approval", Reason: "test reconciliation", Policy: policy, Openings: openings}
}
func activateLedger(t *testing.T, f *apiFixture, a supplierledger.Approval) {
	t.Helper()
	if err := supplierledger.Activate(context.Background(), f.pool, a); err != nil {
		t.Fatal(err)
	}
	var canonical string
	if err := f.pool.QueryRow(context.Background(), `SELECT supplier_cutover_canonical($1)`, ident(1)).Scan(&canonical); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(canonical))
	if hex.EncodeToString(hash[:]) != a.Digest {
		t.Fatal("Go/PostgreSQL cutover canonical mismatch")
	}
}
func ledgerCount(t *testing.T, f *apiFixture, table string, want int) {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != want {
		t.Fatal(table, n, want, err)
	}
}
func ledgerPosition(t *testing.T, f *apiFixture, want supplierledger.Position) {
	t.Helper()
	got, err := supplierledger.ReadPosition(context.Background(), f.pool, ident(1), ident(3))
	if err != nil || got != want {
		t.Fatal(got, want, err)
	}
}
func replayFinancial(t *testing.T, f *apiFixture, version, want string) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	got, err := supplierledger.PostPurchase(ctx, tx, ident(1), version)
	if err != nil || got != want {
		t.Fatal(got, want, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// Recreate the M5 canonical commercial example through the unchanged weighing
// and purchase APIs: 22 x 49,200 g at 8,000/kg plus 1,000 g at 500/kg.
func ledgerExample(t *testing.T, f *apiFixture) (Operation, Receipt, string) {
	t.Helper()
	session := weighing.NewID()
	rev := int64(0)
	entries := []string{}
	send := func(kind, entity string, p weighing.Payload) {
		op := weighing.Operation{OperationID: weighing.NewID(), BusinessID: ident(1), DeviceID: ident(20), EntityID: entity, SessionID: session, BaseRevision: rev, Kind: kind, OccurredAt: time.Now().UTC(), Payload: p}
		status, raw := f.request("POST", "/v1/weighing/operations", f.fieldToken, op)
		if status != 200 {
			t.Fatalf("weighing %d %s", status, raw)
		}
		var receipt weighing.Receipt
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		rev = receipt.Revision
	}
	send("session.create", session, weighing.Payload{SupplierID: ident(3)})
	for n := int32(1); n <= 23; n++ {
		id := weighing.NewID()
		entries = append(entries, id)
		gross, tare := int64(51400), int64(2200)
		if n == 23 {
			gross, tare = 1000, 0
		}
		send("entry.add", id, weighing.Payload{SequenceNumber: n, CommodityID: ident(6), GradeID: ident(7), GrossWeightGrams: gross, TareWeightGrams: tare, NetWeightGrams: gross - tare})
	}
	send("session.review", session, weighing.Payload{})
	send("session.finalize", session, weighing.Payload{})
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	source, err := liveSource(ctx, tx, ident(1), session)
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.sourceRevision = rev
	f.sourceID = weighing.NewID()
	f.purchaseID = weighing.NewID()
	f.hash = source.Hash()
	f.send(f.op("purchase.create", Payload{SessionID: session, SourceHash: f.hash, HashVersion: "weighing-source-v1"}), "")
	segment := weighing.NewID()
	f.line(segment, entries[:22], "8000", "FINAL")
	f.line(weighing.NewID(), entries[22:], "500", "FINAL")
	op, receipt := f.finalize(f.review())
	if receipt.Total == nil || *receipt.Total != 8659700 {
		t.Fatal(receipt)
	}
	return op, receipt, segment
}
func ledgerPriceAdjustment(t *testing.T, f *apiFixture, base Receipt, segment string, rate int64) (Operation, Receipt) {
	t.Helper()
	adj := weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "PRICE", Reason: "explicit negotiated correction"}), "")
	var previous string
	if err := f.pool.QueryRow(context.Background(), `SELECT price_version_id::text FROM purchase_version_lines WHERE business_id=$1 AND version_id=$2 AND segment_id=$3`, ident(1), base.VersionID, segment).Scan(&previous); err != nil {
		t.Fatal(err)
	}
	f.send(f.op("purchase.adjustment.price.set", Payload{AdjustmentID: adj, SegmentID: segment, PriceID: weighing.NewID(), Predecessor: &previous, Status: "FINAL", UnitPrice: json.RawMessage(fmt.Sprint(rate)), Reason: "explicit negotiated correction"}), "")
	review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
	op := f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	return op, f.send(op, "")
}
func canonicalVersion(t *testing.T, f *apiFixture, version string) string {
	t.Helper()
	var raw, digest string
	if err := f.pool.QueryRow(context.Background(), `SELECT purchase_review_canonical(business_id,id),review_hash FROM purchase_versions WHERE business_id=$1 AND id=$2`, ident(1), version).Scan(&raw, &digest); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(raw))
	if hex.EncodeToString(hash[:]) != digest {
		t.Fatal("original canonical purchase hash mismatch")
	}
	return raw
}

func TestSupplierLedgerAcceptedHistoryExactlyOnce(t *testing.T) {
	f := newAPI(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.Backfill, nil))
	op, base, segment := ledgerExample(t, f)
	canonical := canonicalVersion(t, f, base.VersionID)
	ledgerPosition(t, f, supplierledger.Position{Payable: 8659700, Net: 8659700})
	_, positive := ledgerPriceAdjustment(t, f, base, segment, 9000)
	if positive.Delta == nil || *positive.Delta != 1082400 {
		t.Fatal(positive)
	}
	ledgerPosition(t, f, supplierledger.Position{Payable: 9742100, Net: 9742100})
	_, negative := ledgerPriceAdjustment(t, f, positive, segment, 8000)
	if negative.Delta == nil || *negative.Delta != -1082400 {
		t.Fatal(negative)
	}
	zeroOp, zero := ledgerPriceAdjustment(t, f, negative, segment, 8000)
	if zero.Delta == nil || *zero.Delta != 0 {
		t.Fatal(zero)
	}
	for _, replay := range []Operation{op, zeroOp, op, zeroOp} {
		status, raw := f.request("POST", "/v1/purchases/operations", f.token, replay)
		if status != 200 {
			t.Fatal(status, string(raw))
		}
	}
	ledgerCount(t, f, "supplier_financial_effects", 4)
	ledgerCount(t, f, "supplier_ledger_entries", 3)
	ledgerPosition(t, f, supplierledger.Position{Payable: 8659700, Net: 8659700})
	if canonicalVersion(t, f, base.VersionID) != canonical {
		t.Fatal("original purchase rewritten")
	}
	// Different transactions/retries share financial identity, not transport IDs.
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for range 12 {
		wg.Go(func() {
			ctx := context.Background()
			tx, err := f.pool.Begin(ctx)
			if err != nil {
				failures <- err
				return
			}
			defer tx.Rollback(ctx)
			outcome, err := supplierledger.PostPurchase(ctx, tx, ident(1), base.VersionID)
			if err == nil && outcome != "ALREADY_POSTED" {
				err = fmt.Errorf("outcome %s", outcome)
			}
			if err == nil {
				err = tx.Commit(ctx)
			}
			failures <- err
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	ledgerCount(t, f, "supplier_ledger_entries", 3)
	for _, table := range []string{"supplier_financial_cutovers", "supplier_financial_history", "supplier_opening_positions", "supplier_financial_effects", "supplier_ledger_entries"} {
		if table != "supplier_financial_history" && table != "supplier_opening_positions" {
			expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
			expectConstraint(t, f.pool, "DELETE FROM "+table)
		}
		expectConstraint(t, f.pool, "TRUNCATE "+table+" CASCADE")
	}
}

func TestSupplierLedgerCutoverPoliciesAndDisabledReplay(t *testing.T) {
	for _, policy := range []supplierledger.Policy{supplierledger.Backfill, supplierledger.OpeningPolicy} {
		t.Run(string(policy), func(t *testing.T) {
			f := newAPI(t)
			op, base, segment := ledgerExample(t, f)
			_, adjust := ledgerPriceAdjustment(t, f, base, segment, 9000)
			ledgerCount(t, f, "supplier_financial_effects", 0)
			replayFinancial(t, f, base.VersionID, "DISABLED")
			var openings []supplierledger.OpeningInput
			if policy == supplierledger.OpeningPolicy {
				openings = []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: 1000000, Advance: 200000, Reason: "Signed paper-book reconciliation"}}
			}
			r, err := supplierledger.DryRun(context.Background(), f.pool, ident(1), policy, openings)
			if err != nil || len(r.Versions) != 2 || r.Suppliers[0].HistoricalPurchaseValue != 9742100 {
				t.Fatal(r, err)
			}
			ledgerCount(t, f, "supplier_financial_cutovers", 0)
			ledgerCount(t, f, "supplier_ledger_entries", 0)
			a := ledgerApproval(t, f, policy, openings)
			wrong := a
			wrong.Digest = fmt.Sprintf("%064d", 0)
			if err = supplierledger.Activate(context.Background(), f.pool, wrong); !errors.Is(err, supplierledger.ErrCutover) {
				t.Fatal(err)
			}
			ledgerCount(t, f, "supplier_financial_cutovers", 0)
			activateLedger(t, f, a)
			if err = supplierledger.Activate(context.Background(), f.pool, a); !errors.Is(err, supplierledger.ErrCutover) {
				t.Fatal("second cutover", err)
			}
			want := int64(9742100)
			advance := int64(0)
			outcome := "ALREADY_POSTED"
			if policy == supplierledger.OpeningPolicy {
				want = 1000000
				advance = 200000
				outcome = "EXCLUDED"
			}
			ledgerPosition(t, f, supplierledger.Position{Payable: want, AvailableAdvance: advance, Net: want - advance})
			replayFinancial(t, f, base.VersionID, outcome)
			replayFinancial(t, f, adjust.VersionID, outcome)
			if status, raw := f.request("POST", "/v1/purchases/operations", f.token, op); status != 200 {
				t.Fatal(status, string(raw))
			}
			// A new adjustment after opening posts only its delta, not the historical base.
			_, next := ledgerPriceAdjustment(t, f, adjust, segment, 8000)
			if *next.Delta != -1082400 {
				t.Fatal(next)
			}
			ledgerPosition(t, f, supplierledger.Position{Payable: want - 1082400, AvailableAdvance: advance, Net: want - 1082400 - advance})
			for _, table := range []string{"supplier_financial_history", "supplier_opening_positions"} {
				if table == "supplier_opening_positions" && policy == supplierledger.Backfill {
					continue
				}
				expectConstraint(t, f.pool, "UPDATE "+table+" SET business_id=business_id")
				expectConstraint(t, f.pool, "DELETE FROM "+table)
			}
			b, err := os.ReadFile("../../migrations/000007_supplier_ledger.down.sql")
			if err != nil {
				t.Fatal(err)
			}
			expectConstraint(t, f.pool, string(b))
		})
	}
}

// These are database/domain foundations only. There is no payment command/API.
func financialSQL(kind, id, supplier, actor string, payable, advance int64, referenceKind, referenceID string) string {
	refKind, refID := "NULL", "NULL"
	if referenceID != "" {
		refKind = "'" + referenceKind + "'"
		refID = "'" + referenceID + "'"
	}
	return fmt.Sprintf(`INSERT INTO supplier_financial_effects(business_id,kind,source_id,operation_id,supplier_id,payable_delta,advance_delta,actor_id,reason,advance_kind,advance_source_id) VALUES('%s','%s','%s','%s','%s',%d,%d,'%s','disposable financial test',%s,%s)`, ident(1), kind, id, id, supplier, payable, advance, actor, refKind, refID)
}
func TestSupplierLedgerAdvancePaymentTenancyOverflow(t *testing.T) {
	f := newAPI(t)
	expectConstraint(t, f.pool, financialSQL("PAYMENT", weighing.NewID(), ident(3), f.owner.UserID, -1, 0, "", ""))
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: 1000, Reason: "audited opening"}}))
	advance := weighing.NewID()
	application := weighing.NewID()
	mustTransaction(t, f.pool, financialSQL("ADVANCE", advance, ident(3), f.owner.UserID, 0, 500, "", ""))
	apply := financialSQL("ADVANCE_APPLICATION", application, ident(3), f.owner.UserID, -300, -300, "ADVANCE", advance)
	mustTransaction(t, f.pool, apply)
	ledgerPosition(t, f, supplierledger.Position{Payable: 700, AvailableAdvance: 200, Net: 500})
	expectConstraint(t, f.pool, apply)
	expectConstraint(t, f.pool, financialSQL("ADVANCE_APPLICATION", weighing.NewID(), ident(3), f.owner.UserID, -201, -201, "ADVANCE", advance))
	mustTransaction(t, f.pool, financialSQL("PAYMENT", weighing.NewID(), ident(3), f.owner.UserID, -1000, 0, "", ""))
	ledgerPosition(t, f, supplierledger.Position{Payable: -300, AvailableAdvance: 200, Net: -500})
	expectConstraint(t, f.pool, financialSQL("ADVANCE_APPLICATION", weighing.NewID(), ident(3), f.owner.UserID, -1, -1, "ADVANCE", advance))
	expectConstraint(t, f.pool, financialSQL("ADVANCE", weighing.NewID(), ident(3), f.owner.UserID, 0, math.MaxInt64, "", ""))
	expectConstraint(t, f.pool, financialSQL("PAYMENT", weighing.NewID(), ident(3), f.owner.UserID, math.MinInt64, 0, "", ""))
	expectConstraint(t, f.pool, financialSQL("ADVANCE", weighing.NewID(), ident(6), f.owner.UserID, 0, 1, "", ""))
	expectConstraint(t, f.pool, financialSQL("ADVANCE", weighing.NewID(), ident(3), ident(21), 0, 1, "", "")) // FIELD_WORKER
	other := ident(999)
	execSQL(t, f.pool, fmt.Sprintf(`INSERT INTO businesses(id,name) VALUES('%s','other'); INSERT INTO memberships(business_id,user_id,role) VALUES('%s','%s','OWNER'); INSERT INTO weighing_catalog(business_id,id,kind,name,revision,created_at,updated_at) VALUES('%s','%s','SUPPLIER','other',1,now(),now())`, other, other, f.owner.UserID, other, ident(998)))
	expectConstraint(t, f.pool, financialSQL("ADVANCE", weighing.NewID(), ident(998), f.owner.UserID, 0, 1, "", ""))
	otherPosition, err := supplierledger.ReadPosition(context.Background(), f.pool, other, ident(3))
	if err != nil || otherPosition != (supplierledger.Position{}) {
		t.Fatal("tenant leak", otherPosition, err)
	}
	// Legs cannot be appended to a previously sealed source or forged independently.
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO supplier_ledger_entries(business_id,kind,source_id,supplier_id,account,amount_rupiah) VALUES('%s','ADVANCE','%s','%s','PAYABLE',1)`, ident(1), advance, ident(3)))
	ledgerPosition(t, f, supplierledger.Position{Payable: -300, AvailableAdvance: 200, Net: -500})
}

func TestSupplierLedgerStaleCutoverAndAtomicFailure(t *testing.T) {
	f := newAPI(t)
	approval := ledgerApproval(t, f, supplierledger.Backfill, nil)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	if err := supplierledger.Activate(context.Background(), f.pool, approval); !errors.Is(err, supplierledger.ErrCutover) {
		t.Fatal("stale manifest accepted", err)
	}
	if _, err := supplierledger.DryRun(context.Background(), f.pool, ident(1), supplierledger.OpeningPolicy, nil); !errors.Is(err, supplierledger.ErrCutover) {
		t.Fatal("historical supplier omitted", err)
	}
	if _, err := supplierledger.DryRun(context.Background(), f.pool, ident(1), supplierledger.Backfill, []supplierledger.OpeningInput{{SupplierID: ident(3)}}); !errors.Is(err, supplierledger.ErrCutover) {
		t.Fatal("mixed policies", err)
	}
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.OpeningPolicy, []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: math.MaxInt64, Reason: "boundary test"}}))
	f.correction(50000, false)
	source := weighing.NewID()
	adj := weighing.NewID()
	f.send(f.op("purchase.adjustment.create", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, SourceID: source, SourceHash: f.hash, HashVersion: "weighing-source-v1", AdjustmentKind: "WEIGHING", Reason: "test delta overflow"}), "")
	f.sourceID = source
	review := f.send(f.op("purchase.adjustment.review", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID}), "")
	op := f.op("purchase.adjustment.apply", Payload{AdjustmentID: adj, BaseVersionID: base.VersionID, ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	f.send(op, "AMOUNT_OVERFLOW")
	ledgerCount(t, f, "purchase_versions", 1)
	ledgerCount(t, f, "supplier_financial_effects", 1)
	var receipts int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM purchase_operations WHERE business_id=$1 AND operation_id=$2`, ident(1), op.OperationID).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatal("receipt committed without ledger", receipts, err)
	}
	ledgerPosition(t, f, supplierledger.Position{Payable: math.MaxInt64, Net: math.MaxInt64})
}

func TestSupplierLedgerConcurrentFirstFinalization(t *testing.T) {
	f := newAPI(t)
	activateLedger(t, f, ledgerApproval(t, f, supplierledger.Backfill, nil))
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	review := f.review()
	op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for range 12 {
		wg.Go(func() {
			r, err := (Service{f.pool}).Apply(context.Background(), f.token, op)
			if err == nil && r.VersionID != op.Payload.VersionID {
				err = fmt.Errorf("different receipt")
			}
			failures <- err
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	ledgerCount(t, f, "purchase_versions", 1)
	ledgerCount(t, f, "supplier_financial_effects", 1)
	ledgerCount(t, f, "supplier_ledger_entries", 1)
	ledgerPosition(t, f, supplierledger.Position{Payable: 50200, Net: 50200})
}

func TestSupplierLedgerActivationRacesFinalization(t *testing.T) {
	for range 4 {
		f := newAPI(t)
		f.create()
		f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
		review := f.review()
		a := ledgerApproval(t, f, supplierledger.Backfill, nil)
		op := f.op("purchase.finalize", Payload{ReviewDigest: review.ReviewDigest, RoundingPolicy: RoundingPolicy, VersionID: weighing.NewID()})
		start := make(chan struct{})
		approved := make(chan error, 1)
		accepted := make(chan error, 1)
		go func() { <-start; approved <- supplierledger.Activate(context.Background(), f.pool, a) }()
		go func() { <-start; _, err := (Service{f.pool}).Apply(context.Background(), f.token, op); accepted <- err }()
		close(start)
		activationErr := <-approved
		if err := <-accepted; err != nil {
			t.Fatal(err)
		}
		if activationErr == nil {
			ledgerCount(t, f, "supplier_financial_effects", 1)
		} else if errors.Is(activationErr, supplierledger.ErrCutover) {
			ledgerCount(t, f, "supplier_financial_effects", 0)
			ledgerCount(t, f, "supplier_financial_cutovers", 0)
		} else {
			t.Fatal(activationErr)
		}
		ledgerCount(t, f, "purchase_versions", 1)
	}
}

func TestSupplierLedgerRawCutoverCannotBypassManifest(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	// Even a matching digest of an empty manifest cannot omit committed history.
	empty := fmt.Sprintf("supplier-cutover-v1\n%s\nBACKFILL\n", ident(1))
	hash := sha256.Sum256([]byte(empty))
	sql := fmt.Sprintf(`INSERT INTO supplier_financial_cutovers(business_id,id,state,policy,approved_digest,approved_by,operator_reference,approval_reference,reason) VALUES('%s','%s','PREPARED','BACKFILL','%s','%s','test','test','test'); UPDATE supplier_financial_cutovers SET state='ACTIVE';`, ident(1), weighing.NewID(), hex.EncodeToString(hash[:]), f.owner.UserID)
	expectConstraint(t, f.pool, sql)
	ledgerCount(t, f, "supplier_financial_cutovers", 0)
	openings := []supplierledger.OpeningInput{{SupplierID: ident(3), Payable: 0, Advance: 500, Reason: "Explicit zero payable; kasbon dari buku"}}
	a := ledgerApproval(t, f, supplierledger.OpeningPolicy, openings)
	wrong := a
	wrong.OwnerID = ident(21)
	if err := supplierledger.Activate(context.Background(), f.pool, wrong); err == nil {
		t.Fatal("FIELD_WORKER approved cutover")
	}
	if _, err := supplierledger.DryRun(context.Background(), f.pool, ident(1), supplierledger.OpeningPolicy, append(openings, openings[0])); !errors.Is(err, supplierledger.ErrCutover) {
		t.Fatal("duplicate opening", err)
	}
	activateLedger(t, f, a)
	ledgerCount(t, f, "supplier_ledger_entries", 1)
	replayFinancial(t, f, base.VersionID, "EXCLUDED")
	// Direct source insertion must not bypass opening exclusion.
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO supplier_financial_effects(business_id,kind,source_id,operation_id,supplier_id,purchase_version_id,payable_delta,advance_delta,actor_id,reason) VALUES('%s','PURCHASE_BASE','%s','%s','%s','%s',50200,0,'%s','test')`, ident(1), base.VersionID, base.VersionID, ident(3), base.VersionID, f.owner.UserID))
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO supplier_financial_history(business_id,version_id,cutover_id) VALUES('%s','%s','%s')`, ident(1), base.VersionID, a.CutoverID))
	expectConstraint(t, f.pool, fmt.Sprintf(`INSERT INTO supplier_opening_positions(business_id,supplier_id,cutover_id,payable_rupiah,advance_rupiah,reason) VALUES('%s','%s','%s',100,0,'late')`, ident(1), ident(3), a.CutoverID))
	ledgerPosition(t, f, supplierledger.Position{AvailableAdvance: 500, Net: -500})
}

func TestSupplierLedgerMigrationPreservesDisabledHistory(t *testing.T) {
	f := newAPI(t)
	f.create()
	f.line(ident(10), []string{ident(4), ident(5)}, "1000", "FINAL")
	_, base := f.finalize(f.review())
	canonical := canonicalVersion(t, f, base.VersionID)
	ledgerCount(t, f, "supplier_financial_cutovers", 0)
	ledgerCount(t, f, "supplier_financial_effects", 0)
	migration(t, f.pool, "000008_supplier_finance_api.down.sql")
	migration(t, f.pool, "000007_supplier_ledger.down.sql")
	migration(t, f.pool, "000007_supplier_ledger.up.sql")
	migration(t, f.pool, "000008_supplier_finance_api.up.sql")
	if canonicalVersion(t, f, base.VersionID) != canonical {
		t.Fatal("migration rewrote purchase")
	}
	ledgerCount(t, f, "supplier_financial_effects", 0)
	replayFinancial(t, f, base.VersionID, "DISABLED")
	ctx := context.Background()
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = supplierledger.PostPurchase(ctx, tx, ident(888), base.VersionID); err == nil {
		t.Fatal("foreign business source accepted")
	}
}
