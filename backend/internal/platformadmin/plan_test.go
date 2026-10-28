package platformadmin

import (
	"reflect"
	"strings"
	"testing"
)

func emptyPlanDraft() PlanDraft {
	return PlanDraft{Code: "fixture_draft", Name: "Disposable draft", Entitlements: PlanEntitlements{Features: []PlanFeature{}, Users: PlanLimit{Mode: "UNSPECIFIED"}, Devices: PlanLimit{Mode: "UNSPECIFIED"}, Usage: []PlanUsage{}}}
}
func TestPlanExactDecimalAndEntitlementSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		valid       bool
	}{{"zero", "0", true}, {"above JS safe", "9007199254740993", true}, {"int64 max", "9223372036854775807", true}, {"overflow", "9223372036854775808", false}, {"fraction", "1.5", false}, {"exponent", "1e3", false}, {"negative", "-1", false}, {"sign", "+1", false}, {"leading zero", "01", false}} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := planInteger(tc.value)
			if (e == nil) != tc.valid {
				t.Fatal(e)
			}
		})
	}
	d := emptyPlanDraft()
	normalized, e := d.normalize()
	if e != nil || normalized.PriceRupiah != nil || normalized.Period != nil {
		t.Fatal(normalized, e)
	}
	no := false
	zero := "0"
	d.Entitlements.Features = []PlanFeature{{"weighing", &no}}
	d.Entitlements.Users = PlanLimit{"CAPPED", &zero}
	if _, e = d.normalize(); e != nil {
		t.Fatal("feature disabled differs from zero limit", e)
	}
	d.Entitlements.Users = PlanLimit{"UNLIMITED", &zero}
	if _, e = d.normalize(); e == nil {
		t.Fatal("value on unlimited accepted")
	}
	for _, raw := range []string{`{"draft":{"price_rupiah":"1","price_rupiah":"2"}}`, `{"entitlements":{"features":[{"code":"a","available":false,"available":true}]}}`, `{} {}`, `[[[[[[[[[[[[[{}]]]]]]]]]]]]]`} {
		if planUniqueJSON([]byte(raw)) {
			t.Fatal("ambiguous input", raw)
		}
	}
}
func TestPlanCanonicalSnapshotsAndVersionOverflow(t *testing.T) {
	yes, no := true, false
	d := emptyPlanDraft()
	d.Entitlements.Features = []PlanFeature{{"sales", &yes}, {"purchase", &no}}
	a, e := d.normalize()
	if e != nil {
		t.Fatal(e)
	}
	if d.Entitlements.Features[0].Code != "sales" {
		t.Fatal("caller mutated")
	}
	d.Entitlements.Features = []PlanFeature{{"purchase", &no}, {"sales", &yes}}
	b, e := d.normalize()
	if e != nil || !reflect.DeepEqual(planSnapshotHash(a), planSnapshotHash(b)) {
		t.Fatal(e)
	}
	r := PlanSaveRequest{newID(), "0", "Explicit draft", a}
	r.Draft.Name = "Different"
	if string(planHash("a", r)) == string(planHash("b", r)) {
		t.Fatal("identity not bound")
	}
	r.ExpectedVersion = "9223372036854775807"
	if _, _, e = r.normalize(); e == nil {
		t.Fatal("revision overflow")
	}
	d.Entitlements.Features = append(d.Entitlements.Features, d.Entitlements.Features[0])
	if _, e = d.normalize(); e == nil {
		t.Fatal("duplicate feature")
	}
	q := PlanQuery{Limit: 1, Search: "draft"}
	q.Cursor = planNext(q, newID())
	if _, e = q.validate(); e != nil {
		t.Fatal(e)
	}
	q.Search = "changed"
	if _, e = q.validate(); e == nil {
		t.Fatal("filter cursor bypass")
	}
	if planToken(trialPrefix + strings.Repeat("a", 64)) {
		t.Fatal("foreign grant")
	}
}
