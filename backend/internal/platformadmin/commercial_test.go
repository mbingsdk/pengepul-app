package platformadmin

import (
	"testing"
	"time"
)

func TestCommercialValidationAndUTCPeriods(t *testing.T) {
	d := emptyPlanDraft()
	zero := "0"
	yes := true
	d.PriceRupiah = &zero
	d.Period = &PlanPeriod{"MONTHS", 1}
	d.Entitlements.Features = []PlanFeature{{"fixture", &yes}}
	d.Entitlements.Users = PlanLimit{"UNLIMITED", nil}
	d.Entitlements.Devices = PlanLimit{"CAPPED", &zero}
	if publishable(d, false) || !publishable(d, true) {
		t.Fatal("zero approval policy")
	}
	d.Period.Count = 121
	if publishable(d, true) {
		t.Fatal("unbounded commercial period")
	}
	d.Period.Count = 1
	d.Entitlements.Users.Mode = "UNSPECIFIED"
	if publishable(d, true) {
		t.Fatal("unknown limit published")
	}
	for _, tc := range []struct {
		name, start, unit string
		count             int64
		end               string
	}{{"leap clamp", "2024-01-31T23:01:02Z", "MONTHS", 1, "2024-02-29T23:01:02Z"}, {"nonleap clamp", "2025-01-31T23:01:02Z", "MONTHS", 1, "2025-02-28T23:01:02Z"}, {"leap annual", "2024-02-29T12:00:00Z", "MONTHS", 12, "2025-02-28T12:00:00Z"}, {"UTC day DST", "2026-03-08T06:30:00Z", "DAYS", 1, "2026-03-09T06:30:00Z"}, {"multiple months once", "2025-01-31T12:00:00Z", "MONTHS", 2, "2025-03-31T12:00:00Z"}} {
		t.Run(tc.name, func(t *testing.T) {
			start, _ := time.Parse(time.RFC3339, tc.start)
			end, e := subscriptionEnd(start, PlanPeriod{tc.unit, tc.count})
			if e != nil || end.Format(time.RFC3339) != tc.end {
				t.Fatal(end, e)
			}
		})
	}
	if _, e := subscriptionEnd(time.Now(), PlanPeriod{"MONTHS", 9223372036854775807}); e == nil {
		t.Fatal("overflowing period")
	}
}
