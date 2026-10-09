package purchase

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func normalizeID(id string) (string, error) {
	if !uuid.MatchString(id) {
		return "", ErrSource
	}
	return strings.ToLower(id), nil
}
func nullableID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
func digest(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

type Entry struct {
	ID, CorrectionID               string
	Sequence                       int64
	CommodityID, GradeID, PresetID string
	Gross, Tare, Net               int64
	Status                         string
}
type SourceInput struct {
	BusinessID, SessionID, SupplierID string
	Revision                          int64
	Finalized                         bool
	ExpectedEntries                   int
	Entries                           []Entry
}

// Source owns a defensive copy; callers cannot rewrite a captured manifest.
type Source struct {
	input     SourceInput
	canonical string
	hash      string
}

func NewSource(in SourceInput) (Source, error) {
	if !in.Finalized || in.Revision < 1 || len(in.Entries) == 0 || len(in.Entries) > 10000 || in.ExpectedEntries != len(in.Entries) {
		return Source{}, ErrSource
	}
	var err error
	for _, p := range []*string{&in.BusinessID, &in.SessionID, &in.SupplierID} {
		*p, err = normalizeID(*p)
		if err != nil {
			return Source{}, err
		}
	}
	in.Entries = append([]Entry(nil), in.Entries...)
	ids := map[string]bool{}
	sequences := map[int64]bool{}
	weights := []int64{}
	tuples := make([]any, 0, len(in.Entries))
	for i := range in.Entries {
		e := &in.Entries[i]
		for _, p := range []*string{&e.ID, &e.CommodityID, &e.GradeID} {
			*p, err = normalizeID(*p)
			if err != nil {
				return Source{}, err
			}
		}
		for _, p := range []*string{&e.CorrectionID, &e.PresetID} {
			if *p != "" {
				*p, err = normalizeID(*p)
				if err != nil {
					return Source{}, err
				}
			}
		}
		if ids[e.ID] || sequences[e.Sequence] || e.Sequence < 1 || e.Sequence > 10000 || e.Gross < 0 || e.Tare < 0 || e.Tare > e.Gross || e.Net != e.Gross-e.Tare || (e.Status != "ACTIVE" && e.Status != "CANCELED") {
			return Source{}, ErrSource
		}
		if e.Status == "CANCELED" && e.CorrectionID == "" {
			return Source{}, ErrSource
		}
		ids[e.ID] = true
		sequences[e.Sequence] = true
		if e.Status == "ACTIVE" {
			weights = append(weights, e.Net)
		}
	}
	if _, err = Sum(weights); err != nil {
		return Source{}, err
	}
	sort.Slice(in.Entries, func(i, j int) bool { return in.Entries[i].Sequence < in.Entries[j].Sequence })
	for _, e := range in.Entries {
		tuples = append(tuples, []any{e.ID, nullableID(e.CorrectionID), e.Sequence, e.CommodityID, e.GradeID, nullableID(e.PresetID), e.Gross, e.Tare, e.Net, e.Status})
	}
	wire := struct {
		Version    string `json:"version"`
		BusinessID string `json:"business_id"`
		SessionID  string `json:"session_id"`
		Revision   int64  `json:"session_revision"`
		SupplierID string `json:"supplier_id"`
		Entries    []any  `json:"entries"`
	}{"weighing-source-v1", in.BusinessID, in.SessionID, in.Revision, in.SupplierID, tuples}
	data, err := json.Marshal(wire)
	if err != nil {
		return Source{}, err
	}
	return Source{in, string(data), digest(data)}, nil
}
func (s Source) Canonical() string { return s.canonical }
func (s Source) Hash() string      { return s.hash }
func (s Source) Revision() int64   { return s.input.Revision }
func (s Source) Entries() []Entry  { return append([]Entry(nil), s.input.Entries...) }
func (s Source) Net() int64 {
	var n int64
	for _, e := range s.input.Entries {
		if e.Status == "ACTIVE" {
			n += e.Net
		}
	}
	return n
}

type PriceInput struct {
	ID, Status    string
	RupiahPerKg   *int64
	Reason        string
	ZeroConfirmed bool
}
type Price struct {
	id, status    string
	rate          *int64
	reason        string
	zeroConfirmed bool
}

func NewPrice(in PriceInput) (Price, error) {
	id, err := normalizeID(in.ID)
	if err != nil {
		return Price{}, err
	}
	if in.Status != "FINAL" && in.Status != "PROVISIONAL" {
		return Price{}, ErrState
	}
	if in.RupiahPerKg == nil {
		if in.Status == "FINAL" {
			return Price{}, ErrPrice
		}
		return Price{id: id, status: in.Status}, nil
	}
	rate := *in.RupiahPerKg
	if rate < 0 {
		return Price{}, ErrAmount
	}
	if rate == 0 && (!in.ZeroConfirmed || strings.TrimSpace(in.Reason) == "") {
		return Price{}, ErrState
	}
	return Price{id, in.Status, &rate, in.Reason, in.ZeroConfirmed}, nil
}

type Segment struct {
	ID, CommodityID, GradeID string
	Price                    Price
	EntryIDs                 []string
}
type ReviewInput struct {
	BusinessID, PurchaseID            string
	Revision                          int64
	Source                            Source
	Kind, AdjustmentID, BaseVersionID string
	Segments                          []Segment
}
type Review struct {
	input           ReviewInput
	canonical, hash string
	total           int64
	final           bool
}

func NewReview(in ReviewInput) (Review, error) {
	if in.Source.hash == "" || in.Revision < 1 {
		return Review{}, ErrSource
	}
	var err error
	for _, p := range []*string{&in.BusinessID, &in.PurchaseID} {
		*p, err = normalizeID(*p)
		if err != nil {
			return Review{}, err
		}
	}
	if in.BusinessID != in.Source.input.BusinessID {
		return Review{}, ErrSource
	}
	if in.Kind == "BASE_FINAL" {
		if in.AdjustmentID != "" || in.BaseVersionID != "" || in.Source.Net() <= 0 {
			return Review{}, ErrState
		}
	} else if in.Kind == "ADJUSTMENT" {
		for _, p := range []*string{&in.AdjustmentID, &in.BaseVersionID} {
			*p, err = normalizeID(*p)
			if err != nil {
				return Review{}, err
			}
		}
	} else {
		return Review{}, ErrState
	}
	entries := map[string]Entry{}
	for _, e := range in.Source.input.Entries {
		if e.Status == "ACTIVE" {
			entries[e.ID] = e
		}
	}
	used := map[string]bool{}
	segments := map[string]bool{}
	totals := []int64{}
	tuples := []any{}
	allFinal := true
	in.Segments = append([]Segment(nil), in.Segments...)
	for i := range in.Segments {
		s := &in.Segments[i]
		for _, p := range []*string{&s.ID, &s.CommodityID, &s.GradeID} {
			*p, err = normalizeID(*p)
			if err != nil {
				return Review{}, err
			}
		}
		if segments[s.ID] || len(s.EntryIDs) == 0 {
			return Review{}, ErrAssignment
		}
		segments[s.ID] = true
		if s.Price.rate == nil {
			return Review{}, ErrPrice
		}
		allFinal = allFinal && s.Price.status == "FINAL"
		s.EntryIDs = append([]string(nil), s.EntryIDs...)
		weights := []int64{}
		for j, id := range s.EntryIDs {
			id, err = normalizeID(id)
			if err != nil {
				return Review{}, err
			}
			s.EntryIDs[j] = id
			e, ok := entries[id]
			if !ok || used[id] || e.CommodityID != s.CommodityID || e.GradeID != s.GradeID {
				return Review{}, ErrAssignment
			}
			used[id] = true
			weights = append(weights, e.Net)
		}
		sort.Strings(s.EntryIDs)
		amount, err := CalculateLine(weights, *s.Price.rate)
		if err != nil {
			return Review{}, err
		}
		totals = append(totals, amount.Rupiah)
	}
	if len(used) != len(entries) {
		return Review{}, ErrAssignment
	}
	total, err := Sum(totals)
	if err != nil {
		return Review{}, err
	}
	sort.Slice(in.Segments, func(i, j int) bool { return in.Segments[i].ID < in.Segments[j].ID })
	for _, s := range in.Segments {
		weights := []int64{}
		for _, id := range s.EntryIDs {
			weights = append(weights, entries[id].Net)
		}
		a, _ := CalculateLine(weights, *s.Price.rate)
		tuples = append(tuples, []any{s.ID, s.CommodityID, s.GradeID, s.Price.id, s.Price.status, *s.Price.rate, s.EntryIDs, a.Grams, a.Rupiah})
	}
	wire := struct {
		Version       string `json:"version"`
		BusinessID    string `json:"business_id"`
		PurchaseID    string `json:"purchase_id"`
		Revision      int64  `json:"reviewed_revision"`
		SourceHash    string `json:"source_hash"`
		Policy        string `json:"rounding_policy_version"`
		Kind          string `json:"review_kind"`
		AdjustmentID  any    `json:"adjustment_id"`
		BaseVersionID any    `json:"base_commercial_version_id"`
		Segments      []any  `json:"segments"`
		Subtotal      int64  `json:"subtotal_rupiah"`
		Total         int64  `json:"grand_total_rupiah"`
	}{"purchase-review-v1", in.BusinessID, in.PurchaseID, in.Revision, in.Source.hash, RoundingPolicy, in.Kind, nullableID(in.AdjustmentID), nullableID(in.BaseVersionID), tuples, total, total}
	data, err := json.Marshal(wire)
	if err != nil {
		return Review{}, err
	}
	return Review{in, string(data), digest(data), total, allFinal}, nil
}
func (r Review) Canonical() string { return r.canonical }
func (r Review) Digest() string    { return r.hash }
func (r Review) Total() int64      { return r.total }
func (r Review) CanFinalize() bool { return r.hash != "" && r.final }
