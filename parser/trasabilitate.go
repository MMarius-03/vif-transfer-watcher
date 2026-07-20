package parser

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"vif_watcher/model"
)

var (
	dataAbatorizariiRe = regexp.MustCompile(`(?i)Data\s+abatorizarii\s*:\s*(\d{2}/\d{2}/\d{2,4})`)
	trasaLineRe        = regexp.MustCompile(`^(\d+)\s+(16\d{6})\s+(\d{4})\s+\d+\s+.*\s([MF])\s+(` + numberPattern + `)\s+Kg(?:\s+(\S+))?\s*$`)
)

func ParseTrasabilitatePDF(path string) (model.TrasabilitateReport, error) {
	text, err := ExtractText(path)
	if err != nil {
		return model.TrasabilitateReport{}, err
	}
	report, err := ParseTrasabilitateText(path, text)
	if err != nil {
		return model.TrasabilitateReport{}, err
	}
	return report, nil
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
		lot := tokens[i+1]
		lotSamcom := tokens[i+2]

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

		nr, err := strconv.Atoi(token)
		if err != nil {
			return model.TrasabilitateReport{}, err
		}
		kg, err := parseDecimal(tokens[sexIdx+1])
		if err != nil {
			return model.TrasabilitateReport{}, err
		}
		categorie := ""
		next := sexIdx + 3
		if next < len(tokens) && strings.HasPrefix(strings.ToUpper(tokens[next]), "CAT") {
			categorie = tokens[next]
			i = next
		} else {
			i = sexIdx + 2
		}
		report.Lines = append(report.Lines, model.TrasabilitateLine{
			NrAbator:  nr,
			Lot:       lot,
			LotSamcom: lotSamcom,
			KgReala:   kg,
			Categorie: categorie,
			DataAbat:  currentDate,
		})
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
	m := trasaLineRe.FindStringSubmatch(line)
	if m == nil {
		return model.TrasabilitateLine{}, false, nil
	}
	nr, err := strconv.Atoi(m[1])
	if err != nil {
		return model.TrasabilitateLine{}, false, err
	}
	kg, err := parseDecimal(m[5])
	if err != nil {
		return model.TrasabilitateLine{}, false, err
	}
	return model.TrasabilitateLine{
		NrAbator:  nr,
		Lot:       m[2],
		LotSamcom: m[3],
		KgReala:   kg,
		Categorie: strings.TrimSpace(m[6]),
		DataAbat:  currentDate,
	}, true, nil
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
