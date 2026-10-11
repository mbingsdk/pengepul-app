package purchase

import (
	"encoding/json"
	"strings"
	"time"
)

type Fault struct {
	Code    string
	Details any
}

func (f *Fault) Error() string { return f.Code }
func fail(code string) error   { return &Fault{Code: code} }

type Operation struct {
	OperationID  string    `json:"operation_id"`
	BusinessID   string    `json:"business_id"`
	DeviceID     string    `json:"device_id"`
	PurchaseID   string    `json:"purchase_id"`
	BaseRevision int64     `json:"base_revision"`
	Kind         string    `json:"kind"`
	OccurredAt   time.Time `json:"occurred_at"`
	Payload      Payload   `json:"payload"`
}
type Payload struct {
	SessionID        string          `json:"weighing_session_id,omitempty"`
	SourceID         string          `json:"source_version_id"`
	SourceRevision   int64           `json:"expected_source_revision"`
	SourceHash       string          `json:"source_hash,omitempty"`
	HashVersion      string          `json:"source_hash_version,omitempty"`
	Dependency       *string         `json:"depends_on_weighing_operation_id,omitempty"`
	SegmentID        string          `json:"segment_id,omitempty"`
	CommodityID      string          `json:"commodity_id,omitempty"`
	GradeID          string          `json:"grade_id,omitempty"`
	Label            string          `json:"label,omitempty"`
	EntryIDs         []string        `json:"entry_ids,omitempty"`
	PriceID          string          `json:"price_version_id,omitempty"`
	Status           string          `json:"status,omitempty"`
	UnitPrice        json.RawMessage `json:"unit_price_rupiah_per_kg,omitempty"`
	Predecessor      *string         `json:"predecessor_price_version_id,omitempty"`
	Reason           string          `json:"reason,omitempty"`
	ZeroConfirmed    bool            `json:"zero_price_confirmed,omitempty"`
	DiffAcknowledged bool            `json:"diff_acknowledged,omitempty"`
	ReviewDigest     string          `json:"review_digest,omitempty"`
	RoundingPolicy   string          `json:"rounding_policy_version,omitempty"`
	VersionID        string          `json:"commercial_version_id,omitempty"`
	AdjustmentID     string          `json:"adjustment_id,omitempty"`
	BaseVersionID    string          `json:"base_commercial_version_id,omitempty"`
	AdjustmentKind   string          `json:"adjustment_kind,omitempty"`
}
type Receipt struct {
	OperationID    string    `json:"operation_id"`
	PurchaseID     string    `json:"purchase_id"`
	EntityID       string    `json:"entity_id"`
	Revision       int64     `json:"revision"`
	State          State     `json:"state"`
	AcceptedAt     time.Time `json:"accepted_at"`
	SourceRevision int64     `json:"source_revision"`
	VersionID      string    `json:"commercial_version_id,omitempty"`
	ReviewDigest   string    `json:"review_digest,omitempty"`
	Subtotal       *int64    `json:"subtotal_rupiah,omitempty"`
	Total          *int64    `json:"grand_total_rupiah,omitempty"`
	Delta          *int64    `json:"delta_rupiah,omitempty"`
}

var commands = []string{"purchase.create", "purchase.segment.create", "purchase.entries.assign", "purchase.price.set", "purchase.source.refresh", "purchase.review", "purchase.finalize", "purchase.cancel", "purchase.reopen", "purchase.adjustment.create", "purchase.adjustment.segment.create", "purchase.adjustment.entries.assign", "purchase.adjustment.price.set", "purchase.adjustment.review", "purchase.adjustment.apply", "purchase.adjustment.cancel"}

func (op *Operation) validate() error {
	found := false
	for _, k := range commands {
		found = found || op.Kind == k
	}
	if !found {
		return ErrState
	}
	for _, p := range []*string{&op.OperationID, &op.BusinessID, &op.DeviceID, &op.PurchaseID, &op.Payload.SourceID} {
		id, e := normalizeID(*p)
		if e != nil {
			return ErrSource
		}
		*p = id
	}
	p := &op.Payload
	for _, v := range []*string{&p.SessionID, &p.SegmentID, &p.CommodityID, &p.GradeID, &p.PriceID, &p.VersionID, &p.AdjustmentID, &p.BaseVersionID} {
		if *v != "" {
			id, e := normalizeID(*v)
			if e != nil {
				return e
			}
			*v = id
		}
	}
	for _, v := range []*string{p.Predecessor, p.Dependency} {
		if v != nil {
			id, e := normalizeID(*v)
			if e != nil {
				return e
			}
			*v = id
		}
	}
	if op.BaseRevision < 0 || p.SourceRevision < 1 || op.OccurredAt.IsZero() || len(p.Reason) > 500 || len(p.Label) > 160 {
		return ErrSource
	}
	op.OccurredAt = op.OccurredAt.UTC()
	if strings.Contains(op.Kind, "adjustment.") && p.AdjustmentID == "" {
		return ErrState
	}
	if strings.HasSuffix(op.Kind, "entries.assign") {
		if p.SegmentID == "" || len(p.EntryIDs) < 1 || len(p.EntryIDs) > 100 {
			return ErrAssignment
		}
		seen := map[string]bool{}
		for i, id := range p.EntryIDs {
			v, e := normalizeID(id)
			if e != nil || seen[v] {
				return ErrAssignment
			}
			seen[v] = true
			p.EntryIDs[i] = v
		}
	}
	if strings.HasSuffix(op.Kind, "segment.create") && (p.SegmentID == "" || p.CommodityID == "" || p.GradeID == "") {
		return ErrSource
	}
	if strings.HasSuffix(op.Kind, "price.set") {
		if p.SegmentID == "" || p.PriceID == "" || len(p.UnitPrice) == 0 {
			return ErrPrice
		}
		if _, e := p.price(); e != nil {
			return e
		}
	}
	if op.Kind == "purchase.create" || op.Kind == "purchase.source.refresh" || op.Kind == "purchase.adjustment.create" {
		if p.HashVersion != "weighing-source-v1" || len(p.SourceHash) != 64 {
			return ErrSource
		}
	}
	if op.Kind == "purchase.source.refresh" && !p.DiffAcknowledged {
		return ErrSource
	}
	if op.Kind == "purchase.finalize" || op.Kind == "purchase.adjustment.apply" {
		if p.RoundingPolicy != RoundingPolicy || p.VersionID == "" || len(p.ReviewDigest) != 64 {
			return ErrReview
		}
	}
	return nil
}
func (p Payload) price() (Price, error) {
	var value *int64
	if string(p.UnitPrice) != "null" {
		v, e := ParseAmount(string(p.UnitPrice))
		if e != nil {
			return Price{}, e
		}
		value = &v
	}
	return NewPrice(PriceInput{p.PriceID, p.Status, value, p.Reason, p.ZeroConfirmed})
}
func requiredReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return ErrState
	}
	return nil
}
