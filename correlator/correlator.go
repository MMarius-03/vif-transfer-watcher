package correlator

import (
	"fmt"

	"vif_watcher/model"
)

func Correlate(transfer model.TransferReport, trasa model.TrasabilitateReport) (model.ResultReport, error) {
	trasaByLot := make(map[string]model.TrasabilitateLine, len(trasa.Lines))
	for _, line := range trasa.Lines {
		if line.Lot == "" {
			continue
		}
		if existing, ok := trasaByLot[line.Lot]; ok {
			if existing.NrAbator != line.NrAbator || existing.LotSamcom != line.LotSamcom {
				return model.ResultReport{}, fmt.Errorf("LOT ambiguu %s in trasabilitate: Nr. Abat. %d/%d, LOT SAMCOM %s/%s",
					line.Lot, existing.NrAbator, line.NrAbator, existing.LotSamcom, line.LotSamcom)
			}
			continue
		}
		trasaByLot[line.Lot] = line
	}

	result := model.ResultReport{Transfer: transfer}
	for _, block := range transfer.Blocks {
		resultBlock := model.ResultBlock{
			DataTransfer: block.DataTransfer,
			OraTransfer:  block.OraTransfer,
			TipTransfer:  block.TipTransfer,
			Responsabil:  block.Responsabil,
		}
		for _, tr := range block.Lines {
			line := model.ResultLine{
				TransferLine: tr,
				Status:       "LIPSA",
			}
			if ta, ok := trasaByLot[tr.Lot]; ok {
				line.NrAbator = ta.NrAbator
				line.DataAbat = ta.DataAbat
				line.Categorie = ta.Categorie
				line.Status = "OK"
				resultBlock.OKCount++
				result.OKCount++
			} else {
				resultBlock.MissingCount++
				result.MissingCount++
			}
			resultBlock.TotalKg += tr.KgTransfer
			resultBlock.TotalBuc += tr.BucTransfer
			result.TotalKg += tr.KgTransfer
			result.TotalBuc += tr.BucTransfer
			resultBlock.Lines = append(resultBlock.Lines, line)
		}
		result.Blocks = append(result.Blocks, resultBlock)
	}
	return result, nil
}
