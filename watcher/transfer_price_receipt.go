package watcher

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"vif_watcher/model"
	"vif_watcher/reporter"
)

func reserveTransferPriceOutput(transferPath, tracePath string, pricePaths []string, stateRoot, outputDir string, result model.ResultReport) (receipt, bool, error) {
	fingerprint, err := fingerprintTransferPriceSet(transferPath, tracePath, pricePaths)
	if err != nil {
		return receipt{}, false, err
	}
	stateDir := filepath.Join(stateRoot, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return receipt{}, false, err
	}
	receiptPath := filepath.Join(stateDir, "transfer_price_"+fingerprint+".json")
	if existing, err := readReceipt(receiptPath); err == nil {
		if reporter.ValidateTransferPricePDF(existing.OutputPath, result) == nil {
			return existing, true, nil
		}
		if _, statErr := os.Stat(existing.OutputPath); !os.IsNotExist(statErr) {
			existing.OutputPath = reporter.NextTransferPriceOutputPath(result.Transfer, outputDir)
		}
		if err := writeReceiptAtomic(receiptPath, existing); err != nil {
			return receipt{}, false, err
		}
		return existing, false, nil
	} else if !os.IsNotExist(err) {
		quarantine := receiptPath + ".invalid-" + time.Now().Format("20060102_150405")
		if renameErr := os.Rename(receiptPath, quarantine); renameErr != nil {
			return receipt{}, false, fmt.Errorf("bon transfer cu pret invalid %s (%v): %w", receiptPath, err, renameErr)
		}
	}

	created := receipt{
		Fingerprint: fingerprint,
		SourceName:  filepath.Base(transferPath) + " + " + filepath.Base(tracePath) + " + " + priceSourceNames(pricePaths),
		OutputPath:  reporter.NextTransferPriceOutputPath(result.Transfer, outputDir),
		CreatedAt:   time.Now().Format(time.RFC3339),
	}
	if err := writeReceiptAtomic(receiptPath, created); err != nil {
		return receipt{}, false, err
	}
	return created, false, nil
}

func fingerprintTransferPriceSet(transferPath, tracePath string, pricePaths []string) (string, error) {
	transferFingerprint, err := fingerprintFile(transferPath)
	if err != nil {
		return "", err
	}
	pairFingerprint, err := fingerprintPriceSet(tracePath, pricePaths)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte("transfer-price-set\x00"))
	_, _ = hash.Write([]byte(transferFingerprint))
	_, _ = hash.Write([]byte("\x00"))
	_, _ = hash.Write([]byte(pairFingerprint))
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
