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
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetAutoPageBreak(false, 12)
	pdf.AliasNbPages("{nb}")

	fontName := "Arial"
	if g.fontRegular != "" {
		fontName = "ReportFont"
		pdf.AddUTF8Font(fontName, "", g.fontRegular)
		if g.fontBold != "" {
			pdf.AddUTF8Font(fontName, "B", g.fontBold)
		}
	}

	colWidths := []float64{15, 38, 13, 22, 18, 22, 18, 44}
	rowH := 5.0
	bottom := 282.0
	var currentBlock *model.ResultBlock

	pdf.SetFooterFunc(func() {
		pdf.SetY(-10)
		pdf.SetFont(fontName, "", 7)
		pdf.CellFormat(0, 4, fmt.Sprintf("V.I.F. (mvk2edip.p) SAMCOM - SAMCOM MEAT [+Nr.Abatorizare] Editata la data de %s ora %s", report.Transfer.FooterDate, report.Transfer.FooterTime), "", 0, "L", false, 0, "")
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
			if pdf.GetY()+rowH > bottom {
				writePage(block)
			}
			pdf.SetFont(fontName, "B", 8)
			pdf.CellFormat(sum(colWidths[:5]), rowH, "Subtotal", "T", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[5], rowH, parser.FormatDecimal(groupKg), "T", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[6], rowH, parser.FormatDecimal(groupBuc), "T", 0, "R", false, 0, "")
			pdf.CellFormat(colWidths[7], rowH, "", "T", 1, "L", false, 0, "")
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
	pdf.SetFont(fontName, "B", 8)
	pdf.CellFormat(sum(colWidths[:5]), 6, "TOTAL GENERAL", "T", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[5], 6, parser.FormatDecimal(report.TotalKg), "T", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[6], 6, parser.FormatDecimal(report.TotalBuc), "T", 0, "R", false, 0, "")
	pdf.CellFormat(colWidths[7], 6, fmt.Sprintf("(%d linii editate)", report.Transfer.LineCount()), "T", 1, "L", false, 0, "")
	if report.MissingCount > 0 {
		pdf.SetFont(fontName, "", 7)
		pdf.CellFormat(0, 5, fmt.Sprintf("WARNING: %d loturi fara Nr. Abatorizare in trasabilitate", report.MissingCount), "", 1, "L", false, 0, "")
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
		parser.FormatDecimal(report.TotalKg),
		parser.FormatDecimal(report.TotalBuc),
		fmt.Sprintf("(%d linii editate)", report.Transfer.LineCount()),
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
	pdf.SetY(10)
	pdf.SetFont(fontName, "B", 9)
	pdf.CellFormat(145, 5, "VIF- MVTRMUL1 - miscari de stoc multi site1 [+ Nr. Abatorizare]", "", 0, "L", false, 0, "")
	pdf.CellFormat(45, 5, fmt.Sprintf("Pagina %d/{nb}", pdf.PageNo()), "", 1, "R", false, 0, "")

	pdf.SetFont(fontName, "", 8)
	rangeText := report.Transfer.DataInceput
	if report.Transfer.DataSfarsit != "" && report.Transfer.DataSfarsit != report.Transfer.DataInceput {
		rangeText += " -> " + report.Transfer.DataSfarsit
	}
	pdf.CellFormat(95, 4.5, "Data transfer: : "+rangeText, "", 0, "L", false, 0, "")
	pdf.CellFormat(95, 4.5, "Tip : "+report.Transfer.TipCod, "", 1, "L", false, 0, "")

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
	pdf.CellFormat(0, 4.5, "Responsabil transfer: : "+responsabil, "", 1, "L", false, 0, "")
	pdf.CellFormat(125, 4.5, "Tip de transfer: : "+tip, "", 0, "L", false, 0, "")
	pdf.CellFormat(65, 4.5, "Data transfer: : "+data, "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 4.5, "Ora transfer : "+ora, "", 1, "L", false, 0, "")

	pdf.SetFont(fontName, "B", 7.5)
	headers := []string{"Articol", "Denumire", "Nr. Abat.", "LOT", "LOT SAMCOM", "Unitate (Kg)", "Unitate (Buc)", "Transportator"}
	for i, header := range headers {
		pdf.CellFormat(colWidths[i], 6, header, "1", 0, "C", false, 0, "")
	}
	pdf.Ln(-1)
}

func renderResultRow(pdf *gofpdf.Fpdf, fontName string, colWidths []float64, rowH float64, line model.ResultLine, firstInGroup bool) {
	pdf.SetFont(fontName, "", 7.4)
	articol := ""
	denumire := ""
	lotSamcom := ""
	if firstInGroup {
		articol = line.Articol
		denumire = line.Denumire
		lotSamcom = line.LotSamcom
	}
	nr := "-"
	if line.Status == "OK" {
		nr = fmt.Sprintf("%d", line.NrAbator)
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
		truncate(denumire, 27),
		nr,
		line.Lot,
		lotSamcom,
		parser.FormatDecimal(line.KgTransfer),
		parser.FormatDecimal(line.BucTransfer),
		truncate(transportator, 34),
	}
	align := []string{"L", "L", "R", "C", "C", "R", "R", "L"}
	for i, value := range values {
		pdf.CellFormat(colWidths[i], rowH, value, "", 0, align[i], false, 0, "")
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

func truncate(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max-1]) + "."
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
