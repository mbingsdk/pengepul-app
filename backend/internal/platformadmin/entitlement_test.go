package platformadmin

import (
	"testing"
	"time"
)

func TestEntitlementUnknownAndUnmeasured(t *testing.T) {
	zero := "0"
	max := "9223372036854775807"
	for _, l := range []PlanLimit{{Mode: "UNSPECIFIED"}, {Mode: "UNLIMITED"}, {Mode: "CAPPED", Value: &zero}, {Mode: "CAPPED", Value: &max}, {Mode: "invalid"}} {
		got := previewLimit(l)
		if got.MeasurementStatus != "NOT_MEASURED" || got.Used != nil || got.Remaining != nil || got.Exceeded != nil {
			t.Fatal(got)
		}
		if (l.Mode == "UNSPECIFIED" || l.Mode == "invalid") && got.Mode != "UNKNOWN" {
			t.Fatal(got)
		}
		if l.Mode == "CAPPED" && (got.Value == nil || *got.Value != *l.Value) {
			t.Fatal(got)
		}
	}
	for _, status := range []string{"NOT_ASSIGNED", "UNKNOWN", "UNSUPPORTED", "ACTIVE", "EXPIRED"} {
		r := resolveEntitlement(PreviewPeriod{Status: status}, nil)
		if r.State != "UNKNOWN" || r.Users.Mode != "UNKNOWN" || r.Offer != nil || r.AccessDecision != "NOT_EVALUATED" {
			t.Fatal(r)
		}
	}
	start, _ := time.Parse(time.RFC3339, "2026-10-28T00:00:00Z")
	end := start.Add(time.Hour)
	for _, v := range []struct {
		now  time.Time
		want string
	}{{start.Add(-time.Nanosecond), "UNKNOWN"}, {start, "ACTIVE"}, {end.Add(-time.Nanosecond), "ACTIVE"}, {end, "EXPIRED"}} {
		if got := previewPeriod(newID(), &start, &end, v.now, "NOT_ASSIGNED"); got.Status != v.want {
			t.Fatal(got, v)
		}
	}
}
