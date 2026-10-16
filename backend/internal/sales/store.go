package sales

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/purchase"
)

// Store is internal only. Actor is a trusted caller identity, never a device claim.
// There is no HTTP registration or reuse of purchase/finance/inventory grants.
// A pool starts a transaction; an authorized outer pgx.Tx starts a savepoint.
// API callers retain the outer transaction for expiry checks and receipt commit.
type Store struct {
	Pool interface {
		Begin(context.Context) (pgx.Tx, error)
	}
}
type Change struct{ OperationID, ActorID, Reason string }

func (c Change) validate() error {
	if !validID(c.OperationID) || !validID(c.ActorID) || !textOK(c.Reason, 1000, true) {
		return ErrInvalid
	}
	return nil
}

type Receipt struct {
	EntityID    string
	Revision    int64
	OperationID string
}

func (s Store) begin(ctx context.Context, b, actor string) (pgx.Tx, error) {
	if !validID(b) || !validID(actor) {
		return nil, ErrInvalid
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, "SELECT sales_lock($1,$2)", b, actor); e != nil {
		_ = tx.Rollback(ctx)
		return nil, e
	}
	return tx, nil
}

// Customer.Revision is the expected prior revision (zero creates the identity).
func (s Store) SaveCustomer(ctx context.Context, c Customer, change Change) (Receipt, error) {
	if e := c.Validate(); e != nil {
		return Receipt{}, e
	}
	if e := change.validate(); e != nil {
		return Receipt{}, e
	}
	tx, e := s.begin(ctx, c.BusinessID, change.ActorID)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback(ctx)
	h := requestHash(struct {
		Customer Customer
		Change   Change
	}{c, change})
	var old Receipt
	var oldHash string
	e = tx.QueryRow(ctx, "SELECT customer_id::text,revision,request_hash FROM sales_customer_versions WHERE business_id=$1 AND operation_id=$2", c.BusinessID, change.OperationID).Scan(&old.EntityID, &old.Revision, &oldHash)
	if e == nil {
		if h != oldHash {
			return Receipt{}, ErrReused
		}
		old.OperationID = change.OperationID
		return old, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Receipt{}, e
	}
	if c.Revision == 0 {
		_, e = tx.Exec(ctx, "INSERT INTO sales_customers VALUES($1,$2)", c.BusinessID, c.ID)
		if e != nil {
			return Receipt{}, e
		}
	}
	next := int64(1)
	if c.Revision > 0 {
		next, e = purchase.NextRevision(c.Revision)
		if e != nil {
			return Receipt{}, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO sales_customer_versions(business_id,customer_id,revision,operation_id,name,phone,address,notes,active,actor_id,reason,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, c.BusinessID, c.ID, next, change.OperationID, c.Name, c.Phone, c.Address, c.Notes, c.Active, change.ActorID, change.Reason, h)
	if e != nil {
		return Receipt{}, e
	}
	return Receipt{c.ID, next, change.OperationID}, tx.Commit(ctx)
}
func customer(ctx context.Context, tx pgx.Tx, b, id string) (Customer, error) {
	c := Customer{BusinessID: b, ID: id}
	e := tx.QueryRow(ctx, "SELECT revision,name,phone,address,notes,active FROM sales_customer_versions WHERE business_id=$1 AND customer_id=$2 ORDER BY revision DESC LIMIT 1", b, id).Scan(&c.Revision, &c.Name, &c.Phone, &c.Address, &c.Notes, &c.Active)
	return c, e
}
func (s Store) Customer(ctx context.Context, b, actor, id string) (Customer, error) {
	tx, e := s.begin(ctx, b, actor)
	if e != nil {
		return Customer{}, e
	}
	defer tx.Rollback(ctx)
	c, e := customer(ctx, tx, b, id)
	if e != nil {
		return Customer{}, e
	}
	return c, tx.Commit(ctx)
}

// SaveDraft replaces commercial content by appending a complete new revision.
// Segment identities are scoped to the sale; repeated IDs within a revision fail.
func (s Store) SaveDraft(ctx context.Context, d Draft, change Change) (Receipt, error) {
	if e := d.Validate(); e != nil {
		return Receipt{}, e
	}
	if e := change.validate(); e != nil {
		return Receipt{}, e
	}
	d.Segments = append([]Segment(nil), d.Segments...)
	sort.Slice(d.Segments, func(i, j int) bool { return d.Segments[i].ID < d.Segments[j].ID })
	tx, e := s.begin(ctx, d.BusinessID, change.ActorID)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback(ctx)
	h := requestHash(struct {
		Draft  Draft
		Change Change
	}{d, change})
	var old Receipt
	var oldHash string
	e = tx.QueryRow(ctx, "SELECT sale_id::text,revision,request_hash FROM sales_drafts WHERE business_id=$1 AND operation_id=$2", d.BusinessID, change.OperationID).Scan(&old.EntityID, &old.Revision, &oldHash)
	if e == nil {
		if h != oldHash {
			return Receipt{}, ErrReused
		}
		old.OperationID = change.OperationID
		return old, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Receipt{}, e
	}
	if d.Revision == 0 {
		_, e = tx.Exec(ctx, "INSERT INTO sales VALUES($1,$2)", d.BusinessID, d.ID)
		if e != nil {
			return Receipt{}, e
		}
	}
	next := int64(1)
	if d.Revision > 0 {
		next, e = purchase.NextRevision(d.Revision)
		if e != nil {
			return Receipt{}, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO sales_drafts(business_id,sale_id,revision,customer_id,operation_id,actor_id,reason,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, d.BusinessID, d.ID, next, d.CustomerID, change.OperationID, change.ActorID, change.Reason, h)
	if e != nil {
		return Receipt{}, e
	}
	for _, l := range d.Segments {
		_, e = tx.Exec(ctx, `INSERT INTO sales_draft_segments(business_id,sale_id,draft_revision,id,commodity_id,grade_id,grams,rupiah_per_kg,zero_confirmed,zero_reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, d.BusinessID, d.ID, next, l.ID, l.CommodityID, l.GradeID, l.Grams, l.RupiahPerKg, l.ZeroConfirmed, l.ZeroReason)
		if e != nil {
			return Receipt{}, e
		}
	}
	return Receipt{d.ID, next, change.OperationID}, tx.Commit(ctx)
}
func draft(ctx context.Context, tx pgx.Tx, b, id string) (Draft, error) {
	d := Draft{BusinessID: b, ID: id}
	e := tx.QueryRow(ctx, "SELECT revision,customer_id::text FROM sales_drafts WHERE business_id=$1 AND sale_id=$2 ORDER BY revision DESC LIMIT 1", b, id).Scan(&d.Revision, &d.CustomerID)
	if e != nil {
		return d, e
	}
	rows, e := tx.Query(ctx, "SELECT id::text,commodity_id::text,grade_id::text,grams,rupiah_per_kg,zero_confirmed,zero_reason FROM sales_draft_segments WHERE business_id=$1 AND sale_id=$2 AND draft_revision=$3 ORDER BY id", b, id, d.Revision)
	if e != nil {
		return d, e
	}
	defer rows.Close()
	for rows.Next() {
		var l Segment
		if e = rows.Scan(&l.ID, &l.CommodityID, &l.GradeID, &l.Grams, &l.RupiahPerKg, &l.ZeroConfirmed, &l.ZeroReason); e != nil {
			return d, e
		}
		d.Segments = append(d.Segments, l)
	}
	return d, rows.Err()
}

// Prepare reads one locked commercial snapshot. Changes after this call are rejected
// by Review's revision/hash binding, including changes to customer contact details.
func (s Store) Prepare(ctx context.Context, b, actor, id string) (Draft, Customer, Review, error) {
	tx, e := s.begin(ctx, b, actor)
	if e != nil {
		return Draft{}, Customer{}, Review{}, e
	}
	defer tx.Rollback(ctx)
	d, e := draft(ctx, tx, b, id)
	if e != nil {
		return d, Customer{}, Review{}, e
	}
	c, e := customer(ctx, tx, b, d.CustomerID)
	if e != nil {
		return d, c, Review{}, e
	}
	r, e := NewReview(d, c)
	if e != nil {
		return d, c, r, e
	}
	return d, c, r, tx.Commit(ctx)
}
func (s Store) Review(ctx context.Context, b, actor, sale, id string, revision int64, digest string) (Review, error) {
	if !validID(id) {
		return Review{}, ErrInvalid
	}
	tx, e := s.begin(ctx, b, actor)
	if e != nil {
		return Review{}, e
	}
	defer tx.Rollback(ctx)
	var old Review
	var oldSale, oldActor string
	var oldRevision int64
	e = tx.QueryRow(ctx, "SELECT sale_id::text,actor_id::text,draft_revision,canonical,review_hash,grand_total_rupiah FROM sales_reviews WHERE business_id=$1 AND id=$2", b, id).Scan(&oldSale, &oldActor, &oldRevision, &old.canonical, &old.digest, &old.total)
	if e == nil {
		if oldSale != sale || oldActor != actor || oldRevision != revision || old.digest != digest {
			return Review{}, ErrReused
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Review{}, e
	}
	d, e := draft(ctx, tx, b, sale)
	if e != nil {
		return Review{}, e
	}
	c, e := customer(ctx, tx, b, d.CustomerID)
	if e != nil {
		return Review{}, e
	}
	r, e := NewReview(d, c)
	if e != nil {
		return Review{}, e
	}
	if d.Revision != revision || r.Hash() != digest {
		return Review{}, ErrStale
	}
	_, e = tx.Exec(ctx, `INSERT INTO sales_reviews(business_id,id,sale_id,draft_revision,customer_id,customer_revision,actor_id,canonical,review_hash,subtotal_rupiah,grand_total_rupiah) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`, b, id, sale, revision, c.ID, c.Revision, actor, r.Canonical(), r.Hash(), r.Total())
	if e != nil {
		return Review{}, e
	}
	return r, tx.Commit(ctx)
}

// State is derived; old REVIEW snapshots remain immutable but cannot authorize a
// changed draft/customer. Final state takes precedence over later customer edits.
func (s Store) State(ctx context.Context, b, actor, id string) (string, error) {
	tx, e := s.begin(ctx, b, actor)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	var finalized bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM sales_finals WHERE business_id=$1 AND sale_id=$2)", b, id).Scan(&finalized); e != nil {
		return "", e
	}
	if finalized {
		return "FINALIZED", tx.Commit(ctx)
	}
	d, e := draft(ctx, tx, b, id)
	if e != nil {
		return "", e
	}
	c, e := customer(ctx, tx, b, d.CustomerID)
	if e != nil {
		return "", e
	}
	state := "DRAFT"
	r, reviewErr := NewReview(d, c)
	if reviewErr == nil {
		var found bool
		e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM sales_reviews WHERE business_id=$1 AND sale_id=$2 AND review_hash=$3)", b, id, r.Hash()).Scan(&found)
		if e != nil {
			return "", e
		}
		if found {
			state = "REVIEW"
		}
	}
	return state, tx.Commit(ctx)
}
