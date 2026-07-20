package parser

import (
	"path/filepath"
	"strings"

	"vif_watcher/model"
)

func ClassifyPDF(path string) (model.FileType, error) {
	name := strings.ToUpper(filepath.Base(path))
	if containsAny(name, "MVTRMUL1", "TRANSFER") {
		return model.TypeTransfer, nil
	}
	if containsAny(name, "RAPTRAS2", "TRASABILITATE", "TRASAB", "NR ABATOR") {
		return model.TypeTrasabilitate, nil
	}

	preview, err := ReadPDFPreview(path, 1000)
	if err != nil {
		return model.TypeUnknown, err
	}
	preview = strings.ToUpper(preview)
	if strings.Contains(preview, "MVTRMUL1") || strings.Contains(preview, "MISCARI DE STOC MULTI SITE") {
		return model.TypeTransfer, nil
	}
	if strings.Contains(preview, "RAPTRAS2") || strings.Contains(preview, "REGISTRU DE TRASABILITATE") {
		return model.TypeTrasabilitate, nil
	}
	return model.TypeUnknown, nil
}

func containsAny(s string, patterns ...string) bool {
	for _, pattern := range patterns {
		if strings.Contains(s, strings.ToUpper(pattern)) {
			return true
		}
	}
	return false
}
