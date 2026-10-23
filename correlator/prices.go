package correlator

import (
	"fmt"
	"math"
	"strings"
	"time"

	"vif_watcher/model"
)

func CorrelatePrices(trace model.TrasabilitateReport, price model.PriceReport) (model.PriceResultReport, error) {
	if len(trace.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport trasabilitate fara linii")
	}
	if len(price.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport pret fara linii")
	}

	targetDay, err := parseReportDate(price.DataStocului)
	if err != nil {
		return model.PriceResultReport{}, fmt.Errorf("Data stocului invalida %q: %w", price.DataStocului, err)
	}

	var lines []model.TrasabilitateLine
	for index, line := range trace.Lines {
		day, err := validatedTraceDate(line, index)
		if err != nil {
			return model.PriceResultReport{}, err
		}
		if !sameDay(day, targetDay) {
			continue
		}
		line.DataAbat = day.Format("02/01/2006")
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("trasabilitatea nu contine loturi pentru data raportului de pret %s", targetDay.Format("02/01/2006"))
	}
	return correlateSelectedPrices(trace, price, targetDay, lines)
}

// CorrelatePricesForAllLots builds the price report from every LOT present in
// the traceability report. The traceability rows are the source of truth for
// the carcasses included in this independent report.
func CorrelatePricesForAllLots(trace model.TrasabilitateReport, price model.PriceReport) (model.PriceResultReport, error) {
	if len(trace.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport trasabilitate fara linii")
	}
	if len(price.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport pret fara linii")
	}
	targetDay, err := parseReportDate(price.DataStocului)
	if err != nil {
		return model.PriceResultReport{}, fmt.Errorf("Data raportului invalida %q: %w", price.DataStocului, err)
	}
	lines := make([]model.TrasabilitateLine, 0, len(trace.Lines))
	for index, line := range trace.Lines {
		day, err := validatedTraceDate(line, index)
		if err != nil {
			return model.PriceResultReport{}, err
		}
		line.DataAbat = day.Format("02/01/2006")
		lines = append(lines, line)
	}
	return correlateSelectedPrices(trace, price, targetDay, lines)
}

// CorrelatePricesForLots builds the price report from the LOTs present in the
// active transfers. The report date labels the transfer batch; slaughter dates
// may legitimately be earlier and remain attached to the traceability rows.
func CorrelatePricesForLots(trace model.TrasabilitateReport, price model.PriceReport, lots []string) (model.PriceResultReport, error) {
	if len(trace.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport trasabilitate fara linii")
	}
	if len(price.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("raport pret fara linii")
	}
	targetDay, err := parseReportDate(price.DataStocului)
	if err != nil {
		return model.PriceResultReport{}, fmt.Errorf("Data raportului invalida %q: %w", price.DataStocului, err)
	}
	requested := make(map[string]bool, len(lots))
	for _, lot := range lots {
		lot = strings.TrimSpace(lot)
		if lot != "" {
			requested[lot] = true
		}
	}
	if len(requested) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("transferurile nu contin LOT-uri")
	}
	var lines []model.TrasabilitateLine
	for index, line := range trace.Lines {
		if !requested[line.Lot] {
			continue
		}
		day, err := validatedTraceDate(line, index)
		if err != nil {
			return model.PriceResultReport{}, err
		}
		line.DataAbat = day.Format("02/01/2006")
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("trasabilitatea nu contine niciun LOT din transferurile pentru data %s", targetDay.Format("02/01/2006"))
	}
	return correlateSelectedPrices(trace, price, targetDay, lines)
}

func correlateSelectedPrices(trace model.TrasabilitateReport, price model.PriceReport, targetDay time.Time, lines []model.TrasabilitateLine) (model.PriceResultReport, error) {
	priceByLot := make(map[string]float64, len(price.Lines))
	for _, line := range price.Lines {
		if existing, ok := priceByLot[line.Lot]; ok && math.Abs(existing-line.CostNormalized) > 0.0005 {
			return model.PriceResultReport{}, fmt.Errorf("LOT pret ambiguu %s: %.4f si %.4f", line.Lot, existing, line.CostNormalized)
		}
		priceByLot[line.Lot] = line.CostNormalized
	}

	result := model.PriceResultReport{Trace: trace, Price: price}
	summary := model.PriceDaySummary{DataAbat: targetDay.Format("02/01/2006")}
	for _, entry := range lines {
		pret, ok := priceByLot[entry.Lot]
		if !ok {
			continue
		}
		resultLine := model.PriceResultLine{TrasabilitateLine: entry, Status: "OK"}
		pretCopy := pret
		valoare := entry.KgReala * pret
		resultLine.PretLeiKg = &pretCopy
		resultLine.Valoare = &valoare
		summary.EvaluatedCount++
		summary.EvaluatedKg += entry.KgReala
		summary.TotalValue += valoare
		summary.TotalCarcase++
		summary.TotalKg += entry.KgReala
		summary.Lines = append(summary.Lines, resultLine)
		result.Lines = append(result.Lines, resultLine)
	}
	if len(result.Lines) == 0 {
		return model.PriceResultReport{}, fmt.Errorf("nu exista LOT-uri comune pentru data %s intre trasabilitate si raportul de pret", targetDay.Format("02/01/2006"))
	}
	if summary.EvaluatedCount > 0 {
		summary.AverageWeight = summary.EvaluatedKg / float64(summary.EvaluatedCount)
	}
	if summary.EvaluatedKg > 0 {
		summary.WeightedPrice = summary.TotalValue / summary.EvaluatedKg
	}
	result.TotalCarcase = summary.TotalCarcase
	result.Evaluated = summary.EvaluatedCount
	result.Missing = summary.MissingPriceCount
	result.TotalKg = summary.TotalKg
	result.EvaluatedKg = summary.EvaluatedKg
	result.TotalValue = summary.TotalValue
	result.Days = append(result.Days, summary)
	return result, nil
}

func validatedTraceDate(line model.TrasabilitateLine, index int) (time.Time, error) {
	if strings.TrimSpace(line.DataAbat) == "" {
		return time.Time{}, fmt.Errorf("trasabilitate linia %d fara Data abatorizarii", index+1)
	}
	day, err := parseReportDate(line.DataAbat)
	if err != nil {
		return time.Time{}, fmt.Errorf("trasabilitate linia %d are data invalida %q: %w", index+1, line.DataAbat, err)
	}
	return day, nil
}

// CorrelateTransferPrices enriches every transfer line with traceability and,
// independently, with the price found for the same LOT. Transfer lines are
// never removed when a traceability or price match is missing.
func CorrelateTransferPrices(transfer model.TransferReport, trace model.TrasabilitateReport, price model.PriceReport) (model.ResultReport, error) {
	result, err := Correlate(transfer, trace)
	if err != nil {
		return model.ResultReport{}, err
	}
	if len(price.Lines) == 0 {
		return model.ResultReport{}, fmt.Errorf("raport pret fara linii")
	}
	if _, err := parseReportDate(price.DataStocului); err != nil {
		return model.ResultReport{}, fmt.Errorf("Data stocului invalida %q: %w", price.DataStocului, err)
	}

	priceByLot := make(map[string]float64, len(price.Lines))
	for _, line := range price.Lines {
		if existing, ok := priceByLot[line.Lot]; ok && math.Abs(existing-line.CostNormalized) > 0.0005 {
			return model.ResultReport{}, fmt.Errorf("LOT pret ambiguu %s: %.4f si %.4f", line.Lot, existing, line.CostNormalized)
		}
		priceByLot[line.Lot] = line.CostNormalized
	}

	result.Price = price
	for blockIndex := range result.Blocks {
		block := &result.Blocks[blockIndex]
		for lineIndex := range block.Lines {
			line := &block.Lines[lineIndex]
			pret, ok := priceByLot[line.Lot]
			if !ok {
				line.PriceStatus = "FARA PRET"
				block.MissingPrice++
				result.MissingPrice++
				continue
			}
			pretCopy := pret
			valoare := line.KgTransfer * pret
			line.PretLeiKg = &pretCopy
			line.Valoare = &valoare
			line.PriceStatus = "OK"
			block.PricedCount++
			block.PricedKg += line.KgTransfer
			block.TotalValue += valoare
			result.PricedCount++
			result.PricedKg += line.KgTransfer
			result.TotalValue += valoare
		}
	}
	return result, nil
}

func parseReportDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"02/01/2006", "02/01/06"} {
		if t, err := time.Parse(layout, raw); err == nil {
			if t.Year() < 100 {
				t = t.AddDate(2000, 0, 0)
			}
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("format asteptat DD/MM/YYYY sau DD/MM/YY")
}

func sameDay(left, right time.Time) bool {
	ly, lm, ld := left.Date()
	ry, rm, rd := right.Date()
	return ly == ry && lm == rm && ld == rd
}
