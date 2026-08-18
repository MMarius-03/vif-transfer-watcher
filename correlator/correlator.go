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
			if !sameTrasabilitateIdentity(existing, line) {
				return model.ResultReport{}, fmt.Errorf("LOT ambiguu %s in trasabilitate: date diferite pentru acelasi LOT", line.Lot)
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
				line.Varsta = ta.Varsta
				line.Rasa = ta.Rasa
				line.NrMatricol = ta.NrMatricol
				line.Clasificare = ta.Clasificare
				line.Sex = ta.Sex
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

func sameTrasabilitateIdentity(left, right model.TrasabilitateLine) bool {
	return left.NrAbator == right.NrAbator &&
		left.LotSamcom == right.LotSamcom &&
		left.Varsta == right.Varsta &&
		left.Rasa == right.Rasa &&
		left.NrMatricol == right.NrMatricol &&
		left.Clasificare == right.Clasificare &&
		left.Sex == right.Sex &&
		left.KgReala == right.KgReala &&
		left.Categorie == right.Categorie &&
		left.DataAbat == right.DataAbat
}
