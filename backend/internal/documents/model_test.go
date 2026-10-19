package documents

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"lame.local/backend/internal/purchase"
)

func id(n int) string       { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func pointer[T any](v T) *T { return &v }
func paymentContent() Content {
	return Content{BusinessID: id(1), Kind: SupplierPayment, Source: Source{ID: id(2), OperationID: id(3)}, ActorID: id(4), AcceptedAt: "2026-10-19T01:02:03.123456Z", TimeBasis: "SERVER_ACCEPTED", OccurredAt: "2000-01-01T00:00:00Z", Party: Party{Kind: "SUPPLIER", ID: id(5)}, Reason: "Dicatat", PaymentRupiah: pointer(int64(9007199254740993))}
}
func commercialContent() Content {
	c := paymentContent()
	c.Kind = SaleFinal
	c.Party.Kind = "CUSTOMER"
	c.PaymentRupiah = nil
	c.OccurredAt = ""
	c.Source.VersionID = id(6)
	c.Commercial = &Commercial{RoundingPolicy: purchase.RoundingPolicy, SubtotalRupiah: 3, GrandTotalRupiah: 3, Items: []Item{
		{SegmentID: id(9), CommodityID: id(10), GradeID: id(11), Grams: 1, RupiahPerKg: 1500, Remainder: 500, SubtotalRupiah: 2},
		{SegmentID: id(8), CommodityID: id(10), GradeID: id(11), Grams: 1, RupiahPerKg: 500, Remainder: 500, SubtotalRupiah: 1},
		{SegmentID: id(7), CommodityID: id(12), GradeID: id(13), Grams: 1000, RupiahPerKg: 0, ZeroConfirmed: true, PriceReason: "Sampel"},
	}}
	return c
}
func TestCanonicalGoldenAndDefensiveCopy(t *testing.T) {
	c := paymentContent()
	d, e := seal(c)
	if e != nil {
		t.Fatal(e)
	}
	const golden = `{"version":"transaction-document-v1","business_id":"00000000-0000-4000-8000-000000000001","kind":"SUPPLIER_PAYMENT","source":{"id":"00000000-0000-4000-8000-000000000002","operation_id":"00000000-0000-4000-8000-000000000003"},"actor_id":"00000000-0000-4000-8000-000000000004","accepted_at":"2026-10-19T01:02:03.123456Z","time_basis":"SERVER_ACCEPTED","occurred_at":"2000-01-01T00:00:00Z","party":{"kind":"SUPPLIER","id":"00000000-0000-4000-8000-000000000005"},"reason":"Dicatat","payment_rupiah":9007199254740993}`
	if d.Canonical() != golden || d.Digest() != "338919b3a3afe32f59cdbe8b7c975375016c6163794a389c5423a57ad638c04b" {
		t.Fatal("canonical changed", d.Canonical(), d.Digest())
	}
	// Equivalent timezones normalize, and reader identity/time is absent.
	c.AcceptedAt = "2026-10-19T09:02:03.123456+08:00"
	n, e := seal(c)
	if e != nil || n != d {
		t.Fatal(n, e)
	}
	*c.PaymentRupiah = 1
	copy := d.Content()
	*copy.PaymentRupiah = 2
	if *d.Content().PaymentRupiah != 9007199254740993 {
		t.Fatal("mutable document")
	}
	c.Kind = CustomerPayment
	c.Party.Kind = "CUSTOMER"
	n, e = seal(c)
	if e != nil || n.Digest() == d.Digest() {
		t.Fatal(n, e)
	}
}
func TestCommercialRoundingOrderingZeroAndOverflow(t *testing.T) {
	c := commercialContent()
	d, e := seal(c)
	if e != nil {
		t.Fatal(e)
	}
	if d.Content().Commercial.TotalGrams != 1002 || d.Content().Commercial.Items[0].SegmentID != id(7) {
		t.Fatal(d.Content())
	}
	// 1g * 500 + 1g * 1500 rounds to 1+2, not aggregate-rounded 2.
	c.Commercial.Items[0], c.Commercial.Items[2] = c.Commercial.Items[2], c.Commercial.Items[0]
	n, e := seal(c)
	if e != nil || n != d {
		t.Fatal("unstable order", e)
	}
	copy := d.Content()
	copy.Commercial.Items[0].PriceReason = "changed"
	if d.Content().Commercial.Items[0].PriceReason != "Sampel" {
		t.Fatal("mutable items")
	}
	for name, mutate := range map[string]func(*Content){
		"zero without confirmation": func(c *Content) { c.Commercial.Items[2].ZeroConfirmed = false },
		"zero without reason":       func(c *Content) { c.Commercial.Items[2].PriceReason = " " },
		"duplicate segment":         func(c *Content) { c.Commercial.Items[1].SegmentID = c.Commercial.Items[0].SegmentID },
		"subtotal":                  func(c *Content) { c.Commercial.GrandTotalRupiah = 2 },
		"line rounding":             func(c *Content) { c.Commercial.Items[0].SubtotalRupiah = 1 },
		"remainder":                 func(c *Content) { c.Commercial.Items[0].Remainder = 0 },
		"negative grams":            func(c *Content) { c.Commercial.Items[0].Grams = -1 },
		"invalid UTF8":              func(c *Content) { c.Reason = string([]byte{255}) },
	} {
		t.Run(name, func(t *testing.T) {
			v := commercialContent()
			mutate(&v)
			if d, e := seal(v); e == nil || d.Canonical() != "" {
				t.Fatal("accepted invalid", d, e)
			}
		})
	}
	for _, mode := range []string{"line", "grams", "total"} {
		t.Run(mode+" overflow", func(t *testing.T) {
			v := commercialContent()
			switch mode {
			case "line":
				v.Commercial.Items[0].Grams = math.MaxInt64
				v.Commercial.Items[0].RupiahPerKg = math.MaxInt64
			case "grams":
				v.Commercial.Items[2].Grams = math.MaxInt64
			case "total":
				v.Commercial.Items[0].Grams = 1000
				v.Commercial.Items[0].RupiahPerKg = math.MaxInt64
				v.Commercial.Items[0].Remainder = 0
				v.Commercial.Items[0].SubtotalRupiah = math.MaxInt64
			}
			if _, e := seal(v); !errors.Is(e, purchase.ErrOverflow) {
				t.Fatal(e)
			}
		})
	}
	c = commercialContent()
	c.Kind = PurchaseFinal
	c.Party.Kind = "SUPPLIER"
	c.Source.AdjustmentID = id(14)
	c.Commercial.Items = []Item{}
	c.Commercial.GrandTotalRupiah = 0
	c.Commercial.SubtotalRupiah = 0
	c.Commercial.DeltaRupiah = pointer(int64(-3))
	if d, e = seal(c); e != nil || d.Content().Commercial.Items == nil || *d.Content().Commercial.DeltaRupiah != -3 {
		t.Fatal("all-canceled adjustment", e)
	}
}
func TestRequestAndIncompleteSourceFailClosed(t *testing.T) {
	r := Request{BusinessID: id(1), TrustedActorID: id(2), Kind: PurchaseFinal, SourceID: id(3), VersionID: id(4), Token: "internal"}
	for _, mutate := range []func(*Request){
		func(r *Request) { r.BusinessID = "bad" }, func(r *Request) { r.TrustedActorID = strings.Repeat("0", 36) }, func(r *Request) { r.SourceID = "00000000-0000-0000-0000-000000000000" },
		func(r *Request) { r.VersionID = "" }, func(r *Request) { r.Kind = "UNKNOWN" }, func(r *Request) { r.Kind = SaleFinal }, func(r *Request) { r.Token = "" },
	} {
		v := r
		mutate(&v)
		d, e := (Store{}).Read(context.Background(), v)
		if e == nil || d.Canonical() != "" {
			t.Fatal("invalid request reached database", v)
		}
	}
	for _, mutate := range []func(*Content){func(c *Content) { c.ActorID = "bad" }, func(c *Content) { c.AcceptedAt = "unknown" }, func(c *Content) { c.TimeBasis = "DEVICE" }, func(c *Content) { c.Kind = "DRAFT" }, func(c *Content) { c.PaymentRupiah = pointer(int64(0)) }, func(c *Content) { c.Source.OperationID = "" }} {
		c := paymentContent()
		mutate(&c)
		if _, e := seal(c); e == nil {
			t.Fatal("incomplete source accepted")
		}
	}
	if _, e := timestamp(time.Time{}); e == nil {
		t.Fatal("zero timestamp")
	}
}
