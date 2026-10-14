package inventory

import (
	"errors"
	"math"
	"testing"
)

func TestTransformationMassBalance(t *testing.T) {
	base := Transformation{Kind: "SORT", CommodityID: "c", SourceGradeID: "a", Input: 1000, Loss: 50, Outputs: []Output{{"b", 600}, {"c", 350}}, Reason: "sort"}
	for _, tc := range []struct {
		name   string
		change func(*Transformation)
		want   error
	}{
		{"multiple outputs", func(*Transformation) {}, nil},
		{"zero loss", func(x *Transformation) { x.Loss = 0; x.Input = 950 }, nil},
		{"source grade retained", func(x *Transformation) { x.Outputs = []Output{{"a", 950}} }, nil},
		{"unexplained loss", func(x *Transformation) { x.Loss = 49 }, ErrQuantity},
		{"negative loss", func(x *Transformation) { x.Loss = -1 }, ErrQuantity},
		{"duplicate grade", func(x *Transformation) { x.Outputs = []Output{{"b", 600}, {"b", 350}} }, ErrQuantity},
		{"overflow", func(x *Transformation) { x.Input = math.MaxInt64; x.Outputs = []Output{{"b", math.MaxInt64}} }, ErrOverflow},
		{"max exact", func(x *Transformation) {
			x.Input = math.MaxInt64
			x.Loss = 0
			x.Outputs = []Output{{"b", math.MaxInt64}}
		}, nil},
		{"shrinkage", func(x *Transformation) { x.Kind = "SHRINKAGE"; x.Loss = x.Input; x.Outputs = nil }, nil},
		{"shrinkage has output", func(x *Transformation) { x.Kind = "SHRINKAGE"; x.Loss = x.Input }, ErrQuantity},
		{"blank reason", func(x *Transformation) { x.Reason = " " }, ErrQuantity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := base
			tc.change(&x)
			if e := x.Validate(); !errors.Is(e, tc.want) {
				t.Fatalf("got %v want %v", e, tc.want)
			}
		})
	}
}
