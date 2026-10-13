// Package supplierledger owns exact supplier positions, not cash execution or a
// general accounting ledger. Nothing in this package grants a device permission.
package supplierledger

import (
	"errors"
	"math/big"
)

var (
	ErrAmount   = errors.New("invalid supplier financial amount")
	ErrOverflow = errors.New("supplier position exceeds signed integer Rupiah")
	ErrAdvance  = errors.New("advance application exceeds available advance or payable")
	ErrCutover  = errors.New("cutover approval is missing, stale, or inconsistent")
)

type Kind string

const (
	PurchaseBase       Kind = "PURCHASE_BASE"
	PurchaseAdjustment Kind = "PURCHASE_ADJUSTMENT"
	Payment            Kind = "PAYMENT"
	Advance            Kind = "ADVANCE"
	AdvanceApplication Kind = "ADVANCE_APPLICATION"
	OpeningPosition    Kind = "OPENING"
)

// Effect describes one indivisible source effect. Zero purchase versions remain
// receipts without zero-value ledger entries. Advance application has two legs.
type Effect struct {
	Kind             Kind
	Payable, Advance int64
}

type Position struct {
	Payable, AvailableAdvance, Net int64
}

func Purchase(kind string, total, delta int64) (Effect, error) {
	if total < 0 {
		return Effect{}, ErrAmount
	}
	switch kind {
	case "BASE_FINAL":
		if delta != 0 {
			return Effect{}, ErrAmount
		}
		return Effect{PurchaseBase, total, 0}, nil
	case "ADJUSTMENT":
		return Effect{PurchaseAdjustment, delta, 0}, nil
	default:
		return Effect{}, ErrAmount
	}
}

func SupplierPayment(amount int64) (Effect, error) {
	if amount <= 0 {
		return Effect{}, ErrAmount
	}
	return Effect{Payment, -amount, 0}, nil
}
func SupplierAdvance(amount int64) (Effect, error) {
	if amount <= 0 {
		return Effect{}, ErrAmount
	}
	return Effect{Advance, 0, amount}, nil
}
func Opening(payable, advance int64) (Effect, error) {
	if advance < 0 {
		return Effect{}, ErrAmount
	}
	e := Effect{OpeningPosition, payable, advance}
	_, err := Balance([]Effect{e})
	return e, err
}
func ApplyAdvance(position Position, availableFromSource, amount int64) (Effect, error) {
	if amount <= 0 {
		return Effect{}, ErrAmount
	}
	if amount > availableFromSource || amount > position.AvailableAdvance || amount > position.Payable {
		return Effect{}, ErrAdvance
	}
	return Effect{AdvanceApplication, -amount, -amount}, nil
}

func (e Effect) valid() bool {
	switch e.Kind {
	case PurchaseBase:
		return e.Payable >= 0 && e.Advance == 0
	case PurchaseAdjustment:
		return e.Advance == 0
	case Payment:
		return e.Payable < 0 && e.Advance == 0
	case Advance:
		return e.Payable == 0 && e.Advance > 0
	case AdvanceApplication:
		return e.Payable < 0 && e.Payable == e.Advance
	case OpeningPosition:
		return e.Advance >= 0
	default:
		return false
	}
}

// Balance uses wide sums so result does not depend on database row order. All
// returned components must fit int64; negative payable/net is never clamped.
func Balance(effects []Effect) (Position, error) {
	p, a := new(big.Int), new(big.Int)
	for _, e := range effects {
		if !e.valid() {
			return Position{}, ErrAmount
		}
		p.Add(p, big.NewInt(e.Payable))
		a.Add(a, big.NewInt(e.Advance))
	}
	n := new(big.Int).Sub(p, a)
	if !p.IsInt64() || !a.IsInt64() || !n.IsInt64() {
		return Position{}, ErrOverflow
	}
	if a.Sign() < 0 {
		return Position{}, ErrAdvance
	}
	return Position{p.Int64(), a.Int64(), n.Int64()}, nil
}
