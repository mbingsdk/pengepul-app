package weighing

import (
	"math"
	"testing"
)

func TestWeightAndTotals(t *testing.T) {
	for _, tc := range []struct {
		g, t, n int64
		valid   bool
	}{{51400, 0, 51400, true}, {51400, 2200, 49200, true}, {0, 0, 0, true}, {-1, 0, 0, false}, {1, -1, 0, false}, {100, 101, 0, false}, {math.MaxInt64, 1, math.MaxInt64 - 1, true}} {
		got, err := Net(tc.g, tc.t)
		if (err == nil) != tc.valid || tc.valid && got != tc.n {
			t.Fatalf("Net(%d,%d)=%d,%v", tc.g, tc.t, got, err)
		}
	}
	totals, err := Sum([]Weight{{51400, 2200, 49200, false}, {51400, 2200, 49200, false}, {100, 0, 100, true}})
	if err != nil || totals.Count != 2 || totals.Net != 98400 {
		t.Fatalf("totals: %+v %v", totals, err)
	}
	if _, err = Sum([]Weight{{math.MaxInt64, 0, math.MaxInt64, false}, {1, 0, 1, false}}); err == nil {
		t.Fatal("overflow accepted")
	}
}
func TestTransitions(t *testing.T) {
	state := "DRAFT"
	for _, command := range []string{"entry.add", "session.review", "session.resume", "session.review", "session.finalize", "entry.correct"} {
		var err error
		state, err = Transition(state, command, 1)
		if err != nil {
			t.Fatal(command, err)
		}
	}
	if state != "FINALIZED" {
		t.Fatal(state)
	}
	for _, command := range []string{"entry.add", "session.resume", "session.cancel", "session.finalize"} {
		if _, err := Transition(state, command, 1); err == nil {
			t.Fatal("finalized accepted", command)
		}
	}
	if _, err := Transition("REVIEW", "session.finalize", 0); err == nil {
		t.Fatal("empty finalized")
	}
	if _, err := Transition("CANCELED", "entry.correct", 1); err == nil {
		t.Fatal("canceled corrected")
	}
}
