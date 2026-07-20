package correlator

import (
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
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10},
		{Lot: "16123456", LotSamcom: "2662", NrAbator: 10},
	}}
	if _, err := Correlate(model.TransferReport{}, trasa); err != nil {
		t.Fatal(err)
	}
}
