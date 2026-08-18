package reporter

import (
	"math"
	"testing"
)

func TestTransferQuantityUsesTotalLines(t *testing.T) {
	summary := transferPriceSummary{Lines: 40, TotalKg: 400, TotalBuc: 20}
	if got := transferQuantity(summary); math.Abs(got-10) > 0.000001 {
		t.Fatalf("Vaci / 4 = %.3f, astept 10.000", got)
	}
	if got := transferAverageWeight(summary); math.Abs(got-80) > 0.000001 {
		t.Fatalf("Greutate medie = %.3f, astept 80.000", got)
	}
}
