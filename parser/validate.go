package parser

import (
	"fmt"
	"math"
	"strings"
	"time"

	"vif_watcher/model"
)

func ValidateTransfer(report model.TransferReport) error {
	if len(report.Blocks) == 0 || report.LineCount() == 0 {
		return fmt.Errorf("raport transfer fara linii")
	}
	if report.OriginalRows > 0 {
		rowDifference := report.OriginalRows - report.LineCount()
		if rowDifference < 0 {
			rowDifference = -rowDifference
		}
		if rowDifference > 9 {
			return fmt.Errorf("transfer incomplet: PDF-ul declara %d linii, dar au fost extrase %d (diferenta %d, limita 9)", report.OriginalRows, report.LineCount(), rowDifference)
		}
	}
	if err := validDateRange(report.DataInceput, report.DataSfarsit); err != nil {
		return err
	}

	var totalKg, totalBuc float64
	for blockIndex, block := range report.Blocks {
		if len(block.Lines) == 0 {
			return fmt.Errorf("blocul transfer %d nu contine linii", blockIndex+1)
		}
		var blockKg, blockBuc float64
		for lineIndex, line := range block.Lines {
			prefix := fmt.Sprintf("bloc %d, linie %d", blockIndex+1, lineIndex+1)
			if !isArticleToken(line.Articol) || line.Denumire == "" {
				return fmt.Errorf("%s: articol sau denumire invalida", prefix)
			}
			if !isLot(line.Lot) || !isSamcom(line.LotSamcom) {
				return fmt.Errorf("%s: LOT sau LOT SAMCOM invalid", prefix)
			}
			if !finiteNonNegative(line.KgTransfer) || !finiteNonNegative(line.BucTransfer) {
				return fmt.Errorf("%s: cantitate invalida", prefix)
			}
			blockKg += line.KgTransfer
			blockBuc += line.BucTransfer
		}
		if !almostEqual(blockKg, block.TotalKg) || !almostEqual(blockBuc, block.TotalBuc) {
			return fmt.Errorf("blocul %d are totaluri interne inconsistente", blockIndex+1)
		}
		totalKg += blockKg
		totalBuc += blockBuc
	}
	if !almostEqual(totalKg, report.TotalKg) || !almostEqual(totalBuc, report.TotalBuc) {
		return fmt.Errorf("raportul transfer are totaluri interne inconsistente")
	}
	return nil
}

func ValidateTrasabilitate(report model.TrasabilitateReport) error {
	if len(report.Lines) == 0 {
		return fmt.Errorf("raport trasabilitate fara linii")
	}
	for i, line := range report.Lines {
		if line.NrAbator <= 0 || !isLot(line.Lot) || !isSamcom(line.LotSamcom) || !finiteNonNegative(line.KgReala) {
			return fmt.Errorf("trasabilitate linia %d contine date invalide", i+1)
		}
		if !isPlainInt(line.Varsta) || strings.TrimSpace(line.Rasa) == "" || strings.TrimSpace(line.NrMatricol) == "" || strings.TrimSpace(line.Clasificare) == "" {
			return fmt.Errorf("trasabilitate linia %d nu contine toate datele extinse", i+1)
		}
		if line.Sex != "M" && line.Sex != "F" {
			return fmt.Errorf("trasabilitate linia %d contine sex invalid %q", i+1, line.Sex)
		}
	}
	return nil
}

func validDateRange(start, end string) error {
	if start == "" || end == "" {
		return fmt.Errorf("intervalul transferului lipseste")
	}
	startTime, err := time.Parse("02/01/2006", start)
	if err != nil {
		return fmt.Errorf("data de inceput invalida: %s", start)
	}
	endTime, err := time.Parse("02/01/2006", end)
	if err != nil {
		return fmt.Errorf("data de sfarsit invalida: %s", end)
	}
	if endTime.Before(startTime) {
		return fmt.Errorf("interval transfer inversat: %s -> %s", start, end)
	}
	return nil
}

func finiteNonNegative(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= 0.0005
}
