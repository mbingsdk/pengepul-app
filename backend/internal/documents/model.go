// Package documents projects accepted transactions and serves on-demand PDFs.
// It does not issue or persist documents, and never posts a business effect.
package documents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"lame.local/backend/internal/purchase"
)

type Kind string

const (
	PurchaseFinal    Kind = "PURCHASE_FINAL"
	SaleFinal        Kind = "SALE_FINAL"
	SupplierPayment  Kind = "SUPPLIER_PAYMENT"
	CustomerPayment  Kind = "CUSTOMER_PAYMENT"
	CanonicalVersion      = "transaction-document-v1"
)

var (
	ErrInvalid    = errors.New("INVALID_DOCUMENT_REQUEST")
	ErrForbidden  = errors.New("DOCUMENT_ACCESS_REQUIRED")
	ErrNotFound   = errors.New("ACCEPTED_DOCUMENT_SOURCE_NOT_FOUND")
	ErrIncomplete = errors.New("DOCUMENT_SOURCE_INCOMPLETE")
)

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func validID(v string) bool {
	return uuid.MatchString(v) && v != "00000000-0000-0000-0000-000000000000"
}

// Content has no current balance, paid status, legal invoice number or issuance
// time. Optional fields are absent, never inferred from today's master records.
type Content struct {
	Version       string      `json:"version"`
	BusinessID    string      `json:"business_id"`
	Kind          Kind        `json:"kind"`
	Source        Source      `json:"source"`
	ActorID       string      `json:"actor_id"`
	AcceptedAt    string      `json:"accepted_at"`
	TimeBasis     string      `json:"time_basis"`
	OccurredAt    string      `json:"occurred_at,omitempty"`
	Party         Party       `json:"party"`
	Reason        string      `json:"reason"`
	Commercial    *Commercial `json:"commercial,omitempty"`
	PaymentRupiah *int64      `json:"payment_rupiah,omitempty"`
}

type Source struct {
	ID                string `json:"id"`
	VersionID         string `json:"version_id,omitempty"`
	OperationID       string `json:"operation_id,omitempty"`
	DeviceID          string `json:"device_id,omitempty"`
	SessionID         string `json:"weighing_session_id,omitempty"`
	WeighingVersionID string `json:"weighing_version_id,omitempty"`
	SourceHash        string `json:"source_hash,omitempty"`
	ReviewHash        string `json:"review_hash,omitempty"`
	PriorVersionID    string `json:"prior_version_id,omitempty"`
	AdjustmentID      string `json:"adjustment_id,omitempty"`
	AdjustmentKind    string `json:"adjustment_kind,omitempty"`
}
type Party struct {
	Kind     string  `json:"kind"`
	ID       string  `json:"id"`
	Revision int64   `json:"revision,omitempty"`
	Name     *string `json:"name,omitempty"`
	Phone    *string `json:"phone,omitempty"`
	Address  *string `json:"address,omitempty"`
}
type Commercial struct {
	RoundingPolicy   string `json:"rounding_policy"`
	Items            []Item `json:"items"`
	TotalGrams       int64  `json:"total_grams"`
	SubtotalRupiah   int64  `json:"subtotal_rupiah"`
	GrandTotalRupiah int64  `json:"grand_total_rupiah"`
	DeltaRupiah      *int64 `json:"delta_rupiah,omitempty"`
}
type Item struct {
	SegmentID      string  `json:"segment_id"`
	CommodityID    string  `json:"commodity_id"`
	GradeID        string  `json:"grade_id"`
	CommodityName  *string `json:"commodity_name,omitempty"`
	GradeName      *string `json:"grade_name,omitempty"`
	PriceVersionID string  `json:"price_version_id,omitempty"`
	PackageCount   *int64  `json:"package_count,omitempty"`
	Grams          int64   `json:"grams"`
	RupiahPerKg    int64   `json:"rupiah_per_kg"`
	Remainder      int64   `json:"remainder"`
	SubtotalRupiah int64   `json:"subtotal_rupiah"`
	ZeroConfirmed  bool    `json:"zero_confirmed"`
	PriceReason    string  `json:"price_reason"`
}

// Document owns immutable bytes. Content returns a fresh defensive copy.
// Only Store.Read can construct an accepted document outside this package.
type Document struct{ canonical, digest string }

func (d Document) Canonical() string { return d.canonical }
func (d Document) Digest() string    { return d.digest }
func (d Document) Content() Content {
	var c Content
	_ = json.Unmarshal([]byte(d.canonical), &c)
	return c
}
func hash(s string) string { n := sha256.Sum256([]byte(s)); return hex.EncodeToString(n[:]) }
func timestamp(t time.Time) (string, error) {
	if t.IsZero() || t.Year() < 1 || t.Year() > 9999 {
		return "", ErrIncomplete
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}

func seal(c Content) (Document, error) {
	if !validID(c.BusinessID) || !validID(c.Source.ID) || !validID(c.ActorID) || !validID(c.Party.ID) {
		return Document{}, ErrIncomplete
	}
	for _, id := range []string{c.Source.VersionID, c.Source.OperationID, c.Source.DeviceID, c.Source.SessionID, c.Source.WeighingVersionID, c.Source.PriorVersionID, c.Source.AdjustmentID} {
		if id != "" && !validID(id) {
			return Document{}, ErrIncomplete
		}
	}
	at, e := time.Parse(time.RFC3339Nano, c.AcceptedAt)
	if e != nil {
		return Document{}, ErrIncomplete
	}
	if c.AcceptedAt, e = timestamp(at); e != nil {
		return Document{}, e
	}
	if c.OccurredAt != "" {
		at, e = time.Parse(time.RFC3339Nano, c.OccurredAt)
		if e != nil {
			return Document{}, ErrIncomplete
		}
		if c.OccurredAt, e = timestamp(at); e != nil {
			return Document{}, e
		}
	}
	if c.TimeBasis != "SERVER_ACCEPTED" && !(c.Kind == PurchaseFinal && c.TimeBasis == "SERVER_VERSION_CREATED" && c.Source.OperationID == "") {
		return Document{}, ErrIncomplete
	}
	if c.Kind == PurchaseFinal || c.Kind == SaleFinal {
		if c.Commercial == nil || c.PaymentRupiah != nil || c.Source.VersionID == "" {
			return Document{}, ErrIncomplete
		}
		if c.Kind == PurchaseFinal && c.Party.Kind != "SUPPLIER" || c.Kind == SaleFinal && c.Party.Kind != "CUSTOMER" {
			return Document{}, ErrIncomplete
		}
		v := *c.Commercial
		if v.RoundingPolicy != purchase.RoundingPolicy || len(v.Items) > 10000 || (len(v.Items) == 0 && c.Source.AdjustmentID == "") {
			return Document{}, ErrIncomplete
		}
		v.Items = append([]Item{}, v.Items...)
		sort.Slice(v.Items, func(i, j int) bool { return v.Items[i].SegmentID < v.Items[j].SegmentID })
		weights, amounts := []int64{}, []int64{}
		for i, item := range v.Items {
			if !validID(item.SegmentID) || !validID(item.CommodityID) || !validID(item.GradeID) || (i > 0 && item.SegmentID == v.Items[i-1].SegmentID) || (item.PriceVersionID != "" && !validID(item.PriceVersionID)) || (item.PackageCount != nil && *item.PackageCount < 1) {
				return Document{}, ErrIncomplete
			}
			if item.RupiahPerKg == 0 && (!item.ZeroConfirmed || strings.TrimSpace(item.PriceReason) == "") {
				return Document{}, ErrIncomplete
			}
			a, e := purchase.CalculateLine([]int64{item.Grams}, item.RupiahPerKg)
			if e != nil {
				return Document{}, e
			}
			if a.Rupiah != item.SubtotalRupiah || a.Remainder != item.Remainder {
				return Document{}, ErrIncomplete
			}
			weights = append(weights, item.Grams)
			amounts = append(amounts, item.SubtotalRupiah)
		}
		v.TotalGrams, e = purchase.Sum(weights)
		if e != nil {
			return Document{}, e
		}
		total, e := purchase.Sum(amounts)
		if e != nil {
			return Document{}, e
		}
		if total != v.SubtotalRupiah || total != v.GrandTotalRupiah {
			return Document{}, ErrIncomplete
		}
		c.Commercial = &v
	} else if c.Kind == SupplierPayment || c.Kind == CustomerPayment {
		if c.Commercial != nil || c.PaymentRupiah == nil || *c.PaymentRupiah <= 0 || c.Source.OperationID == "" || c.Source.VersionID != "" || c.OccurredAt == "" || strings.TrimSpace(c.Reason) == "" {
			return Document{}, ErrIncomplete
		}
		if c.Kind == SupplierPayment && c.Party.Kind != "SUPPLIER" || c.Kind == CustomerPayment && c.Party.Kind != "CUSTOMER" {
			return Document{}, ErrIncomplete
		}
	} else {
		return Document{}, ErrIncomplete
	}
	c.Version = CanonicalVersion
	// PostgreSQL text is UTF-8; reject malformed Go strings rather than silently
	// replacing them in JSON. Numeric JSON is always typed int64.
	texts := []string{c.Reason}
	for _, s := range []*string{c.Party.Name, c.Party.Phone, c.Party.Address} {
		if s != nil {
			texts = append(texts, *s)
		}
	}
	if c.Commercial != nil {
		for _, i := range c.Commercial.Items {
			texts = append(texts, i.PriceReason)
			for _, s := range []*string{i.CommodityName, i.GradeName} {
				if s != nil {
					texts = append(texts, *s)
				}
			}
		}
	}
	for _, s := range texts {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return Document{}, ErrIncomplete
		}
	}
	b, e := json.Marshal(c)
	if e != nil {
		return Document{}, e
	}
	return Document{string(b), hash(string(b))}, nil
}
