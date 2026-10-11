package purchase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/platform/dbgen"
	"lame.local/backend/internal/weighing"
	"strings"
	"time"
)

func (s Service) Apply(ctx context.Context, token string, op Operation) (Receipt, error) {
	var receipt Receipt
	if e := op.validate(); e != nil {
		return receipt, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return receipt, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token)
	if e != nil {
		return receipt, e
	}
	if a.BusinessID != op.BusinessID || a.DeviceID != op.DeviceID {
		return receipt, fail("FORBIDDEN")
	}
	encoded, e := json.Marshal(op)
	if e != nil {
		return receipt, e
	}
	hash := sha256.Sum256(encoded)
	prior, e := dbgen.New(tx).GetPurchaseOperation(ctx, dbgen.GetPurchaseOperationParams{BusinessID: weighing.UUID(a.BusinessID), OperationID: weighing.UUID(op.OperationID)})
	if e == nil {
		if !bytes.Equal(hash[:], prior.RequestHash) || a.DeviceID != prior.DeviceID {
			return receipt, fail("OPERATION_REUSED")
		}
		e = json.Unmarshal(prior.Result, &receipt)
		if e != nil {
			return receipt, e
		}
		return receipt, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return receipt, e
	}
	var h stored
	if op.Kind == "purchase.create" {
		h, e = create(ctx, tx, a, op)
	} else {
		h, e = load(ctx, tx, a.BusinessID, op.PurchaseID)
	}
	if e != nil {
		return receipt, e
	}
	receipt = Receipt{OperationID: op.OperationID, PurchaseID: op.PurchaseID, EntityID: op.PurchaseID, AcceptedAt: time.Now().UTC()}
	if op.Kind != "purchase.create" {
		if h.p.deviceID != a.DeviceID {
			return receipt, fail("DEVICE_NOT_OWNER")
		}
		if e = h.p.check(op.BaseRevision); e != nil {
			return receipt, e
		}
		e = mutate(ctx, tx, a, op, &h, &receipt)
		if e != nil {
			return receipt, e
		}
		if e = saveHeader(ctx, tx, a, h); e != nil {
			return receipt, e
		}
	}
	receipt.Revision = h.p.revision
	receipt.State = h.p.state
	receipt.SourceRevision = h.p.source.Revision()
	if h.p.pending != nil {
		receipt.SourceRevision = h.p.pending.source.Revision()
	}
	result, e := json.Marshal(receipt)
	if e != nil {
		return receipt, e
	}
	refs, _ := json.Marshal(map[string]any{"source_version_id": op.Payload.SourceID, "segment_id": op.Payload.SegmentID, "price_version_id": op.Payload.PriceID, "adjustment_id": op.Payload.AdjustmentID, "commercial_version_id": receipt.VersionID, "review_digest": receipt.ReviewDigest})
	_, e = tx.Exec(ctx, `INSERT INTO purchase_operations(business_id,operation_id,purchase_id,device_id,request_hash,result,accepted_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, a.BusinessID, op.OperationID, op.PurchaseID, a.DeviceID, hash[:], result, receipt.AcceptedAt)
	if e != nil {
		return receipt, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO purchase_audit_events(business_id,id,purchase_id,revision,command,reason,user_id,device_id,occurred_at,accepted_at,references_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, a.BusinessID, op.OperationID, op.PurchaseID, h.p.revision, op.Kind, op.Payload.Reason, a.UserID, a.DeviceID, op.OccurredAt, receipt.AcceptedAt, refs)
	if e != nil {
		return receipt, e
	}
	// Long source copies cannot commit using a grant that expired during processing.
	var valid bool
	e = tx.QueryRow(ctx, `SELECT expires_at>clock_timestamp() FROM purchase_device_grants WHERE business_id=$1 AND device_id=$2`, a.BusinessID, a.DeviceID).Scan(&valid)
	if e != nil {
		return receipt, e
	}
	if !valid {
		return receipt, fail("FORBIDDEN")
	}
	return receipt, tx.Commit(ctx)
}
func validateLive(ctx context.Context, tx pgx.Tx, b, session string, p Payload) (Source, error) {
	if p.Dependency != nil {
		var rev int64
		var entity string
		e := tx.QueryRow(ctx, `SELECT (result->>'revision')::bigint,result->>'entity_id' FROM weighing_operations WHERE business_id=$1 AND operation_id=$2`, b, *p.Dependency).Scan(&rev, &entity)
		if errors.Is(e, pgx.ErrNoRows) {
			return Source{}, fail("DEPENDENCY_PENDING")
		}
		if e != nil {
			return Source{}, e
		}
		if rev != p.SourceRevision {
			return Source{}, ErrSource
		}
		if entity != session {
			var belongs bool
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM weighing_entries WHERE business_id=$1 AND session_id=$2 AND id=$3 AND revision=$4 UNION ALL SELECT 1 FROM weighing_corrections WHERE business_id=$1 AND session_id=$2 AND id=$3 AND revision=$4)`, b, session, entity, rev).Scan(&belongs)
			if e != nil {
				return Source{}, e
			}
			if !belongs {
				return Source{}, ErrSource
			}
		}
	}
	src, e := liveSource(ctx, tx, b, session)
	if e != nil {
		return src, e
	}
	if src.Revision() != p.SourceRevision {
		return src, ErrSourceChanged
	}
	return src, nil
}
func create(ctx context.Context, tx pgx.Tx, a Access, op Operation) (stored, error) {
	var h stored
	p := op.Payload
	if op.BaseRevision != 0 || p.SessionID == "" {
		return h, ErrStale
	}
	var existing string
	e := tx.QueryRow(ctx, `SELECT id::text FROM purchases WHERE business_id=$1 AND (weighing_session_id=$2 OR id=$3)`, a.BusinessID, p.SessionID, op.PurchaseID).Scan(&existing)
	if e == nil {
		return h, &Fault{"PURCHASE_ALREADY_EXISTS", map[string]string{"purchase_id": existing}}
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return h, e
	}
	src, e := validateLive(ctx, tx, a.BusinessID, p.SessionID, p)
	if e != nil {
		return h, e
	}
	if src.Hash() != p.SourceHash {
		return h, ErrSource
	}
	h.p, e = NewPurchase(op.PurchaseID, a.DeviceID, src)
	if e != nil {
		return h, e
	}
	h.sessionID = p.SessionID
	h.sourceID = p.SourceID
	_, e = tx.Exec(ctx, `INSERT INTO purchases(business_id,id,weighing_session_id,supplier_id,device_id,user_id,state,revision,source_version_id) VALUES($1,$2,$3,$4,$5,$6,'DRAFT',1,$7)`, a.BusinessID, op.PurchaseID, p.SessionID, src.input.SupplierID, a.DeviceID, a.UserID, p.SourceID)
	if e != nil {
		return h, e
	}
	return h, importSource(ctx, tx, a.BusinessID, op.PurchaseID, p.SourceID, src)
}
func mutate(ctx context.Context, tx pgx.Tx, a Access, op Operation, h *stored, r *Receipt) error {
	p := op.Payload
	b := a.BusinessID
	id := op.PurchaseID
	live, e := validateLive(ctx, tx, b, h.sessionID, p)
	if e != nil {
		return e
	}
	isAdj := strings.HasPrefix(op.Kind, "purchase.adjustment.")
	creatingAdj := op.Kind == "purchase.adjustment.create"
	if isAdj && !creatingAdj {
		if h.p.pending == nil || h.p.pending.id != p.AdjustmentID {
			return ErrState
		}
		if p.SourceID != h.adjustmentSourceID || (op.Kind != "purchase.adjustment.cancel" && live.Revision() != h.p.pending.source.Revision()) {
			return ErrSourceChanged
		}
		if (op.Kind == "purchase.adjustment.review" || op.Kind == "purchase.adjustment.apply") && p.BaseVersionID != h.p.pending.base {
			return ErrStale
		}
	} else if !creatingAdj && op.Kind != "purchase.source.refresh" {
		if p.SourceID != h.sourceID || (op.Kind != "purchase.cancel" && op.Kind != "purchase.reopen" && live.Revision() != h.p.source.Revision()) {
			return ErrSourceChanged
		}
	}
	adj := ""
	if isAdj {
		adj = p.AdjustmentID
		r.EntityID = adj
	}
	switch op.Kind {
	case "purchase.segment.create", "purchase.entries.assign", "purchase.price.set", "purchase.adjustment.segment.create", "purchase.adjustment.entries.assign", "purchase.adjustment.price.set":
		if isAdj {
			h.p, e = h.p.EditAdjustment(op.BaseRevision)
		} else {
			h.p, e = h.p.Edit(op.BaseRevision, h.p.source)
		}
		if e != nil {
			return e
		}
		if strings.HasSuffix(op.Kind, "segment.create") {
			e = createSegment(ctx, tx, a, id, adj, p)
			r.EntityID = p.SegmentID
		}
		if strings.HasSuffix(op.Kind, "entries.assign") {
			e = assignEntries(ctx, tx, b, id, adj, p)
			r.EntityID = p.SegmentID
		}
		if strings.HasSuffix(op.Kind, "price.set") {
			e = setPrice(ctx, tx, a, id, adj, p)
			r.EntityID = p.SegmentID
		}
		if e != nil {
			return e
		}
		if isAdj {
			_, e = tx.Exec(ctx, `UPDATE purchase_adjustments SET state='DRAFT',review_hash=NULL,reviewed_revision=NULL WHERE business_id=$1 AND id=$2`, b, adj)
		}
	case "purchase.source.refresh":
		if live.Hash() != p.SourceHash {
			return ErrSource
		}
		h.p, e = h.p.Edit(op.BaseRevision, live)
		if e != nil {
			return e
		}
		if p.SourceID == h.sourceID {
			return ErrSource
		}
		if e = importSource(ctx, tx, b, id, p.SourceID, live); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `DELETE FROM purchase_entry_assignments WHERE business_id=$1 AND purchase_id=$2`, b, id)
		h.sourceID = p.SourceID
	case "purchase.review", "purchase.adjustment.review":
		ss, err := segments(ctx, tx, b, id, adj)
		if err != nil {
			return err
		}
		if isAdj {
			h.p, e = h.p.ReviewAdjustment(op.BaseRevision, live.Revision(), ss)
		} else {
			h.p, e = h.p.ReviewDraft(op.BaseRevision, live.Revision(), ss)
		}
		if e != nil {
			return e
		}
		review := h.p.review
		if isAdj {
			review = h.p.pending.review
			_, e = tx.Exec(ctx, `UPDATE purchase_adjustments SET state='REVIEW',reviewed_revision=$3,review_hash=$4 WHERE business_id=$1 AND id=$2`, b, adj, h.p.revision, review.hash)
		}
		r.ReviewDigest = review.hash
		r.Total = &review.total
		r.Subtotal = &review.total
	case "purchase.finalize":
		h.p, e = h.p.Finalize(op.BaseRevision, live.Revision(), p.ReviewDigest, p.VersionID)
		if e != nil {
			return e
		}
		v := h.p.versions[0]
		e = saveVersion(ctx, tx, a, h.p, h.sourceID, "BASE_FINAL", v, "")
		h.finalID = v.id
		h.latestID = v.id
		r.VersionID = v.id
		r.Total = &v.review.total
		r.Subtotal = &v.review.total
	case "purchase.cancel":
		h.p, e = h.p.Cancel(op.BaseRevision, p.Reason)
		h.reason = p.Reason
	case "purchase.reopen":
		h.p, e = h.p.Reopen(op.BaseRevision, p.Reason)
		h.reason = p.Reason
	case "purchase.adjustment.create":
		if p.BaseVersionID != h.latestID || live.Hash() != p.SourceHash {
			return ErrSource
		}
		if p.AdjustmentKind == "PRICE" && live.Revision() != h.p.source.Revision() {
			return ErrSourceChanged
		}
		h.p, e = h.p.StartAdjustment(op.BaseRevision, adj, p.AdjustmentKind, p.Reason, live)
		if e != nil {
			return e
		}
		if live.Revision() == h.p.source.Revision() {
			if p.SourceID != h.sourceID {
				return ErrSource
			}
		} else {
			if e = ensureSource(ctx, tx, b, id, p.SourceID, live); e != nil {
				return e
			}
		}
		h.adjustmentSourceID = p.SourceID
		_, e = tx.Exec(ctx, `INSERT INTO purchase_adjustments(business_id,purchase_id,id,base_version_id,source_version_id,kind,reason,state) VALUES($1,$2,$3,$4,$5,$6,$7,'DRAFT')`, b, id, adj, p.BaseVersionID, p.SourceID, p.AdjustmentKind, p.Reason)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO purchase_adjustment_lines SELECT business_id,purchase_id,$3,segment_id,price_version_id FROM purchase_version_lines WHERE business_id=$1 AND version_id=$2`, b, h.latestID, adj)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO purchase_adjustment_assignments SELECT v.business_id,v.purchase_id,$3,v.entry_id,$4,v.segment_id FROM purchase_version_entries v JOIN purchase_source_entries s ON s.business_id=v.business_id AND s.source_version_id=$4 AND s.entry_id=v.entry_id JOIN purchase_price_segments g ON g.business_id=v.business_id AND g.id=v.segment_id WHERE v.business_id=$1 AND v.version_id=$2 AND s.status='ACTIVE' AND (s.commodity_id,s.grade_id)=(g.commodity_id,g.grade_id)`, b, h.latestID, adj, p.SourceID)
	case "purchase.adjustment.cancel":
		h.p, e = h.p.CancelAdjustment(op.BaseRevision, p.Reason)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE purchase_adjustments SET state='CANCELED',review_hash=NULL,reviewed_revision=NULL WHERE business_id=$1 AND id=$2`, b, adj)
	case "purchase.adjustment.apply":
		kind := h.p.pending.kind
		h.p, e = h.p.ApplyAdjustment(op.BaseRevision, live.Revision(), p.ReviewDigest, p.VersionID)
		if e != nil {
			return e
		}
		v := h.p.versions[len(h.p.versions)-1]
		e = saveVersion(ctx, tx, a, h.p, h.adjustmentSourceID, "ADJUSTMENT", v, kind)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE purchase_adjustments SET state='APPLIED',resulting_version_id=$3 WHERE business_id=$1 AND id=$2`, b, adj, v.id)
		h.sourceID = h.adjustmentSourceID
		h.latestID = v.id
		r.VersionID = v.id
		r.Total = &v.review.total
		r.Subtotal = &v.review.total
		r.Delta = &v.delta
	default:
		return ErrState
	}
	return e
}
func saveHeader(ctx context.Context, tx pgx.Tx, a Access, h stored) error {
	var reviewed any = h.reviewed
	var hash any = nullableID(h.reviewHash)
	if h.p.state == Draft || h.p.state == Canceled {
		reviewed = nil
		hash = nil
	} else if h.p.review.hash != "" {
		reviewed = h.p.review.input.Revision
		hash = h.p.review.hash
	}
	_, e := tx.Exec(ctx, `UPDATE purchases SET state=$3,revision=$4,source_version_id=$5,reviewed_revision=$6,review_hash=$7,finalized_version_id=$8,latest_version_id=$9,finalized_at=CASE WHEN state='FINALIZED' THEN finalized_at WHEN $3='FINALIZED' THEN now() ELSE NULL END,reason=$10 WHERE business_id=$1 AND id=$2`, a.BusinessID, h.p.id, h.p.state, h.p.revision, h.sourceID, reviewed, hash, nullableID(h.finalID), nullableID(h.latestID), h.reason)
	return e
}
func createSegment(ctx context.Context, tx pgx.Tx, a Access, purchase, adj string, p Payload) error {
	_, e := tx.Exec(ctx, `INSERT INTO purchase_price_segments(business_id,purchase_id,id,commodity_id,grade_id,label) VALUES($1,$2,$3,$4,$5,$6)`, a.BusinessID, purchase, p.SegmentID, p.CommodityID, p.GradeID, p.Label)
	if e != nil {
		return e
	}
	if adj != "" {
		_, e = tx.Exec(ctx, `INSERT INTO purchase_adjustment_lines(business_id,purchase_id,adjustment_id,segment_id) VALUES($1,$2,$3,$4)`, a.BusinessID, purchase, adj, p.SegmentID)
	} else {
		_, e = tx.Exec(ctx, `INSERT INTO purchase_draft_lines(business_id,purchase_id,segment_id) VALUES($1,$2,$3)`, a.BusinessID, purchase, p.SegmentID)
	}
	return e
}
func assignEntries(ctx context.Context, tx pgx.Tx, b, purchase, adj string, p Payload) error {
	for _, id := range p.EntryIDs {
		var e error
		if adj != "" {
			_, e = tx.Exec(ctx, `INSERT INTO purchase_adjustment_assignments(business_id,purchase_id,adjustment_id,entry_id,source_version_id,segment_id) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(business_id,adjustment_id,entry_id) DO UPDATE SET source_version_id=excluded.source_version_id,segment_id=excluded.segment_id`, b, purchase, adj, id, p.SourceID, p.SegmentID)
		} else {
			_, e = tx.Exec(ctx, `INSERT INTO purchase_entry_assignments(business_id,purchase_id,entry_id,source_version_id,segment_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(business_id,purchase_id,entry_id) DO UPDATE SET source_version_id=excluded.source_version_id,segment_id=excluded.segment_id`, b, purchase, id, p.SourceID, p.SegmentID)
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func setPrice(ctx context.Context, tx pgx.Tx, a Access, purchase, adj string, p Payload) error {
	lines, _, col, key := draftTables(adj, purchase)
	var prior string
	e := tx.QueryRow(ctx, fmt.Sprintf(`SELECT coalesce(price_version_id::text,'') FROM %s WHERE business_id=$1 AND %s=$2 AND segment_id=$3`, lines, col), a.BusinessID, key, p.SegmentID).Scan(&prior)
	if e != nil {
		return e
	}
	requested := ""
	if p.Predecessor != nil {
		requested = *p.Predecessor
	}
	if prior != requested {
		return ErrStale
	}
	if prior != "" {
		if e = requiredReason(p.Reason); e != nil {
			return e
		}
	}
	price, e := p.price()
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO purchase_price_versions(business_id,purchase_id,id,segment_id,predecessor_id,status,unit_price_rupiah_per_kg,reason,zero_confirmed,user_id,device_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, a.BusinessID, purchase, p.PriceID, p.SegmentID, nullableID(prior), p.Status, price.rate, p.Reason, p.ZeroConfirmed, a.UserID, a.DeviceID)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET price_version_id=$4 WHERE business_id=$1 AND %s=$2 AND segment_id=$3`, lines, col), a.BusinessID, key, p.SegmentID, p.PriceID)
	return e
}
