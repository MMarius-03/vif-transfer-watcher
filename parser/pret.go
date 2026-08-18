package parser

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"

	"vif_watcher/model"
)

const priceNumberPattern = `(?:\d+(?:\.\d{3})*(?:,\d+)?|\d+(?:,\d+)?)`

var (
	priceDataStoculuiRe = regexp.MustCompile(`(?i)Data\s+stocului\s*:\s*(\d{2}/\d{2}/\d{4})`)
	priceArticleRe      = regexp.MustCompile(`(?i)\bArticol\s*:\s*(\d{5,})\b`)
	priceLineRe         = regexp.MustCompile(`(?:^|\s)(?:(\d{5,})\s+.+?\s+)?(16\d{6})\s+(D\d{2})\s+(` + priceNumberPattern + `)\s+Kg\s+(` + priceNumberPattern + `)\s+(?:RON|LEI)/Kg\b`)
	priceNumberRe       = regexp.MustCompile(priceNumberPattern)
	vitaDateRangeRe     = regexp.MustCompile(`(?i)Data\s+de\s+introd(?:\s*\[1\])?\s*:\s*(\d{2}/\d{2}/\d{4})(?:\s*->\s*(\d{2}/\d{2}/\d{4}))?`)
	vitaPriceLineRe     = regexp.MustCompile(`(?i)\b(\d{6}|16\d{6})\s+(` + priceNumberPattern + `)\s+(?:RON|LEI)\s*/\s*Kg\s+(\d{2}/\d{2}/\d{4})\b`)
	vitaKgMarkerRe      = regexp.MustCompile(`(?i)\b(?:RON|LEI)\s*/\s*Kg\b`)
)

func ParsePricePDF(path string) (model.PriceReport, error) {
	text, err := ExtractText(path)
	if err != nil {
		return model.PriceReport{}, err
	}

	upper := strings.ToUpper(text)
	if strings.Contains(upper, "VITA3") || strings.Contains(upper, "PRET CARCASA VITA3") {
		return ParseVITA3PriceText(path, text)
	}

	positionedReport, positionedRows, positionedErr := parsePricePositionedPDF(path, text)
	if positionedErr == nil {
		if err := finalizePriceReport(&positionedReport, positionedRows); err == nil {
			return positionedReport, nil
		} else {
			positionedErr = err
		}
	}

	textReport, _, textErr := ParsePriceText(path, text)
	if textErr == nil {
		return textReport, nil
	}
	return model.PriceReport{}, fmt.Errorf("positioned parser: %v; text parser: %v", positionedErr, textErr)
}

func ParsePriceText(path, text string) (model.PriceReport, int, error) {
	lines := splitCleanLines(text)
	report := model.PriceReport{
		SourcePath:   path,
		SourcePaths:  []string{path},
		Format:       "STVACTAA",
		DataStocului: findPriceStockDate(lines),
		Articol:      findPriceArticle(lines),
		DeclaredRows: findEditedRows(lines),
	}

	textLines, articleFromLines, err := parsePriceLinesFromTextLines(path, lines)
	if err != nil {
		return model.PriceReport{}, 0, err
	}
	if report.Articol == "" {
		report.Articol = articleFromLines
	}
	report.Lines = textLines
	extractedRows := len(report.Lines)
	if err := finalizePriceReport(&report, extractedRows); err != nil {
		return model.PriceReport{}, extractedRows, err
	}
	return report, extractedRows, nil
}

func parsePricePositionedPDF(path, text string) (report model.PriceReport, extractedRows int, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			report = model.PriceReport{}
			extractedRows = 0
			err = fmt.Errorf("biblioteca PDF a esuat la citirea pozitiilor: %v", recovered)
		}
	}()

	file, reader, err := pdf.Open(path)
	if err != nil {
		return model.PriceReport{}, 0, err
	}
	defer file.Close()

	lines := splitCleanLines(text)
	report = model.PriceReport{
		SourcePath:   path,
		SourcePaths:  []string{path},
		Format:       "STVACTAA",
		DataStocului: findPriceStockDate(lines),
		Articol:      findPriceArticle(lines),
		DeclaredRows: findEditedRows(lines),
	}
	for pageIndex := 1; pageIndex <= reader.NumPage(); pageIndex++ {
		page := reader.Page(pageIndex)
		if page.V.IsNull() {
			continue
		}
		pageText := page.Content().Text
		pageMetaLines := positionedPlainLines(pageText)
		if report.DataStocului == "" {
			report.DataStocului = findPriceStockDate(pageMetaLines)
		}
		if report.Articol == "" {
			report.Articol = findPriceArticle(pageMetaLines)
		}
		if report.DeclaredRows == 0 {
			report.DeclaredRows = findEditedRows(pageMetaLines)
		}
		pageLines, pageErr := parsePricePositionedPage(pageText)
		textLines, _, textErr := parsePriceLinesFromTextLines(path, pageMetaLines)
		if pageErr != nil {
			if len(textLines) == 0 {
				return model.PriceReport{}, 0, fmt.Errorf("%s pagina %d: %w", filepath.Base(path), pageIndex, pageErr)
			}
			pageLines = nil
		}
		if textErr != nil {
			if len(pageLines) == 0 {
				return model.PriceReport{}, 0, fmt.Errorf("%s pagina %d: %w", filepath.Base(path), pageIndex, textErr)
			}
		} else {
			pageLines = appendMissingPriceLines(pageLines, textLines)
		}
		report.Lines = append(report.Lines, pageLines...)
	}
	extractedRows = len(report.Lines)
	if extractedRows == 0 {
		return model.PriceReport{}, 0, fmt.Errorf("%s: no positioned price lines found", filepath.Base(path))
	}
	return report, extractedRows, nil
}

func parsePricePositionedPage(texts []pdf.Text) ([]model.PriceLine, error) {
	anchors := positionedPriceLotAnchors(texts)
	if len(anchors) == 0 {
		return nil, nil
	}

	lines := make([]model.PriceLine, 0, len(anchors))
	for index, anchor := range anchors {
		upper := anchor.y + 7
		if index > 0 {
			upper = (anchors[index-1].y + anchor.y) / 2
		}
		lower := anchor.y - 7
		if index+1 < len(anchors) {
			lower = (anchor.y + anchors[index+1].y) / 2
		}

		lot := positionedCellText(texts, 285, 370, lower, upper)
		dep := positionedCellText(texts, 365, 415, lower, upper)
		kgText := positionedCellText(texts, 415, 505, lower, upper)
		costText := positionedCellText(texts, 505, 575, lower, upper)
		if !isLot(lot) {
			return nil, fmt.Errorf("LOT invalid in raport pret: %q", lot)
		}
		kg, err := parseFirstPriceNumber(kgText)
		if err != nil {
			return nil, fmt.Errorf("LOT %s: cantitate stoc invalida %q: %w", lot, kgText, err)
		}
		cost, err := parseFirstPriceNumber(costText)
		if err != nil {
			return nil, fmt.Errorf("LOT %s: cost invalid %q: %w", lot, costText, err)
		}
		lines = append(lines, model.PriceLine{
			Lot:     lot,
			Dep:     dep,
			KgStoc:  kg,
			CostRaw: cost,
		})
	}
	return lines, nil
}

func parsePriceLinesFromTextLines(path string, lines []string) ([]model.PriceLine, string, error) {
	var parsed []model.PriceLine
	currentArticle := ""
	for _, line := range lines {
		if match := priceLineRe.FindStringSubmatch(line); match != nil {
			if match[1] != "" {
				currentArticle = match[1]
			}
			kg, err := parseDecimal(match[4])
			if err != nil {
				return nil, "", fmt.Errorf("%s: cantitate pret invalida pentru LOT %s: %w", filepath.Base(path), match[2], err)
			}
			cost, err := parseDecimal(match[5])
			if err != nil {
				return nil, "", fmt.Errorf("%s: cost invalid pentru LOT %s: %w", filepath.Base(path), match[2], err)
			}
			parsed = append(parsed, model.PriceLine{
				Lot:     match[2],
				Dep:     match[3],
				KgStoc:  kg,
				CostRaw: cost,
			})
		}
	}
	return parsed, currentArticle, nil
}

func appendMissingPriceLines(lines, candidates []model.PriceLine) []model.PriceLine {
	seen := make(map[string]model.PriceLine, len(lines))
	for _, line := range lines {
		seen[line.Lot] = line
	}
	for _, candidate := range candidates {
		if _, ok := seen[candidate.Lot]; ok {
			continue
		}
		lines = append(lines, candidate)
		seen[candidate.Lot] = candidate
	}
	return lines
}

func positionedPriceLotAnchors(texts []pdf.Text) []positionedTextLine {
	var bands []positionedTextLine
	for _, item := range texts {
		if item.X < 285 || item.X >= 370 || strings.TrimSpace(item.S) == "" {
			continue
		}
		found := -1
		for index := range bands {
			if math.Abs(bands[index].y-item.Y) <= 1.5 {
				found = index
				break
			}
		}
		if found < 0 {
			bands = append(bands, positionedTextLine{y: item.Y, items: []pdf.Text{item}})
		} else {
			bands[found].items = append(bands[found].items, item)
		}
	}

	anchors := bands[:0]
	for _, band := range bands {
		value := positionedLineValue(band.items)
		if isLot(value) {
			anchors = append(anchors, band)
		}
	}
	sortPositionedLinesTopDown(anchors)
	return anchors
}

func positionedLineValue(items []pdf.Text) string {
	sortTextByX(items)
	var value strings.Builder
	for _, item := range items {
		value.WriteString(item.S)
	}
	return strings.TrimSpace(value.String())
}

func positionedPlainLines(texts []pdf.Text) []string {
	var bands []positionedTextLine
	for _, item := range texts {
		if strings.TrimSpace(item.S) == "" && item.S != " " {
			continue
		}
		found := -1
		for index := range bands {
			if math.Abs(bands[index].y-item.Y) <= 1.5 {
				found = index
				break
			}
		}
		if found < 0 {
			bands = append(bands, positionedTextLine{y: item.Y, items: []pdf.Text{item}})
		} else {
			bands[found].items = append(bands[found].items, item)
		}
	}
	sortPositionedLinesTopDown(bands)
	lines := make([]string, 0, len(bands))
	for _, band := range bands {
		sortTextByX(band.items)
		var value strings.Builder
		lastX := math.Inf(-1)
		for _, item := range band.items {
			if !math.IsInf(lastX, -1) && item.X-lastX > 10 && !strings.HasSuffix(value.String(), " ") {
				value.WriteByte(' ')
			}
			value.WriteString(item.S)
			lastX = item.X
		}
		if clean := strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(value.String(), " ")); clean != "" {
			lines = append(lines, clean)
		}
	}
	return lines
}

func parseFirstPriceNumber(text string) (float64, error) {
	value := priceNumberRe.FindString(text)
	if value == "" {
		return 0, fmt.Errorf("valoare lipsa")
	}
	return parseDecimal(value)
}

func findPriceStockDate(lines []string) string {
	for _, line := range lines {
		if match := priceDataStoculuiRe.FindStringSubmatch(line); match != nil {
			return match[1]
		}
	}
	return ""
}

func findPriceArticle(lines []string) string {
	for _, line := range lines {
		if match := priceArticleRe.FindStringSubmatch(line); match != nil {
			return match[1]
		}
	}
	return ""
}

func finalizePriceReport(report *model.PriceReport, extractedRows int) error {
	if report.DataStocului == "" {
		return fmt.Errorf("raport pret fara Data stocului")
	}
	if report.Articol != "101136" {
		return fmt.Errorf("raport pret pentru articol invalid %q, astept 101136", report.Articol)
	}
	report.DataInceput = report.DataStocului
	report.DataSfarsit = report.DataStocului
	if report.DeclaredRows > 0 && report.DeclaredRows != extractedRows {
		return fmt.Errorf("raport pret incomplet: PDF-ul declara %d linii, dar au fost extrase %d", report.DeclaredRows, extractedRows)
	}
	if len(report.Lines) == 0 {
		return fmt.Errorf("raport pret fara linii")
	}

	seen := make(map[string]model.PriceLine, len(report.Lines))
	deduped := make([]model.PriceLine, 0, len(report.Lines))
	for index, line := range report.Lines {
		prefix := fmt.Sprintf("raport pret linia %d", index+1)
		if !isLot(line.Lot) {
			return fmt.Errorf("%s: LOT invalid %q", prefix, line.Lot)
		}
		if line.Dep != "D04" {
			return fmt.Errorf("%s: depozit invalid %q, astept D04", prefix, line.Dep)
		}
		if !finiteNonNegative(line.KgStoc) || !finiteNonNegative(line.CostRaw) {
			return fmt.Errorf("%s: cantitate sau cost invalid", prefix)
		}
		line.CostNormalized = normalizePriceCost(line.CostRaw)
		line.DataPret = report.DataStocului
		if !finiteNonNegative(line.CostNormalized) || line.CostNormalized > 500 {
			return fmt.Errorf("%s: cost invalid dupa normalizare pentru LOT %s: %.4f", prefix, line.Lot, line.CostRaw)
		}
		if existing, ok := seen[line.Lot]; ok {
			if !samePriceLine(existing, line) {
				return fmt.Errorf("LOT pret ambiguu %s: costuri diferite %.4f si %.4f", line.Lot, existing.CostNormalized, line.CostNormalized)
			}
			continue
		}
		seen[line.Lot] = line
		deduped = append(deduped, line)
	}
	report.Lines = deduped
	return nil
}

func ParseVITA3PriceText(path, text string) (model.PriceReport, error) {
	lines := splitCleanLines(text)
	report := model.PriceReport{
		SourcePath:  path,
		SourcePaths: []string{path},
		Format:      "VITA3",
		Articol:     findPriceArticle(lines),
	}
	if match := vitaDateRangeRe.FindStringSubmatch(text); match != nil {
		report.DataInceput = match[1]
		report.DataSfarsit = match[1]
		if match[2] != "" {
			report.DataSfarsit = match[2]
		}
	}
	if report.Articol == "" && strings.Contains(text, "101136") {
		report.Articol = "101136"
	}

	matches := vitaPriceLineRe.FindAllStringSubmatch(text, -1)
	markers := vitaKgMarkerRe.FindAllStringIndex(text, -1)
	if len(matches) != len(markers) {
		return model.PriceReport{}, fmt.Errorf("raport VITA3 incomplet: %d linii RON/Kg, dar au fost extrase %d", len(markers), len(matches))
	}
	for index, match := range matches {
		// VITA3 also contains legacy six-digit LOTs. Transfer and RAPTRAS2
		// identify carcasses by the eight-digit VIF LOT, so legacy rows are
		// validated by the extraction count but are not eligible for matching.
		if !isLot(match[1]) {
			continue
		}
		cost, err := parseDecimal(match[2])
		if err != nil {
			return model.PriceReport{}, fmt.Errorf("raport VITA3 linia %d LOT %s: cost invalid: %w", index+1, match[1], err)
		}
		report.Lines = append(report.Lines, model.PriceLine{
			Lot: match[1], CostRaw: cost, CostNormalized: normalizePriceCost(cost), DataPret: match[3],
		})
	}
	if err := finalizeVITA3PriceReport(&report); err != nil {
		return model.PriceReport{}, err
	}
	return report, nil
}

func finalizeVITA3PriceReport(report *model.PriceReport) error {
	if report.DataInceput == "" || report.DataSfarsit == "" {
		return fmt.Errorf("raport VITA3 fara intervalul Data de introd")
	}
	start, err := parseFullDate(report.DataInceput)
	if err != nil {
		return fmt.Errorf("raport VITA3 data de inceput invalida %q", report.DataInceput)
	}
	end, err := parseFullDate(report.DataSfarsit)
	if err != nil || end.Before(start) {
		return fmt.Errorf("raport VITA3 data de sfarsit invalida %q", report.DataSfarsit)
	}
	if report.Articol != "101136" {
		return fmt.Errorf("raport VITA3 pentru articol invalid %q, astept 101136", report.Articol)
	}
	if len(report.Lines) == 0 {
		return fmt.Errorf("raport VITA3 fara linii RON/Kg")
	}

	seen := make(map[string]model.PriceLine, len(report.Lines))
	deduped := make([]model.PriceLine, 0, len(report.Lines))
	var latestPriceDay time.Time
	for index, line := range report.Lines {
		prefix := fmt.Sprintf("raport VITA3 linia %d", index+1)
		if !isLot(line.Lot) {
			return fmt.Errorf("%s: LOT invalid %q", prefix, line.Lot)
		}
		day, err := parseFullDate(line.DataPret)
		if err != nil || day.Before(start) || day.After(end) {
			return fmt.Errorf("%s LOT %s: Data de introd %q este in afara intervalului %s -> %s", prefix, line.Lot, line.DataPret, report.DataInceput, report.DataSfarsit)
		}
		if !finiteNonNegative(line.CostNormalized) || line.CostNormalized > 500 {
			return fmt.Errorf("%s LOT %s: cost invalid %.4f", prefix, line.Lot, line.CostRaw)
		}
		if existing, ok := seen[line.Lot]; ok {
			if math.Abs(existing.CostNormalized-line.CostNormalized) > 0.0005 || existing.DataPret != line.DataPret {
				return fmt.Errorf("LOT pret ambiguu %s in VITA3: %.4f/%s si %.4f/%s", line.Lot, existing.CostNormalized, existing.DataPret, line.CostNormalized, line.DataPret)
			}
			continue
		}
		seen[line.Lot] = line
		deduped = append(deduped, line)
		if latestPriceDay.IsZero() || day.After(latestPriceDay) {
			latestPriceDay = day
		}
	}
	report.Lines = deduped
	if latestPriceDay.IsZero() {
		return fmt.Errorf("raport VITA3 fara LOT-uri VIF de 8 cifre")
	}
	report.DataStocului = latestPriceDay.Format("02/01/2006")
	return nil
}

func parseFullDate(raw string) (time.Time, error) {
	return time.Parse("02/01/2006", strings.TrimSpace(raw))
}

func normalizePriceCost(raw float64) float64 {
	// VITA3 poate deplasa separatorul zecimal la export: 32,50 apare ca
	// 325,0000, iar 27,98 ca 2.798,0000. Articolul este exprimat in RON/Kg,
	// deci readucem succesiv valorile supraunitare in intervalul valid.
	for raw > 100 {
		raw /= 10
	}
	return raw
}

func samePriceLine(left, right model.PriceLine) bool {
	return math.Abs(left.CostNormalized-right.CostNormalized) <= 0.0005 &&
		math.Abs(left.KgStoc-right.KgStoc) <= 0.0005 &&
		left.Dep == right.Dep
}

func sortTextByX(items []pdf.Text) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].X < items[j].X
	})
}

func sortPositionedLinesTopDown(lines []positionedTextLine) {
	sort.Slice(lines, func(i, j int) bool {
		return lines[i].y > lines[j].y
	})
}
