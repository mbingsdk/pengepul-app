package platformadmin

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const invoiceColumns = `i.id::text,i.business_id::text,i.business_name,i.subscription_id::text,i.publication_id::text,i.plan_id::text,i.version::text,i.snapshot_hash,i.plan_code,i.plan_name,i.period_unit,i.period_count,i.started_at,i.ends_at,o.recorded_at,o.principal_id::text,i.reference,i.amount_rupiah::text,coalesce(p.paid,0)::text,i.reason`
const invoiceFrom = ` FROM platform_saas_invoices i JOIN platform_billing_operations o ON o.operation_id=i.operation_id LEFT JOIN LATERAL (SELECT sum(amount_rupiah) paid FROM platform_saas_payments WHERE invoice_id=i.id AND business_id=i.business_id) p ON true`

func scanInvoice(row pgx.Row) (Invoice, error) {
	var i Invoice
	var hash []byte
	e := row.Scan(&i.ID, &i.BusinessID, &i.BusinessName, &i.SubscriptionID, &i.PublicationID, &i.PlanID, &i.Version, &hash, &i.PlanCode, &i.PlanName, &i.Period.Unit, &i.Period.Count, &i.StartedAt, &i.EndsAt, &i.IssuedAt, &i.PrincipalID, &i.Reference, &i.AmountRupiah, &i.PaidRupiah, &i.Reason)
	if e != nil {
		return i, e
	}
	total, e := planInteger(i.AmountRupiah)
	if e != nil {
		return i, e
	}
	paid, e := planInteger(i.PaidRupiah)
	if e != nil {
		return i, e
	}
	remaining, e := invoiceRemainder(total, paid)
	if e != nil {
		return i, e
	}
	i.OutstandingRupiah = strconv.FormatInt(remaining, 10)
	i.Status = "UNPAID"
	if paid > 0 {
		i.Status = "PARTIAL"
	}
	if remaining == 0 {
		i.Status = "PAID"
	}
	i.SnapshotDigest = hex.EncodeToString(hash)
	i.StartedAt = i.StartedAt.UTC()
	i.EndsAt = i.EndsAt.UTC()
	i.IssuedAt = i.IssuedAt.UTC()
	return i, nil
}

type BillingQuery struct {
	ID, BusinessID, Cursor, Status string
	Limit                          int
	Candidates                     bool
}

func (s Store) ReadBilling(ctx context.Context, token string, q BillingQuery) (BillingPage, error) {
	var empty BillingPage
	if q.Limit < 1 || q.Limit > 100 || (q.ID != "" && !canonicalID(q.ID)) || (q.BusinessID != "" && !canonicalID(q.BusinessID)) || (q.Status != "" && q.Status != "UNPAID" && q.Status != "PARTIAL" && q.Status != "PAID") || (q.Candidates && (q.ID != "" || q.Status != "")) {
		return empty, ErrRequest
	}
	resource := "invoices/" + q.ID + "/" + q.BusinessID + "/" + q.Status
	if q.Candidates {
		resource = "invoice-candidates/" + q.BusinessID
	}
	after, e := commercialAfter(resource, q.Cursor)
	if e != nil {
		return empty, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	a, e := billingAuthorize(ctx, tx, token, InvoiceReadScope)
	if e != nil {
		return empty, e
	}
	out := BillingPage{Invoices: []Invoice{}, Candidates: []InvoiceCandidate{}, Payments: []BillingReceipt{}, AccessExpiresAt: a.expiry}
	auditAction := "invoice.read"
	auditBusiness, auditInvoice := "", ""
	if q.Candidates {
		auditAction = "candidates.read"
		rows, e := tx.Query(ctx, `SELECT s.business_id::text,b.name,s.operation_id::text,s.plan_id::text,s.version::text,v.name,v.price_rupiah::text,s.started_at,s.ends_at FROM platform_tenant_subscriptions s JOIN businesses b ON b.id=s.business_id JOIN platform_plan_versions v ON v.plan_id=s.plan_id AND v.version=s.version WHERE ($1='' OR s.business_id=NULLIF($1,'')::uuid) AND ($2='' OR s.operation_id>NULLIF($2,'')::uuid) AND NOT EXISTS(SELECT 1 FROM platform_saas_invoices i WHERE i.subscription_id=s.operation_id) ORDER BY s.operation_id LIMIT $3`, q.BusinessID, after, q.Limit+1)
		if e != nil {
			return empty, e
		}
		defer rows.Close()
		for rows.Next() {
			var c InvoiceCandidate
			if e = rows.Scan(&c.BusinessID, &c.BusinessName, &c.SubscriptionID, &c.PlanID, &c.Version, &c.PlanName, &c.AmountRupiah, &c.StartedAt, &c.EndsAt); e != nil {
				return empty, e
			}
			c.StartedAt = c.StartedAt.UTC()
			c.EndsAt = c.EndsAt.UTC()
			out.Candidates = append(out.Candidates, c)
		}
		if e = rows.Err(); e != nil {
			return empty, e
		}
		rows.Close()
		if len(out.Candidates) > q.Limit {
			out.Candidates = out.Candidates[:q.Limit]
			out.NextCursor = commercialCursor(resource, out.Candidates[q.Limit-1].SubscriptionID)
		}
	} else if q.ID != "" {
		i, e := scanInvoice(tx.QueryRow(ctx, `SELECT `+invoiceColumns+invoiceFrom+` WHERE i.id=$1 AND ($2='' OR i.business_id=NULLIF($2,'')::uuid)`, q.ID, q.BusinessID))
		if errors.Is(e, pgx.ErrNoRows) {
			if e = approvalCheckExpiry(ctx, tx, a); e != nil {
				return empty, e
			}
			return empty, ErrNotFound
		}
		if e != nil {
			return empty, e
		}
		out.Invoices = append(out.Invoices, i)
		auditBusiness = i.BusinessID
		auditInvoice = i.ID
		rows, e := tx.Query(ctx, billingReceiptSQL+` WHERE o.kind='PAYMENT' AND o.invoice_id=$1 AND o.business_id=$2 AND ($3='' OR o.operation_id>NULLIF($3,'')::uuid) ORDER BY o.operation_id LIMIT $4`, i.ID, i.BusinessID, after, q.Limit+1)
		if e != nil {
			return empty, e
		}
		defer rows.Close()
		for rows.Next() {
			r, e := scanBilling(rows)
			if e != nil {
				return empty, e
			}
			out.Payments = append(out.Payments, r)
		}
		if e = rows.Err(); e != nil {
			return empty, e
		}
		rows.Close()
		if len(out.Payments) > q.Limit {
			out.Payments = out.Payments[:q.Limit]
			out.NextCursor = commercialCursor(resource, out.Payments[q.Limit-1].OperationID)
		}
	} else {
		rows, e := tx.Query(ctx, `SELECT `+invoiceColumns+invoiceFrom+` WHERE ($1='' OR i.business_id=NULLIF($1,'')::uuid) AND ($2='' OR i.id>NULLIF($2,'')::uuid) AND ($3='' OR ($3='UNPAID' AND i.amount_rupiah>0 AND coalesce(p.paid,0)=0) OR ($3='PARTIAL' AND coalesce(p.paid,0)>0 AND p.paid<i.amount_rupiah) OR ($3='PAID' AND coalesce(p.paid,0)=i.amount_rupiah)) ORDER BY i.id LIMIT $4`, q.BusinessID, after, q.Status, q.Limit+1)
		if e != nil {
			return empty, e
		}
		defer rows.Close()
		for rows.Next() {
			i, e := scanInvoice(rows)
			if e != nil {
				return empty, e
			}
			out.Invoices = append(out.Invoices, i)
		}
		if e = rows.Err(); e != nil {
			return empty, e
		}
		rows.Close()
		if len(out.Invoices) > q.Limit {
			out.Invoices = out.Invoices[:q.Limit]
			out.NextCursor = commercialCursor(resource, out.Invoices[q.Limit-1].ID)
		}
	}
	if e = billingAudit(ctx, tx, a, auditAction, "", auditBusiness, auditInvoice); e != nil {
		return empty, e
	}
	out.ObservedAt, e = finishTrial(ctx, tx, a.expiry)
	if e != nil {
		return empty, e
	}
	return out, nil
}
