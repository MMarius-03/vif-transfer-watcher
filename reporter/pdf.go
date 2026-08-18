package reporter

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jung-kurt/gofpdf"

	"vif_watcher/model"
	"vif_watcher/parser"
)

type Generator struct {
	fontRegular string
	fontBold    string
}

const (
	reportMarginX     = 8.0
	reportBottomY     = 198.0
	resultRowHeight   = 4.0
	subtotalRowHeight = 4.6

	columnKg          = 10
	columnBuc         = 11
	columnTransporter = 12
)

var reportColumnWidths = []float64{14, 40, 14, 21, 19, 12, 17, 32, 21, 9, 20, 19, 43}

func New() *Generator {
	return &Generator{}
}

func (g *Generator) Generate(report model.ResultReport, outputDir string) (string, error) {
	outPath := NextOutputPath(report.Transfer, outputDir)
	return g.GenerateTo(report, outPath)
}

func (g *Generator) GenerateTo(report model.ResultReport, outPath string) (string, error) {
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
	pdf.SetMargins(reportMarginX, 8, reportMarginX)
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

	colWidths := reportColumnWidths
	rowH := resultRowHeight
	bottom := reportBottomY
	var currentBlock *model.ResultBlock

	pdf.SetFooterFunc(func() {
		pdf.SetY(-8)
		pdf.SetFont(fontName, "", 6.5)
		pdf.CellFormat(0, 3.5, fmt.Sprintf("V.I.F. (mvk2edip.p) SAMCOM - SAMCOM MEAT [+Nr.Abatorizare + Trasabilitate] Editata la data de %s ora %s", report.Transfer.FooterDate, report.Transfer.FooterTime), "", 0, "L", false, 0, "")
	})
	pdf.SetHeaderFunc(func() {
		renderHeader(pdf, fontName, report, currentBlock, colWidths)
	})

	writePage := func(block *model.ResultBlock) {
		currentBlock = block
		pdf.AddPage()
	}

	for blockIdx := range report.Blocks {
		block := &report.Blocks[blockIdx]
		if pdf.PageNo() == 0 || blockIdx > 0 {
			writePage(block)
		} else {
			currentBlock = block
		}

		lastGroup := ""
		groupKg := 0.0
		groupBuc := 0.0
		groupStarted := false

		flushSubtotal := func() {
			if !groupStarted {
				return
			}
			if pdf.GetY()+subtotalRowHeight > bottom {
				writePage(block)
			}
			pdf.SetFont(fontName, "B", 6.5)
			pdf.SetDrawColor(110, 110, 110)
			pdf.CellFormat(sum(colWidths[:columnKg]), subtotalRowHeight, "Subtotal", "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[columnKg], subtotalRowHeight, parser.FormatDecimal(groupKg), "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[columnBuc], subtotalRowHeight, parser.FormatDecimal(groupBuc), "1", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[columnTransporter], subtotalRowHeight, "", "1", 1, "L", false, 0, "")
		}

		for _, line := range block.Lines {
			groupKey := line.Articol + "|" + line.Denumire + "|" + line.LotSamcom
			if !groupStarted {
				groupStarted = true
				lastGroup = groupKey
			}
			if groupKey != lastGroup {
				flushSubtotal()
				lastGroup = groupKey
				groupKg = 0
				groupBuc = 0
			}
			if pdf.GetY()+rowH > bottom {
				writePage(block)
			}
			firstInGroup := groupKg == 0 && groupBuc == 0
			renderResultRow(pdf, fontName, colWidths, rowH, line, firstInGroup)
			groupKg += line.KgTransfer
			groupBuc += line.BucTransfer
		}
		flushSubtotal()
	}

	if pdf.GetY()+16 > bottom && len(report.Blocks) > 0 {
		currentBlock = &report.Blocks[len(report.Blocks)-1]
		pdf.AddPage()
	}
	pdf.Ln(2)
	pdf.SetFont(fontName, "B", 7)
	pdf.SetDrawColor(40, 40, 40)
	pdf.CellFormat(sum(colWidths[:columnKg]), 5.5, "TOTAL GENERAL", "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[columnKg], 5.5, parser.FormatDecimal(report.TotalKg), "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[columnBuc], 5.5, parser.FormatDecimal(report.TotalBuc), "1", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[columnTransporter], 5.5, fmt.Sprintf("(%d linii editate)", report.Transfer.LineCount()), "1", 1, "L", false, 0, "")
	if report.MissingCount > 0 {
		pdf.SetFont(fontName, "", 6.5)
		pdf.CellFormat(0, 4, fmt.Sprintf("WARNING: %d loturi fara date in trasabilitate", report.MissingCount), "", 1, "L", false, 0, "")
	}

	tmp, err := os.CreateTemp(outputDir, ".vif-report-*.pdf.tmp")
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
	if err := ValidatePDF(tmpPath, report); err != nil {
		return "", fmt.Errorf("PDF generat invalid: %w", err)
	}
	if err := renameWithRetry(tmpPath, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

func ValidatePDF(path string, report model.ResultReport) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() < 1024 {
		return fmt.Errorf("fisier prea mic: %d bytes", info.Size())
	}
	text, err := parser.ExtractText(path)
	if err != nil {
		return err
	}
	checks := []string{
		"TOTAL GENERAL",
		"Varsta",
		"Rasa",
		"Nr Matricol",
		"Clasificare",
		"Sex",
		parser.FormatDecimal(report.TotalKg),
		parser.FormatDecimal(report.TotalBuc),
		fmt.Sprintf("(%d linii editate)", report.Transfer.LineCount()),
	}
	for _, block := range report.Blocks {
		for _, line := range block.Lines {
			if line.Status != "OK" {
				continue
			}
			checks = append(checks, line.Varsta, line.Rasa, line.NrMatricol, line.Clasificare, line.Sex)
			break
		}
		if len(checks) > 9 {
			break
		}
	}
	for _, expected := range checks {
		if !strings.Contains(text, expected) {
			return fmt.Errorf("continut obligatoriu lipsa: %q", expected)
		}
	}
	return nil
}

func renameWithRetry(src, dest string) error {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := os.Rename(src, dest); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	return fmt.Errorf("nu pot publica raportul %s: %w", dest, lastErr)
}

func renderHeader(pdf *gofpdf.Fpdf, fontName string, report model.ResultReport, block *model.ResultBlock, colWidths []float64) {
	totalWidth := sum(colWidths)
	pdf.SetXY(reportMarginX, 8)
	pdf.SetFont(fontName, "B", 9)
	pdf.CellFormat(totalWidth-40, 4.5, "VIF- MVTRMUL1 - miscari de stoc multi site1 [+ Nr. Abatorizare + Trasabilitate]", "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 4.5, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")

	pdf.SetFont(fontName, "", 7.2)
	rangeText := report.Transfer.DataInceput
	if report.Transfer.DataSfarsit != "" && report.Transfer.DataSfarsit != report.Transfer.DataInceput {
		rangeText += " -> " + report.Transfer.DataSfarsit
	}
	pdf.CellFormat(totalWidth*0.5, 3.8, "Data transfer: : "+rangeText, "", 0, "L", false, 0, "")
	pdf.CellFormat(totalWidth*0.5, 3.8, "Tip : "+report.Transfer.TipCod, "", 1, "L", false, 0, "")

	responsabil := report.Transfer.Responsabil
	tip := ""
	data := ""
	ora := ""
	if block != nil {
		if block.Responsabil != "" {
			responsabil = block.Responsabil
		}
		tip = block.TipTransfer
		data = block.DataTransfer
		ora = block.OraTransfer
	}
	pdf.CellFormat(totalWidth, 3.8, "Responsabil transfer: : "+responsabil, "", 1, "L", false, 0, "")
	pdf.CellFormat(totalWidth*0.65, 3.8, "Tip de transfer: : "+tip, "", 0, "L", false, 0, "")
	pdf.CellFormat(totalWidth*0.35, 3.8, "Data transfer: : "+data, "", 1, "L", false, 0, "")
	pdf.CellFormat(totalWidth, 3.8, "Ora transfer : "+ora, "", 1, "L", false, 0, "")

	renderTableHeader(pdf, fontName, colWidths)
}

func renderTableHeader(pdf *gofpdf.Fpdf, fontName string, colWidths []float64) {
	headers := []string{
		"Articol", "Denumire", "Nr.\nAbat.", "LOT", "LOT\nSAMCOM",
		"Varsta", "Rasa", "Nr Matricol", "Clasificare", "Sex",
		"Unitate\n(Kg)", "Unitate\n(Buc)", "Transportator",
	}
	headerY := pdf.GetY()
	headerHeight := 7.6
	x := reportMarginX
	pdf.SetFillColor(235, 235, 235)
	pdf.SetDrawColor(80, 80, 80)
	pdf.SetFont(fontName, "B", 6.2)
	for index, header := range headers {
		width := colWidths[index]
		pdf.Rect(x, headerY, width, headerHeight, "DF")
		lines := strings.Count(header, "\n") + 1
		textY := headerY + 2.5
		if lines > 1 {
			textY = headerY + 0.8
		}
		pdf.SetXY(x, textY)
		pdf.MultiCell(width, 3, header, "", "C", false)
		x += width
	}
	pdf.SetXY(reportMarginX, headerY+headerHeight)
}

func renderResultRow(pdf *gofpdf.Fpdf, fontName string, colWidths []float64, rowH float64, line model.ResultLine, firstInGroup bool) {
	pdf.SetFont(fontName, "", 6.2)
	articol := ""
	denumire := ""
	lotSamcom := ""
	if firstInGroup {
		articol = line.Articol
		denumire = line.Denumire
		lotSamcom = line.LotSamcom
	}
	nr := "-"
	varsta := "-"
	rasa := "-"
	nrMatricol := "-"
	clasificare := "-"
	sex := "-"
	if line.Status == "OK" {
		nr = fmt.Sprintf("%d", line.NrAbator)
		varsta = line.Varsta
		rasa = line.Rasa
		nrMatricol = line.NrMatricol
		clasificare = line.Clasificare
		sex = line.Sex
	}
	transportator := line.Transportator
	if line.Status != "OK" {
		if transportator == "" {
			transportator = "LIPSA"
		} else {
			transportator += " / LIPSA"
		}
	}
	values := []string{
		articol,
		denumire,
		nr,
		line.Lot,
		lotSamcom,
		varsta,
		rasa,
		nrMatricol,
		clasificare,
		sex,
		parser.FormatDecimal(line.KgTransfer),
		parser.FormatDecimal(line.BucTransfer),
		transportator,
	}
	align := []string{"L", "L", "R", "C", "C", "C", "C", "L", "C", "C", "R", "R", "L"}
	pdf.SetDrawColor(205, 205, 205)
	for i, value := range values {
		value = fitCellText(pdf, value, colWidths[i]-1.2)
		pdf.CellFormat(colWidths[i], rowH, value, "1", 0, align[i], false, 0, "")
	}
	pdf.Ln(-1)
}

func findFonts() (string, string) {
	candidates := []struct {
		regular string
		bold    string
	}{
		{filepath.Join("fonts", "DejaVuSans.ttf"), filepath.Join("fonts", "DejaVuSans-Bold.ttf")},
		{filepath.Join("fonts", "arial.ttf"), filepath.Join("fonts", "arialbd.ttf")},
		{`C:\Windows\Fonts\arial.ttf`, `C:\Windows\Fonts\arialbd.ttf`},
		{`C:\Windows\Fonts\segoeui.ttf`, `C:\Windows\Fonts\segoeuib.ttf`},
	}
	for _, candidate := range candidates {
		if exists(candidate.regular) {
			bold := ""
			if exists(candidate.bold) {
				bold = candidate.bold
			}
			return candidate.regular, bold
		}
	}
	return "", ""
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func sum(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total
}

func fitCellText(pdf *gofpdf.Fpdf, value string, maxWidth float64) string {
	if pdf.GetStringWidth(value) <= maxWidth {
		return value
	}
	runes := []rune(value)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "."
		if pdf.GetStringWidth(candidate) <= maxWidth {
			return candidate
		}
	}
	if len(runes) == 1 && pdf.GetStringWidth(string(runes)) <= maxWidth {
		return string(runes)
	}
	return ""
}

func outputFilename(report model.TransferReport) string {
	code := report.TipCod
	if code == "" {
		code = "TR"
	}
	datePart := datePart(report.DataInceput, report.DataSfarsit)
	if datePart == "" {
		datePart = time.Now().Format("20060102_150405")
	}
	return sanitizeFilename(fmt.Sprintf("Transfer_NrAbator_%s_%s.pdf", code, datePart))
}

func datePart(start, end string) string {
	if start == "" {
		return ""
	}
	if end == "" || end == start {
		if t, err := time.Parse("02/01/2006", start); err == nil {
			return t.Format("20060102")
		}
		return strings.ReplaceAll(start, "/", "_")
	}
	st, sErr := time.Parse("02/01/2006", start)
	et, eErr := time.Parse("02/01/2006", end)
	if sErr == nil && eErr == nil && st.Month() == et.Month() && st.Year() == et.Year() {
		return fmt.Sprintf("%02d_%02d_%02d_%04d", st.Day(), et.Day(), int(st.Month()), st.Year())
	}
	return strings.ReplaceAll(start+"_"+end, "/", "_")
}

func sanitizeFilename(name string) string {
	re := regexp.MustCompile(`[<>:"/\\|?*]+`)
	name = re.ReplaceAllString(name, "_")
	name = regexp.MustCompile(`\s+`).ReplaceAllString(name, "_")
	return strings.Trim(name, "._ ")
}

func sanitizeReadableFilename(name string) string {
	re := regexp.MustCompile(`[<>:"/\\|?*]+`)
	name = re.ReplaceAllString(name, "_")
	name = regexp.MustCompile(`\s+`).ReplaceAllString(name, " ")
	return strings.Trim(name, ". ")
}

func NextOutputPath(report model.TransferReport, dir string) string {
	name := outputFilename(report)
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
