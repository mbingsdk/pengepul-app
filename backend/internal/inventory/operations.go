package inventory

import (
	"math/big"
	"strings"
)

type Output struct {
	GradeID string `json:"grade_id"`
	Grams   int64  `json:"quantity_grams"`
}

// Transformation preserves gross input/output evidence even when an output is
// returned to the source grade. Persistence aggregates net movements per grade.
type Transformation struct {
	Kind          string   `json:"kind"`
	CommodityID   string   `json:"commodity_id"`
	SourceGradeID string   `json:"source_grade_id"`
	Input         int64    `json:"input_grams"`
	Loss          int64    `json:"shrinkage_grams"`
	Outputs       []Output `json:"outputs"`
	Reason        string   `json:"reason"`
}

// Validate never infers a loss or clamps a discrepancy. A wholly lost input uses
// SHRINKAGE; SORT requires at least one positive output and an explicit loss.
func (t Transformation) Validate() error {
	if t.CommodityID == "" || t.SourceGradeID == "" || t.Input <= 0 || t.Loss < 0 || strings.TrimSpace(t.Reason) == "" || len(t.Reason) > 500 {
		return ErrQuantity
	}
	if t.Kind == "SHRINKAGE" {
		if len(t.Outputs) != 0 || t.Loss != t.Input {
			return ErrQuantity
		}
		return nil
	}
	if t.Kind != "SORT" || len(t.Outputs) < 1 || len(t.Outputs) > 100 {
		return ErrQuantity
	}
	total := big.NewInt(t.Loss)
	seen := map[string]bool{}
	for _, o := range t.Outputs {
		if o.GradeID == "" || o.Grams <= 0 || seen[o.GradeID] {
			return ErrQuantity
		}
		seen[o.GradeID] = true
		total.Add(total, big.NewInt(o.Grams))
	}
	if !total.IsInt64() {
		return ErrOverflow
	}
	if total.Int64() != t.Input {
		return ErrQuantity
	}
	return nil
}
