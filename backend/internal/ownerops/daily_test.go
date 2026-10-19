package ownerops

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestDailyCivilDayBounds(t *testing.T) {
	for _, c := range []struct {
		d, z, start string
		hours       int
	}{
		{"2026-10-19", "Asia/Makassar", "2026-10-18T16:00:00Z", 24},
		{"2026-03-08", "America/New_York", "2026-03-08T05:00:00Z", 23},
		{"2026-11-01", "America/New_York", "2026-11-01T04:00:00Z", 25},
		{"2018-11-04", "America/Sao_Paulo", "2018-11-04T03:00:00Z", 23},
		{"2026-04-05", "Australia/Lord_Howe", "2026-04-04T13:00:00Z", 0},
	} {
		a, b, e := dayBounds(c.d, c.z)
		if e != nil || a.Format(time.RFC3339) != c.start || c.hours != 0 && b.Sub(a) != time.Duration(c.hours)*time.Hour {
			t.Fatal(c, a, b, e)
		}
		if c.hours == 0 && b.Sub(a) != 24*time.Hour+30*time.Minute {
			t.Fatal(a, b)
		}
	}
	for _, d := range []string{"2026-02-30", "26-10-01", "2026-10-01Z", "0001-01-01"} {
		if _, _, e := dayBounds(d, "UTC"); e == nil {
			t.Fatal(d)
		}
	}
	if _, _, e := dayBounds("2011-12-30", "Pacific/Apia"); e == nil {
		t.Fatal("skipped date accepted")
	}
	if _, _, e := dayBounds("2026-10-19", "invalid"); e == nil {
		t.Fatal("unknown timezone")
	}
	for _, q := range []string{"", "date=2026-01-01&date=2026-01-01", "date=2026-01-01&business_id=x", "date=2026-01-01&source=SALE"} {
		if _, e := parseReportDate(q); e == nil {
			t.Fatal(q)
		}
	}
}
func TestDailyExactSeparatedTotalsAndOverflow(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	events := []DailyEvent{{EventKind: "PAYMENT", Rupiah: n(9007199254740993)}, {EventKind: "ADVANCE", Rupiah: n(2)}, {EventKind: "PAYMENT", Rupiah: n(1)}, {EventKind: "SALE_OUT", CommodityID: "c", GradeID: "g", Grams: n(-1003)}, {EventKind: "ADJUSTMENT_PRICE", Rupiah: n(-17)}}
	totals, e := summarize(events)
	if e != nil || len(totals) != 4 {
		t.Fatal(totals, e)
	}
	for _, v := range totals {
		if v.EventKind == "PAYMENT" && (*v.Rupiah != 9007199254740994 || v.Count != 2) {
			t.Fatal(v)
		}
	}
	for _, pair := range [][2]int64{{math.MaxInt64, 1}, {math.MinInt64, -1}} {
		_, e = summarize([]DailyEvent{{EventKind: "X", Rupiah: n(pair[0])}, {EventKind: "X", Rupiah: n(pair[1])}})
		if !errors.Is(e, ErrOverflow) {
			t.Fatal(e)
		}
	}
}
