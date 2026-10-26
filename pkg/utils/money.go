// Package utils provides small helpers shared across the application.
package utils

import "math"

const (
	// CentsPerUnit is the number of minor units in one major currency unit.
	CentsPerUnit = 100

	// MaxAmount is the largest amount a single entry may carry.
	// It keeps cent arithmetic far away from int64 overflow.
	MaxAmount = 1e13
)

// ToCents converts a decimal amount into integer minor units.
//
// ok is false when the amount is not a positive, finite multiple of 0.01 within
// the supported range, so callers can turn that into a domain-specific error.
// Working in cents keeps sums exact: 0.1 + 0.2 and 0.3 are both 30 cents.
func ToCents(amount float64) (cents int64, ok bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return 0, false
	}
	if amount > MaxAmount {
		return 0, false
	}

	scaled := amount * CentsPerUnit
	rounded := math.Round(scaled)
	if math.Abs(scaled-rounded) > 1e-6 {
		return 0, false
	}

	return int64(rounded), true
}

// FromCents converts integer minor units back into a decimal amount.
func FromCents(cents int64) float64 {
	return float64(cents) / CentsPerUnit
}
