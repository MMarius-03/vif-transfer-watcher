package correlator

import (
	"testing"
	"vif_watcher/model"
)

func TestCorrelatePricesSelectsOnlyTargetDay(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{Lot: "16300001", DataAbat: "18/09/2026", KgReala: 100},
		{Lot: "16300002", DataAbat: "19/09/2026", KgReala: 120},
	}}
	price := model.PriceReport{DataStocului: "19/09/2026", Lines: []model.PriceLine{
		{Lot: "16300001", CostNormalized: 10},
		{Lot: "16300002", CostNormalized: 11},
	}}
	result, err := CorrelatePrices(trace, price)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Lines) != 1 || result.Lines[0].Lot != "16300002" {
		t.Fatalf("linii selectate = %+v", result.Lines)
	}
}
