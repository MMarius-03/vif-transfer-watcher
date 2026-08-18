package reporter

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"

	"vif_watcher/model"
	"vif_watcher/parser"
)

type transferPriceSummary struct {
	Date         string
	Lines        int
	TraceOK      int
	TraceMissing int
	PriceOK      int
	PriceMissing int
	TotalKg      float64
	TotalBuc     float64
	PricedKg     float64
	TotalValue   float64
}

func (g *Generator) GenerateTransferPrice(report model.ResultReport, outputDir string) (string, error) {
	return g.GenerateTransferPriceTo(report, NextTransferPriceOutputPath(report.Transfer, outputDir))
}

func (g *Generator) GenerateTransferPriceTo(report model.ResultReport, outPath string) (string, error) {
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
	pdf.SetMargins(6, 7, 6)
	pdf.SetAutoPageBreak(false, 8)
	pdf.AliasNbPages("{nb}")
	font := "Arial"
	if g.fontRegular != "" {
		font = "ReportFont"
		pdf.AddUTF8Font(font, "", g.fontRegular)
		if g.fontBold != "" {
			pdf.AddUTF8Font(font, "B", g.fontBold)
		}
	}

	editTime := time.Now()
	pdf.SetFooterFunc(func() {
		pdf.SetY(-7)
		pdf.SetFont(font, "", 6.2)
		pdf.CellFormat(0, 4, fmt.Sprintf("Raport transfer + trasabilitate + preturi - generat la %s", editTime.Format("02/01/2006 15:04")), "", 0, "L", false, 0, "")
	})

	days, total := summarizeTransferPrices(report)
	drawTransferPriceSummary(pdf, font, report, days, total)
	drawTransferPriceDetails(pdf, font, report, days)
	drawTransferPriceFinal(pdf, font, report, days, total)

	tmp, err := os.CreateTemp(outputDir, ".vif-transfer-price-*.pdf.tmp")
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
	if err := ValidateTransferPricePDF(tmpPath, report); err != nil {
		return "", fmt.Errorf("PDF transfer cu pret generat invalid: %w", err)
	}
	if err := renameWithRetry(tmpPath, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

func summarizeTransferPrices(report model.ResultReport) ([]transferPriceSummary, transferPriceSummary) {
	byDate := map[string]*transferPriceSummary{}
	var dates []string
	var total transferPriceSummary
	for _, block := range report.Blocks {
		date := normalizeSummaryDate(block.DataTransfer)
		if _, ok := byDate[date]; !ok {
			byDate[date] = &transferPriceSummary{Date: date}
			dates = append(dates, date)
		}
		for _, line := range block.Lines {
			addTransferPriceSummary(byDate[date], line)
			addTransferPriceSummary(&total, line)
		}
	}
	sort.SliceStable(dates, func(i, j int) bool {
		left, leftErr := time.Parse("02/01/2006", dates[i])
		right, rightErr := time.Parse("02/01/2006", dates[j])
		if leftErr != nil || rightErr != nil {
			return dates[i] < dates[j]
		}
		return left.Before(right)
	})
	days := make([]transferPriceSummary, 0, len(dates))
	for _, date := range dates {
		days = append(days, *byDate[date])
	}
	return days, total
}

func addTransferPriceSummary(summary *transferPriceSummary, line model.ResultLine) {
	summary.Lines++
	summary.TotalKg += line.KgTransfer
	summary.TotalBuc += line.BucTransfer
	if line.Status == "OK" {
		summary.TraceOK++
	} else {
		summary.TraceMissing++
	}
	if line.PretLeiKg != nil && line.Valoare != nil {
		summary.PriceOK++
		summary.PricedKg += line.KgTransfer
		summary.TotalValue += *line.Valoare
	} else {
		summary.PriceMissing++
	}
}

func drawTransferPriceSummary(pdf *gofpdf.Fpdf, font string, report model.ResultReport, days []transferPriceSummary, total transferPriceSummary) {
	pdf.AddPage()
	pdf.SetXY(6, 7)
	pdf.SetFont(font, "B", 11)
	pdf.CellFormat(230, 5, "RAPORT TRANSFER - TRASABILITATE + PRETURI", "", 0, "L", false, 0, "")
	pdf.SetFont(font, "B", 8)
	pdf.CellFormat(50, 5, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")

	rangeText := report.Transfer.DataInceput
	if report.Transfer.DataSfarsit != "" && report.Transfer.DataSfarsit != report.Transfer.DataInceput {
		rangeText += " -> " + report.Transfer.DataSfarsit
	}
	pdf.SetFont(font, "", 7)
	pdf.CellFormat(0, 4, "Transfer: "+filepath.Base(report.Transfer.SourcePath), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 4, "Perioada transfer: "+rangeText+" | Tip: "+report.Transfer.TipCod+" | Perioada preturi: "+priceRangeLabel(report.Price), "", 1, "L", false, 0, "")
	pdf.Ln(2)

	drawTransferMetric(pdf, font, "Linii transfer", fmt.Sprintf("%d", total.Lines), 6, 30, 38)
	drawTransferMetric(pdf, font, "Kg transfer", parser.FormatDecimal(total.TotalKg), 46, 30, 43)
	drawTransferMetric(pdf, font, "Vaci / 4", parser.FormatDecimal(transferQuantity(total)), 91, 30, 40)
	drawTransferMetric(pdf, font, "Greutate medie", parser.FormatDecimal(transferAverageWeight(total)), 133, 30, 43)
	drawTransferMetric(pdf, font, "Valoare", parser.FormatDecimal2(total.TotalValue), 178, 30, 50)
	drawTransferMetric(pdf, font, "Pret mediu", parser.FormatDecimal2(transferAveragePrice(total)), 230, 30, 35)
	drawTransferMetric(pdf, font, "Fara pret", fmt.Sprintf("%d", total.PriceMissing), 267, 30, 24)

	pdf.SetY(48)
	headers := []string{"Data transfer", "Linii", "Trasa OK", "Lipsa trasa", "Pret OK", "Fara pret", "Kg", "Greut. medie", "Vaci / 4", "Valoare", "Pret mediu"}
	widths := []float64{26, 16, 20, 22, 18, 20, 31, 28, 24, 34, 25}
	drawTransferTableHeader(pdf, font, headers, widths, 7)
	for _, day := range days {
		values := []string{
			day.Date, fmt.Sprintf("%d", day.Lines), fmt.Sprintf("%d", day.TraceOK), fmt.Sprintf("%d", day.TraceMissing),
			fmt.Sprintf("%d", day.PriceOK), fmt.Sprintf("%d", day.PriceMissing), parser.FormatDecimal(day.TotalKg),
			parser.FormatDecimal(transferAverageWeight(day)), parser.FormatDecimal(transferQuantity(day)),
			parser.FormatDecimal2(day.TotalValue), parser.FormatDecimal2(transferAveragePrice(day)),
		}
		drawTransferCells(pdf, font, values, widths, 5, []string{"L", "R", "R", "R", "R", "R", "R", "R", "R", "R", "R"}, false, false)
	}
	pdf.Ln(4)
	pdf.SetFont(font, "B", 8)
	pdf.CellFormat(0, 5, "Regula pret: rapoartele de pret completeaza LOT-urile prin match exact LOT.", "", 1, "L", false, 0, "")
	pdf.SetFont(font, "", 7)
	pdf.MultiCell(0, 4, "Randurile fara pret sunt pastrate si marcate FARA PRET. Valoarea se calculeaza Kg transfer x Pret lei/Kg.", "", "L", false)
}

func drawTransferPriceDetails(pdf *gofpdf.Fpdf, font string, report model.ResultReport, days []transferPriceSummary) {
	linesByDate := map[string][]model.ResultLine{}
	for _, block := range report.Blocks {
		date := normalizeSummaryDate(block.DataTransfer)
		linesByDate[date] = append(linesByDate[date], block.Lines...)
	}
	summaryByDate := map[string]transferPriceSummary{}
	for _, day := range days {
		summaryByDate[day.Date] = day
	}
	headers := []string{"LOT", "SAMCOM", "Nr Abat", "Data Abat", "Varsta", "Rasa", "Nr Matricol", "Clasif", "Sex", "Kg", "Buc", "Pret", "Valoare", "Status"}
	widths := []float64{19, 14, 12, 16, 11, 16, 40, 15, 8, 18, 13, 17, 22, 33}
	align := []string{"C", "C", "R", "C", "C", "C", "L", "C", "C", "R", "R", "R", "R", "L"}
	bottom := 199.0

	addPage := func(date, label string) {
		pdf.AddPage()
		pdf.SetXY(6, 7)
		pdf.SetFont(font, "B", 9)
		pdf.CellFormat(220, 4.5, "RAPORT TRANSFER - DETALII", "", 0, "L", false, 0, "")
		pdf.CellFormat(60, 4.5, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")
		pdf.SetFont(font, "", 6.8)
		pdf.CellFormat(0, 4, "Tip: "+report.Transfer.TipCod+" | Data transfer: "+date+" | Perioada preturi: "+priceRangeLabel(report.Price), "", 1, "L", false, 0, "")
		drawTransferDayBand(pdf, font, label, date, sum(widths))
		drawTransferTableHeader(pdf, font, headers, widths, 7)
	}

	for _, day := range days {
		lines := linesByDate[day.Date]
		addPage(day.Date, "INCEPUT ZI")
		for index, line := range lines {
			if pdf.GetY()+4.1 > bottom {
				addPage(day.Date, "CONTINUARE ZI")
			}
			pret, valoare := "-", "-"
			if line.PretLeiKg != nil {
				pret = parser.FormatDecimal2(*line.PretLeiKg)
			}
			if line.Valoare != nil {
				valoare = parser.FormatDecimal2(*line.Valoare)
			}
			nrAbat, dataAbat, varsta, rasa, nrMatricol, clasif, sex := "-", "-", "-", "-", "-", "-", "-"
			if line.Status == "OK" {
				nrAbat, dataAbat = fmt.Sprintf("%d", line.NrAbator), line.DataAbat
				varsta, rasa, nrMatricol, clasif, sex = line.Varsta, line.Rasa, line.NrMatricol, line.Clasificare, line.Sex
			}
			status := transferLineStatus(line)
			values := []string{line.Lot, line.LotSamcom, nrAbat, dataAbat, varsta, rasa, nrMatricol, clasif, sex,
				parser.FormatDecimal(line.KgTransfer), parser.FormatDecimal(line.BucTransfer), pret, valoare, status}
			drawTransferCells(pdf, font, values, widths, 4.1, align, status != "OK", index%2 == 1)
		}
		if pdf.GetY()+21 > bottom {
			addPage(day.Date, "FINAL ZI")
		}
		drawTransferDayTotal(pdf, font, summaryByDate[day.Date], sum(widths))
	}
}

func drawTransferPriceFinal(pdf *gofpdf.Fpdf, font string, report model.ResultReport, days []transferPriceSummary, total transferPriceSummary) {
	pdf.AddPage()
	pdf.SetXY(6, 7)
	pdf.SetFont(font, "B", 11)
	pdf.CellFormat(220, 5, "REZUMAT FINAL - MEDII SI TOTALURI", "", 0, "L", false, 0, "")
	pdf.SetFont(font, "B", 8)
	pdf.CellFormat(60, 5, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")
	pdf.SetFont(font, "", 7)
	pdf.CellFormat(0, 4, "Tip transfer: "+report.Transfer.TipCod+" | Perioada preturi: "+priceRangeLabel(report.Price), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 4, "Vaci / 4 = numar total de linii / 4. Greutate medie = Kg total / (Buc total / 4). Pret mediu = Valoare / Kg cu pret.", "", 1, "L", false, 0, "")
	pdf.Ln(4)
	headers := []string{"Data transfer", "Linii", "Vaci / 4", "Kg total", "Greutate medie", "Kg cu pret", "Pret mediu", "Valoare"}
	widths := []float64{34, 20, 32, 34, 36, 32, 30, 40}
	align := []string{"L", "R", "R", "R", "R", "R", "R", "R"}
	drawTransferTableHeader(pdf, font, headers, widths, 7)
	for _, day := range days {
		drawTransferFinalRow(pdf, font, widths, align, day, false)
	}
	pdf.Ln(2)
	drawTransferFinalRow(pdf, font, widths, align, total, true)
}

func drawTransferMetric(pdf *gofpdf.Fpdf, font, label, value string, x, y, width float64) {
	pdf.SetFillColor(242, 242, 242)
	pdf.SetDrawColor(100, 100, 100)
	pdf.Rect(x, y, width, 14, "DF")
	pdf.SetXY(x+2, y+2)
	pdf.SetFont(font, "", 6.5)
	pdf.CellFormat(width-4, 3.5, label, "", 1, "L", false, 0, "")
	pdf.SetX(x + 2)
	pdf.SetFont(font, "B", 9)
	pdf.CellFormat(width-4, 6, value, "", 0, "L", false, 0, "")
}

func drawTransferDayBand(pdf *gofpdf.Fpdf, font, label, date string, width float64) {
	pdf.SetFillColor(218, 230, 244)
	pdf.SetDrawColor(90, 120, 160)
	pdf.SetFont(font, "B", 7.4)
	pdf.CellFormat(width, 5.4, fmt.Sprintf("%s: %s", label, date), "1", 1, "L", true, 0, "")
}

func drawTransferDayTotal(pdf *gofpdf.Fpdf, font string, summary transferPriceSummary, width float64) {
	pdf.Ln(1)
	pdf.SetFillColor(210, 210, 210)
	pdf.SetDrawColor(80, 80, 80)
	pdf.SetFont(font, "B", 7)
	pdf.CellFormat(width, 5, "TOTAL ZI: "+summary.Date, "1", 1, "L", true, 0, "")
	headers := []string{"Linii", "Kg total", "Vaci / 4", "Greutate medie", "Pret mediu", "Valoare", "Fara pret"}
	widths := []float64{22, 38, 38, 38, 34, 46, 28}
	values := []string{fmt.Sprintf("%d", summary.Lines), parser.FormatDecimal(summary.TotalKg), parser.FormatDecimal(transferQuantity(summary)),
		parser.FormatDecimal(transferAverageWeight(summary)), parser.FormatDecimal2(transferAveragePrice(summary)),
		parser.FormatDecimal2(summary.TotalValue), fmt.Sprintf("%d", summary.PriceMissing)}
	drawTransferTableHeader(pdf, font, headers, widths, 6)
	drawTransferCells(pdf, font, values, widths, 5, []string{"R", "R", "R", "R", "R", "R", "R"}, false, false)
}

func drawTransferFinalRow(pdf *gofpdf.Fpdf, font string, widths []float64, align []string, summary transferPriceSummary, total bool) {
	label := summary.Date
	fill := false
	if total {
		label = "TOTAL GENERAL"
		fill = true
		pdf.SetFillColor(230, 230, 230)
		pdf.SetFont(font, "B", 6.5)
	} else {
		pdf.SetFillColor(255, 255, 255)
		pdf.SetFont(font, "", 6.3)
	}
	values := []string{label, fmt.Sprintf("%d", summary.Lines), parser.FormatDecimal(transferQuantity(summary)),
		parser.FormatDecimal(summary.TotalKg), parser.FormatDecimal(transferAverageWeight(summary)), parser.FormatDecimal(summary.PricedKg),
		parser.FormatDecimal2(transferAveragePrice(summary)), parser.FormatDecimal2(summary.TotalValue)}
	pdf.SetDrawColor(180, 180, 180)
	for index, value := range values {
		pdf.CellFormat(widths[index], 5, value, "1", 0, align[index], fill, 0, "")
	}
	pdf.Ln(-1)
}

func drawTransferTableHeader(pdf *gofpdf.Fpdf, font string, headers []string, widths []float64, height float64) {
	pdf.SetFillColor(225, 225, 225)
	pdf.SetDrawColor(80, 80, 80)
	pdf.SetFont(font, "B", 6.1)
	x, y := pdf.GetX(), pdf.GetY()
	for index, header := range headers {
		pdf.Rect(x, y, widths[index], height, "DF")
		pdf.SetXY(x, y+1.1)
		pdf.MultiCell(widths[index], 2.6, header, "", "C", false)
		x += widths[index]
	}
	pdf.SetXY(6, y+height)
}

func drawTransferCells(pdf *gofpdf.Fpdf, font string, values []string, widths []float64, height float64, align []string, warning, zebra bool) {
	if warning {
		pdf.SetFillColor(255, 243, 205)
	} else if zebra {
		pdf.SetFillColor(248, 248, 248)
	} else {
		pdf.SetFillColor(255, 255, 255)
	}
	pdf.SetDrawColor(205, 205, 205)
	pdf.SetFont(font, "", 5.9)
	for index, value := range values {
		value = fitCellText(pdf, value, widths[index]-1)
		pdf.CellFormat(widths[index], height, value, "1", 0, align[index], warning || zebra, 0, "")
	}
	pdf.Ln(-1)
}

func transferLineStatus(line model.ResultLine) string {
	var values []string
	if line.Status != "OK" {
		values = append(values, "LIPSA TRASA")
	}
	if line.PriceStatus != "OK" {
		values = append(values, "FARA PRET")
	}
	if len(values) == 0 {
		return "OK"
	}
	return strings.Join(values, " + ")
}

func transferQuantity(summary transferPriceSummary) float64 {
	return float64(summary.Lines) / 4
}

func transferAverageWeight(summary transferPriceSummary) float64 {
	carcase := summary.TotalBuc / 4
	if carcase <= 0 {
		return 0
	}
	return summary.TotalKg / carcase
}

func transferAveragePrice(summary transferPriceSummary) float64 {
	if summary.PricedKg <= 0 {
		return 0
	}
	return summary.TotalValue / summary.PricedKg
}

func priceRangeLabel(report model.PriceReport) string {
	end := report.DataSfarsit
	if end == "" {
		end = report.DataStocului
	}
	if report.DataInceput != "" && report.DataInceput != end {
		return report.DataInceput + " -> " + end
	}
	return end
}

func normalizeSummaryDate(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"02/01/2006", "02/01/06"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			if parsed.Year() < 100 {
				parsed = parsed.AddDate(2000, 0, 0)
			}
			return parsed.Format("02/01/2006")
		}
	}
	return raw
}

func ValidateTransferPricePDF(path string, report model.ResultReport) error {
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
	checks := []string{"RAPORT TRANSFER - TRASABILITATE + PRETURI", "Nr Abat", "Data Abat", "Pret", "Valoare",
		"Vaci / 4", "Greutate medie", "Pret mediu", "TOTAL GENERAL", priceRangeLabel(report.Price),
		parser.FormatDecimal(report.TotalKg), parser.FormatDecimal2(report.TotalValue)}
	for _, block := range report.Blocks {
		for _, line := range block.Lines {
			checks = append(checks, line.Lot)
		}
	}
	if strings.Contains(text, "Subtotal") {
		return fmt.Errorf("raportul contine subtotal LOT SAMCOM")
	}
	for _, expected := range checks {
		if expected != "" && !strings.Contains(text, expected) {
			return fmt.Errorf("continut obligatoriu lipsa: %q", expected)
		}
	}
	return nil
}

func transferPriceOutputFilename(report model.TransferReport) string {
	code := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(report.TipCod)), "TR")
	if code == "" {
		code = "necunoscut"
	}
	dateLabel := transferFilenameDate(report.DataInceput, report.DataSfarsit)
	if dateLabel == "" {
		dateLabel = time.Now().Format("02.01.2006 15.04.05")
	}
	return sanitizeReadableFilename(fmt.Sprintf("Transfer %s detaliat %s.pdf", code, dateLabel))
}

func transferFilenameDate(start, end string) string {
	format := func(raw string) string {
		raw = strings.TrimSpace(raw)
		for _, layout := range []string{"02/01/2006", "02/01/06", "20060102"} {
			if value, err := time.Parse(layout, raw); err == nil {
				if value.Year() < 100 {
					value = value.AddDate(2000, 0, 0)
				}
				return value.Format("02.01.2006")
			}
		}
		return strings.ReplaceAll(raw, "/", ".")
	}
	startLabel := format(start)
	endLabel := format(end)
	if startLabel == "" {
		return ""
	}
	if endLabel == "" || endLabel == startLabel {
		return startLabel
	}
	return startLabel + "-" + endLabel
}

func NextTransferPriceOutputPath(report model.TransferReport, dir string) string {
	name := transferPriceOutputFilename(report)
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for index := 1; ; index++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s_%02d%s", base, index, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}
