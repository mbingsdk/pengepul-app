package purchase

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

type goldenFile struct {
	PriceCases []struct {
		ID, Status, Reason, Total string
		Price                     *string
		Confirmed                 bool
		ReviewError               string `json:"review_error"`
		PriceError                string `json:"price_error"`
		FinalizeError             string `json:"finalize_error"`
	} `json:"price_cases"`
	Money []struct {
		ID       string
		Segments []struct {
			Grams []string
			Price string
		}
		Total, Error string
	}
	Deltas        []struct{ ID, Previous, Replacement, Delta string }
	InvalidTokens []string `json:"invalid_tokens"`
	Hashes        []struct{ ID, Canonical, SHA256 string }
}

func TestSharedPriceStateVectors(t *testing.T) {
	_, _, template, _, _ := fixtureObjects(t)
	input := template.input.Source.input
	input.Entries = append([]Entry(nil), input.Entries[:1]...)
	input.ExpectedEntries = 1
	input.Entries[0].Gross = 1000
	input.Entries[0].Tare = 0
	input.Entries[0].Net = 1000
	source, err := NewSource(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range goldens(t).PriceCases {
		t.Run(v.ID, func(t *testing.T) {
			var rate *int64
			if v.Price != nil {
				value := mustAmount(t, *v.Price)
				rate = &value
			}
			price, e := NewPrice(PriceInput{ID: template.input.Segments[0].Price.id, Status: v.Status, RupiahPerKg: rate, Reason: v.Reason, ZeroConfirmed: v.Confirmed})
			if v.PriceError != "" {
				if e == nil || e.Error() != v.PriceError {
					t.Fatalf("price error %v", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			in := template.input
			in.Source = source
			in.Segments = append([]Segment(nil), in.Segments[:1]...)
			in.Segments[0].Price = price
			r, e := NewReview(in)
			if v.ReviewError != "" {
				if e == nil || e.Error() != v.ReviewError {
					t.Fatalf("review error %v", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if r.Total() != mustAmount(t, v.Total) {
				t.Fatal(r.Total())
			}
			if r.CanFinalize() != (v.FinalizeError == "") {
				t.Fatal("incorrect finalizability")
			}
		})
	}
}

func goldens(t *testing.T) goldenFile {
	t.Helper()
	b, e := os.ReadFile("../../../testdata/purchase/golden.json")
	if e != nil {
		t.Fatal(e)
	}
	var g goldenFile
	if e = json.Unmarshal(b, &g); e != nil {
		t.Fatal(e)
	}
	return g
}
func mustAmount(t *testing.T, s string) int64 {
	t.Helper()
	v, e := ParseAmount(s)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestSharedMoneyVectors(t *testing.T) {
	g := goldens(t)
	for _, v := range g.Money {
		t.Run(v.ID, func(t *testing.T) {
			var amounts []int64
			var err error
			for _, s := range v.Segments {
				var weights []int64
				for _, w := range s.Grams {
					var n int64
					n, err = ParseAmount(w)
					if err != nil {
						break
					}
					weights = append(weights, n)
				}
				if err != nil {
					break
				}
				var price int64
				price, err = ParseAmount(s.Price)
				if err != nil {
					break
				}
				var a LineAmount
				a, err = CalculateLine(weights, price)
				if err != nil {
					break
				}
				amounts = append(amounts, a.Rupiah)
			}
			var got int64
			if err == nil {
				got, err = Sum(amounts)
			}
			if v.Error != "" {
				if err == nil || err.Error() != v.Error {
					t.Fatalf("want %s got %v", v.Error, err)
				}
				return
			}
			if err != nil || got != mustAmount(t, v.Total) {
				t.Fatalf("total %d: %v", got, err)
			}
		})
	}
	for _, v := range g.Deltas {
		t.Run(v.ID, func(t *testing.T) {
			got, e := Delta(mustAmount(t, v.Previous), mustAmount(t, v.Replacement))
			var expected int64
			if e2 := json.Unmarshal([]byte(v.Delta), &expected); e2 != nil {
				t.Fatal(e2)
			}
			if e != nil || got != expected {
				t.Fatalf("delta %d: %v", got, e)
			}
		})
	}
	for _, s := range g.InvalidTokens {
		if _, e := ParseAmount(s); !errors.Is(e, ErrAmount) {
			t.Errorf("accepted token %q", s)
		}
	}
	if _, e := NextRevision(math.MaxInt64); !errors.Is(e, ErrOverflow) {
		t.Fatal(e)
	}
	if _, e := Delta(-1, 0); !errors.Is(e, ErrAmount) {
		t.Fatal(e)
	}
}
func decode[T any](t *testing.T, b json.RawMessage) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func sourceFixture(t *testing.T, canonical string) Source {
	t.Helper()
	var w struct {
		BusinessID string              `json:"business_id"`
		SessionID  string              `json:"session_id"`
		SupplierID string              `json:"supplier_id"`
		Revision   int64               `json:"session_revision"`
		Entries    [][]json.RawMessage `json:"entries"`
	}
	if e := json.Unmarshal([]byte(canonical), &w); e != nil {
		t.Fatal(e)
	}
	in := SourceInput{BusinessID: w.BusinessID, SessionID: w.SessionID, SupplierID: w.SupplierID, Revision: w.Revision, Finalized: true, ExpectedEntries: len(w.Entries)}
	for _, e := range w.Entries {
		in.Entries = append(in.Entries, Entry{decode[string](t, e[0]), decode[string](t, e[1]), decode[int64](t, e[2]), decode[string](t, e[3]), decode[string](t, e[4]), decode[string](t, e[5]), decode[int64](t, e[6]), decode[int64](t, e[7]), decode[int64](t, e[8]), decode[string](t, e[9])})
	}
	// Intentionally invert incoming order; construction must canonicalize it.
	for i, j := 0, len(in.Entries)-1; i < j; i, j = i+1, j-1 {
		in.Entries[i], in.Entries[j] = in.Entries[j], in.Entries[i]
	}
	s, e := NewSource(in)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func reviewFixture(t *testing.T, canonical string, sources map[string]Source) Review {
	t.Helper()
	w := decode[map[string]json.RawMessage](t, []byte(canonical))
	in := ReviewInput{BusinessID: decode[string](t, w["business_id"]), PurchaseID: decode[string](t, w["purchase_id"]), Revision: decode[int64](t, w["reviewed_revision"]), Source: sources[decode[string](t, w["source_hash"])], Kind: decode[string](t, w["review_kind"]), AdjustmentID: decode[string](t, w["adjustment_id"]), BaseVersionID: decode[string](t, w["base_commercial_version_id"])}
	for _, s := range decode[[][]json.RawMessage](t, w["segments"]) {
		rate := decode[int64](t, s[5])
		price, e := NewPrice(PriceInput{ID: decode[string](t, s[3]), Status: decode[string](t, s[4]), RupiahPerKg: &rate, Reason: "fixture zero", ZeroConfirmed: true})
		if e != nil {
			t.Fatal(e)
		}
		in.Segments = append(in.Segments, Segment{decode[string](t, s[0]), decode[string](t, s[1]), decode[string](t, s[2]), price, decode[[]string](t, s[6])})
	}
	for i, j := 0, len(in.Segments)-1; i < j; i, j = i+1, j-1 {
		in.Segments[i], in.Segments[j] = in.Segments[j], in.Segments[i]
	}
	r, e := NewReview(in)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func fixtureObjects(t *testing.T) (Source, Source, Review, Review, Review) {
	t.Helper()
	g := goldens(t)
	sources := map[string]Source{}
	var ss []Source
	var rr []Review
	for _, v := range g.Hashes {
		if strings.HasPrefix(v.ID, "S") {
			s := sourceFixture(t, v.Canonical)
			sources[s.hash] = s
			ss = append(ss, s)
		} else {
			rr = append(rr, reviewFixture(t, v.Canonical, sources))
		}
	}
	return ss[0], ss[1], rr[0], rr[1], rr[2]
}
func TestSharedCanonicalVectors(t *testing.T) {
	sources := map[string]Source{}
	for _, v := range goldens(t).Hashes {
		t.Run(v.ID, func(t *testing.T) {
			var canonical, hash string
			if strings.HasPrefix(v.ID, "S") {
				s := sourceFixture(t, v.Canonical)
				canonical, hash = s.Canonical(), s.Hash()
				sources[hash] = s
			} else {
				r := reviewFixture(t, v.Canonical, sources)
				canonical, hash = r.Canonical(), r.Digest()
				if (v.ID == "R2") == r.CanFinalize() {
					t.Fatal("incorrect provisional finalization")
				}
			}
			if canonical != v.Canonical || hash != v.SHA256 {
				t.Fatalf("canonical/hash mismatch\n%s\n%s", canonical, hash)
			}
		})
	}
}
func TestSnapshotValidationAndImmutability(t *testing.T) {
	s, _, r, _, _ := fixtureObjects(t)
	copy := s.Entries()
	copy[0].Net = 0
	if s.Entries()[0].Net != 49200 {
		t.Fatal("source alias")
	}
	input := s.input
	input.Entries = s.Entries()
	input.ExpectedEntries++
	if _, e := NewSource(input); !errors.Is(e, ErrSource) {
		t.Fatal("partial manifest accepted")
	}
	input = s.input
	input.Entries = s.Entries()
	input.Entries[1].Sequence = input.Entries[0].Sequence
	if _, e := NewSource(input); !errors.Is(e, ErrSource) {
		t.Fatal("duplicate sequence")
	}
	in := r.input
	in.Segments = append([]Segment(nil), r.input.Segments...)
	in.Segments[0].EntryIDs = append(in.Segments[0].EntryIDs, in.Segments[0].EntryIDs[0])
	if _, e := NewReview(in); !errors.Is(e, ErrAssignment) {
		t.Fatal("duplicate membership")
	}
	in = r.input
	in.BusinessID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if _, e := NewReview(in); !errors.Is(e, ErrSource) {
		t.Fatal("tenant mismatch")
	}
	in = r.input
	in.Segments = in.Segments[:1]
	if _, e := NewReview(in); !errors.Is(e, ErrAssignment) {
		t.Fatal("missing entry")
	}
	normalized, e := normalizeID("AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA")
	if e != nil || normalized != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatal(normalized, e)
	}
	rate := int64(0)
	if _, e := NewPrice(PriceInput{ID: r.input.Segments[0].Price.id, Status: "FINAL", RupiahPerKg: &rate}); !errors.Is(e, ErrState) {
		t.Fatal("unconfirmed zero")
	}
	if _, e := NewPrice(PriceInput{ID: r.input.Segments[0].Price.id, Status: "FINAL"}); !errors.Is(e, ErrPrice) {
		t.Fatal("missing final price")
	}
}
func TestLifecycleAndAppendOnlyAdjustment(t *testing.T) {
	s, corrected, r, provisional, adjusted := fixtureObjects(t)
	p, e := NewPurchase(r.input.PurchaseID, "00000000-0000-4000-8000-000000000020", s)
	if e != nil {
		t.Fatal(e)
	}
	original := p
	p, e = p.ReviewDraft(p.Revision(), s.Revision(), provisional.input.Segments)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Finalize(p.Revision(), s.Revision(), p.Review().Digest(), "00000000-0000-4000-8000-000000000016"); !errors.Is(e, ErrState) {
		t.Fatal("provisional finalized")
	}
	p, e = p.Edit(p.Revision(), s)
	if e != nil {
		t.Fatal(e)
	}
	p, e = p.ReviewDraft(p.Revision(), s.Revision(), r.input.Segments)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Finalize(p.Revision(), corrected.Revision(), p.Review().Digest(), "00000000-0000-4000-8000-000000000016"); !errors.Is(e, ErrSourceChanged) {
		t.Fatal("stale source accepted")
	}
	if _, e = p.Finalize(p.Revision(), s.Revision(), "wrong", "00000000-0000-4000-8000-000000000016"); !errors.Is(e, ErrReview) {
		t.Fatal("wrong digest accepted")
	}
	p, e = p.Finalize(p.Revision(), s.Revision(), p.Review().Digest(), "00000000-0000-4000-8000-000000000016")
	if e != nil {
		t.Fatal(e)
	}
	base := p
	if _, e = p.Edit(p.Revision(), s); !errors.Is(e, ErrState) {
		t.Fatal("edited final")
	}
	if _, e = p.Cancel(p.Revision(), "reason"); !errors.Is(e, ErrState) {
		t.Fatal("canceled final")
	}
	p, e = p.StartAdjustment(p.Revision(), adjusted.input.AdjustmentID, "WEIGHING", "cancel package", corrected)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.StartAdjustment(p.Revision(), "00000000-0000-4000-8000-000000000017", "PRICE", "reason", corrected); !errors.Is(e, ErrState) {
		t.Fatal("two open adjustments")
	}
	p, e = p.ReviewAdjustment(p.Revision(), corrected.Revision(), adjusted.input.Segments)
	if e != nil {
		t.Fatal(e)
	}
	reviewed := p
	if _, e = p.EditAdjustment(p.Revision() - 1); !errors.Is(e, ErrStale) {
		t.Fatal("stale adjustment edit accepted")
	}
	p, e = p.EditAdjustment(p.Revision())
	if e != nil {
		t.Fatal(e)
	}
	if p.AdjustmentReview().CanFinalize() || !reviewed.AdjustmentReview().CanFinalize() || p.Versions()[0].Total() != base.Versions()[0].Total() {
		t.Fatal("adjustment edit must invalidate only the new proposal review")
	}
	if _, e = p.ApplyAdjustment(p.Revision(), corrected.Revision(), reviewed.AdjustmentReview().Digest(), "00000000-0000-4000-8000-000000000018"); !errors.Is(e, ErrState) {
		t.Fatal("edited adjustment applied without a new review")
	}
	p, e = p.ReviewAdjustment(p.Revision(), corrected.Revision(), adjusted.input.Segments)
	if e != nil {
		t.Fatal(e)
	}
	p, e = p.ApplyAdjustment(p.Revision(), corrected.Revision(), p.AdjustmentReview().Digest(), "00000000-0000-4000-8000-000000000018")
	if e != nil {
		t.Fatal(e)
	}
	history := p.Versions()
	if len(history) != 2 || history[0].Total() != 394100 || history[1].Total() != 393600 || history[1].Delta() != -500 || history[1].PriorID() != history[0].ID() {
		t.Fatal(history)
	}
	if original.State() != Draft || len(base.Versions()) != 1 {
		t.Fatal("mutated earlier aggregate")
	}
	if _, e = p.ApplyAdjustment(p.Revision(), corrected.Revision(), adjusted.Digest(), "00000000-0000-4000-8000-000000000019"); !errors.Is(e, ErrState) {
		t.Fatal("double apply")
	}
	if _, e = p.StartAdjustment(p.Revision(), adjusted.input.AdjustmentID, "WEIGHING", "again", corrected); !errors.Is(e, ErrState) {
		t.Fatal("reused adjustment ID")
	}
	// An explicit all-canceled correction is a zero-valued replacement, not deletion.
	all := corrected.input
	all.Entries = corrected.Entries()
	all.Revision++
	all.Entries[0].Status = "CANCELED"
	all.Entries[0].CorrectionID = "00000000-0000-4000-8000-000000000034"
	zeroSource, e := NewSource(all)
	if e != nil {
		t.Fatal(e)
	}
	p, e = p.StartAdjustment(p.Revision(), "00000000-0000-4000-8000-000000000035", "WEIGHING", "all canceled", zeroSource)
	if e != nil {
		t.Fatal(e)
	}
	p, e = p.ReviewAdjustment(p.Revision(), zeroSource.Revision(), nil)
	if e != nil {
		t.Fatal(e)
	}
	p, e = p.ApplyAdjustment(p.Revision(), zeroSource.Revision(), p.AdjustmentReview().Digest(), "00000000-0000-4000-8000-000000000036")
	if e != nil {
		t.Fatal(e)
	}
	if p.Versions()[2].Total() != 0 || p.Versions()[2].Delta() != -393600 || p.Versions()[0].Total() != 394100 {
		t.Fatal("zero correction rewrote history")
	}
	oldRound, _ := CalculateLine([]int64{100}, 6)
	newRound, _ := CalculateLine([]int64{200}, 6)
	if d, _ := Delta(oldRound.Rupiah, newRound.Rupiah); d != 0 {
		t.Fatal("rounded weight difference instead of totals")
	}
	canceled, e := original.Cancel(1, "not purchased")
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := canceled.Reopen(2, "resume")
	if e != nil || reopened.id != original.id || reopened.State() != Draft {
		t.Fatal(e)
	}
	if _, e = reopened.Edit(1, s); !errors.Is(e, ErrStale) {
		t.Fatal("stale revision")
	}
}
