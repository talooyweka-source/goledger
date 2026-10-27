package utils_test

import (
	"math"
	"testing"

	"github.com/talooyweka-source/goledger/pkg/utils"
)

func TestToCents(t *testing.T) {
	tests := []struct {
		name   string
		amount float64
		want   int64
		ok     bool
	}{
		{name: "whole amount", amount: 10, want: 1000, ok: true},
		{name: "single cent", amount: 0.01, want: 1, ok: true},
		{name: "two decimals", amount: 125.55, want: 12555, ok: true},
		{name: "one decimal", amount: 0.1, want: 10, ok: true},
		{name: "max amount", amount: utils.MaxAmount, want: 1e15, ok: true},
		{name: "sub cent", amount: 0.005, want: 0, ok: false},
		{name: "sub cent above", amount: 10.001, want: 0, ok: false},
		{name: "zero", amount: 0, want: 0, ok: false},
		{name: "negative", amount: -5, want: 0, ok: false},
		{name: "too large", amount: utils.MaxAmount + 1, want: 0, ok: false},
		{name: "not a number", amount: math.NaN(), want: 0, ok: false},
		{name: "infinite", amount: math.Inf(1), want: 0, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cents, ok := utils.ToCents(tt.amount)
			if ok != tt.ok || cents != tt.want {
				t.Fatalf("ToCents(%v) = %d, %v; want %d, %v", tt.amount, cents, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestFromCents(t *testing.T) {
	tests := []struct {
		cents int64
		want  float64
	}{
		{cents: 0, want: 0},
		{cents: 1, want: 0.01},
		{cents: 10, want: 0.1},
		{cents: 12555, want: 125.55},
		{cents: -250, want: -2.5},
	}

	for _, tt := range tests {
		if got := utils.FromCents(tt.cents); got != tt.want {
			t.Fatalf("FromCents(%d) = %v; want %v", tt.cents, got, tt.want)
		}
	}
}

func TestCentsSumsAreExact(t *testing.T) {
	first, ok := utils.ToCents(0.1)
	if !ok {
		t.Fatal("expected 0.1 to convert")
	}
	second, ok := utils.ToCents(0.2)
	if !ok {
		t.Fatal("expected 0.2 to convert")
	}
	expected, ok := utils.ToCents(0.3)
	if !ok {
		t.Fatal("expected 0.3 to convert")
	}

	if first+second != expected {
		t.Fatalf("0.1 + 0.2 must equal 0.3 in cents, got %d + %d != %d", first, second, expected)
	}
}
