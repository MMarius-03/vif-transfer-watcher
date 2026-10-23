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

func TestValidateTransferAllowsPartialExtractionWhenRowsDeclaredDiffer(t *testing.T) {
	report := model.TransferReport{
		DataInceput: "17/07/2026", DataSfarsit: "17/07/2026", OriginalRows: 2,
		Blocks: []model.TransferBlock{{
			Lines:    []model.TransferLine{{Articol: "101136", Denumire: "CARCASA", Lot: "16123456", LotSamcom: "2662", KgTransfer: 10, BucTransfer: 1}},
			TotalKg:  10,
			TotalBuc: 1,
		}},
		TotalKg: 10, TotalBuc: 1,
	}
	if err := parser.ValidateTransfer(report); err != nil {
		t.Fatalf("ValidateTransfer rejected parsed rows only because row counts differ: %v", err)
	}
}

func TestValidateTransferRejectsRowDifferenceOverNine(t *testing.T) {
	report := model.TransferReport{
		DataInceput: "17/07/2026", DataSfarsit: "17/07/2026", OriginalRows: 11,
		Blocks: []model.TransferBlock{{
			Lines:    []model.TransferLine{{Articol: "101136", Denumire: "CARCASA", Lot: "16123456", LotSamcom: "2662", KgTransfer: 10, BucTransfer: 1}},
			TotalKg:  10,
			TotalBuc: 1,
		}},
		TotalKg: 10, TotalBuc: 1,
	}
	if err := parser.ValidateTransfer(report); err == nil {
		t.Fatal("ValidateTransfer accepted a row-count difference greater than nine")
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
	byLot := map[string]model.TrasabilitateLine{}
	for _, line := range report.Lines {
		byLot[line.Lot] = line
	}
	if byLot["16196090"].NrAbator != 82 {
		t.Fatalf("nr abator 16196090 = %d", byLot["16196090"].NrAbator)
	}
	if byLot["16199010"].NrAbator != 10 {
		t.Fatalf("nr abator 16199010 = %d", byLot["16199010"].NrAbator)
	}
	first := byLot["16196001"]
	if first.Varsta != "65" || first.Rasa != "BR" || first.NrMatricol != "RO504011140602" || first.Clasificare != "DP+2" || first.Sex != "F" {
		t.Fatalf("date extinse 16196001 = %+v", first)
	}
	wrappedRace := byLot["16196038"]
	if wrappedRace.Rasa != "RED HOLL" || wrappedRace.NrMatricol != "RO508009358136" {
		t.Fatalf("rasa pe doua randuri 16196038 = %+v", wrappedRace)
	}
}

func TestParseTrasabilitateTextExtendedFields(t *testing.T) {
	text := `Data abatorizarii : 15/07/26
38 16196038 2663 83 RED HOLL RO508009358136 D-P1 F 173,000 Kg CATBA2`

	report, err := parser.ParseTrasabilitateText("inline.pdf", text)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Lines) != 1 {
		t.Fatalf("lines = %d", len(report.Lines))
	}
	line := report.Lines[0]
	if line.Varsta != "83" || line.Rasa != "RED HOLL" || line.NrMatricol != "RO508009358136" || line.Clasificare != "D-P1" || line.Sex != "F" {
		t.Fatalf("date extinse = %+v", line)
	}
}

func TestParseTrasabilitateTextRejectsMissingRace(t *testing.T) {
	text := `1 16196001 2663 65 RO504011140602 DP+2 F 217,000 Kg CATBA3`
	if _, err := parser.ParseTrasabilitateText("inline.pdf", text); err == nil {
		t.Fatal("parser accepted a traceability row without race")
	}
}

func TestParsePriceRealReport(t *testing.T) {
	path := firstExistingPath(t,
		filepath.Join("..", "modulnou", "fisere de intrare", "pret 28_07.pdf"),
		`C:\Users\Marius\Desktop\VIFTransferWatcher_1.4.5_windows_amd64\errors preturi\pret 28_07.pdf`,
		`C:\Users\Marius\Desktop\VIFTransferWatcher_1.4.4_windows_amd64\processed preturi\pret 28_07.pdf`,
	)
	report, err := parser.ParsePricePDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.DataStocului != "28/07/2026" {
		t.Fatalf("DataStocului = %s", report.DataStocului)
	}
	if report.Articol != "101136" {
		t.Fatalf("Articol = %s", report.Articol)
	}
	if report.DeclaredRows != 301 || len(report.Lines) != 301 {
		t.Fatalf("price lines = %d declared = %d", len(report.Lines), report.DeclaredRows)
	}
	byLot := map[string]model.PriceLine{}
	for _, line := range report.Lines {
		byLot[line.Lot] = line
	}
	line, ok := byLot["16190053"]
	if !ok {
		t.Fatal("LOT 16190053 missing from price report")
	}
	if math.Abs(line.CostNormalized-30) > 0.0001 {
		t.Fatalf("normalized cost 16190053 = %.4f", line.CostNormalized)
	}
}

func TestParsePriceNarrowLayoutRealReport(t *testing.T) {
	path := `C:\Users\Marius\Desktop\27.07.2026.pdf`
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("fixture local absent: %s", path)
	} else if err != nil {
		t.Fatal(err)
	}
	report, err := parser.ParsePricePDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.DataStocului != "27/07/2026" {
		t.Fatalf("DataStocului = %s", report.DataStocului)
	}
	if report.Articol != "101136" {
		t.Fatalf("Articol = %s", report.Articol)
	}
	if len(report.Lines) == 0 {
		t.Fatal("price lines missing")
	}
	byLot := map[string]model.PriceLine{}
	for _, line := range report.Lines {
		byLot[line.Lot] = line
	}
	line, ok := byLot["16190053"]
	if !ok {
		t.Fatal("LOT 16190053 missing from price report")
	}
	if line.Dep != "D04" {
		t.Fatalf("dep 16190053 = %s", line.Dep)
	}
	if math.Abs(line.CostNormalized-30) > 0.0001 {
		t.Fatalf("normalized cost 16190053 = %.4f", line.CostNormalized)
	}
}

func TestClassifyPDFUsesReportCodeForPrice(t *testing.T) {
	path := firstExistingPath(t,
		filepath.Join("..", "modulnou", "fisere de intrare", "pret 28_07.pdf"),
		`C:\Users\Marius\Desktop\VIFTransferWatcher_1.4.5_windows_amd64\errors preturi\pret 28_07.pdf`,
		`C:\Users\Marius\Desktop\VIFTransferWatcher_1.4.4_windows_amd64\processed preturi\pret 28_07.pdf`,
	)
	fileType, err := parser.ClassifyPDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if fileType != model.TypePret {
		t.Fatalf("file type = %s", fileType.String())
	}
}

func TestParsePriceTextDeduplicatesIdenticalLots(t *testing.T) {
	text := `VIF- STVACTAA - Stoc per articol cu pret
Articol : 101136
Data stocului : 28/07/2026
101136 CARCASA BOVINA ADULTA 16205270 D04 63,000 Kg 2.261,0000 RON/Kg 1424,430
16205270 D04 63,000 Kg 2.261,0000 RON/Kg 1424,430
(2 linii editate)`
	report, _, err := parser.ParsePriceText("inline.pdf", text)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Lines) != 1 {
		t.Fatalf("deduped lines = %d", len(report.Lines))
	}
	if math.Abs(report.Lines[0].CostNormalized-22.61) > 0.0001 {
		t.Fatalf("normalized cost = %.4f", report.Lines[0].CostNormalized)
	}
}

func TestParsePriceTextRejectsConflictingDuplicateLots(t *testing.T) {
	text := `VIF- STVACTAA - Stoc per articol cu pret
Articol : 101136
Data stocului : 28/07/2026
101136 CARCASA BOVINA ADULTA 16205270 D04 63,000 Kg 22,6100 RON/Kg 1424,430
16205270 D04 63,000 Kg 23,0000 RON/Kg 1449,000
(2 linii editate)`
	if _, _, err := parser.ParsePriceText("inline.pdf", text); err == nil {
		t.Fatal("parser accepted conflicting duplicate LOT prices")
	}
}

func TestParseVITA3PriceTextKeepsOnlyEightDigitKgPrices(t *testing.T) {
	text := `VIF- VITA3 - Pret carcasa Vita3
Data de introd [1] : 01/08/2026 -> 03/08/2026
Articol : 101136
16213001 1.400,0000 RON/Buc 01/08/2026
16213001 28,0000 RON/Kg 01/08/2026
208651 29,5000 RON/Kg 01/08/2026`
	report, err := parser.ParseVITA3PriceText("inline.pdf", text)
	if err != nil {
		t.Fatal(err)
	}
	if report.Format != "VITA3" || report.DataInceput != "01/08/2026" || report.DataSfarsit != "03/08/2026" || report.DataStocului != "01/08/2026" {
		t.Fatalf("metadate VITA3 = %+v", report)
	}
	if len(report.Lines) != 1 || report.Lines[0].Lot != "16213001" || report.Lines[0].CostNormalized != 28 || report.Lines[0].DataPret != "01/08/2026" {
		t.Fatalf("linii VITA3 = %+v", report.Lines)
	}
}

func TestParseVITA3RealReport(t *testing.T) {
	path := `C:\Users\Marius\Desktop\fisiere pentru teste\pret raport nou.pdf`
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("fixture local absent: %s", path)
	}
	report, err := parser.ParsePricePDF(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.Format != "VITA3" || report.DataInceput != "20/07/2026" || report.DataStocului != "31/07/2026" || len(report.Lines) != 1660 {
		t.Fatalf("raport VITA3 real = format %s interval %s-%s linii %d", report.Format, report.DataInceput, report.DataStocului, len(report.Lines))
	}
	count31 := 0
	for _, line := range report.Lines {
		if line.DataPret == "31/07/2026" {
			count31++
		}
	}
	if count31 != 145 {
		t.Fatalf("linii VITA3 din 31/07 = %d", count31)
	}
}

func TestMergePriceReportsRejectsConflictingLot(t *testing.T) {
	first := model.PriceReport{Format: "VITA3", Articol: "101136", DataInceput: "31/07/2026", DataSfarsit: "31/07/2026", DataStocului: "31/07/2026", Lines: []model.PriceLine{{Lot: "16213001", CostNormalized: 28}}}
	second := model.PriceReport{Format: "VITA3", Articol: "101136", DataInceput: "01/08/2026", DataSfarsit: "03/08/2026", DataStocului: "01/08/2026", Lines: []model.PriceLine{{Lot: "16213001", CostNormalized: 29}}}
	if _, err := parser.MergePriceReports(first, second); err == nil {
		t.Fatal("MergePriceReports accepted conflicting prices for the same LOT")
	}
}

func TestRealVITA3CatalogMatchesTransfer03ExactlyByLot(t *testing.T) {
	root := `C:\Users\Marius\Desktop\fisiere pentru teste`
	paths := []string{
		filepath.Join(root, "pret raport nou.pdf"),
		filepath.Join(root, "pret raport 01-03.pdf"),
		filepath.Join(root, "raport trasabilitate 25__03.pdf"),
		filepath.Join(root, "transfer 03 sc1--sc2.pdf"),
		filepath.Join(root, "transfer 03  sc1--sc3.pdf"),
	}
	for _, path := range paths {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Skipf("fixture local absent: %s", path)
		}
	}
	priceA, err := parser.ParsePricePDF(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	priceB, err := parser.ParsePricePDF(paths[1])
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := parser.MergePriceReports(priceA, priceB)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.DataStocului != "01/08/2026" || catalog.DataSfarsit != "03/08/2026" {
		t.Fatalf("catalog dates = target %s range end %s", catalog.DataStocului, catalog.DataSfarsit)
	}
	trace, err := parser.ParseTrasabilitatePDF(paths[2])
	if err != nil {
		t.Fatal(err)
	}

	for index, expected := range []struct {
		lines, priced, missing int
		missingLot             string
	}{{152, 151, 1, "16213114"}, {41, 41, 0, ""}} {
		transfer, err := parser.ParseTransferPDF(paths[index+3])
		if err != nil {
			t.Fatal(err)
		}
		result, err := correlator.CorrelateTransferPrices(transfer, trace, catalog)
		if err != nil {
			t.Fatal(err)
		}
		if transfer.LineCount() != expected.lines || result.PricedCount != expected.priced || result.MissingPrice != expected.missing {
			t.Fatalf("transfer %s: lines=%d priced=%d missing=%d", transfer.TipCod, transfer.LineCount(), result.PricedCount, result.MissingPrice)
		}
		if expected.missingLot != "" {
			found := false
			for _, block := range result.Blocks {
				for _, line := range block.Lines {
					if line.Lot == expected.missingLot && line.PriceStatus == "FARA PRET" {
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("missing LOT %s was not preserved", expected.missingLot)
			}
		}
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

func firstExistingPath(t *testing.T, paths ...string) string {
	t.Helper()
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	t.Skipf("fixture local absent: %v", paths)
	return ""
}
