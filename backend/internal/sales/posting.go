package sales

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// FinalizeRequest is internal trusted-caller input, never a device authorization.
// SourceID must equal SaleID: a different transport identity cannot post it again.
type FinalizeRequest struct {
	BusinessID, SaleID, SourceID, OperationID         string
	CustomerID, ReviewID, ReviewHash, ActorID, Reason string
	DraftRevision                                     int64
}

func (r FinalizeRequest) Validate() error {
	for _, id := range []string{r.BusinessID, r.SaleID, r.SourceID, r.OperationID, r.CustomerID, r.ReviewID, r.ActorID} {
		if !validID(id) {
			return ErrInvalid
		}
	}
	if r.SourceID != r.SaleID || r.DraftRevision < 1 || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(r.ReviewHash) || !textOK(r.Reason, 1000, true) {
		return ErrInvalid
	}
	return nil
}

// Finalize returns the original persisted receipt on an identical retry, even if
// the customer has since changed. Authorization is rechecked on every replay.
// SQL revalidates the review and posts both effects and the receipt atomically.
func (s Store) Finalize(ctx context.Context, r FinalizeRequest) (json.RawMessage, error) {
	if e := r.Validate(); e != nil {
		return nil, e
	}
	tx, e := s.begin(ctx, r.BusinessID, r.ActorID)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var prior FinalizeRequest
	var receipt json.RawMessage
	prior.BusinessID = r.BusinessID
	e = tx.QueryRow(ctx, `SELECT f.sale_id::text,f.source_id::text,f.operation_id::text,f.customer_id::text,f.review_id::text,f.review_hash,f.actor_id::text,f.reason,f.draft_revision,c.receipt
 FROM sales_finals f JOIN sales_final_receipts c USING(business_id,operation_id)
 WHERE f.business_id=$1 AND (f.operation_id=$2 OR f.sale_id=$3)`, r.BusinessID, r.OperationID, r.SaleID).Scan(
		&prior.SaleID, &prior.SourceID, &prior.OperationID, &prior.CustomerID, &prior.ReviewID, &prior.ReviewHash, &prior.ActorID, &prior.Reason, &prior.DraftRevision, &receipt)
	if e == nil {
		if prior != r {
			return nil, ErrReused
		}
		return receipt, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO sales_finals(business_id,sale_id,source_id,operation_id,customer_id,review_id,review_hash,actor_id,reason,draft_revision)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, r.BusinessID, r.SaleID, r.SourceID, r.OperationID, r.CustomerID, r.ReviewID, r.ReviewHash, r.ActorID, r.Reason, r.DraftRevision)
	if e != nil {
		return nil, e
	}
	e = tx.QueryRow(ctx, "SELECT receipt FROM sales_final_receipts WHERE business_id=$1 AND operation_id=$2", r.BusinessID, r.OperationID).Scan(&receipt)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return receipt, nil
}

// Receivable sums only the customer subledger. Disabled is never reported as zero.
// No customer payment or supplier balance is part of this operation.
func (s Store) Receivable(ctx context.Context, b, actor, customerID string) (int64, error) {
	if !validID(customerID) {
		return 0, ErrInvalid
	}
	tx, e := s.begin(ctx, b, actor)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(ctx)
	var active bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=$1)", b).Scan(&active); e != nil {
		return 0, e
	}
	if !active {
		return 0, ErrReceivableInactive
	}
	var total int64
	e = tx.QueryRow(ctx, `SELECT coalesce((SELECT sum(amount_rupiah) FROM customer_receivable_entries WHERE business_id=$1 AND customer_id=$2),0)::bigint
 FROM sales_customers WHERE business_id=$1 AND id=$2`, b, customerID).Scan(&total)
	if e != nil {
		return 0, e
	}
	return total, tx.Commit(ctx)
}
