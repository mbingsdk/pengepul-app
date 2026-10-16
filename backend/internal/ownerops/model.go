// Package ownerops projects accepted server records. It exposes no HTTP routes,
// mutation, cutover, persisted summary or device-local sync state.
package ownerops

import (
	"errors"
	"sort"
	"time"
)

type Status string

const (
	Available      Status = "AVAILABLE"
	Inactive       Status = "INACTIVE"
	AccessRequired Status = "ACCESS_REQUIRED"
	Unknown        Status = "UNKNOWN"
	LastKnown      Status = "LAST_KNOWN"
)

var (
	ErrForbidden = errors.New("OWNER_OPERATIONS_FORBIDDEN")
	ErrInvalid   = errors.New("OWNER_OPERATIONS_INVALID_REQUEST")
	ErrOverflow  = errors.New("OWNER_OPERATIONS_OVERFLOW")
	ErrLimit     = errors.New("OWNER_OPERATIONS_LIMIT_EXCEEDED")
)

// Data is nil unless AVAILABLE. UNKNOWN is the safe zero value via unknown().
// LAST_KNOWN is reserved for a future authorized cache adapter, never emitted by Read.
type Section[T any] struct {
	Status     Status
	ObservedAt *time.Time
	Data       *T
}

type Reference struct {
	BusinessID, Kind, ID             string
	SourceID, VersionID, OperationID string
}

type Activity struct {
	Reference
	State                                 string
	Revision                              int64
	SourceRevision, CurrentSourceRevision int64
	SourceChanged, ReviewStale            bool
	RecordedAt                            time.Time
	// Final commercial value, not a current payable/receivable or cash position.
	FinalRupiah *int64
	// Purchase's latest accepted price version, distinct from its source snapshot.
	AcceptedVersionID string
}

type SupplierPosition struct {
	Reference
	PayableRupiah, AdvanceRupiah, NetRupiah int64
}
type Stock struct {
	Reference
	GradeID string
	Grams   int64
}
type Receivable struct {
	Reference
	Rupiah int64
}

type Attention struct {
	Reference
	Code       string
	Priority   int
	RecordedAt time.Time
}
type Filter struct{ Source, Code string }

type Overview struct {
	BusinessID string
	// One MVCC snapshot across all AVAILABLE sections, not a promise of freshness
	// after return. ObservedAt is the first statement's database clock.
	ObservedAt                 time.Time
	Snapshot                   string
	Weighing, Purchases, Sales Section[[]Activity]
	SupplierFinance            Section[[]SupplierPosition]
	Inventory                  Section[[]Stock]
	CustomerReceivables        Section[[]Receivable]
	NeedsAttention             []Attention
}

func unknown(b string) Overview {
	return Overview{BusinessID: b, Weighing: Section[[]Activity]{Status: Unknown}, Purchases: Section[[]Activity]{Status: Unknown}, Sales: Section[[]Activity]{Status: Unknown}, SupplierFinance: Section[[]SupplierPosition]{Status: Unknown}, Inventory: Section[[]Stock]{Status: Unknown}, CustomerReceivables: Section[[]Receivable]{Status: Unknown}}
}

func validateFilter(f Filter) error {
	if f.Source != "" && f.Source != "PURCHASE" && f.Source != "SALE" {
		return ErrInvalid
	}
	switch f.Code {
	case "", "PURCHASE_SOURCE_CHANGED", "PURCHASE_UNFINALIZED", "SALE_REVIEW_STALE", "SALE_UNFINALIZED":
		return nil
	default:
		return ErrInvalid
	}
}

// AttentionFor never infers missing payments, overdue debt, low stock or offline
// intents. Canceled/final records are informational unless a purchase source changed.
func AttentionFor(records []Activity, f Filter) ([]Attention, error) {
	if e := validateFilter(f); e != nil {
		return nil, e
	}
	out := []Attention{}
	for _, a := range records {
		code := ""
		priority := 2
		switch a.Kind {
		case "PURCHASE":
			if a.State == "CANCELED" {
				continue
			}
			if a.SourceChanged {
				code = "PURCHASE_SOURCE_CHANGED"
				priority = 1
			} else if a.State == "DRAFT" || a.State == "REVIEW" {
				code = "PURCHASE_UNFINALIZED"
			}
		case "SALE":
			if a.State == "FINALIZED" {
				continue
			}
			if a.ReviewStale {
				code = "SALE_REVIEW_STALE"
				priority = 1
			} else if a.State == "DRAFT" || a.State == "REVIEW" {
				code = "SALE_UNFINALIZED"
			}
		}
		if code != "" && (f.Source == "" || f.Source == a.Kind) && (f.Code == "" || f.Code == code) {
			out = append(out, Attention{a.Reference, code, priority, a.RecordedAt})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if !a.RecordedAt.Equal(b.RecordedAt) {
			return a.RecordedAt.Before(b.RecordedAt)
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Code < b.Code
	})
	return out, nil
}
