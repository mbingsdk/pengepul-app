package sales

import (
	"errors"
	"fmt"
	"lame.local/backend/internal/purchase"
	"math"
	"testing"
)

func id(n int) string     { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func rate(n int64) *int64 { return &n }
func example() (Draft, Customer) {
	c := Customer{BusinessID: id(1), ID: id(2), Revision: 1, Name: "Pelanggan | satu\n", Address: "Jalan 1", Active: true}
	d := Draft{BusinessID: c.BusinessID, ID: id(3), Revision: 1, CustomerID: c.ID, Segments: []Segment{
		{ID: id(10), CommodityID: id(4), GradeID: id(5), Grams: 1, RupiahPerKg: rate(500)},
		{ID: id(11), CommodityID: id(4), GradeID: id(5), Grams: 1, RupiahPerKg: rate(500)},
		{ID: id(12), CommodityID: id(6), GradeID: id(7), Grams: 1001, RupiahPerKg: rate(1001)},
	}}
	return d, c
}
func TestCommercialMathAndSnapshotBinding(t *testing.T) {
	d, c := example()
	r, e := NewReview(d, c)
	if e != nil || r.Total() != 1004 {
		t.Fatal(r, e)
	}
	d.Segments[0], d.Segments[2] = d.Segments[2], d.Segments[0]
	if !r.Current(d, c) {
		t.Fatal("input order affects canonical review")
	}
	for _, change := range []func(*Draft, *Customer){
		func(d *Draft, c *Customer) { c.ID = id(99); d.CustomerID = c.ID },
		func(d *Draft, c *Customer) { d.Segments[0].ID = id(99) },
		func(d *Draft, c *Customer) { d.Segments[0].GradeID = id(99) },
		func(d *Draft, c *Customer) { d.Segments[0].CommodityID = id(99) },
		func(d *Draft, c *Customer) { d.Segments[0].Grams++ },
		func(d *Draft, c *Customer) { d.Segments[0].RupiahPerKg = rate(2) },
		func(d *Draft, c *Customer) { c.Name = "renamed" },
		func(d *Draft, c *Customer) { c.Active = false },
	} {
		copyDraft := d
		copyDraft.Segments = append([]Segment(nil), d.Segments...)
		copyCustomer := c
		change(&copyDraft, &copyCustomer)
		if r.Current(copyDraft, copyCustomer) {
			t.Fatal("changed input retained review")
		}
	}
	saved := r.Canonical()
	d.Segments[0].Grams = 999
	c.Name = "mutated"
	if r.Canonical() != saved {
		t.Fatal("review aliases mutable input")
	}
	if !errors.Is((FinalizationIntent{}).ValidateForPosting(), ErrFinalizationUnavailable) {
		t.Fatal("unsafe finalization")
	}
}
func TestZeroMissingPriceAndOverflow(t *testing.T) {
	d, c := example()
	d.Segments = d.Segments[:1]
	d.Segments[0].RupiahPerKg = rate(0)
	if _, e := NewReview(d, c); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	d.Segments[0].ZeroConfirmed = true
	d.Segments[0].ZeroReason = "Sample disetujui"
	r, e := NewReview(d, c)
	if e != nil || r.Total() != 0 {
		t.Fatal(r, e)
	}
	d.Segments[0].ZeroReason = ""
	d.Segments[0].ZeroConfirmed = false
	d.Segments[0].RupiahPerKg = nil
	if _, e = NewReview(d, c); !errors.Is(e, ErrUnpriced) {
		t.Fatal(e)
	}
	d.Segments[0].Grams = 9007199254740993
	d.Segments[0].RupiahPerKg = rate(1000)
	r, e = NewReview(d, c)
	if e != nil || r.Total() != 9007199254740993 {
		t.Fatal(r, e)
	}
	d.Segments[0].Grams = math.MaxInt64
	d.Segments[0].RupiahPerKg = rate(1001)
	if _, e = NewReview(d, c); !errors.Is(e, purchase.ErrOverflow) {
		t.Fatal(e)
	}
	d.Segments[0].Grams = 1
	d.Segments[0].RupiahPerKg = rate(math.MaxInt64)
	extra := d.Segments[0]
	extra.ID = id(50)
	extra.Grams = 1000
	d.Segments = append(d.Segments, extra)
	if _, e = NewReview(d, c); !errors.Is(e, purchase.ErrOverflow) {
		t.Fatal("grand total", e)
	}
	d.Segments[0].Grams = math.MaxInt64
	d.Segments[0].RupiahPerKg = rate(0)
	d.Segments[0].ZeroConfirmed = true
	d.Segments[0].ZeroReason = "explicit"
	if _, e = NewReview(d, c); !errors.Is(e, purchase.ErrOverflow) {
		t.Fatal("weight sum", e)
	}
	d, c = example()
	d.Segments = append(d.Segments, d.Segments[0])
	if _, e = NewReview(d, c); !errors.Is(e, ErrInvalid) {
		t.Fatal("duplicate segment", e)
	}
}
