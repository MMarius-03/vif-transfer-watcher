package parser

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ledongthuc/pdf"

	"vif_watcher/model"
)

var (
	dataAbatorizariiRe = regexp.MustCompile(`(?i)Data\s+abatorizarii\s*:\s*(\d{2}/\d{2}/\d{2,4})`)
)

func ParseTrasabilitatePDF(path string) (model.TrasabilitateReport, error) {
	text, err := ExtractText(path)
	if err != nil {
		return model.TrasabilitateReport{}, err
	}

	positionedReport, positionedErr := parseTrasabilitatePositionedPDF(path)
	if positionedErr == nil {
		if validationErr := ValidateTrasabilitate(positionedReport); validationErr == nil {
			positionedErr = nil
		} else {
			positionedErr = validationErr
		}
	}

	textReport, textErr := ParseTrasabilitateText(path, text)
	if positionedErr == nil {
		if textErr == nil && len(positionedReport.Lines) != len(textReport.Lines) {
			return model.TrasabilitateReport{}, fmt.Errorf(
				"extragere trasabilitate inconsistenta: parser pozitional %d linii, parser text %d linii",
				len(positionedReport.Lines), len(textReport.Lines),
			)
		}
		return positionedReport, nil
	}
	if textErr == nil {
		return textReport, nil
	}
	return model.TrasabilitateReport{}, fmt.Errorf("positioned parser: %v; text parser: %v", positionedErr, textErr)
}

func ParseTrasabilitateText(path, text string) (model.TrasabilitateReport, error) {
	report, err := parseTrasabilitateLayoutText(path, text)
	if err == nil {
		if validationErr := ValidateTrasabilitate(report); validationErr == nil {
			return report, nil
		} else {
			err = validationErr
		}
	}
	tokenReport, tokenErr := parseTrasabilitateTokenText(path, text)
	if tokenErr == nil {
		if validationErr := ValidateTrasabilitate(tokenReport); validationErr == nil {
			return tokenReport, nil
		} else {
			tokenErr = validationErr
		}
	}
	return model.TrasabilitateReport{}, fmt.Errorf("%v; token fallback: %v", err, tokenErr)
}

func parseTrasabilitateLayoutText(path, text string) (model.TrasabilitateReport, error) {
	lines := splitCleanLines(text)
	report := model.TrasabilitateReport{SourcePaths: []string{path}}
	currentDate := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := dataAbatorizariiRe.FindStringSubmatch(line); m != nil {
			currentDate = m[1]
			continue
		} else if strings.Contains(strings.ToLower(line), "data abatorizarii") && i+1 < len(lines) && isTrasaDate(lines[i+1]) {
			currentDate = lines[i+1]
			continue
		}
		if parsed, ok, err := parseTrasabilitateLine(line, currentDate); err != nil {
			return model.TrasabilitateReport{}, fmt.Errorf("%s: parse trasabilitate line %q: %w", filepath.Base(path), line, err)
		} else if ok {
			report.Lines = append(report.Lines, parsed)
			continue
		}
		if i+1 < len(lines) {
			joined := line + " " + lines[i+1]
			if parsed, ok, err := parseTrasabilitateLine(joined, currentDate); err != nil {
				return model.TrasabilitateReport{}, fmt.Errorf("%s: parse trasabilitate joined line %q: %w", filepath.Base(path), joined, err)
			} else if ok {
				report.Lines = append(report.Lines, parsed)
				i++
			}
		}
	}
	if len(report.Lines) == 0 {
		return model.TrasabilitateReport{}, fmt.Errorf("%s: no trasabilitate lines found", filepath.Base(path))
	}
	return report, nil
}

func parseTrasabilitateTokenText(path, text string) (model.TrasabilitateReport, error) {
	tokens := splitCleanLines(text)
	report := model.TrasabilitateReport{SourcePaths: []string{path}}
	currentDate := ""

	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if m := dataAbatorizariiRe.FindStringSubmatch(token); m != nil {
			currentDate = m[1]
			continue
		}
		if strings.Contains(strings.ToLower(token), "data abatorizarii") && i+1 < len(tokens) && isTrasaDate(tokens[i+1]) {
			currentDate = tokens[i+1]
			i++
			continue
		}

		if !isPlainInt(token) || i+3 >= len(tokens) || !isLot(tokens[i+1]) || !isSamcom(tokens[i+2]) || !isPlainInt(tokens[i+3]) {
			continue
		}
		sexIdx := -1
		limit := i + 18
		if limit > len(tokens)-3 {
			limit = len(tokens) - 3
		}
		for j := i + 4; j <= limit; j++ {
			if (tokens[j] == "M" || tokens[j] == "F") && isNumberToken(tokens[j+1]) && strings.EqualFold(tokens[j+2], "Kg") {
				sexIdx = j
				break
			}
		}
		if sexIdx < 0 {
			continue
		}

		end := sexIdx + 3
		if end < len(tokens) && strings.HasPrefix(strings.ToUpper(tokens[end]), "CAT") {
			end++
		}
		parsed, ok, err := parseTrasabilitateFields(tokens[i:end], currentDate)
		if err != nil {
			return model.TrasabilitateReport{}, err
		}
		if !ok {
			continue
		}
		report.Lines = append(report.Lines, parsed)
		i = end - 1
	}
	if len(report.Lines) == 0 {
		return model.TrasabilitateReport{}, fmt.Errorf("%s: no trasabilitate lines found", filepath.Base(path))
	}
	return report, nil
}

func MergeTrasabilitate(reports ...model.TrasabilitateReport) model.TrasabilitateReport {
	merged := model.TrasabilitateReport{}
	for _, report := range reports {
		merged.SourcePaths = append(merged.SourcePaths, report.SourcePaths...)
		merged.Lines = append(merged.Lines, report.Lines...)
	}
	return merged
}

func parseTrasabilitateLine(line, currentDate string) (model.TrasabilitateLine, bool, error) {
	if !strings.Contains(line, "16") || !strings.Contains(strings.ToLower(line), "kg") {
		return model.TrasabilitateLine{}, false, nil
	}
	return parseTrasabilitateFields(strings.Fields(line), currentDate)
}

func parseTrasabilitateFields(fields []string, currentDate string) (model.TrasabilitateLine, bool, error) {
	if len(fields) < 10 || !isPlainInt(fields[0]) || !isLot(fields[1]) || !isSamcom(fields[2]) || !isPlainInt(fields[3]) {
		return model.TrasabilitateLine{}, false, nil
	}

	sexIdx := -1
	for i := 6; i+2 < len(fields); i++ {
		if (fields[i] == "M" || fields[i] == "F") && isNumberToken(fields[i+1]) && strings.EqualFold(fields[i+2], "Kg") {
			sexIdx = i
			break
		}
	}
	if sexIdx < 6 {
		return model.TrasabilitateLine{}, false, nil
	}

	nr, err := strconv.Atoi(fields[0])
	if err != nil {
		return model.TrasabilitateLine{}, false, err
	}
	kg, err := parseDecimal(fields[sexIdx+1])
	if err != nil {
		return model.TrasabilitateLine{}, false, err
	}
	categorie := ""
	if sexIdx+3 < len(fields) && strings.HasPrefix(strings.ToUpper(fields[sexIdx+3]), "CAT") {
		categorie = fields[sexIdx+3]
	}

	return model.TrasabilitateLine{
		NrAbator:    nr,
		Lot:         fields[1],
		LotSamcom:   fields[2],
		Varsta:      fields[3],
		Rasa:        strings.Join(fields[4:sexIdx-2], " "),
		NrMatricol:  fields[sexIdx-2],
		Clasificare: fields[sexIdx-1],
		Sex:         fields[sexIdx],
		KgReala:     kg,
		Categorie:   categorie,
		DataAbat:    currentDate,
	}, true, nil
}

type positionedTextLine struct {
	y     float64
	items []pdf.Text
}

func parseTrasabilitatePositionedPDF(path string) (report model.TrasabilitateReport, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			report = model.TrasabilitateReport{}
			err = fmt.Errorf("biblioteca PDF a esuat la citirea pozitiilor: %v", recovered)
		}
	}()

	file, reader, err := pdf.Open(path)
	if err != nil {
		return model.TrasabilitateReport{}, err
	}
	defer file.Close()

	report = model.TrasabilitateReport{SourcePaths: []string{path}}
	currentDate := ""
	for pageIndex := 1; pageIndex <= reader.NumPage(); pageIndex++ {
		page := reader.Page(pageIndex)
		if page.V.IsNull() {
			continue
		}
		if plain, plainErr := page.GetPlainText(nil); plainErr == nil {
			if match := dataAbatorizariiRe.FindStringSubmatch(plain); match != nil {
				currentDate = match[1]
			}
		}
		lines, parseErr := parseTrasabilitatePositionedPage(page.Content().Text, currentDate)
		if parseErr != nil {
			return model.TrasabilitateReport{}, fmt.Errorf("%s pagina %d: %w", filepath.Base(path), pageIndex, parseErr)
		}
		report.Lines = append(report.Lines, lines...)
	}
	if len(report.Lines) == 0 {
		return model.TrasabilitateReport{}, fmt.Errorf("%s: no positioned trasabilitate lines found", filepath.Base(path))
	}
	return report, nil
}

func parseTrasabilitatePositionedPage(texts []pdf.Text, currentDate string) ([]model.TrasabilitateLine, error) {
	anchors := positionedLotAnchors(texts)
	if len(anchors) == 0 {
		return nil, nil
	}

	lines := make([]model.TrasabilitateLine, 0, len(anchors))
	for index, anchor := range anchors {
		upper := anchor.y + 8
		if index > 0 {
			upper = (anchors[index-1].y + anchor.y) / 2
		}
		lower := anchor.y - 8
		if index+1 < len(anchors) {
			lower = (anchor.y + anchors[index+1].y) / 2
		}

		nrText := positionedCellText(texts, 25, 70, lower, upper)
		lot := positionedCellText(texts, 70, 130, lower, upper)
		lotSamcom := positionedCellText(texts, 130, 175, lower, upper)
		varsta := positionedCellText(texts, 175, 210, lower, upper)
		rasa := positionedCellText(texts, 210, 255, lower, upper)
		nrMatricol := positionedCellText(texts, 255, 345, lower, upper)
		clasificare := positionedCellText(texts, 345, 405, lower, upper)
		sex := positionedCellText(texts, 405, 445, lower, upper)
		kgText := positionedCellText(texts, 445, 535, lower, upper)
		categorie := positionedCellText(texts, 535, 610, lower, upper)

		nr, err := strconv.Atoi(nrText)
		if err != nil {
			return nil, fmt.Errorf("LOT %s: Nr. Abat. invalid %q", lot, nrText)
		}
		kgFields := strings.Fields(kgText)
		if len(kgFields) == 0 {
			return nil, fmt.Errorf("LOT %s: cantitate reala lipsa", lot)
		}
		kg, err := parseDecimal(kgFields[0])
		if err != nil {
			return nil, fmt.Errorf("LOT %s: cantitate reala invalida %q", lot, kgText)
		}

		lines = append(lines, model.TrasabilitateLine{
			NrAbator:    nr,
			Lot:         lot,
			LotSamcom:   lotSamcom,
			Varsta:      varsta,
			Rasa:        rasa,
			NrMatricol:  nrMatricol,
			Clasificare: clasificare,
			Sex:         sex,
			KgReala:     kg,
			Categorie:   categorie,
			DataAbat:    currentDate,
		})
	}
	return lines, nil
}

func positionedLotAnchors(texts []pdf.Text) []positionedTextLine {
	var bands []positionedTextLine
	for _, item := range texts {
		if item.X < 70 || item.X >= 130 || strings.TrimSpace(item.S) == "" {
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
		sort.Slice(band.items, func(i, j int) bool {
			return band.items[i].X < band.items[j].X
		})
		var value strings.Builder
		for _, item := range band.items {
			value.WriteString(item.S)
		}
		if isLot(strings.TrimSpace(value.String())) {
			anchors = append(anchors, band)
		}
	}
	sort.Slice(anchors, func(i, j int) bool {
		return anchors[i].y > anchors[j].y
	})
	return anchors
}

func positionedCellText(texts []pdf.Text, minX, maxX, lowerY, upperY float64) string {
	var lines []positionedTextLine
	for _, item := range texts {
		if item.X < minX || item.X >= maxX || item.Y <= lowerY || item.Y > upperY || strings.TrimSpace(item.S) == "" {
			continue
		}
		found := -1
		for index := range lines {
			if math.Abs(lines[index].y-item.Y) <= 1.5 {
				found = index
				break
			}
		}
		if found < 0 {
			lines = append(lines, positionedTextLine{y: item.Y, items: []pdf.Text{item}})
		} else {
			lines[found].items = append(lines[found].items, item)
		}
	}
	sort.Slice(lines, func(i, j int) bool {
		return lines[i].y > lines[j].y
	})

	var values []string
	for _, line := range lines {
		sort.Slice(line.items, func(i, j int) bool {
			return line.items[i].X < line.items[j].X
		})
		var value strings.Builder
		for _, item := range line.items {
			value.WriteString(item.S)
		}
		if clean := strings.TrimSpace(value.String()); clean != "" {
			values = append(values, clean)
		}
	}
	return strings.Join(values, " ")
}

func isTrasaDate(s string) bool {
	return regexp.MustCompile(`^\d{2}/\d{2}/\d{2,4}$`).MatchString(s)
}

func isPlainInt(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
