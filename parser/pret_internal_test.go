package parser

import (
	"math"
	"testing"
)

func TestNormalizePriceCostRepairsShiftedVITA3Decimals(t *testing.T) {
	tests := []struct {
		raw  float64
		want float64
	}{
		{raw: 0, want: 0},
		{raw: 32.5, want: 32.5},
		{raw: 325, want: 32.5},
		{raw: 500, want: 50},
		{raw: 2798, want: 27.98},
	}
	for _, test := range tests {
		if got := normalizePriceCost(test.raw); math.Abs(got-test.want) > 0.0001 {
			t.Errorf("normalizePriceCost(%v) = %v, want %v", test.raw, got, test.want)
		}
	}
}
