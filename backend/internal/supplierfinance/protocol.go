// Package supplierfinance authorizes explicit financial records over the M1
// supplier ledger. It neither activates cutovers nor executes cash transfers.
package supplierfinance

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"lame.local/backend/internal/supplierledger"
)

type fault string

func (f fault) Error() string { return string(f) }

const Read = "finance.read"

func capability(kind supplierledger.Kind) string {
	switch kind {
	case supplierledger.Payment:
		return "payment.record"
	case supplierledger.Advance:
		return "advance.record"
	case supplierledger.AdvanceApplication:
		return "advance.apply"
	}
	return ""
}

type Operation struct {
	BusinessID      string              `json:"business_id"`
	DeviceID        string              `json:"device_id"`
	OperationID     string              `json:"operation_id"`
	SourceID        string              `json:"source_id"`
	SupplierID      string              `json:"supplier_id"`
	Kind            supplierledger.Kind `json:"kind"`
	Amount          int64               `json:"amount_rupiah"`
	AdvanceKind     supplierledger.Kind `json:"advance_kind,omitempty"`
	AdvanceSourceID string              `json:"advance_source_id,omitempty"`
	Reason          string              `json:"reason"`
	OccurredAt      time.Time           `json:"occurred_at"`
}
type Position struct {
	Payable          int64 `json:"payable_rupiah"`
	AvailableAdvance int64 `json:"available_advance_rupiah"`
	Net              int64 `json:"net_position_rupiah"`
}
type Receipt struct {
	Operation  Operation `json:"operation"`
	ActorID    string    `json:"actor_id"`
	AcceptedAt time.Time `json:"accepted_at"`
	Position   Position  `json:"position_after"`
}

func normalizeID(s string) (string, error) {
	var id pgtype.UUID
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || id.Scan(s) != nil || id.Bytes == [16]byte{} {
		return "", fault("INVALID_REQUEST")
	}
	return strings.ToLower(s), nil
}
func (o *Operation) validate() error {
	for _, p := range []*string{&o.BusinessID, &o.DeviceID, &o.OperationID, &o.SourceID, &o.SupplierID} {
		id, e := normalizeID(*p)
		if e != nil {
			return e
		}
		*p = id
	}
	if capability(o.Kind) == "" || o.Amount <= 0 || strings.TrimSpace(o.Reason) == "" || len(o.Reason) > 500 || strings.ContainsRune(o.Reason, 0) || o.OccurredAt.IsZero() || o.OccurredAt.Year() < 1 || o.OccurredAt.Year() > 9999 {
		return fault("INVALID_REQUEST")
	}
	if o.Kind == supplierledger.AdvanceApplication {
		id, e := normalizeID(o.AdvanceSourceID)
		if e != nil {
			return e
		}
		o.AdvanceSourceID = id
		if o.AdvanceKind != supplierledger.Advance && o.AdvanceKind != supplierledger.OpeningPosition {
			return fault("INVALID_REQUEST")
		}
	} else if o.AdvanceKind != "" || o.AdvanceSourceID != "" {
		return fault("INVALID_REQUEST")
	}
	o.OccurredAt = o.OccurredAt.UTC()
	return nil
}

// Canonical typed JSON uses int64, never interface{} numbers or float64. Null,
// fractions, exponents, quoted numbers and overflow cannot become valid amounts.
func requestBytes(o Operation) ([]byte, error) { return json.Marshal(o) }
