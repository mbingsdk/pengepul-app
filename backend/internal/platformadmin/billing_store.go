package platformadmin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
)

func billingAuthorize(ctx context.Context, tx pgx.Tx, token, scope string) (approvalAccess, error) {
	var a approvalAccess
	if !billingToken(token) {
		return a, ErrAccess
	}
	h := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_billing_grants WHERE token_hash=$1 AND ($2='' OR scope=$2) AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, h[:], scope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, e
}

const billingReceiptSQL = `SELECT o.operation_id::text,o.kind,o.business_id::text,o.invoice_id::text,i.reference,i.subscription_id::text,coalesce(p.amount_rupiah,i.amount_rupiah)::text,o.principal_id::text,o.grant_id::text,o.request_hash,o.recorded_at,coalesce(p.method,''),coalesce(p.evidence_reference,''),coalesce(p.reason,i.reason) FROM platform_billing_operations o JOIN platform_saas_invoices i ON i.id=o.invoice_id AND i.business_id=o.business_id LEFT JOIN platform_saas_payments p ON p.operation_id=o.operation_id`

func scanBilling(row pgx.Row) (BillingReceipt, error) {
	var r BillingReceipt
	var hash []byte
	e := row.Scan(&r.OperationID, &r.Kind, &r.BusinessID, &r.InvoiceID, &r.Reference, &r.SubscriptionID, &r.AmountRupiah, &r.PrincipalID, &r.GrantID, &hash, &r.RecordedAt, &r.Method, &r.EvidenceReference, &r.Reason)
	r.RequestDigest = hex.EncodeToString(hash)
	r.RecordedAt = r.RecordedAt.UTC()
	return r, e
}
func billingAudit(ctx context.Context, tx pgx.Tx, a approvalAccess, action, id, business, invoice string) error {
	_, e := tx.Exec(ctx, `INSERT INTO platform_billing_audit(action,grant_id,principal_id,operation_id,business_id,invoice_id,reference) VALUES($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,'authenticated SaaS billing; no bank verification; enforcement off')`, action, a.grant, a.principal, id, business, invoice)
	return e
}
func (s Store) beginBilling(ctx context.Context, token, scope, id string, hash []byte) (pgx.Tx, approvalAccess, *BillingReceipt, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, approvalAccess{}, nil, e
	}
	fail := func(e error) (pgx.Tx, approvalAccess, *BillingReceipt, error) {
		_ = tx.Rollback(ctx)
		return nil, approvalAccess{}, nil, e
	}
	a, e := billingAuthorize(ctx, tx, token, scope)
	if e != nil {
		return fail(e)
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,709))`, id); e != nil {
		return fail(e)
	}
	r, e := scanBilling(tx.QueryRow(ctx, billingReceiptSQL+` WHERE o.operation_id=$1`, id))
	if check := approvalCheckExpiry(ctx, tx, a); check != nil {
		return fail(check)
	}
	if e == nil {
		if r.PrincipalID != a.principal || r.GrantID != a.grant || r.RequestDigest != hex.EncodeToString(hash) {
			return fail(ErrBillingConflict)
		}
		return tx, a, &r, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return fail(e)
	}
	return tx, a, nil, nil
}
func finishBilling(ctx context.Context, tx pgx.Tx, a approvalAccess, id string, prior *BillingReceipt) (BillingReceipt, error) {
	var empty BillingReceipt
	if prior != nil {
		_, e := finishTrial(ctx, tx, a.expiry)
		return *prior, e
	}
	r, e := scanBilling(tx.QueryRow(ctx, billingReceiptSQL+` WHERE o.operation_id=$1`, id))
	if e != nil {
		return empty, e
	}
	if e = billingAudit(ctx, tx, a, "operation.accept", id, r.BusinessID, r.InvoiceID); e != nil {
		return empty, e
	}
	if _, e = finishTrial(ctx, tx, a.expiry); e != nil {
		return empty, e
	}
	return r, nil
}
func insertBilling(ctx context.Context, tx pgx.Tx, a approvalAccess, id, kind, business, invoice string, hash []byte) error {
	_, e := tx.Exec(ctx, `INSERT INTO platform_billing_operations(operation_id,kind,business_id,invoice_id,principal_id,grant_id,scope,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, kind, business, invoice, a.principal, a.grant, a.scope, hash)
	return e
}
func (s Store) IssueInvoice(ctx context.Context, token string, r InvoiceIssueRequest) (BillingReceipt, error) {
	var empty BillingReceipt
	if !r.valid() {
		return empty, ErrRequest
	}
	hash := commercialHash(r)
	tx, a, prior, e := s.beginBilling(ctx, token, InvoiceIssueScope, r.OperationID, hash)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if prior != nil {
		return finishBilling(ctx, tx, a, r.OperationID, prior)
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	var eligible bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_tenant_subscriptions s JOIN platform_plan_publications p ON p.operation_id=s.publication_id WHERE s.business_id=$1 AND s.operation_id=$2 AND NOT EXISTS(SELECT 1 FROM platform_saas_invoices i WHERE i.subscription_id=s.operation_id))`, r.BusinessID, r.SubscriptionID).Scan(&eligible)
	if e != nil {
		return empty, e
	}
	if !eligible {
		return empty, ErrBillingState
	}
	if e = insertBilling(ctx, tx, a, r.OperationID, "ISSUE", r.BusinessID, r.OperationID, hash); e != nil {
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO platform_saas_invoices(id,operation_id,business_id,subscription_id,reason) VALUES($1,$1,$2,$3,$4)`, r.OperationID, r.BusinessID, r.SubscriptionID, r.Reason)
	if e != nil {
		return empty, e
	}
	return finishBilling(ctx, tx, a, r.OperationID, nil)
}
func (s Store) RecordInvoicePayment(ctx context.Context, token, invoice string, r InvoicePaymentRequest) (BillingReceipt, error) {
	var empty BillingReceipt
	if !canonicalID(invoice) || !r.valid() {
		return empty, ErrRequest
	}
	hash := commercialHash(struct {
		Invoice string
		Request InvoicePaymentRequest
	}{invoice, r})
	tx, a, prior, e := s.beginBilling(ctx, token, InvoicePaymentScope, r.OperationID, hash)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if prior != nil {
		return finishBilling(ctx, tx, a, r.OperationID, prior)
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id::text FROM businesses WHERE id=$1 FOR UPDATE`, r.BusinessID).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	var total int64
	e = tx.QueryRow(ctx, `SELECT amount_rupiah FROM platform_saas_invoices WHERE id=$1 AND business_id=$2 FOR UPDATE`, invoice, r.BusinessID).Scan(&total)
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	var sum string
	if e = tx.QueryRow(ctx, `SELECT coalesce(sum(amount_rupiah),0)::text FROM platform_saas_payments WHERE invoice_id=$1 AND business_id=$2`, invoice, r.BusinessID).Scan(&sum); e != nil {
		return empty, e
	}
	paid, e := strconv.ParseInt(sum, 10, 64)
	if e != nil {
		return empty, ErrBillingState
	}
	remaining, e := invoiceRemainder(total, paid)
	if e != nil {
		return empty, e
	}
	amount, _ := planInteger(r.AmountRupiah)
	if amount > remaining {
		return empty, ErrBillingState
	}
	if e = insertBilling(ctx, tx, a, r.OperationID, "PAYMENT", r.BusinessID, invoice, hash); e != nil {
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO platform_saas_payments(operation_id,business_id,invoice_id,amount_rupiah,method,evidence_reference,payment_received_confirmed,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.OperationID, r.BusinessID, invoice, amount, r.Method, r.EvidenceReference, r.PaymentReceivedConfirmed, r.Reason)
	if e != nil {
		return empty, e
	}
	return finishBilling(ctx, tx, a, r.OperationID, nil)
}
func (s Store) BillingReceipt(ctx context.Context, token, id string) (BillingReceiptPage, error) {
	var empty BillingReceiptPage
	if !canonicalID(id) {
		return empty, ErrRequest
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := billingAuthorize(ctx, tx, token, "")
	if e != nil {
		return empty, e
	}
	if a.scope == InvoiceReadScope {
		return empty, ErrAccess
	}
	r, e := scanBilling(tx.QueryRow(ctx, billingReceiptSQL+` WHERE o.operation_id=$1 AND o.principal_id=$2 AND o.scope=$3`, id, a.principal, a.scope))
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, ErrNotFound
	}
	if e != nil {
		return empty, e
	}
	if e = billingAudit(ctx, tx, a, "receipt.read", id, r.BusinessID, r.InvoiceID); e != nil {
		return empty, e
	}
	now, e := finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return BillingReceiptPage{r, now, a.expiry}, nil
}
