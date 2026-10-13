package supplierledger

import (
	"errors"
	"math"
	"testing"
)

func TestSupplierPositionAndSettlement(t *testing.T) {
	base, err := Purchase("BASE_FINAL", 8659700, 0)
	if err != nil {
		t.Fatal(err)
	}
	adjust, err := Purchase("ADJUSTMENT", 9742100, 1082400)
	if err != nil {
		t.Fatal(err)
	}
	paid, err := SupplierPayment(2000000)
	if err != nil {
		t.Fatal(err)
	}
	advance, err := SupplierAdvance(3000000)
	if err != nil {
		t.Fatal(err)
	}
	effects := []Effect{base, adjust, paid, advance}
	p, err := Balance(effects)
	if err != nil || p != (Position{7742100, 3000000, 4742100}) {
		t.Fatal(p, err)
	}
	apply, err := ApplyAdvance(p, 3000000, 1000000)
	if err != nil {
		t.Fatal(err)
	}
	p, err = Balance(append(effects, apply))
	if err != nil || p != (Position{6742100, 2000000, 4742100}) {
		t.Fatal(p, err)
	}
	if _, err = ApplyAdvance(p, 0, 1); !errors.Is(err, ErrAdvance) {
		t.Fatal("consumed source reused", err)
	}
	if _, err = ApplyAdvance(p, 2000000, 2000001); !errors.Is(err, ErrAdvance) {
		t.Fatal(err)
	}
	if _, err = ApplyAdvance(Position{1, 100, -99}, 100, 2); !errors.Is(err, ErrAdvance) {
		t.Fatal(err)
	}
	overpaid, _ := SupplierPayment(9000000)
	p, err = Balance([]Effect{base, overpaid})
	if err != nil || p.Net != -340300 || p.Payable != -340300 {
		t.Fatal("negative credit clamped", p, err)
	}
}

func TestSignedAmountsZeroAndOverflow(t *testing.T) {
	for _, delta := range []int64{1082400, -1082400, 0} {
		e, err := Purchase("ADJUSTMENT", 8659700+delta, delta)
		if err != nil || e.Payable != delta {
			t.Fatal(e, err)
		}
	}
	for _, n := range []int64{0, -1, math.MinInt64} {
		if _, e := SupplierPayment(n); !errors.Is(e, ErrAmount) {
			t.Fatal(n, e)
		}
		if _, e := SupplierAdvance(n); !errors.Is(e, ErrAmount) {
			t.Fatal(n, e)
		}
	}
	for _, tc := range []struct {
		effects []Effect
		want    error
	}{
		{[]Effect{{OpeningPosition, math.MaxInt64, 0}, {PurchaseAdjustment, 1, 0}}, ErrOverflow},
		{[]Effect{{OpeningPosition, math.MinInt64, 0}, {Payment, -1, 0}}, ErrOverflow},
		{[]Effect{{OpeningPosition, math.MinInt64, 1}}, ErrOverflow},
		{[]Effect{{Advance, 0, math.MaxInt64}, {Advance, 0, 1}}, ErrOverflow},
		{[]Effect{{AdvanceApplication, -1, -1}}, ErrAdvance},
		{[]Effect{{Payment, 1, 0}}, ErrAmount},
	} {
		if _, err := Balance(tc.effects); !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
	// Exact intermediate cancellation is independent of read order.
	p, err := Balance([]Effect{{PurchaseBase, math.MaxInt64, 0}, {PurchaseAdjustment, 1, 0}, {Payment, -1, 0}})
	if err != nil || p.Payable != math.MaxInt64 {
		t.Fatal(p, err)
	}
	p, err = Balance([]Effect{{OpeningPosition, -100, 50}})
	if err != nil || p.Net != -150 {
		t.Fatal(p, err)
	}
	if _, err = Opening(0, -1); !errors.Is(err, ErrAmount) {
		t.Fatal(err)
	}
	if _, err = Purchase("BASE_FINAL", 1, 1); !errors.Is(err, ErrAmount) {
		t.Fatal(err)
	}
	if _, err = Purchase("DRAFT", 1, 0); !errors.Is(err, ErrAmount) {
		t.Fatal(err)
	}
}
