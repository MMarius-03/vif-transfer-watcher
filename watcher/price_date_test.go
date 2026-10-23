package watcher

import (
	"testing"
	"vif_watcher/model"
)

func TestLatestTraceDateUsesOnlyNewestSlaughterDay(t *testing.T) {
	got, err := latestTraceDate(model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{DataAbat: "17/09/2026"},
		{DataAbat: "19/09/2026"},
		{DataAbat: "18/09/2026"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "19/09/2026" {
		t.Fatalf("data cea mai recenta = %s, want 19/09/2026", got)
	}
}

func TestLatestPriceDateFromTransfersUsesNewestTransferDay(t *testing.T) {
	got, err := latestPriceDateFromParsedTransfers([]parsedTransfer{
		{path: `C:\input\transfer-1-2.pdf`, report: model.TransferReport{DataSfarsit: "18/09/2026"}},
		{path: `C:\input\transfer-1-3.pdf`, report: model.TransferReport{DataSfarsit: "19/09/2026"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "19/09/2026" {
		t.Fatalf("data transfer cea mai recenta = %s, want 19/09/2026", got)
	}
}

func TestSelectTracePriceDateFallsBackWhenTransferDayIsAbsent(t *testing.T) {
	got, fallback, err := selectTracePriceDate(model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{DataAbat: "18/09/2026"},
		{DataAbat: "19/09/2026"},
	}}, "21/09/2026")
	if err != nil {
		t.Fatal(err)
	}
	if got != "19/09/2026" || !fallback {
		t.Fatalf("selectie = %s, fallback = %v; want 19/09/2026 si true", got, fallback)
	}
}

func TestSelectTracePriceDateKeepsTransferDayWhenPresent(t *testing.T) {
	got, fallback, err := selectTracePriceDate(model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		{DataAbat: "18/09/2026"},
		{DataAbat: "19/09/2026"},
	}}, "18/09/2026")
	if err != nil {
		t.Fatal(err)
	}
	if got != "18/09/2026" || fallback {
		t.Fatalf("selectie = %s, fallback = %v; want 18/09/2026 si false", got, fallback)
	}
}
