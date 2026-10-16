package salesapi

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"lame.local/backend/internal/sales"
)

func (s Service) Apply(ctx context.Context, token, kind string, c Command) (json.RawMessage, error) {
	if e := c.validate(kind); e != nil {
		return nil, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	a, e := authorize(ctx, tx, token, scope(kind))
	if e != nil {
		return nil, e
	}
	if c.BusinessID != a.BusinessID || c.DeviceID != a.DeviceID {
		return nil, fault("FORBIDDEN")
	}
	request, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	var result json.RawMessage
	var identical bool
	e = tx.QueryRow(ctx, `SELECT result,device_id=$4 AND actor_id=$5 AND request=$6::jsonb FROM sales_api_operations WHERE business_id=$1 AND kind=$2 AND operation_id=$3`, a.BusinessID, kind, c.OperationID, a.DeviceID, a.UserID, request).Scan(&result, &identical)
	if e == nil {
		if !identical {
			return nil, fault("OPERATION_REUSED")
		}
		return result, commitAuthorized(ctx, tx, a)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	// Never adopt an earlier internal M1/M2 operation as this device's command.
	existsSQL := map[string]string{
		"CUSTOMER": "SELECT EXISTS(SELECT 1 FROM sales_customer_versions WHERE business_id=$1 AND operation_id=$2)",
		"DRAFT":    "SELECT EXISTS(SELECT 1 FROM sales_drafts WHERE business_id=$1 AND operation_id=$2)",
		"REVIEW":   "SELECT EXISTS(SELECT 1 FROM sales_reviews WHERE business_id=$1 AND id=$2)",
		"FINALIZE": "SELECT EXISTS(SELECT 1 FROM sales_finals WHERE business_id=$1 AND operation_id=$2)",
		"PAYMENT":  "SELECT EXISTS(SELECT 1 FROM customer_payment_operations WHERE business_id=$1 AND operation_id=$2)",
	}
	identity := c.OperationID
	if kind == "REVIEW" {
		identity = c.Review.ID
	}
	var exists bool
	if e = tx.QueryRow(ctx, existsSQL[kind], a.BusinessID, identity).Scan(&exists); e != nil {
		return nil, e
	}
	if exists {
		return nil, fault("OPERATION_REUSED")
	}
	store := sales.Store{Pool: tx}
	change := sales.Change{OperationID: c.OperationID, ActorID: a.UserID, Reason: c.Reason}
	switch kind {
	case "CUSTOMER", "DRAFT":
		var receipt sales.Receipt
		if kind == "CUSTOMER" {
			receipt, e = store.SaveCustomer(ctx, c.customer(), change)
		} else {
			receipt, e = store.SaveDraft(ctx, c.draft(), change)
		}
		if e == nil {
			result, e = json.Marshal(map[string]any{"business_id": a.BusinessID, "operation_id": receipt.OperationID, "entity_id": receipt.EntityID, "revision": receipt.Revision, "status": "ACCEPTED"})
		}
	case "REVIEW":
		r := c.Review
		_, e = store.Review(ctx, a.BusinessID, a.UserID, r.SaleID, r.ID, r.Revision, r.Hash)
		if e == nil {
			result, e = json.Marshal(map[string]any{"business_id": a.BusinessID, "operation_id": c.OperationID, "sale_id": r.SaleID, "review_id": r.ID, "draft_revision": r.Revision, "review_hash": r.Hash, "status": "REVIEWED"})
		}
	case "FINALIZE":
		result, e = store.Finalize(ctx, c.finalize(a.UserID))
	case "PAYMENT":
		p := c.Payment
		if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=$1)", a.BusinessID).Scan(&exists); e == nil && !exists {
			e = fault("CUSTOMER_RECEIVABLE_INACTIVE")
		}
		if e == nil {
			e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM sales_customers WHERE business_id=$1 AND id=$2)", a.BusinessID, p.CustomerID).Scan(&exists)
			if e == nil && !exists {
				e = fault("NOT_FOUND")
			}
		}
		if e == nil {
			e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM customer_payment_operations WHERE business_id=$1 AND source_id=$2)", a.BusinessID, p.SourceID).Scan(&exists)
			if e == nil && exists {
				e = fault("SOURCE_ALREADY_RECORDED")
			}
		}
		if e == nil {
			e = tx.QueryRow(ctx, `INSERT INTO customer_payment_operations(business_id,operation_id,source_id,customer_id,device_id,actor_id,amount_rupiah,reason,occurred_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING receipt`, a.BusinessID, c.OperationID, p.SourceID, p.CustomerID, a.DeviceID, a.UserID, p.Amount, c.Reason, p.OccurredAt).Scan(&result)
		}
	}
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO sales_api_operations(business_id,kind,operation_id,device_id,actor_id,request,result) VALUES($1,$2,$3,$4,$5,$6,$7)`, a.BusinessID, kind, c.OperationID, a.DeviceID, a.UserID, request, result)
	if e != nil {
		return nil, e
	}
	if e = commitAuthorized(ctx, tx, a); e != nil {
		return nil, e
	}
	return result, nil
}
