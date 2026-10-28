package platformadmin

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/jackc/pgx/v5"
)

func entitlementAuthorize(ctx context.Context, tx pgx.Tx, token string) (approvalAccess, error) {
	var a approvalAccess
	if !entitlementToken(token) {
		return a, ErrAccess
	}
	hash := sha256.Sum256([]byte(token))
	e := tx.QueryRow(ctx, `SELECT id::text,principal_id::text,scope,expires_at FROM platform_entitlement_grants WHERE token_hash=$1 AND scope=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp() FOR SHARE`, hash[:], EntitlementReadScope).Scan(&a.grant, &a.principal, &a.scope, &a.expiry)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, ErrAccess
	}
	return a, e
}
func (s Store) EntitlementPreview(ctx context.Context, token, business string) (EntitlementPreview, error) {
	var empty EntitlementPreview
	if !canonicalID(business) {
		return empty, ErrRequest
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := entitlementAuthorize(ctx, tx, token)
	if e != nil {
		return empty, e
	}
	out := EntitlementPreview{BusinessID: business, AccessExpiresAt: a.expiry, Invoice: PreviewInvoice{Status: "NOT_ISSUED"}, Payments: PreviewPayments{Status: "NONE", Count: "0", TotalRupiah: "0"}}
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&out.ObservedAt); e != nil {
		return empty, e
	}
	out.ObservedAt = out.ObservedAt.UTC()
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM businesses WHERE id=$1)`, business).Scan(&exists); e != nil {
		return empty, e
	}
	if !exists {
		if e = approvalCheckExpiry(ctx, tx, a); e != nil {
			return empty, e
		}
		return empty, ErrNotFound
	}
	trial, _, e := scanTrial(tx.QueryRow(ctx, `SELECT `+trialColumns+` FROM platform_trial_events WHERE business_id=$1`, business))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	out.Trial = previewPeriod("", nil, nil, out.ObservedAt, "NOT_STARTED")
	if e == nil {
		out.Trial = previewPeriod(trial.OperationID, &trial.StartedAt, &trial.EndsAt, out.ObservedAt, "NOT_STARTED")
	}
	assigned, e := scanCommercial(tx.QueryRow(ctx, commercialReceiptSQL+` WHERE o.business_id=$1 AND o.kind='ASSIGN'`, business))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	out.Subscription = previewPeriod("", nil, nil, out.ObservedAt, "NOT_ASSIGNED")
	var offer *PlanVersion
	if e == nil {
		out.Subscription = previewPeriod(assigned.OperationID, assigned.StartedAt, assigned.EndsAt, out.ObservedAt, "NOT_ASSIGNED")
		p, e := scanPlan(tx.QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plan_versions WHERE plan_id=$1 AND version=$2::bigint`, assigned.PlanID, assigned.Version))
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return empty, e
		}
		if e == nil {
			versions := []PlanVersion{p.PlanVersion}
			if e = enrichPublications(ctx, tx, versions); e != nil {
				return empty, e
			}
			if versions[0].Publication != nil && versions[0].Publication.OperationID == assigned.PublicationID && versions[0].SnapshotDigest == assigned.SnapshotDigest {
				offer = &versions[0]
			}
		}
	}
	out.Entitlement = resolveEntitlement(out.Subscription, offer)
	invoice, e := scanInvoice(tx.QueryRow(ctx, `SELECT `+invoiceColumns+invoiceFrom+` WHERE i.business_id=$1`, business))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	if e == nil {
		if out.Subscription.OperationID == "" || invoice.SubscriptionID != out.Subscription.OperationID || invoice.BusinessID != business || offer == nil || !publishable(offer.Draft, true) || invoice.PlanID != offer.PlanID || invoice.Version != offer.Version || invoice.PublicationID != offer.Publication.OperationID || invoice.SnapshotDigest != offer.SnapshotDigest || invoice.AmountRupiah != *offer.Draft.PriceRupiah || assigned.StartedAt == nil || assigned.EndsAt == nil || !invoice.StartedAt.Equal(*assigned.StartedAt) || !invoice.EndsAt.Equal(*assigned.EndsAt) {
			return empty, ErrCommercialState
		}
		out.Invoice = PreviewInvoice{Status: invoice.Status, SubscriptionID: invoice.SubscriptionID, ID: invoice.ID, Reference: invoice.Reference, AmountRupiah: &invoice.AmountRupiah, OutstandingRupiah: &invoice.OutstandingRupiah}
		out.Payments.TotalRupiah = invoice.PaidRupiah
		if e = tx.QueryRow(ctx, `SELECT count(*)::text,max(o.recorded_at) FROM platform_saas_payments p JOIN platform_billing_operations o ON o.operation_id=p.operation_id AND o.business_id=p.business_id AND o.invoice_id=p.invoice_id WHERE p.business_id=$1 AND p.invoice_id=$2`, business, invoice.ID).Scan(&out.Payments.Count, &out.Payments.LastRecordedAt); e != nil {
			return empty, e
		}
		if out.Payments.Count != "0" {
			out.Payments.Status = "RECORDED"
		}
		if out.Payments.LastRecordedAt != nil {
			v := out.Payments.LastRecordedAt.UTC()
			out.Payments.LastRecordedAt = &v
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO platform_entitlement_audit(action,principal_id,grant_id,business_id,reference) VALUES('preview.read',$1,$2,$3,'one SaaS snapshot; configured entitlements only; no usage counters or operational permission')`, a.principal, a.grant, business); e != nil {
		return empty, e
	}
	if _, e = finishTrial(ctx, tx, a.expiry); e != nil {
		return empty, e
	}
	return out, nil
}
