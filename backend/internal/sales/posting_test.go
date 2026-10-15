package sales

import (
	"errors"
	"strings"
	"testing"

	"lame.local/backend/internal/inventory"
)

func TestFinalizationBindingAndSaleOutDirection(t *testing.T) {
	r := FinalizeRequest{BusinessID: id(1), SaleID: id(3), SourceID: id(3), OperationID: id(30), CustomerID: id(2), ReviewID: id(31), ReviewHash: strings.Repeat("a", 64), ActorID: id(8), Reason: "explicit", DraftRevision: 1}
	if e := r.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*FinalizeRequest){
		func(r *FinalizeRequest) { r.SourceID = id(99) }, func(r *FinalizeRequest) { r.CustomerID = "" }, func(r *FinalizeRequest) { r.ActorID = "" },
		func(r *FinalizeRequest) { r.ReviewHash = "invalid" }, func(r *FinalizeRequest) { r.DraftRevision = 0 }, func(r *FinalizeRequest) { r.Reason = " " },
	} {
		bad := r
		mutate(&bad)
		if !errors.Is(bad.Validate(), ErrInvalid) {
			t.Fatal("incomplete binding allowed")
		}
	}
	dimension := inventory.Dimension{CommodityID: id(4), GradeID: id(5)}
	movements := []inventory.Movement{{Dimension: dimension, Kind: inventory.Opening, Grams: 1000}, {Dimension: dimension, Kind: inventory.SaleOut, Grams: -123}}
	balance, e := inventory.Balance(movements)
	if e != nil || balance[dimension] != 877 {
		t.Fatal(balance, e)
	}
	movements[1].Grams = 123
	if _, e = inventory.Balance(movements); !errors.Is(e, inventory.ErrQuantity) {
		t.Fatal(e)
	}
	movements[1].Grams = -1001
	if _, e = inventory.Balance(movements); !errors.Is(e, inventory.ErrQuantity) {
		t.Fatal(e)
	}
}
