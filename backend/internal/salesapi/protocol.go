// Package salesapi exposes separately authorized commercial and receivable commands.
package salesapi

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"lame.local/backend/internal/sales"
)

const (
	Read           = "sales.read"
	CustomerWrite  = "customer.write"
	Write          = "sales.write"
	ReceivableRead = "receivable.read"
	PaymentRecord  = "customer.payment"
)

type fault string

func (f fault) Error() string { return string(f) }
func normalizeID(s string) (string, error) {
	var id pgtype.UUID
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || id.Scan(s) != nil || id.Bytes == [16]byte{} {
		return "", fault("INVALID_REQUEST")
	}
	return strings.ToLower(s), nil
}
func validID(s string) bool { normalized, e := normalizeID(s); return e == nil && normalized == s }

type Customer struct {
	ID       string  `json:"id"`
	Revision *int64  `json:"revision"`
	Name     string  `json:"name"`
	Phone    *string `json:"phone"`
	Address  string  `json:"address"`
	Notes    string  `json:"notes"`
	Active   *bool   `json:"active"`
}
type Segment struct {
	ID            string `json:"id"`
	CommodityID   string `json:"commodity_id"`
	GradeID       string `json:"grade_id"`
	Grams         int64  `json:"grams"`
	Price         *int64 `json:"rupiah_per_kg"`
	ZeroConfirmed bool   `json:"zero_confirmed"`
	ZeroReason    string `json:"zero_reason"`
}
type Draft struct {
	ID         string    `json:"id"`
	Revision   *int64    `json:"revision"`
	CustomerID string    `json:"customer_id"`
	Segments   []Segment `json:"segments"`
}
type Review struct {
	SaleID   string `json:"sale_id"`
	ID       string `json:"review_id"`
	Revision int64  `json:"draft_revision"`
	Hash     string `json:"review_hash"`
}
type Finalize struct {
	Review
	CustomerID string `json:"customer_id"`
	SourceID   string `json:"source_id"`
}
type Payment struct {
	SourceID   string    `json:"source_id"`
	CustomerID string    `json:"customer_id"`
	Amount     int64     `json:"amount_rupiah"`
	OccurredAt time.Time `json:"occurred_at"`
}
type Command struct {
	BusinessID  string    `json:"business_id"`
	DeviceID    string    `json:"device_id"`
	OperationID string    `json:"operation_id"`
	Reason      string    `json:"reason"`
	Customer    *Customer `json:"customer,omitempty"`
	Draft       *Draft    `json:"draft,omitempty"`
	Review      *Review   `json:"review,omitempty"`
	Finalize    *Finalize `json:"finalize,omitempty"`
	Payment     *Payment  `json:"payment,omitempty"`
}

func scope(kind string) string {
	switch kind {
	case "CUSTOMER":
		return CustomerWrite
	case "DRAFT", "REVIEW", "FINALIZE":
		return Write
	case "PAYMENT":
		return PaymentRecord
	}
	return ""
}
func (c Command) customer() sales.Customer {
	return sales.Customer{BusinessID: c.BusinessID, ID: c.Customer.ID, Revision: *c.Customer.Revision, Name: c.Customer.Name, Phone: c.Customer.Phone, Address: c.Customer.Address, Notes: c.Customer.Notes, Active: *c.Customer.Active}
}
func (c Command) draft() sales.Draft {
	d := sales.Draft{BusinessID: c.BusinessID, ID: c.Draft.ID, Revision: *c.Draft.Revision, CustomerID: c.Draft.CustomerID}
	for _, x := range c.Draft.Segments {
		d.Segments = append(d.Segments, sales.Segment{ID: x.ID, CommodityID: x.CommodityID, GradeID: x.GradeID, Grams: x.Grams, RupiahPerKg: x.Price, ZeroConfirmed: x.ZeroConfirmed, ZeroReason: x.ZeroReason})
	}
	return d
}
func (c Command) finalize(actor string) sales.FinalizeRequest {
	x := c.Finalize
	return sales.FinalizeRequest{BusinessID: c.BusinessID, SaleID: x.SaleID, SourceID: x.SourceID, OperationID: c.OperationID, CustomerID: x.CustomerID, ReviewID: x.ID, ReviewHash: x.Hash, ActorID: actor, Reason: c.Reason, DraftRevision: x.Revision}
}
func (c *Command) validate(kind string) error {
	if !validID(c.BusinessID) || !validID(c.DeviceID) || !validID(c.OperationID) || !utf8.ValidString(c.Reason) || strings.ContainsRune(c.Reason, 0) || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 500 {
		return fault("INVALID_REQUEST")
	}
	count := 0
	for _, present := range []bool{c.Customer != nil, c.Draft != nil, c.Review != nil, c.Finalize != nil, c.Payment != nil} {
		if present {
			count++
		}
	}
	if count != 1 {
		return fault("INVALID_REQUEST")
	}
	switch kind {
	case "CUSTOMER":
		if c.Customer == nil || c.Customer.Revision == nil || c.Customer.Active == nil {
			return fault("INVALID_REQUEST")
		}
		return c.customer().Validate()
	case "DRAFT":
		if c.Draft == nil || c.Draft.Revision == nil {
			return fault("INVALID_REQUEST")
		}
		return c.draft().Validate()
	case "REVIEW":
		if c.Review == nil {
			return fault("INVALID_REQUEST")
		}
		r := c.Review
		if !validID(r.SaleID) || !validID(r.ID) || r.Revision < 1 || len(r.Hash) != 64 || strings.Trim(r.Hash, "0123456789abcdef") != "" {
			return fault("INVALID_REQUEST")
		}
	case "FINALIZE":
		if c.Finalize == nil {
			return fault("INVALID_REQUEST")
		}
		return c.finalize(c.DeviceID).Validate() // actor shape only; server actor supplied later.
	case "PAYMENT":
		if c.Payment == nil {
			return fault("INVALID_REQUEST")
		}
		p := c.Payment
		if !validID(p.SourceID) || !validID(p.CustomerID) || p.Amount <= 0 || p.OccurredAt.IsZero() || p.OccurredAt.Year() < 1 || p.OccurredAt.Year() > 9999 {
			return fault("INVALID_REQUEST")
		}
		normalized := *p
		normalized.OccurredAt = p.OccurredAt.UTC()
		c.Payment = &normalized
	default:
		return fault("INVALID_REQUEST")
	}
	return nil
}

// Check duplicate keys and null scalars before typed, unknown-field-strict decoding.
// int64 fields reject decimal/exponent/quoted/overflow input; no float conversion.
func decode(raw []byte, out any) error {
	if !utf8.Valid(raw) {
		return fault("INVALID_REQUEST")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int, string) error
	walk = func(depth int, key string) error {
		if depth > 16 {
			return fault("INVALID_REQUEST")
		}
		token, e := d.Token()
		if e != nil {
			return e
		}
		if token == nil && key != "phone" && key != "rupiah_per_kg" {
			return fault("INVALID_REQUEST")
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					k, e := d.Token()
					if e != nil {
						return e
					}
					name, ok := k.(string)
					if !ok || seen[name] {
						return fault("INVALID_REQUEST")
					}
					seen[name] = true
					if e = walk(depth+1, name); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e = walk(depth+1, ""); e != nil {
						return e
					}
				}
			default:
				return fault("INVALID_REQUEST")
			}
			_, e = d.Token()
			return e
		}
		return nil
	}
	if walk(0, "") != nil {
		return fault("INVALID_REQUEST")
	}
	if _, e := d.Token(); e != io.EOF {
		return fault("INVALID_REQUEST")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(&struct{}{}) != io.EOF {
		return fault("INVALID_REQUEST")
	}
	return nil
}
