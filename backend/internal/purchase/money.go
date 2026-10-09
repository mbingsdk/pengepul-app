// Package purchase contains pure purchase rules. It exposes no HTTP operations.
package purchase

import (
	"errors"
	"math"
	"math/big"
	"regexp"
)

var (
	ErrOverflow      = errors.New("AMOUNT_OVERFLOW")
	ErrAmount        = errors.New("INVALID_AMOUNT")
	ErrSource        = errors.New("INVALID_SOURCE")
	ErrAssignment    = errors.New("ASSIGNMENT_INCOMPLETE")
	ErrPrice         = errors.New("PRICE_INCOMPLETE")
	ErrState         = errors.New("INVALID_STATE")
	ErrStale         = errors.New("STALE_REVISION")
	ErrSourceChanged = errors.New("SOURCE_CHANGED")
	ErrReview        = errors.New("REVIEW_CHANGED")
)

const RoundingPolicy = "IDR_PER_SEGMENT_HALF_UP_V1"

var integerToken = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

// ParseAmount accepts an exact, nonnegative integer JSON token, never a float,
// exponent, quoted number or an integer narrowed before checking its range.
func ParseAmount(token string) (int64, error) {
	if !integerToken.MatchString(token) {
		return 0, ErrAmount
	}
	n, ok := new(big.Int).SetString(token, 10)
	if !ok || !n.IsInt64() {
		return 0, ErrOverflow
	}
	return n.Int64(), nil
}

type LineAmount struct{ Grams, Remainder, Rupiah int64 }

func Sum(values []int64) (int64, error) {
	n := new(big.Int)
	for _, v := range values {
		if v < 0 {
			return 0, ErrAmount
		}
		n.Add(n, big.NewInt(v))
	}
	if !n.IsInt64() {
		return 0, ErrOverflow
	}
	return n.Int64(), nil
}
func CalculateLine(weights []int64, price int64) (LineAmount, error) {
	if price < 0 {
		return LineAmount{}, ErrAmount
	}
	w, err := Sum(weights)
	if err != nil {
		return LineAmount{}, err
	}
	n := new(big.Int).Mul(big.NewInt(w), big.NewInt(price))
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(n, big.NewInt(1000), r)
	if r.Int64() >= 500 {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() {
		return LineAmount{}, ErrOverflow
	}
	return LineAmount{w, r.Int64(), q.Int64()}, nil
}
func Delta(previous, replacement int64) (int64, error) {
	if previous < 0 || replacement < 0 {
		return 0, ErrAmount
	}
	return replacement - previous, nil // Both operands are in [0, MaxInt64].
}
func NextRevision(revision int64) (int64, error) {
	if revision < 1 {
		return 0, ErrStale
	}
	if revision == math.MaxInt64 {
		return 0, ErrOverflow
	}
	return revision + 1, nil
}
