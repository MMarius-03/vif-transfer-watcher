package reporter_test

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	pdfreader "github.com/ledongthuc/pdf"

	"vif_watcher/correlator"
	"vif_watcher/model"
	"vif_watcher/parser"
	"vif_watcher/reporter"
)

func TestGenerateExtendedLandscapePDF(t *testing.T) {
	transferLines := []model.TransferLine{
		{
			Articol: "101136", Denumire: "CARCASA VITA", Lot: "16196001", LotSamcom: "2663",
			KgTransfer: 217, BucTransfer: 1, Transportator: "SC SAMCOM SA",
		},
		{
			Articol: "101136", Denumire: "CARCASA VITA", Lot: "16199999", LotSamcom: "2663",
			KgTransfer: 173, BucTransfer: 1, Transportator: "SC SAMCOM SA",
		},
	}
	report := model.ResultReport{
		Transfer: model.TransferReport{
			TipCod: "TR1_3", DataInceput: "15/07/2026", DataSfarsit: "15/07/2026",
			Responsabil: "TEST", FooterDate: "15/07/2026", FooterTime: "16:01",
			Blocks: []model.TransferBlock{{
				DataTransfer: "15/07/2026", OraTransfer: "12:00", TipTransfer: "SC1->SC3",
				Responsabil: "TEST", Lines: transferLines, TotalKg: 390, TotalBuc: 2,
			}},
			TotalKg: 390, TotalBuc: 2, OriginalRows: 2,
		},
		Blocks: []model.ResultBlock{{
			DataTransfer: "15/07/2026", OraTransfer: "12:00", TipTransfer: "SC1->SC3",
			Responsabil: "TEST", TotalKg: 390, TotalBuc: 2, OKCount: 1, MissingCount: 1,
			Lines: []model.ResultLine{
				{
					TransferLine: transferLines[0], NrAbator: 1, Varsta: "65", Rasa: "BR",
					NrMatricol: "RO504011140602", Clasificare: "DP+2", Sex: "F", Status: "OK",
				},
				{TransferLine: transferLines[1], Status: "LIPSA"},
			},
		}},
		TotalKg: 390, TotalBuc: 2, OKCount: 1, MissingCount: 1,
	}

	outPath := filepath.Join(t.TempDir(), "extended.pdf")
	if _, err := reporter.New().GenerateTo(report, outPath); err != nil {
		t.Fatal(err)
	}

	text, err := parser.ExtractText(outPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"Varsta", "Rasa", "Nr Matricol", "Clasificare", "Sex",
		"65", "BR", "RO504011140602", "DP+2", "F",
		"WARNING: 1 loturi fara date in trasabilitate",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("generated PDF is missing %q", expected)
		}
	}

	file, reader, err := pdfreader.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pageValue := reader.Page(1).V
	mediaBox := pageValue.Key("MediaBox")
	for mediaBox.IsNull() && !pageValue.IsNull() {
		pageValue = pageValue.Key("Parent")
		mediaBox = pageValue.Key("MediaBox")
	}
	if mediaBox.Len() < 4 {
		t.Fatal("generated PDF has no MediaBox")
	}
	width := mediaBox.Index(2).Float64() - mediaBox.Index(0).Float64()
	height := mediaBox.Index(3).Float64() - mediaBox.Index(1).Float64()
	if width <= height || math.Abs(width-841.89) > 2 || math.Abs(height-595.28) > 2 {
		t.Fatalf("page is not A4 landscape: %.2f x %.2f", width, height)
	}
}

func TestGenerateContinuousPricePDFWithFinalAverages(t *testing.T) {
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		pricePDFTraceLine(1, "16280001", "2671", "27/07/26", 100),
		pricePDFTraceLine(2, "16280002", "2671", "28/07/26", 200),
		pricePDFTraceLine(3, "16280003", "2671", "28/07/26", 300),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Articol: "101136", DeclaredRows: 2, Lines: []model.PriceLine{
		{Lot: "16280001", Dep: "D04", KgStoc: 100, CostRaw: 20, CostNormalized: 20},
		{Lot: "16280002", Dep: "D04", KgStoc: 200, CostRaw: 30, CostNormalized: 30},
	}}
	result, err := correlator.CorrelatePrices(trace, price)
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "price.pdf")
	if _, err := reporter.New().GeneratePriceTo(result, outPath); err != nil {
		t.Fatal(err)
	}
	text, err := parser.ExtractText(outPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"cu PRETURI", "LOT SAMCOM", "Pret", "Valoare", "16280002",
		"Raport cu data: 28/07/2026", "TOTAL RAPORT", "Greutate medie / carcasa",
		"Pret mediu ponderat", "6.000,00",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("generated price PDF is missing %q", expected)
		}
	}
	if strings.Contains(text, "16280001") || strings.Contains(text, "16280003") {
		t.Fatal("generated price PDF included a lot that is absent from the price report")
	}
	if strings.Contains(text, "Data abatorizarii") || strings.Contains(text, "REZUMAT GENERAL") {
		t.Fatal("generated price PDF is still segmented by traceability days")
	}
	if strings.Contains(text, "lipsa pret: 1") {
		t.Fatal("generated price PDF still reports missing prices after filtering to priced lots")
	}
	outDir := t.TempDir()
	generatedPath, err := reporter.New().GeneratePrice(result, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(generatedPath) != "Trasabilitate+Pret 28.07.2026.pdf" {
		t.Fatalf("generated filename = %s", filepath.Base(generatedPath))
	}
}

func TestGenerateTransferPricePDFKeepsMissingRowsAndDailyTotals(t *testing.T) {
	transfer := model.TransferReport{
		SourcePath: "transfer-test.pdf", TipCod: "TR1_2", DataInceput: "27/07/2026", DataSfarsit: "28/07/2026",
		Blocks: []model.TransferBlock{
			{DataTransfer: "27/07/2026", Lines: []model.TransferLine{{Lot: "16270001", LotSamcom: "2670", KgTransfer: 100, BucTransfer: 4}}},
			{DataTransfer: "28/07/2026", Lines: []model.TransferLine{{Lot: "16280001", LotSamcom: "2671", KgTransfer: 50, BucTransfer: 4}}},
		},
	}
	trace := model.TrasabilitateReport{Lines: []model.TrasabilitateLine{
		pricePDFTraceLine(1, "16270001", "2670", "27/07/26", 100),
	}}
	price := model.PriceReport{DataStocului: "28/07/2026", Lines: []model.PriceLine{{Lot: "16270001", CostNormalized: 20}}}
	result, err := correlator.CorrelateTransferPrices(transfer, trace, price)
	if err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(t.TempDir(), "transfer-price.pdf")
	if _, err := reporter.New().GenerateTransferPriceTo(result, outPath); err != nil {
		t.Fatal(err)
	}
	text, err := parser.ExtractText(outPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"RAPORT TRANSFER - TRASABILITATE + PRETURI", "INCEPUT ZI: 27/07/2026",
		"INCEPUT ZI: 28/07/2026", "TOTAL ZI: 27/07/2026", "TOTAL ZI: 28/07/2026",
		"16270001", "16280001", "FARA PRET", "LIPSA TRASA", "Vaci / 4",
		"Vaci / 4 = numar total de linii / 4", "Greutate medie", "Pret mediu", "TOTAL GENERAL",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("generated transfer price PDF is missing %q", expected)
		}
	}
	if strings.Contains(text, "Subtotal") {
		t.Fatal("generated transfer price PDF contains a LOT SAMCOM subtotal")
	}
	if strings.Contains(text, "Kg total / 4") {
		t.Fatal("generated transfer price PDF still documents the old quantity formula")
	}
	name := filepath.Base(reporter.NextTransferPriceOutputPath(transfer, t.TempDir()))
	if name != "Transfer 1_2 detaliat 27.07.2026-28.07.2026.pdf" {
		t.Fatalf("generated transfer filename = %s", name)
	}
}

func pricePDFTraceLine(nr int, lot, lotSamcom, date string, kg float64) model.TrasabilitateLine {
	return model.TrasabilitateLine{
		NrAbator: nr, Lot: lot, LotSamcom: lotSamcom, Varsta: "30", Rasa: "AB ANGUS",
		NrMatricol: "RO123456789012", Clasificare: "DP+2", Sex: "F",
		KgReala: kg, DataAbat: date,
	}
}
