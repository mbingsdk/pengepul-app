// Package sales prepares commercial drafts/reviews only. It cannot finalize sales.
package sales

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"lame.local/backend/internal/purchase"
)

var (
	ErrInvalid                 = errors.New("INVALID_SALE")
	ErrUnpriced                = errors.New("SALE_UNPRICED")
	ErrStale                   = errors.New("STALE_SALE_REVIEW")
	ErrReused                  = errors.New("OPERATION_REUSED")
	ErrFinalizationUnavailable = errors.New("SALES_FINALIZATION_UNAVAILABLE")
)

const RoundingPolicy = purchase.RoundingPolicy

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func validID(s string) bool {
	return uuidPattern.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func textOK(s string, max int, required bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && len(s) <= max && (!required || strings.TrimSpace(s) != "")
}
func hash(s string) string     { n := sha256.Sum256([]byte(s)); return hex.EncodeToString(n[:]) }
func requestHash(v any) string { b, _ := json.Marshal(v); return hash(string(b)) }

type Customer struct {
	BusinessID string
	ID         string
	Revision   int64
	Name       string
	Phone      *string
	Address    string
	Notes      string
	Active     bool
}

func (c Customer) Validate() error {
	if !validID(c.BusinessID) || !validID(c.ID) || c.Revision < 0 || !textOK(c.Name, 500, true) || !textOK(c.Address, 4000, false) || !textOK(c.Notes, 4000, false) ||
		(c.Phone != nil && !textOK(*c.Phone, 100, true)) {
		return ErrInvalid
	}
	return nil
}

type Segment struct {
	ID            string
	CommodityID   string
	GradeID       string
	Grams         int64
	RupiahPerKg   *int64 // nil is unpriced, never an implicit zero.
	ZeroConfirmed bool
	ZeroReason    string
}

func (s Segment) Validate() error {
	if !validID(s.ID) || !validID(s.CommodityID) || !validID(s.GradeID) || s.Grams <= 0 || !textOK(s.ZeroReason, 1000, false) {
		return ErrInvalid
	}
	if s.RupiahPerKg != nil && *s.RupiahPerKg < 0 {
		return ErrInvalid
	}
	if s.RupiahPerKg != nil && *s.RupiahPerKg == 0 {
		if !s.ZeroConfirmed || !textOK(s.ZeroReason, 1000, true) {
			return ErrInvalid
		}
	} else if s.ZeroConfirmed || s.ZeroReason != "" {
		return ErrInvalid
	}
	return nil
}

type Draft struct {
	BusinessID string
	ID         string
	Revision   int64
	CustomerID string
	Segments   []Segment
}

func (d Draft) Validate() error {
	if !validID(d.BusinessID) || !validID(d.ID) || !validID(d.CustomerID) || d.Revision < 0 || len(d.Segments) > 1000 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	weights := make([]int64, 0, len(d.Segments))
	for _, s := range d.Segments {
		if e := s.Validate(); e != nil {
			return e
		}
		if seen[s.ID] {
			return ErrInvalid
		}
		seen[s.ID] = true
		weights = append(weights, s.Grams)
	}
	_, e := purchase.Sum(weights)
	return e
}

// Review exposes value accessors only; callers cannot mutate a reviewed snapshot.
type Review struct {
	canonical, digest string
	total             int64
}

func (r Review) Canonical() string { return r.canonical }
func (r Review) Hash() string      { return r.digest }
func (r Review) Total() int64      { return r.total }
func NewReview(d Draft, c Customer) (Review, error) {
	if e := d.Validate(); e != nil {
		return Review{}, e
	}
	if e := c.Validate(); e != nil {
		return Review{}, e
	}
	if d.Revision < 1 || c.Revision < 1 || !c.Active || c.BusinessID != d.BusinessID || c.ID != d.CustomerID || len(d.Segments) == 0 {
		return Review{}, ErrInvalid
	}
	phone := "-"
	if c.Phone != nil {
		phone = hex.EncodeToString([]byte(*c.Phone))
	}
	var out strings.Builder
	fmt.Fprintf(&out, "sales-review-v1\n%s\n%s\n%d\n%s\n%d\n%x\n%s\n%x\n%x\n%s\n", d.BusinessID, d.ID, d.Revision, c.ID, c.Revision, c.Name, phone, c.Address, c.Notes, RoundingPolicy)
	lines := append([]Segment(nil), d.Segments...)
	sort.Slice(lines, func(i, j int) bool { return lines[i].ID < lines[j].ID })
	var amounts []int64
	for _, s := range lines {
		if s.RupiahPerKg == nil {
			return Review{}, ErrUnpriced
		}
		amount, e := purchase.CalculateLine([]int64{s.Grams}, *s.RupiahPerKg)
		if e != nil {
			return Review{}, e
		}
		confirmed := 0
		if s.ZeroConfirmed {
			confirmed = 1
		}
		fmt.Fprintf(&out, "%s|%s|%s|%d|%d|%d|%x|%d\n", s.ID, s.CommodityID, s.GradeID, s.Grams, *s.RupiahPerKg, confirmed, s.ZeroReason, amount.Rupiah)
		amounts = append(amounts, amount.Rupiah)
	}
	total, e := purchase.Sum(amounts)
	if e != nil {
		return Review{}, e
	}
	fmt.Fprintf(&out, "TOTAL|%d\n", total)
	canonical := out.String()
	return Review{canonical, hash(canonical), total}, nil
}
func (r Review) Current(d Draft, c Customer) bool {
	next, e := NewReview(d, c)
	return e == nil && next.digest == r.digest
}

// FinalizationIntent is the future transaction's binding, not a posting adapter.
// Implementing it requires atomic SALE_OUT + a separate customer receivable ledger
// + immutable final commercial version + unique receipt. Neither effect may commit alone.
type FinalizationIntent struct{ BusinessID, SaleID, ReviewID, ReviewHash, OperationID string }

func (FinalizationIntent) ValidateForPosting() error { return ErrFinalizationUnavailable }
