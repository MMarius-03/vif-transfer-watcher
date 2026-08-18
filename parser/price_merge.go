package parser

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"vif_watcher/model"
)

// MergePriceReports builds one exact-LOT catalog. Conflicting prices are
// rejected because silently choosing one would produce financially wrong data.
func MergePriceReports(reports ...model.PriceReport) (model.PriceReport, error) {
	if len(reports) == 0 {
		return model.PriceReport{}, fmt.Errorf("nu exista rapoarte de pret")
	}

	merged := model.PriceReport{Articol: "101136"}
	seenSources := map[string]bool{}
	byLot := map[string]model.PriceLine{}
	var starts, rangeEnds, targetDays []time.Time
	formats := map[string]bool{}

	for index, report := range reports {
		if len(report.Lines) == 0 {
			return model.PriceReport{}, fmt.Errorf("raportul de pret %d nu contine linii", index+1)
		}
		if report.Articol != "101136" {
			return model.PriceReport{}, fmt.Errorf("raportul de pret %d are articolul %q, astept 101136", index+1, report.Articol)
		}
		startRaw := report.DataInceput
		if startRaw == "" {
			startRaw = report.DataStocului
		}
		start, err := parseFullDate(startRaw)
		if err != nil {
			return model.PriceReport{}, fmt.Errorf("raportul de pret %d are data de inceput invalida %q", index+1, startRaw)
		}
		rangeEndRaw := report.DataSfarsit
		if rangeEndRaw == "" {
			rangeEndRaw = report.DataStocului
		}
		rangeEnd, err := parseFullDate(rangeEndRaw)
		if err != nil || rangeEnd.Before(start) {
			return model.PriceReport{}, fmt.Errorf("raportul de pret %d are data finala invalida %q", index+1, rangeEndRaw)
		}
		targetDay, err := parseFullDate(report.DataStocului)
		if err != nil || targetDay.Before(start) || targetDay.After(rangeEnd) {
			return model.PriceReport{}, fmt.Errorf("raportul de pret %d are data efectiva invalida %q", index+1, report.DataStocului)
		}
		starts = append(starts, start)
		rangeEnds = append(rangeEnds, rangeEnd)
		targetDays = append(targetDays, targetDay)
		formats[report.Format] = true
		merged.DeclaredRows += report.DeclaredRows

		sources := report.SourcePaths
		if len(sources) == 0 && report.SourcePath != "" {
			sources = []string{report.SourcePath}
		}
		for _, source := range sources {
			if source != "" && !seenSources[source] {
				seenSources[source] = true
				merged.SourcePaths = append(merged.SourcePaths, source)
			}
		}

		for _, line := range report.Lines {
			if existing, ok := byLot[line.Lot]; ok {
				if math.Abs(existing.CostNormalized-line.CostNormalized) > 0.0005 {
					return model.PriceReport{}, fmt.Errorf("LOT pret ambiguu %s intre rapoarte: %.4f si %.4f", line.Lot, existing.CostNormalized, line.CostNormalized)
				}
				continue
			}
			byLot[line.Lot] = line
		}
	}

	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	sort.Slice(rangeEnds, func(i, j int) bool { return rangeEnds[i].Before(rangeEnds[j]) })
	sort.Slice(targetDays, func(i, j int) bool { return targetDays[i].Before(targetDays[j]) })
	merged.DataInceput = starts[0].Format("02/01/2006")
	merged.DataSfarsit = rangeEnds[len(rangeEnds)-1].Format("02/01/2006")
	merged.DataStocului = targetDays[len(targetDays)-1].Format("02/01/2006")
	sort.Strings(merged.SourcePaths)
	if len(merged.SourcePaths) > 0 {
		merged.SourcePath = merged.SourcePaths[0]
	}
	var formatNames []string
	for format := range formats {
		if format != "" {
			formatNames = append(formatNames, format)
		}
	}
	sort.Strings(formatNames)
	merged.Format = strings.Join(formatNames, "+")

	var lots []string
	for lot := range byLot {
		lots = append(lots, lot)
	}
	sort.Strings(lots)
	for _, lot := range lots {
		merged.Lines = append(merged.Lines, byLot[lot])
	}
	return merged, nil
}
