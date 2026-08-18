package reporter

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"
	pdfreader "github.com/ledongthuc/pdf"

	"vif_watcher/model"
	"vif_watcher/parser"
)

const (
	priceMarginX   = 8.0
	priceBottomY   = 190.0
	priceRowHeight = 5.35

	priceColKg      = 8
	priceColPret    = 9
	priceColValoare = 10
)

var priceColumnWidths = []float64{25, 21, 13, 22, 49, 17, 23, 9, 31, 29, 35}

func (g *Generator) GeneratePrice(report model.PriceResultReport, outputDir string) (string, error) {
	outPath := NextPriceOutputPath(report, outputDir)
	return g.GeneratePriceTo(report, outPath)
}

func (g *Generator) GeneratePriceTo(report model.PriceResultReport, outPath string) (string, error) {
	outputDir := filepath.Dir(outPath)
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return "", err
	}
	if info, err := os.Stat(outPath); err == nil {
		return "", fmt.Errorf("fisierul de iesire exista deja: %s (%d bytes)", outPath, info.Size())
	} else if !os.IsNotExist(err) {
		return "", err
	}

	g.fontRegular, g.fontBold = findFonts()
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(priceMarginX, 8, priceMarginX)
	pdf.SetAutoPageBreak(false, 10)
	pdf.AliasNbPages("{nb}")

	fontName := "Arial"
	if g.fontRegular != "" {
		fontName = "ReportFont"
		pdf.AddUTF8Font(fontName, "", g.fontRegular)
		if g.fontBold != "" {
			pdf.AddUTF8Font(fontName, "B", g.fontBold)
		}
	}

	editTime := time.Now()
	pdf.SetFooterFunc(func() {
		pdf.SetY(-8)
		pdf.SetFont(fontName, "", 6.7)
		pdf.CellFormat(0, 3.5, fmt.Sprintf("V.I.F. (otedip.p) SAMCOM - SAMCOM MEAT Editata la data de %s ora %s", editTime.Format("02/01/2006"), editTime.Format("15:04")), "", 0, "L", false, 0, "")
	})

	writePage := func() {
		pdf.AddPage()
		renderPriceHeader(pdf, fontName, report, priceColumnWidths)
	}

	writePage()
	for _, line := range report.Lines {
		if pdf.GetY()+priceRowHeight > priceBottomY {
			writePage()
		}
		renderPriceRow(pdf, fontName, priceColumnWidths, line)
	}
	if pdf.GetY()+18 > priceBottomY {
		pdf.AddPage()
		renderPriceGeneralSummary(pdf, fontName, report)
	} else {
		renderPriceTotals(pdf, fontName, priceColumnWidths, report)
	}

	tmp, err := os.CreateTemp(outputDir, ".vif-price-report-*.pdf.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	defer os.Remove(tmpPath)

	if err := pdf.OutputFileAndClose(tmpPath); err != nil {
		return "", err
	}
	if err := ValidatePricePDF(tmpPath, report); err != nil {
		return "", fmt.Errorf("PDF preturi generat invalid: %w", err)
	}
	if err := renameWithRetry(tmpPath, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

func renderPriceHeader(pdf *gofpdf.Fpdf, fontName string, report model.PriceResultReport, colWidths []float64) {
	totalWidth := sum(colWidths)
	pdf.SetXY(priceMarginX, 8)
	pdf.SetFont(fontName, "B", 9.2)
	pdf.CellFormat(totalWidth-40, 4.8, "VIF- RAPTRAS2 - Registru de TRASABILITATE DOCTORI CU KG 2 (cu PRETURI)", "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 4.8, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")

	pdf.SetFont(fontName, "", 7.4)
	pdf.CellFormat(totalWidth*0.45, 4, "Raport cu data: "+report.Price.DataStocului, "", 0, "L", false, 0, "")
	pdf.CellFormat(totalWidth*0.55, 4, "Articol: "+report.Price.Articol+" CARCASA BOVINA ADULTA", "", 1, "L", false, 0, "")
	pdf.CellFormat(totalWidth, 4, fmt.Sprintf("%d carcase - tabel continuu", report.TotalCarcase), "", 1, "L", false, 0, "")
	renderPriceTableHeader(pdf, fontName, colWidths)
}

func renderPriceTableHeader(pdf *gofpdf.Fpdf, fontName string, colWidths []float64) {
	headers := []string{
		"LOT /\nOrdine",
		"LOT SAMCOM",
		"Varsta",
		"Rasa",
		"Nr Matricol",
		"Nr\nAbat.",
		"Clasif.",
		"Sex",
		"Cantitate reala\n[ACT]",
		"Pret\nlei/Kg",
		"Valoare\nlei",
	}
	headerY := pdf.GetY() + 1
	headerHeight := 8.8
	x := priceMarginX
	pdf.SetFillColor(235, 235, 235)
	pdf.SetDrawColor(40, 40, 40)
	pdf.SetLineWidth(0.25)
	pdf.SetFont(fontName, "B", 7.2)
	for index, header := range headers {
		width := colWidths[index]
		pdf.Rect(x, headerY, width, headerHeight, "DF")
		lines := strings.Count(header, "\n") + 1
		textY := headerY + 2.7
		if lines > 1 {
			textY = headerY + 1.2
		}
		pdf.SetXY(x, textY)
		pdf.MultiCell(width, 3, header, "", "C", false)
		x += width
	}
	pdf.SetLineWidth(0.8)
	pdf.Line(priceMarginX, headerY+headerHeight, priceMarginX+sum(colWidths), headerY+headerHeight)
	pdf.SetLineWidth(0.2)
	pdf.SetXY(priceMarginX, headerY+headerHeight)
}

func renderPriceRow(pdf *gofpdf.Fpdf, fontName string, colWidths []float64, line model.PriceResultLine) {
	pret := "-"
	valoare := "-"
	if line.PretLeiKg != nil {
		pret = parser.FormatDecimal2(*line.PretLeiKg)
	}
	if line.Valoare != nil {
		valoare = parser.FormatDecimal2(*line.Valoare)
	}
	values := []string{
		line.Lot,
		line.LotSamcom,
		line.Varsta,
		line.Rasa,
		line.NrMatricol,
		fmt.Sprintf("%d", line.NrAbator),
		line.Clasificare,
		line.Sex,
		parser.FormatDecimal(line.KgReala),
		pret,
		valoare,
	}
	align := []string{"C", "C", "C", "C", "L", "R", "C", "C", "R", "R", "R"}
	boldColumns := map[int]bool{0: true, 5: true, 9: true}
	pdf.SetDrawColor(185, 185, 185)
	for index, value := range values {
		style := ""
		if boldColumns[index] {
			style = "B"
		}
		pdf.SetFont(fontName, style, 8.0)
		value = fitCellText(pdf, value, colWidths[index]-1.2)
		pdf.CellFormat(colWidths[index], priceRowHeight, value, "1", 0, align[index], false, 0, "")
	}
	pdf.Ln(-1)
}

func renderPriceTotals(pdf *gofpdf.Fpdf, fontName string, colWidths []float64, report model.PriceResultReport) {
	average := 0.0
	if report.TotalCarcase > 0 {
		average = report.TotalKg / float64(report.TotalCarcase)
	}
	weighted := 0.0
	if report.TotalKg > 0 {
		weighted = report.TotalValue / report.TotalKg
	}

	pdf.SetFont(fontName, "B", 8.0)
	pdf.SetDrawColor(40, 40, 40)
	pdf.CellFormat(sum(colWidths[:priceColKg]), 5.8, "TOTAL RAPORT", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColKg], 5.8, parser.FormatDecimal(report.TotalKg), "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColPret], 5.8, "", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColValoare], 5.8, parser.FormatDecimal2(report.TotalValue), "1", 1, "R", false, 0, "")

	pdf.SetFont(fontName, "", 7.8)
	pdf.CellFormat(sum(colWidths[:priceColKg]), 5.5, "Greutate medie / carcasa", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColKg], 5.5, optionalDecimal3(average, report.TotalCarcase > 0), "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColPret]+colWidths[priceColValoare], 5.5, fmt.Sprintf("Carcase in raport: %d", report.TotalCarcase), "1", 1, "L", false, 0, "")

	pdf.CellFormat(sum(colWidths[:priceColKg]), 5.5, "Pret mediu ponderat", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColKg], 5.5, "", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColPret], 5.5, optionalDecimal2(weighted, report.TotalKg > 0), "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[priceColValoare], 5.5, "", "1", 1, "R", false, 0, "")
}

func renderPriceGeneralSummary(pdf *gofpdf.Fpdf, fontName string, report model.PriceResultReport) {
	totalWidth := sum(priceColumnWidths)
	pdf.SetXY(priceMarginX, 8)
	pdf.SetFont(fontName, "B", 9.2)
	pdf.CellFormat(totalWidth-40, 4.8, "VIF- RAPTRAS2 - Registru de TRASABILITATE DOCTORI CU KG 2 (cu PRETURI)", "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 4.8, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")

	pdf.Ln(10)
	pdf.SetFont(fontName, "B", 13)
	pdf.CellFormat(totalWidth, 8, priceGeneralTitle(report), "", 1, "C", false, 0, "")
	pdf.Ln(5)

	average := 0.0
	if report.Evaluated > 0 {
		average = report.EvaluatedKg / float64(report.Evaluated)
	}
	weighted := 0.0
	if report.EvaluatedKg > 0 {
		weighted = report.TotalValue / report.EvaluatedKg
	}
	rows := [][2]string{
		{"Cantitate totala", parser.FormatDecimal(report.TotalKg) + " Kg"},
		{"Valoare totala", parser.FormatDecimal2(report.TotalValue) + " lei"},
		{"Numar carcase in raport", fmt.Sprintf("%d", report.TotalCarcase)},
		{"Greutate medie / carcasa", optionalDecimal3(average, report.Evaluated > 0) + " Kg"},
		{"Pret mediu ponderat", optionalDecimal2(weighted, report.EvaluatedKg > 0) + " lei/Kg"},
	}
	x := priceMarginX + 55
	labelW := 85.0
	valueW := 70.0
	pdf.SetX(x)
	pdf.SetDrawColor(50, 50, 50)
	for _, row := range rows {
		pdf.SetX(x)
		pdf.SetFont(fontName, "B", 9.5)
		pdf.CellFormat(labelW, 8, row[0], "1", 0, "L", false, 0, "")
		pdf.SetFont(fontName, "", 9.5)
		pdf.CellFormat(valueW, 8, row[1], "1", 1, "R", false, 0, "")
	}
}

func ValidatePricePDF(path string, report model.PriceResultReport) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() < 1024 {
		return fmt.Errorf("fisier prea mic: %d bytes", info.Size())
	}
	if err := validateLandscapeA4(path); err != nil {
		return err
	}
	text, err := parser.ExtractText(path)
	if err != nil {
		return err
	}
	checks := []string{
		"RAPTRAS2",
		"cu PRETURI",
		"LOT",
		"LOT SAMCOM",
		"Varsta",
		"Rasa",
		"Nr Matricol",
		"Clasif.",
		"Sex",
		"Pret",
		"Valoare",
		"Raport cu data: " + report.Price.DataStocului,
		"Greutate medie / carcasa",
		"Pret mediu ponderat",
		parser.FormatDecimal(report.TotalKg),
		parser.FormatDecimal2(report.TotalValue),
	}
	for _, line := range report.Lines {
		checks = append(checks, line.Lot)
	}
	if strings.Contains(text, "Data abatorizarii") || strings.Contains(text, "REZUMAT GENERAL") {
		return fmt.Errorf("raportul continuu contine segmentare pe zile")
	}
	if report.Missing > 0 && !strings.Contains(text, "-") {
		return fmt.Errorf("raportul are preturi lipsa, dar nu contine marcajul '-'")
	}
	for _, expected := range checks {
		if expected == "" {
			continue
		}
		if !strings.Contains(text, expected) {
			return fmt.Errorf("continut obligatoriu lipsa: %q", expected)
		}
	}
	return nil
}

func validateLandscapeA4(path string) error {
	file, reader, err := pdfreader.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	pageValue := reader.Page(1).V
	mediaBox := pageValue.Key("MediaBox")
	for mediaBox.IsNull() && !pageValue.IsNull() {
		pageValue = pageValue.Key("Parent")
		mediaBox = pageValue.Key("MediaBox")
	}
	if mediaBox.Len() < 4 {
		return fmt.Errorf("PDF fara MediaBox")
	}
	width := mediaBox.Index(2).Float64() - mediaBox.Index(0).Float64()
	height := mediaBox.Index(3).Float64() - mediaBox.Index(1).Float64()
	if width <= height || math.Abs(width-841.89) > 3 || math.Abs(height-595.28) > 3 {
		return fmt.Errorf("pagina nu este A4 landscape: %.2f x %.2f", width, height)
	}
	return nil
}

func optionalDecimal3(value float64, ok bool) string {
	if !ok {
		return "-"
	}
	return parser.FormatDecimal(value)
}

func optionalDecimal2(value float64, ok bool) string {
	if !ok {
		return "-"
	}
	return parser.FormatDecimal2(value)
}

func priceLotSamcomLabel(lines []model.PriceResultLine) string {
	seen := map[string]bool{}
	var values []string
	for _, line := range lines {
		if line.LotSamcom == "" || seen[line.LotSamcom] {
			continue
		}
		seen[line.LotSamcom] = true
		values = append(values, line.LotSamcom)
	}
	if len(values) == 0 {
		return "-"
	}
	if len(values) > 3 {
		return "MULTIPLU"
	}
	return strings.Join(values, ", ")
}

func formatShortReportDate(raw string) string {
	t, err := time.Parse("02/01/2006", raw)
	if err != nil {
		return raw
	}
	return t.Format("02/01/06")
}

func priceGeneralTitle(report model.PriceResultReport) string {
	if priceDate, err := parsePriceReportDate(report.Price.DataStocului); err == nil {
		return fmt.Sprintf("REZUMAT FINAL %02d %s %04d", priceDate.Day(), romanianMonth(priceDate.Month()), priceDate.Year())
	}
	if len(report.Days) == 0 {
		return "REZUMAT FINAL"
	}
	start, sErr := time.Parse("02/01/2006", report.Days[0].DataAbat)
	end, eErr := time.Parse("02/01/2006", report.Days[len(report.Days)-1].DataAbat)
	if sErr != nil || eErr != nil {
		return "REZUMAT FINAL"
	}
	if sameMonthYear(start, end) {
		return fmt.Sprintf("REZUMAT FINAL %02d-%02d %s %04d", start.Day(), end.Day(), romanianMonth(end.Month()), end.Year())
	}
	return fmt.Sprintf("REZUMAT FINAL %s - %s", start.Format("02/01/2006"), end.Format("02/01/2006"))
}

func priceOutputFilename(report model.PriceResultReport) string {
	if priceDate, err := parsePriceReportDate(report.Price.DataStocului); err == nil {
		return sanitizeReadableFilename("Trasabilitate+Pret " + priceDate.Format("02.01.2006") + ".pdf")
	}
	if len(report.Days) == 0 {
		return sanitizeReadableFilename("Trasabilitate+Pret " + time.Now().Format("02.01.2006 15.04.05") + ".pdf")
	}
	start, sErr := time.Parse("02/01/2006", report.Days[0].DataAbat)
	end, eErr := time.Parse("02/01/2006", report.Days[len(report.Days)-1].DataAbat)
	if sErr != nil || eErr != nil {
		return sanitizeReadableFilename("Trasabilitate+Pret " + strings.ReplaceAll(report.Days[0].DataAbat, "/", ".") + ".pdf")
	}
	var dateLabel string
	if sameDayLocal(start, end) {
		dateLabel = start.Format("02.01.2006")
	} else {
		dateLabel = start.Format("02.01.2006") + "-" + end.Format("02.01.2006")
	}
	return sanitizeReadableFilename("Trasabilitate+Pret " + dateLabel + ".pdf")
}

func parsePriceReportDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"02/01/2006", "02/01/06"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("data invalida")
}

func NextPriceOutputPath(report model.PriceResultReport, dir string) string {
	name := priceOutputFilename(report)
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s_%02d%s", base, i, ext)
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return filepath.Join(dir, candidate)
		}
	}
}

func romanianMonth(month time.Month) string {
	names := map[time.Month]string{
		time.January:   "IANUARIE",
		time.February:  "FEBRUARIE",
		time.March:     "MARTIE",
		time.April:     "APRILIE",
		time.May:       "MAI",
		time.June:      "IUNIE",
		time.July:      "IULIE",
		time.August:    "AUGUST",
		time.September: "SEPTEMBRIE",
		time.October:   "OCTOMBRIE",
		time.November:  "NOIEMBRIE",
		time.December:  "DECEMBRIE",
	}
	if name, ok := names[month]; ok {
		return name
	}
	return strings.ToUpper(month.String())
}

func sameMonthYear(left, right time.Time) bool {
	return left.Year() == right.Year() && left.Month() == right.Month()
}

func sameDayLocal(left, right time.Time) bool {
	ly, lm, ld := left.Date()
	ry, rm, rd := right.Date()
	return ly == ry && lm == rm && ld == rd
}
