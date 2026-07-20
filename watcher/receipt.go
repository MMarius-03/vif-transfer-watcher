package watcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vif_watcher/model"
	"vif_watcher/parser"
	"vif_watcher/reporter"
)

type receipt struct {
	Fingerprint string `json:"fingerprint"`
	SourceName  string `json:"source_name"`
	OutputPath  string `json:"output_path"`
	CreatedAt   string `json:"created_at"`
}

func reserveOutput(transferPath, stateRoot, outputDir string, result model.ResultReport) (receipt, string, bool, error) {
	fingerprint, err := fingerprintFile(transferPath)
	if err != nil {
		return receipt{}, "", false, err
	}
	stateDir := filepath.Join(stateRoot, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return receipt{}, "", false, err
	}
	receiptPath := filepath.Join(stateDir, fingerprint+".json")
	if existing, err := readReceipt(receiptPath); err == nil {
		if reporter.ValidatePDF(existing.OutputPath, result) == nil {
			return existing, receiptPath, true, nil
		}
		if _, statErr := os.Stat(existing.OutputPath); os.IsNotExist(statErr) {
			return existing, receiptPath, false, nil
		}
		// Never overwrite an unrelated or damaged file that happens to occupy
		// a path reserved before a crash.
		existing.OutputPath = reporter.NextOutputPath(result.Transfer, outputDir)
		if err := writeReceiptAtomic(receiptPath, existing); err != nil {
			return receipt{}, "", false, err
		}
		return existing, receiptPath, false, nil
	} else if !os.IsNotExist(err) {
		quarantine := receiptPath + ".invalid-" + time.Now().Format("20060102_150405")
		if renameErr := os.Rename(receiptPath, quarantine); renameErr != nil {
			return receipt{}, "", false, fmt.Errorf("bon de procesare invalid %s (%v), nu poate fi izolat: %w", receiptPath, err, renameErr)
		}
	}

	created := receipt{
		Fingerprint: fingerprint,
		SourceName:  filepath.Base(transferPath),
		OutputPath:  reporter.NextOutputPath(result.Transfer, outputDir),
		CreatedAt:   time.Now().Format(time.RFC3339),
	}
	if err := writeReceiptAtomic(receiptPath, created); err != nil {
		return receipt{}, "", false, err
	}
	return created, receiptPath, false, nil
}

func readReceipt(path string) (receipt, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return receipt{}, err
	}
	var value receipt
	if err := json.Unmarshal(raw, &value); err != nil {
		return receipt{}, err
	}
	if value.Fingerprint == "" || value.OutputPath == "" {
		return receipt{}, fmt.Errorf("campuri obligatorii lipsa")
	}
	return value, nil
}

func writeReceiptAtomic(path string, value receipt) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vif-state-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return replaceFile(tmpPath, path)
}

func completedReceiptOutput(transferPath, stateRoot string, maxPDFBytes int64) (string, bool, error) {
	fingerprint, err := fingerprintFile(transferPath)
	if err != nil {
		return "", false, err
	}
	receiptPath := filepath.Join(stateRoot, ".vif-state", fingerprint+".json")
	value, err := readReceipt(receiptPath)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if err := validatePDFEnvelope(value.OutputPath, maxPDFBytes); err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	text, err := parser.ExtractText(value.OutputPath)
	if err != nil {
		return "", false, err
	}
	if !strings.Contains(text, "TOTAL GENERAL") || !strings.Contains(text, "Nr. Abatorizare") {
		return "", false, fmt.Errorf("raportul rezervat nu contine marcajele VIF obligatorii: %s", value.OutputPath)
	}
	return value.OutputPath, true, nil
}
