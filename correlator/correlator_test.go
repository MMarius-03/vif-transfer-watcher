package correlator

import (
	"math"
	"testing"

	"vif_watcher/model"
)

func TestCorrelateRejectsConflictingDuplicateLot(t *testing.T) {
	trasa := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10},
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 11},
	}}
	if _, err := Correlate(model.TransferReport{}, trasa); err == nil {
		t.Fatal("Correlate accepted two slaughter numbers for the same lot")
	}
}

func TestCorrelateAllowsIdenticalDuplicateLot(t *testing.T) {
	trasa := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10, Varsta: "24", Rasa: "BR", NrMatricol: "RO123", Clasificare: "DP+2", Sex: "F"},
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10, Varsta: "24", Rasa: "BR", NrMatricol: "RO123", Clasificare: "DP+2", Sex: "F"},
	}}
	if _, err := Correlate(model.TransferReport{}, trasa); err != nil {
		t.Fatal(err)
	}
}

func TestCorrelateCopiesExtendedTraceability(t *testing.T) {
	transfer := model.TransferReport{Blocks: []model.TransferBlock{{
		Lines: []model.TransferLine{{Lot: "16123456", LotSamcom: "2662"}},
	}}}
	trasa := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{{
		Lot: "16123456", LotSamcom: "2662", NrAbator: 10,
		Varsta: "24", Rasa: "HOLL RED", NrMatricol: "RO123",
		Clasificare: "DP+2", Sex: "F",
	}}}

	result, err := Correlate(transfer, trasa)
	if err != nil {
		t.Fatal(err)
	}
	line := result.Blocks[0].Lines[0]
	if line.Varsta != "24" || line.Rasa != "HOLL RED" || line.NrMatricol != "RO123" || line.Clasificare != "DP+2" || line.Sex != "F" {
		t.Fatalf("date extinse incorecte: %+v", line)
	}
}

func TestCorrelateRejectsConflictingExtendedTraceability(t *testing.T) {
	trasa := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10, Varsta: "24", Rasa: "BR", NrMatricol: "RO123", Clasificare: "DP+2", Sex: "F"},
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10, Varsta: "24", Rasa: "MET", NrMatricol: "RO123", Clasificare: "DP+2", Sex: "F"},
	}}
	if _, err := Correlate(model.TransferReport{}, trasa); err == nil {
		t.Fatal("Correlate accepted conflicting extended traceability")
	}
}

func TestCorrelatePricesKeepsOnlyTargetDateLotsPresentInPriceReport(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16280001", "2671", "27/07/26", 100),
		priceTraceLine("16280002", "2671", "28/07/26", 200),
		priceTraceLine("16280003", "2671", "28/07/26", 300),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Articol: "101136", Lines: []model.PriceLine{
		{Lot: "16280001", Dep: "D04", KgStoc: 100, CostNormalized: 20},
		{Lot: "16280002", Dep: "D04", KgStoc: 200, CostNormalized: 30},
		{Lot: "16289999", Dep: "D04", KgStoc: 1, CostNormalized: 99},
	}}

	result, err := CorrelatePrices(trace, price)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Days) != 1 {
		t.Fatalf("days = %d", len(result.Days))
	}
	if result.TotalCarcase != 1 || result.Evaluated != 1 || result.Missing != 0 {
		t.Fatalf("counts = total %d evaluated %d missing %d", result.TotalCarcase, result.Evaluated, result.Missing)
	}
	if math.Abs(result.TotalKg-200) > 0.001 || math.Abs(result.EvaluatedKg-200) > 0.001 || math.Abs(result.TotalValue-6000) > 0.001 {
		t.Fatalf("totals = kg %.3f evalkg %.3f value %.3f", result.TotalKg, result.EvaluatedKg, result.TotalValue)
	}
	day2 := result.Days[0]
	if math.Abs(day2.AverageWeight-200) > 0.001 || math.Abs(day2.WeightedPrice-30) > 0.001 {
		t.Fatalf("day2 averages = %.3f %.3f", day2.AverageWeight, day2.WeightedPrice)
	}
}

func TestCorrelatePricesRejectsNoCommonLots(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16280001", "2671", "28/07/26", 100),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Articol: "101136", Lines: []model.PriceLine{{Lot: "16289999", Dep: "D04", CostNormalized: 20}}}
	if _, err := CorrelatePrices(trace, price); err == nil {
		t.Fatal("CorrelatePrices accepted reports without common lots")
	}
}

func TestCorrelatePricesIgnoresMatchingLotsFromOtherDays(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16280001", "2671", "23/07/26", 100),
		priceTraceLine("16280002", "2671", "24/07/26", 100),
		priceTraceLine("16280003", "2671", "25/07/26", 100),
		priceTraceLine("16280004", "2671", "26/07/26", 100),
		priceTraceLine("16280005", "2671", "27/07/26", 100),
		priceTraceLine("16280006", "2671", "28/07/26", 100),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Articol: "101136", Lines: []model.PriceLine{
		{Lot: "16280001", Dep: "D04", CostNormalized: 20},
		{Lot: "16280006", Dep: "D04", CostNormalized: 30},
	}}
	result, err := CorrelatePrices(trace, price)
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalCarcase != 1 || len(result.Days) != 1 || result.Days[0].DataAbat != "28/07/2026" || result.Lines[0].Lot != "16280006" {
		t.Fatalf("wide traceability result = %+v", result)
	}
}

func TestCorrelatePricesForLotsUsesTransferSelectionAcrossSlaughterDays(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16300001", "2689", "05/08/26", 100),
		priceTraceLine("16300002", "2689", "08/08/26", 200),
		priceTraceLine("16309999", "2689", "10/08/26", 300),
	}}
	price := model.PriceReport{DataStocului: "10/08/2026", Lines: []model.PriceLine{
		{Lot: "16300001", CostNormalized: 20},
		{Lot: "16300002", CostNormalized: 30},
		{Lot: "16309999", CostNormalized: 99},
	}}

	result, err := CorrelatePricesForLots(trace, price, []string{"16300001", "16300002"})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalCarcase != 2 || len(result.Lines) != 2 {
		t.Fatalf("carcase = %d, linii = %d", result.TotalCarcase, len(result.Lines))
	}
	if result.Days[0].DataAbat != "10/08/2026" {
		t.Fatalf("data raportului = %s", result.Days[0].DataAbat)
	}
	if result.Lines[0].DataAbat != "05/08/2026" || result.Lines[1].DataAbat != "08/08/2026" {
		t.Fatalf("date abatorizare = %s, %s", result.Lines[0].DataAbat, result.Lines[1].DataAbat)
	}
	if math.Abs(result.TotalValue-8000) > 0.001 {
		t.Fatalf("valoare = %.3f", result.TotalValue)
	}
}

func TestCorrelatePricesForAllLotsUsesTraceabilityAcrossSlaughterDays(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16300001", DataAbat: "18/09/2026", KgReala: 100},
		{Lot: "16300002", DataAbat: "19/09/2026", KgReala: 120},
	}}
	price := model.PriceReport{DataStocului: "19/09/2026", Lines: []model.PriceLine{
		{Lot: "16300001", CostNormalized: 10},
		{Lot: "16300002", CostNormalized: 11},
	}}

	result, err := CorrelatePricesForAllLots(trace, price)
	if err != nil {
		t.Fatalf("CorrelatePricesForAllLots() error = %v", err)
	}
	if got := len(result.Lines); got != 2 {
		t.Fatalf("expected both traceability LOTs, got %d", got)
	}
	if result.Days[0].DataAbat != "19/09/2026" {
		t.Fatalf("expected report date 19/09/2026, got %q", result.Days[0].DataAbat)
	}
}

func TestCorrelatePricesRequiresStockDateInTraceability(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16280001", "2671", "28/07/26", 100),
	}}
	price := model.PriceReport{DataStocului: "27/07/2026", Articol: "101136", Lines: []model.PriceLine{{Lot: "16280001", Dep: "D04", CostNormalized: 20}}}
	if _, err := CorrelatePrices(trace, price); err == nil {
		t.Fatal("CorrelatePrices accepted traceability from a different day")
	}
}

func TestCorrelateRejectsDuplicateLotWithDifferentDateOrWeight(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16280001", LotSamcom: "2671", NrAbator: 1, KgReala: 100, DataAbat: "28/07/2026"},
		{Lot: "16280001", LotSamcom: "2671", NrAbator: 1, KgReala: 101, DataAbat: "29/07/2026"},
	}}
	if _, err := Correlate(model.TransferReport{}, trace); err == nil {
		t.Fatal("Correlate accepted one LOT with different date and weight")
	}
}

func TestCorrelateTransferPricesKeepsAllTransferLots(t *testing.T) {
	transfer := model.TransferReport{Blocks: []model.TransferBlock{{
		DataTransfer: "28/07/2026",
		Lines: []model.TransferLine{
			{Lot: "16280001", LotSamcom: "2671", KgTransfer: 100, BucTransfer: 4},
			{Lot: "16280002", LotSamcom: "2671", KgTransfer: 50, BucTransfer: 4},
			{Lot: "16280003", LotSamcom: "2671", KgTransfer: 25, BucTransfer: 4},
		},
	}}}
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		priceTraceLine("16280001", "2671", "27/07/26", 100),
		priceTraceLine("16280002", "2671", "28/07/26", 50),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Lines: []model.PriceLine{
		{Lot: "16280001", CostNormalized: 20},
		{Lot: "16280002", CostNormalized: 0},
	}}

	result, err := CorrelateTransferPrices(transfer, trace, price)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Blocks) != 1 || len(result.Blocks[0].Lines) != 3 {
		t.Fatalf("transfer lines were filtered: %+v", result.Blocks)
	}
	if result.PricedCount != 2 || result.MissingPrice != 1 || result.OKCount != 2 || result.MissingCount != 1 {
		t.Fatalf("counts = priced %d missing price %d trace %d missing trace %d", result.PricedCount, result.MissingPrice, result.OKCount, result.MissingCount)
	}
	if math.Abs(result.PricedKg-150) > 0.001 || math.Abs(result.TotalValue-2000) > 0.001 {
		t.Fatalf("priced totals = kg %.3f value %.3f", result.PricedKg, result.TotalValue)
	}
	zeroPrice := result.Blocks[0].Lines[1]
	if zeroPrice.PretLeiKg == nil || *zeroPrice.PretLeiKg != 0 || zeroPrice.PriceStatus != "OK" {
		t.Fatalf("zero price was not preserved as valid: %+v", zeroPrice)
	}
	missing := result.Blocks[0].Lines[2]
	if missing.PretLeiKg != nil || missing.PriceStatus != "FARA PRET" {
		t.Fatalf("missing price line = %+v", missing)
	}
}

func priceTraceLine(lot, lotSamcom, date string, kg float64) model.TrasabilitateLine {
	return model.TrasabilitateLine{
		NrAbator: 1, Lot: lot, LotSamcom: lotSamcom, Varsta: "30", Rasa: "BR",
		NrMatricol: "RO123456789012", Clasificare: "DP+2", Sex: "F",
		KgReala: kg, DataAbat: date,
	}
}
