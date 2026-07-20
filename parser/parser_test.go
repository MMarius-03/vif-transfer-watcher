package parser_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"vif_watcher/correlator"
	"vif_watcher/model"
	"vif_watcher/parser"
)

func TestParseTransferSC3(t *testing.T) {
	path := fixturePath(t, "transfer 17-20 sc1--sc3 (fisier de transfer).pdf")
	report, err := parser.ParseTransferPDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.TipCod != "TR1_3" {
		t.Fatalf("TipCod = %s", report.TipCod)
	}
	if len(report.Blocks) != 2 {
		t.Fatalf("blocks = %d", len(report.Blocks))
	}
	if report.LineCount() != 27 {
		t.Fatalf("lines = %d", report.LineCount())
	}
	if math.Abs(report.TotalKg-5276) > 0.001 {
		t.Fatalf("TotalKg = %.3f", report.TotalKg)
	}
	if math.Abs(report.TotalBuc-94) > 0.001 {
		t.Fatalf("TotalBuc = %.3f", report.TotalBuc)
	}
}

func TestValidateTransferRejectsPartialExtraction(t *testing.T) {
	report := model.TransferReport{
		DataInceput: "17/07/2026", DataSfarsit: "17/07/2026", OriginalRows: 2,
		Blocks: []model.TransferBlock{{
			Lines:    []model.TransferLine{{Articol: "101136", Denumire: "CARCASA", Lot: "16123456", LotSamcom: "2662", KgTransfer: 10, BucTransfer: 1}},
			TotalKg:  10,
			TotalBuc: 1,
		}},
		TotalKg: 10, TotalBuc: 1,
	}
	if err := parser.ValidateTransfer(report); err == nil {
		t.Fatal("ValidateTransfer accepted fewer rows than declared by the PDF")
	}
}

func TestParseTransferSC2(t *testing.T) {
	path := fixturePath(t, "transfer 17-20 sc1--sc2 (fisier de transfer).pdf")
	report, err := parser.ParseTransferPDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.TipCod != "TR1_2" {
		t.Fatalf("TipCod = %s", report.TipCod)
	}
	if len(report.Blocks) != 4 {
		t.Fatalf("blocks = %d", len(report.Blocks))
	}
	if report.LineCount() != 248 {
		t.Fatalf("lines = %d", report.LineCount())
	}
	if math.Abs(report.TotalKg-55816) > 0.001 {
		t.Fatalf("TotalKg = %.3f", report.TotalKg)
	}
	if math.Abs(report.TotalBuc-988) > 0.001 {
		t.Fatalf("TotalBuc = %.3f", report.TotalBuc)
	}
}

func TestParseTrasabilitate(t *testing.T) {
	path := fixturePath(t, "nr abator si lot samcom 17-20(fisier de unde luam nr abator pentru lotul respectiv plus in caz de nevoie lot samcom).pdf")
	report, err := parser.ParseTrasabilitatePDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Lines) != 650 {
		t.Fatalf("lines = %d", len(report.Lines))
	}
	byLot := map[string]int{}
	for _, line := range report.Lines {
		byLot[line.Lot] = line.NrAbator
	}
	if byLot["16196090"] != 82 {
		t.Fatalf("nr abator 16196090 = %d", byLot["16196090"])
	}
	if byLot["16199010"] != 10 {
		t.Fatalf("nr abator 16199010 = %d", byLot["16199010"])
	}
}

func TestCorrelateSC3(t *testing.T) {
	transferPath := fixturePath(t, "transfer 17-20 sc1--sc3 (fisier de transfer).pdf")
	trasaPath := fixturePath(t, "nr abator si lot samcom 17-20(fisier de unde luam nr abator pentru lotul respectiv plus in caz de nevoie lot samcom).pdf")
	transfer, err := parser.ParseTransferPDF(transferPath)
	if err != nil {
		t.Fatal(err)
	}
	trasa, err := parser.ParseTrasabilitatePDF(trasaPath)
	if err != nil {
		t.Fatal(err)
	}
	result, err := correlator.Correlate(transfer, trasa)
	if err != nil {
		t.Fatal(err)
	}
	if result.MissingCount != 0 {
		t.Fatalf("missing = %d", result.MissingCount)
	}
	if result.OKCount != 27 {
		t.Fatalf("ok = %d", result.OKCount)
	}
}

func fixturePath(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "fisiere de test", name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("fixture local absent: %s", path)
	} else if err != nil {
		t.Fatal(err)
	}
	return path
}
