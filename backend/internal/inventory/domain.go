// Package inventory owns exact, movement-derived stock. It exposes no device API.
package inventory

import (
	"errors"
	"math/big"
)

type Kind string

const (
	PurchaseIn         Kind = "PURCHASE_IN"
	PurchaseAdjustment Kind = "PURCHASE_ADJUSTMENT"
	Opening            Kind = "OPENING"
	SortIn             Kind = "SORT_IN"
	SortOut            Kind = "SORT_OUT"
	Shrinkage          Kind = "SHRINKAGE"
	SaleOut            Kind = "SALE_OUT"
)

var (
	ErrQuantity = errors.New("invalid inventory quantity or dimension")
	ErrOverflow = errors.New("inventory quantity exceeds int64")
	ErrInactive = errors.New("inventory inactive")
	ErrCutover  = errors.New("inventory cutover unavailable or invalid")
)

type Dimension struct{ CommodityID, GradeID string }
type Movement struct {
	Dimension
	Kind  Kind
	Grams int64
}
type Package struct {
	ID string
	Dimension
	NetGrams int64
	Active   bool
}

// Balance uses wide intermediates: input order cannot create spurious overflow.
// Signed deltas are supported, but negative stock is not enabled in this slice.
func Balance(movements []Movement) (map[Dimension]int64, error) {
	totals := map[Dimension]*big.Int{}
	for _, m := range movements {
		if m.CommodityID == "" || m.GradeID == "" || m.Grams == 0 {
			return nil, ErrQuantity
		}
		switch m.Kind {
		case PurchaseIn, Opening, SortIn:
			if m.Grams < 0 {
				return nil, ErrQuantity
			}
		case SortOut, Shrinkage, SaleOut:
			if m.Grams > 0 {
				return nil, ErrQuantity
			}
		case PurchaseAdjustment:
		default:
			return nil, ErrQuantity
		}
		if totals[m.Dimension] == nil {
			totals[m.Dimension] = new(big.Int)
		}
		totals[m.Dimension].Add(totals[m.Dimension], big.NewInt(m.Grams))
	}
	out := map[Dimension]int64{}
	for d, n := range totals {
		if !n.IsInt64() {
			return nil, ErrOverflow
		}
		if n.Sign() < 0 {
			return nil, ErrQuantity
		}
		out[d] = n.Int64()
	}
	return out, nil
}

// PurchaseDelta compares effective package membership, never price segments.
// Callers supply validated immutable purchase snapshots, including canceled rows.
func PurchaseDelta(previous, current []Package) (map[Dimension]int64, error) {
	totals := map[Dimension]*big.Int{}
	for index, packages := range [][]Package{previous, current} {
		seen := map[string]bool{}
		for _, p := range packages {
			if p.ID == "" || seen[p.ID] || p.NetGrams < 0 || p.CommodityID == "" || p.GradeID == "" {
				return nil, ErrQuantity
			}
			seen[p.ID] = true
			if !p.Active {
				continue
			}
			if totals[p.Dimension] == nil {
				totals[p.Dimension] = new(big.Int)
			}
			n := big.NewInt(p.NetGrams)
			if index == 0 {
				n.Neg(n)
			}
			totals[p.Dimension].Add(totals[p.Dimension], n)
		}
	}
	out := map[Dimension]int64{}
	for d, n := range totals {
		if !n.IsInt64() {
			return nil, ErrOverflow
		}
		if n.Sign() != 0 {
			out[d] = n.Int64()
		}
	}
	return out, nil
}
