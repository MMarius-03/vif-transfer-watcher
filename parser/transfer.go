package parser

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"vif_watcher/model"
)

var (
	transferCodeRe      = regexp.MustCompile(`(?i)\bTip\s*:\s*(TR1_\d+)\b`)
	transferDateRangeRe = regexp.MustCompile(`(?i)Data\s+transfer\s*:\s*:?\s*(\d{2}/\d{2}/\d{4})(?:\s*->\s*(\d{2}/\d{2}/\d{4}))?`)
	dateRangeOnlyRe     = regexp.MustCompile(`^(\d{2}/\d{2}/\d{4})(?:\s*->\s*(\d{2}/\d{2}/\d{4}))?$`)
	timeOnlyRe          = regexp.MustCompile(`^\d{1,2}:\d{2}$`)
	transferTimeRe      = regexp.MustCompile(`(?i)Ora\s+transfer\s*:?\s*(\d{1,2}:\d{2})`)
	footerEditRe        = regexp.MustCompile(`(?i)Editata\s+la\s+data\s+de\s+(\d{2}/\d{2}/\d{4})`)
	footerOraRe         = regexp.MustCompile(`(?i)^ora\s+(\d{1,2}:\d{2})`)
	mainTransferLineRe  = regexp.MustCompile(`^(\d{5,})\s+(.+?)\s+(16\d{6,7})\s+(\d{4})\s+(` + numberPattern + `)\s+(` + numberPattern + `)(?:\s+(.*))?$`)
	newSamcomLineRe     = regexp.MustCompile(`^(16\d{6,7})\s+(\d{4})\s+(` + numberPattern + `)\s+(` + numberPattern + `)(?:\s+(.*))?$`)
	contTransferLineRe  = regexp.MustCompile(`^(16\d{6,7})\s+(` + numberPattern + `)\s+(` + numberPattern + `)(?:\s+(.*))?$`)
	subtotalLineRe      = regexp.MustCompile(`^` + numberPattern + `\s+` + numberPattern + `$`)
	editedRowsRe        = regexp.MustCompile(`\((\d+)\s+linii\s+editate\)`)
)

func ParseTransferPDF(path string) (model.TransferReport, error) {
	text, err := ExtractText(path)
	if err != nil {
		return model.TransferReport{}, err
	}
	return ParseTransferText(path, text)
}

func ParseTransferText(path, text string) (model.TransferReport, error) {
	report, err := parseTransferLayoutText(path, text)
	if err == nil {
		if validationErr := ValidateTransfer(report); validationErr == nil {
			return report, nil
		} else {
			err = validationErr
		}
	}
	tokenReport, tokenErr := parseTransferTokenText(path, text)
	if tokenErr == nil {
		if validationErr := ValidateTransfer(tokenReport); validationErr == nil {
			return tokenReport, nil
		} else {
			tokenErr = validationErr
		}
	}
	return model.TransferReport{}, fmt.Errorf("%v; token fallback: %v", err, tokenErr)
}

func parseTransferLayoutText(path, text string) (model.TransferReport, error) {
	lines := splitCleanLines(text)
	report := model.TransferReport{SourcePath: path}

	report.TipCod = findTransferCode(lines)
	report.DataInceput, report.DataSfarsit = findTransferRange(lines)
	report.FooterDate, report.FooterTime = findFooterEdit(lines)
	report.OriginalRows = findEditedRows(lines)

	currentBlock := -1
	lastArticle := ""
	lastDenumire := ""
	lastLotSamcom := ""

	for i, line := range lines {
		if strings.Contains(strings.ToLower(line), "tip de transfer") {
			header := parseTransferHeader(lines, i)
			if header.TipTransfer != "" {
				if currentBlock < 0 || !sameBlock(report.Blocks[currentBlock], header) {
					report.Blocks = append(report.Blocks, header)
					currentBlock = len(report.Blocks) - 1
				}
			}
			continue
		}

		if currentBlock < 0 || shouldSkipTransferLine(line) {
			continue
		}

		parsed, ok, err := parseTransferDataLine(line, lastArticle, lastDenumire, lastLotSamcom)
		if err != nil {
			return model.TransferReport{}, fmt.Errorf("%s: parse transfer line %q: %w", filepath.Base(path), line, err)
		}
		if !ok {
			continue
		}

		if parsed.Articol != "" {
			lastArticle = parsed.Articol
		}
		if parsed.Denumire != "" {
			lastDenumire = parsed.Denumire
		}
		if parsed.LotSamcom != "" {
			lastLotSamcom = parsed.LotSamcom
		}
		if parsed.Articol == "" {
			parsed.Articol = lastArticle
		}
		if parsed.Denumire == "" {
			parsed.Denumire = lastDenumire
		}
		if parsed.LotSamcom == "" {
			parsed.LotSamcom = lastLotSamcom
		}

		block := &report.Blocks[currentBlock]
		block.Lines = append(block.Lines, parsed)
		block.TotalKg += parsed.KgTransfer
		block.TotalBuc += parsed.BucTransfer
		report.TotalKg += parsed.KgTransfer
		report.TotalBuc += parsed.BucTransfer
	}

	if len(report.Blocks) == 0 {
		return model.TransferReport{}, fmt.Errorf("%s: no transfer blocks found", filepath.Base(path))
	}
	if report.LineCount() == 0 {
		return model.TransferReport{}, fmt.Errorf("%s: no transfer lines found", filepath.Base(path))
	}
	if report.TipCod == "" {
		report.TipCod = inferTransferCode(report.Blocks[0].TipTransfer)
	}
	if report.DataInceput == "" || report.DataSfarsit == "" {
		report.DataInceput, report.DataSfarsit = inferDateRange(report.Blocks)
	}
	report.Responsabil = summarizeResponsabil(report.Blocks)
	return report, nil
}

func parseTransferTokenText(path, text string) (model.TransferReport, error) {
	tokens := splitCleanLines(text)
	report := model.TransferReport{SourcePath: path}

	report.TipCod = findTransferCode(tokens)
	report.DataInceput, report.DataSfarsit = findTransferRange(tokens)
	report.FooterDate, report.FooterTime = findFooterEdit(tokens)
	report.OriginalRows = findEditedRows(tokens)

	currentBlock := -1
	lastArticle := ""
	lastDenumire := ""
	lastLotSamcom := ""

	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		lower := strings.ToLower(token)
		if strings.Contains(lower, "tip de transfer") {
			header := parseTransferHeader(tokens, i)
			if header.TipTransfer != "" {
				if currentBlock < 0 || !sameBlock(report.Blocks[currentBlock], header) {
					report.Blocks = append(report.Blocks, header)
					currentBlock = len(report.Blocks) - 1
				}
			}
			continue
		}
		if currentBlock < 0 || isHeaderLike(token) {
			continue
		}

		if isArticleToken(token) && i+5 < len(tokens) && isLot(tokens[i+2]) && isSamcom(tokens[i+3]) && isNumberToken(tokens[i+4]) && isNumberToken(tokens[i+5]) {
			kg, err := parseDecimal(tokens[i+4])
			if err != nil {
				return model.TransferReport{}, err
			}
			buc, err := parseDecimal(tokens[i+5])
			if err != nil {
				return model.TransferReport{}, err
			}
			line := model.TransferLine{
				Articol:       token,
				Denumire:      tokens[i+1],
				Lot:           tokens[i+2],
				LotSamcom:     tokens[i+3],
				KgTransfer:    kg,
				BucTransfer:   buc,
				Transportator: "",
			}
			next := i + 6
			if next < len(tokens) && isTransportatorToken(tokens[next]) {
				line.Transportator = tokens[next]
				i = next
			} else {
				i += 5
			}
			lastArticle = line.Articol
			lastDenumire = line.Denumire
			lastLotSamcom = line.LotSamcom
			addTransferLine(&report, currentBlock, line)
			continue
		}

		if isLot(token) && i+3 < len(tokens) && isSamcom(tokens[i+1]) && isNumberToken(tokens[i+2]) && isNumberToken(tokens[i+3]) {
			kg, err := parseDecimal(tokens[i+2])
			if err != nil {
				return model.TransferReport{}, err
			}
			buc, err := parseDecimal(tokens[i+3])
			if err != nil {
				return model.TransferReport{}, err
			}
			line := model.TransferLine{
				Articol:       lastArticle,
				Denumire:      lastDenumire,
				Lot:           token,
				LotSamcom:     tokens[i+1],
				KgTransfer:    kg,
				BucTransfer:   buc,
				Transportator: "",
			}
			next := i + 4
			if next < len(tokens) && isTransportatorToken(tokens[next]) {
				line.Transportator = tokens[next]
				i = next
			} else {
				i += 3
			}
			lastLotSamcom = line.LotSamcom
			addTransferLine(&report, currentBlock, line)
			continue
		}

		if isLot(token) && i+2 < len(tokens) && isNumberToken(tokens[i+1]) && isNumberToken(tokens[i+2]) {
			kg, err := parseDecimal(tokens[i+1])
			if err != nil {
				return model.TransferReport{}, err
			}
			buc, err := parseDecimal(tokens[i+2])
			if err != nil {
				return model.TransferReport{}, err
			}
			line := model.TransferLine{
				Articol:       lastArticle,
				Denumire:      lastDenumire,
				Lot:           token,
				LotSamcom:     lastLotSamcom,
				KgTransfer:    kg,
				BucTransfer:   buc,
				Transportator: "",
			}
			next := i + 3
			if next < len(tokens) && isTransportatorToken(tokens[next]) {
				line.Transportator = tokens[next]
				i = next
			} else {
				i += 2
			}
			addTransferLine(&report, currentBlock, line)
			continue
		}

		if isNumberToken(token) && i+1 < len(tokens) && isNumberToken(tokens[i+1]) {
			i++
		}
	}

	if len(report.Blocks) == 0 {
		return model.TransferReport{}, fmt.Errorf("%s: no transfer blocks found", filepath.Base(path))
	}
	if report.LineCount() == 0 {
		return model.TransferReport{}, fmt.Errorf("%s: no transfer lines found", filepath.Base(path))
	}
	if report.TipCod == "" {
		report.TipCod = inferTransferCode(report.Blocks[0].TipTransfer)
	}
	if report.DataInceput == "" || report.DataSfarsit == "" {
		report.DataInceput, report.DataSfarsit = inferDateRange(report.Blocks)
	}
	report.Responsabil = summarizeResponsabil(report.Blocks)
	return report, nil
}

func splitCleanLines(text string) []string {
	raw := strings.Split(normalizeText(text), "\n")
	lines := make([]string, 0, len(raw))
	spaceRe := regexp.MustCompile(`\s+`)
	for _, line := range raw {
		line = strings.TrimSpace(spaceRe.ReplaceAllString(line, " "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func findTransferCode(lines []string) string {
	for i, line := range lines {
		if m := transferCodeRe.FindStringSubmatch(line); m != nil {
			return strings.ToUpper(m[1])
		}
		if strings.EqualFold(strings.TrimSpace(line), "Tip :") && i+1 < len(lines) && strings.HasPrefix(strings.ToUpper(lines[i+1]), "TR1_") {
			return strings.ToUpper(lines[i+1])
		}
	}
	return ""
}

func findTransferRange(lines []string) (string, string) {
	for i, line := range lines {
		if m := transferDateRangeRe.FindStringSubmatch(line); m != nil {
			if m[2] != "" {
				return m[1], m[2]
			}
		}
		if strings.Contains(strings.ToLower(line), "data transfer") && i+1 < len(lines) {
			if m := dateRangeOnlyRe.FindStringSubmatch(lines[i+1]); m != nil && m[2] != "" {
				return m[1], m[2]
			}
		}
	}
	for i, line := range lines {
		if m := transferDateRangeRe.FindStringSubmatch(line); m != nil {
			return m[1], m[1]
		}
		if strings.Contains(strings.ToLower(line), "data transfer") && i+1 < len(lines) {
			if m := dateRangeOnlyRe.FindStringSubmatch(lines[i+1]); m != nil {
				return m[1], m[1]
			}
		}
	}
	return "", ""
}

func findFooterEdit(lines []string) (string, string) {
	date := ""
	ora := ""
	for _, line := range lines {
		if m := footerEditRe.FindStringSubmatch(line); m != nil {
			date = m[1]
		}
		if m := footerOraRe.FindStringSubmatch(line); m != nil {
			ora = m[1]
		}
	}
	if date == "" {
		date = time.Now().Format("02/01/2006")
	}
	if ora == "" {
		ora = time.Now().Format("15:04")
	}
	return date, ora
}

func findEditedRows(lines []string) int {
	for _, line := range lines {
		if m := editedRowsRe.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func parseTransferHeader(lines []string, idx int) model.TransferBlock {
	block := model.TransferBlock{
		TipTransfer: cleanAfterMarker(lines[idx], "Tip de transfer"),
		Responsabil: extractResponsabil(lines, idx),
	}
	block.TipTransfer = trimAtAny(block.TipTransfer, " Data transfer", " Ora transfer", " Articol ")
	if block.TipTransfer == "" {
		for j := idx + 1; j < len(lines) && j <= idx+4; j++ {
			if isHeaderLike(lines[j]) {
				if strings.Contains(strings.ToLower(lines[j]), "data transfer") {
					break
				}
				continue
			}
			block.TipTransfer = lines[j]
			break
		}
	}

	for j := idx; j < len(lines) && j <= idx+8; j++ {
		if block.DataTransfer == "" {
			if m := transferDateRangeRe.FindStringSubmatch(lines[j]); m != nil {
				block.DataTransfer = m[1]
			} else if strings.Contains(strings.ToLower(lines[j]), "data transfer") && j+1 < len(lines) {
				if m := dateRangeOnlyRe.FindStringSubmatch(lines[j+1]); m != nil {
					block.DataTransfer = m[1]
				}
			}
		}
		if block.OraTransfer == "" {
			if m := transferTimeRe.FindStringSubmatch(lines[j]); m != nil {
				block.OraTransfer = m[1]
			} else if strings.Contains(strings.ToLower(lines[j]), "ora transfer") && j+1 < len(lines) && timeOnlyRe.MatchString(lines[j+1]) {
				block.OraTransfer = lines[j+1]
			}
		}
		if strings.Contains(strings.ToLower(lines[j]), "articol denumire") {
			break
		}
	}
	return block
}

func cleanAfterMarker(line, marker string) string {
	lower := strings.ToLower(line)
	pos := strings.Index(lower, strings.ToLower(marker))
	if pos < 0 {
		return ""
	}
	rest := line[pos+len(marker):]
	if colon := strings.Index(rest, ":"); colon >= 0 {
		rest = rest[colon+1:]
	}
	rest = strings.TrimSpace(rest)
	rest = strings.TrimPrefix(rest, ":")
	return strings.TrimSpace(rest)
}

func trimAtAny(s string, markers ...string) string {
	lower := strings.ToLower(s)
	cut := len(s)
	for _, marker := range markers {
		if idx := strings.Index(lower, strings.ToLower(marker)); idx >= 0 && idx < cut {
			cut = idx
		}
	}
	return strings.TrimSpace(s[:cut])
}

func extractResponsabil(lines []string, tipIdx int) string {
	start := tipIdx - 4
	if start < 0 {
		start = 0
	}
	for j := tipIdx - 1; j >= start; j-- {
		line := lines[j]
		if !strings.Contains(strings.ToLower(line), "responsabil transfer") {
			continue
		}
		value := cleanAfterMarker(line, "Responsabil transfer")
		if value != "" && !strings.Contains(strings.ToLower(value), "inclus") {
			return normalizeResponsabil(value)
		}
		nextNames := followingNameLines(lines, j+1, tipIdx)
		if nextNames != "" {
			return normalizeResponsabil(nextNames)
		}
		prev := nearestNameLine(lines, j-1, -1, start)
		if strings.Contains(strings.ToLower(prev), "inclus") {
			prev = ""
		}
		return normalizeResponsabil(prev)
	}
	return ""
}

func followingNameLines(lines []string, start, limit int) string {
	var names []string
	for i := start; i < len(lines) && i < limit; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || isHeaderLike(line) {
			continue
		}
		if strings.Contains(strings.ToLower(line), "inclus") {
			continue
		}
		names = append(names, line)
	}
	return strings.Join(names, " ")
}

func nearestNameLine(lines []string, idx, step, limit int) string {
	for {
		if step < 0 && idx < limit {
			return ""
		}
		if step > 0 && idx > limit {
			return ""
		}
		line := strings.TrimSpace(lines[idx])
		if line != "" && !isHeaderLike(line) {
			return line
		}
		idx += step
	}
}

func normalizeResponsabil(s string) string {
	s = strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(s, " "))
	return trimAtAny(s, " Tip de transfer", " Data transfer", " Articol ")
}

func sameBlock(a, b model.TransferBlock) bool {
	return a.DataTransfer == b.DataTransfer &&
		a.OraTransfer == b.OraTransfer &&
		a.TipTransfer == b.TipTransfer &&
		a.Responsabil == b.Responsabil
}

func shouldSkipTransferLine(line string) bool {
	lower := strings.ToLower(line)
	if subtotalLineRe.MatchString(line) {
		return true
	}
	return strings.Contains(lower, "vif-") ||
		strings.Contains(lower, "v.i.f.") ||
		strings.Contains(lower, "samcom - samcom meat") ||
		strings.Contains(lower, "mobilizarea selectiei") ||
		strings.Contains(lower, "tip de gestiune") ||
		strings.Contains(lower, "marcator de stoc") ||
		strings.Contains(lower, "responsabil transfer") ||
		strings.Contains(lower, "tip de transfer") ||
		strings.Contains(lower, "data transfer") ||
		strings.Contains(lower, "ora transfer") ||
		strings.Contains(lower, "articol denumire") ||
		strings.Contains(lower, "total general") ||
		strings.Contains(lower, "unitate (kg)") ||
		strings.Contains(lower, "linii editate") ||
		strings.Contains(lower, "editata la data")
}

func isHeaderLike(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "vif-") ||
		strings.Contains(lower, "v.i.f.") ||
		strings.Contains(lower, "samcom - samcom meat") ||
		strings.Contains(lower, "pagina") ||
		strings.Contains(lower, "responsabil transfer") ||
		strings.Contains(lower, "tip de transfer") ||
		strings.Contains(lower, "data transfer") ||
		strings.Contains(lower, "ora transfer") ||
		strings.Contains(lower, "articol denumire") ||
		strings.Contains(lower, "mobilizarea selectiei") ||
		strings.Contains(lower, "editata la data")
}

func parseTransferDataLine(line, lastArticle, lastDenumire, lastLotSamcom string) (model.TransferLine, bool, error) {
	if m := mainTransferLineRe.FindStringSubmatch(line); m != nil {
		kg, err := parseDecimal(m[5])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		buc, err := parseDecimal(m[6])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		return model.TransferLine{
			Articol:       m[1],
			Denumire:      strings.TrimSpace(m[2]),
			Lot:           m[3],
			LotSamcom:     m[4],
			KgTransfer:    kg,
			BucTransfer:   buc,
			Transportator: strings.TrimSpace(m[7]),
		}, true, nil
	}
	if m := newSamcomLineRe.FindStringSubmatch(line); m != nil {
		kg, err := parseDecimal(m[3])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		buc, err := parseDecimal(m[4])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		return model.TransferLine{
			Articol:       lastArticle,
			Denumire:      lastDenumire,
			Lot:           m[1],
			LotSamcom:     m[2],
			KgTransfer:    kg,
			BucTransfer:   buc,
			Transportator: strings.TrimSpace(m[5]),
		}, true, nil
	}
	if m := contTransferLineRe.FindStringSubmatch(line); m != nil {
		kg, err := parseDecimal(m[2])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		buc, err := parseDecimal(m[3])
		if err != nil {
			return model.TransferLine{}, false, err
		}
		return model.TransferLine{
			Articol:       lastArticle,
			Denumire:      lastDenumire,
			Lot:           m[1],
			LotSamcom:     lastLotSamcom,
			KgTransfer:    kg,
			BucTransfer:   buc,
			Transportator: strings.TrimSpace(m[4]),
		}, true, nil
	}
	return model.TransferLine{}, false, nil
}

func addTransferLine(report *model.TransferReport, blockIndex int, line model.TransferLine) {
	block := &report.Blocks[blockIndex]
	block.Lines = append(block.Lines, line)
	block.TotalKg += line.KgTransfer
	block.TotalBuc += line.BucTransfer
	report.TotalKg += line.KgTransfer
	report.TotalBuc += line.BucTransfer
}

func isArticleToken(s string) bool {
	if isLot(s) {
		return false
	}
	if len(s) < 5 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isLot(s string) bool {
	return regexp.MustCompile(`^16\d{6,7}$`).MatchString(s)
}

func isSamcom(s string) bool {
	return regexp.MustCompile(`^\d{4}$`).MatchString(s)
}

func isNumberToken(s string) bool {
	return regexp.MustCompile(`^\d+(?:[.,]\d{3})*$`).MatchString(s)
}

func isTransportatorToken(s string) bool {
	if s == "" || isHeaderLike(s) || isLot(s) || isSamcom(s) || isNumberToken(s) {
		return false
	}
	if dateRangeOnlyRe.MatchString(s) || timeOnlyRe.MatchString(s) {
		return false
	}
	return true
}

func inferTransferCode(tipTransfer string) string {
	switch {
	case strings.Contains(strings.ToLower(tipTransfer), "sc1->sc2"):
		return "TR1_2"
	case strings.Contains(strings.ToLower(tipTransfer), "sc1->sc3"):
		return "TR1_3"
	default:
		return "TR_UNKNOWN"
	}
}

func inferDateRange(blocks []model.TransferBlock) (string, string) {
	type dated struct {
		raw string
		t   time.Time
	}
	var dates []dated
	for _, block := range blocks {
		if block.DataTransfer == "" {
			continue
		}
		if t, err := time.Parse("02/01/2006", block.DataTransfer); err == nil {
			dates = append(dates, dated{raw: block.DataTransfer, t: t})
		}
	}
	if len(dates) == 0 {
		return "", ""
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].t.Before(dates[j].t) })
	return dates[0].raw, dates[len(dates)-1].raw
}

func summarizeResponsabil(blocks []model.TransferBlock) string {
	seen := map[string]bool{}
	var values []string
	for _, block := range blocks {
		if block.Responsabil == "" || seen[block.Responsabil] {
			continue
		}
		seen[block.Responsabil] = true
		values = append(values, block.Responsabil)
	}
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		return values[0]
	}
	return "MULTIPLU"
}
