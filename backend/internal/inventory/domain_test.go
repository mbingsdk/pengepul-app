package inventory

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestEffectivePackagesAndExactDelta(t *testing.T) {
	a, b := Dimension{"carrot", "large"}, Dimension{"carrot", "small"}
	old := []Package{{"one", a, 49200, true}, {"two", a, 1000, true}}
	next := []Package{{"one", b, 48001, true}, {"two", a, 1000, false}}
	got, e := PurchaseDelta(old, next)
	want := map[Dimension]int64{a: -50200, b: 48001}
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, e)
	}
	if got, e = PurchaseDelta(old, old); e != nil || len(got) != 0 {
		t.Fatal("price-only", got, e)
	}
	if got, e = PurchaseDelta(nil, old); e != nil || got[a] != 50200 {
		t.Fatal(got, e)
	}
	if _, e = PurchaseDelta(nil, append(old, old[0])); !errors.Is(e, ErrQuantity) {
		t.Fatal("duplicate membership", e)
	}
}
func TestInventoryOverflowAndDirections(t *testing.T) {
	d := Dimension{"commodity", "grade"}
	for _, kind := range []Kind{PurchaseIn, Opening, SortIn} {
		if _, e := Balance([]Movement{{d, kind, -1}}); !errors.Is(e, ErrQuantity) {
			t.Fatal(kind, e)
		}
	}
	for _, kind := range []Kind{SortOut, Shrinkage} {
		if _, e := Balance([]Movement{{d, kind, 1}}); !errors.Is(e, ErrQuantity) {
			t.Fatal(kind, e)
		}
	}
	if _, e := Balance([]Movement{{d, Opening, math.MaxInt64}, {d, PurchaseIn, 1}}); !errors.Is(e, ErrOverflow) {
		t.Fatal(e)
	}
	got, e := Balance([]Movement{{d, Opening, math.MaxInt64}, {d, PurchaseIn, 1}, {d, PurchaseAdjustment, -1}})
	if e != nil || got[d] != math.MaxInt64 {
		t.Fatal(got, e)
	}
	if _, e = Balance([]Movement{{d, Shrinkage, -1}}); !errors.Is(e, ErrQuantity) {
		t.Fatal(e)
	}
	if _, e = PurchaseDelta(nil, []Package{{"one", d, math.MaxInt64, true}, {"two", d, 1, true}}); !errors.Is(e, ErrOverflow) {
		t.Fatal(e)
	}
	if _, e = PurchaseDelta([]Package{{"one", d, math.MaxInt64, true}, {"two", d, 2, true}}, nil); !errors.Is(e, ErrOverflow) {
		t.Fatal(e)
	}
}
