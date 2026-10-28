package platformadmin

import (
	"testing"
	"time"
)

func TestTrialRequestAndServerTimeBoundaries(t *testing.T) {
	now := time.Now().UTC()
	r := TrialStartRequest{newID(), 1, "Explicit pilot trial"}
	for _, tc := range []struct {
		name   string
		days   int64
		reason string
		valid  bool
	}{
		{"minimum", 1, r.Reason, true}, {"maximum", 90, r.Reason, true}, {"zero", 0, r.Reason, false}, {"overflow", 9223372036854775807, r.Reason, false}, {"above cap", 91, r.Reason, false}, {"missing reason", 1, "", false}, {"control", 1, "a\nb", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := r
			q.DurationDays = tc.days
			q.Reason = tc.reason
			if (q.validate() == nil) != tc.valid {
				t.Fatal(q)
			}
		})
	}
	event := TrialReceipt{StartedAt: now, EndsAt: now.Add(24 * time.Hour)}
	for _, tc := range []struct {
		name string
		at   time.Time
		want string
	}{{"start inclusive", now, "ACTIVE"}, {"before end", event.EndsAt.Add(-time.Microsecond), "ACTIVE"}, {"end exclusive", event.EndsAt, "EXPIRED"}, {"past", event.EndsAt.Add(time.Hour), "EXPIRED"}, {"clock regression", now.Add(-time.Second), "UNKNOWN"}} {
		t.Run(tc.name, func(t *testing.T) {
			if got := trialStatus(&event, tc.at); got != tc.want {
				t.Fatal(got)
			}
		})
	}
	if trialStatus(nil, now) != "NOT_STARTED" {
		t.Fatal("default trial")
	}
	changed := r
	changed.DurationDays = 2
	if string(trialHash("a", r)) == string(trialHash("a", changed)) || string(trialHash("a", r)) == string(trialHash("b", r)) {
		t.Fatal("hash binding")
	}
}
