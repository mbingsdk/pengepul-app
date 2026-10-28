package platformadmin

import (
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const InvoiceReadScope = "platform.invoices.read"
const InvoiceIssueScope = "platform.invoices.issue"
const InvoicePaymentScope = "platform.invoice_payments.record"
const billingPrefix = "lame_billing_"

var ErrBillingConflict = errors.New("billing operation conflicts")
var ErrBillingState = errors.New("invoice source or remainder unavailable")

func billingToken(s string) bool {
	if !strings.HasPrefix(s, billingPrefix) || len(s) != len(billingPrefix)+64 {
		return false
	}
	_, e := hex.DecodeString(s[len(billingPrefix):])
	return e == nil
}
func validBillingScope(s string) bool {
	return s == InvoiceReadScope || s == InvoiceIssueScope || s == InvoicePaymentScope
}

type InvoiceIssueRequest struct {
	OperationID    string `json:"operation_id"`
	BusinessID     string `json:"business_id"`
	SubscriptionID string `json:"subscription_id"`
	Reason         string `json:"reason"`
}

func (r InvoiceIssueRequest) valid() bool {
	return canonicalID(r.OperationID) && canonicalID(r.BusinessID) && canonicalID(r.SubscriptionID) && approvalReason(r.Reason)
}

type InvoicePaymentRequest struct {
	OperationID              string `json:"operation_id"`
	BusinessID               string `json:"business_id"`
	AmountRupiah             string `json:"amount_rupiah"`
	Method                   string `json:"method"`
	EvidenceReference        string `json:"evidence_reference"`
	PaymentReceivedConfirmed bool   `json:"payment_received_confirmed"`
	Reason                   string `json:"reason"`
}

func (r InvoicePaymentRequest) valid() bool {
	n, e := planInteger(r.AmountRupiah)
	return canonicalID(r.OperationID) && canonicalID(r.BusinessID) && e == nil && n > 0 && (r.Method == "BANK_TRANSFER" || r.Method == "CASH" || r.Method == "OTHER") && reference(r.EvidenceReference, 200) && r.EvidenceReference == strings.TrimSpace(r.EvidenceReference) && r.PaymentReceivedConfirmed && approvalReason(r.Reason)
}
func invoiceRemainder(total, paid int64) (int64, error) {
	if total < 0 || paid < 0 || paid > total {
		return 0, ErrBillingState
	}
	return total - paid, nil
}

type BillingReceipt struct {
	OperationID        string    `json:"operation_id"`
	Kind               string    `json:"kind"`
	BusinessID         string    `json:"business_id"`
	InvoiceID          string    `json:"invoice_id"`
	Reference          string    `json:"reference"`
	SubscriptionID     string    `json:"subscription_id"`
	AmountRupiah       string    `json:"amount_rupiah"`
	PrincipalID        string    `json:"principal_id"`
	GrantID            string    `json:"grant_id"`
	RequestDigest      string    `json:"request_digest"`
	RecordedAt         time.Time `json:"recorded_at"`
	Method             string    `json:"method,omitempty"`
	EvidenceReference  string    `json:"evidence_reference,omitempty"`
	Reason             string    `json:"reason"`
	EnforcementEnabled bool      `json:"enforcement_enabled"`
}
type Invoice struct {
	ID                string     `json:"id"`
	BusinessID        string     `json:"business_id"`
	BusinessName      string     `json:"business_name"`
	SubscriptionID    string     `json:"subscription_id"`
	PublicationID     string     `json:"publication_id"`
	PlanID            string     `json:"plan_id"`
	Version           string     `json:"version"`
	SnapshotDigest    string     `json:"snapshot_digest"`
	PlanCode          string     `json:"plan_code"`
	PlanName          string     `json:"plan_name"`
	Period            PlanPeriod `json:"period"`
	StartedAt         time.Time  `json:"started_at"`
	EndsAt            time.Time  `json:"ends_at"`
	IssuedAt          time.Time  `json:"issued_at"`
	PrincipalID       string     `json:"principal_id"`
	Reference         string     `json:"reference"`
	AmountRupiah      string     `json:"amount_rupiah"`
	PaidRupiah        string     `json:"paid_rupiah"`
	OutstandingRupiah string     `json:"outstanding_rupiah"`
	Status            string     `json:"status"`
	Reason            string     `json:"reason"`
}
type InvoiceCandidate struct {
	BusinessID     string    `json:"business_id"`
	BusinessName   string    `json:"business_name"`
	SubscriptionID string    `json:"subscription_id"`
	PlanID         string    `json:"plan_id"`
	Version        string    `json:"version"`
	PlanName       string    `json:"plan_name"`
	AmountRupiah   string    `json:"amount_rupiah"`
	StartedAt      time.Time `json:"started_at"`
	EndsAt         time.Time `json:"ends_at"`
}
type BillingPage struct {
	Invoices           []Invoice          `json:"invoices"`
	Candidates         []InvoiceCandidate `json:"candidates"`
	Payments           []BillingReceipt   `json:"payments"`
	NextCursor         string             `json:"next_cursor,omitempty"`
	ObservedAt         time.Time          `json:"observed_at"`
	AccessExpiresAt    time.Time          `json:"access_expires_at"`
	EnforcementEnabled bool               `json:"enforcement_enabled"`
}
type BillingReceiptPage struct {
	Receipt         BillingReceipt `json:"receipt"`
	ObservedAt      time.Time      `json:"observed_at"`
	AccessExpiresAt time.Time      `json:"access_expires_at"`
}
