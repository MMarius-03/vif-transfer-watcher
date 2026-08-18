package watcher

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"vif_watcher/model"
	"vif_watcher/reporter"
)

func reservePriceOutput(trasaPath string, pricePaths []string, stateRoot, outputDir string, result model.PriceResultReport) (receipt, string, bool, error) {
	fingerprint, err := fingerprintPriceSetForDate(trasaPath, pricePaths, result.Price.DataStocului)
	if err != nil {
		return receipt{}, "", false, err
	}
	stateDir := filepath.Join(stateRoot, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return receipt{}, "", false, err
	}
	receiptPath := filepath.Join(stateDir, "price_"+fingerprint+".json")
	if existing, err := readReceipt(receiptPath); err == nil {
		if reporter.ValidatePricePDF(existing.OutputPath, result) == nil {
			return existing, receiptPath, true, nil
		}
		if _, statErr := os.Stat(existing.OutputPath); os.IsNotExist(statErr) {
			return existing, receiptPath, false, nil
		}
		existing.OutputPath = reporter.NextPriceOutputPath(result, outputDir)
		if err := writeReceiptAtomic(receiptPath, existing); err != nil {
			return receipt{}, "", false, err
		}
		return existing, receiptPath, false, nil
	} else if !os.IsNotExist(err) {
		quarantine := receiptPath + ".invalid-" + time.Now().Format("20060102_150405")
		if renameErr := os.Rename(receiptPath, quarantine); renameErr != nil {
			return receipt{}, "", false, fmt.Errorf("bon de procesare preturi invalid %s (%v), nu poate fi izolat: %w", receiptPath, err, renameErr)
		}
	}

	created := receipt{
		Fingerprint: fingerprint,
		SourceName:  filepath.Base(trasaPath) + " + " + priceSourceNames(pricePaths),
		OutputPath:  reporter.NextPriceOutputPath(result, outputDir),
		CreatedAt:   time.Now().Format(time.RFC3339),
	}
	if err := writeReceiptAtomic(receiptPath, created); err != nil {
		return receipt{}, "", false, err
	}
	return created, receiptPath, false, nil
}

func fingerprintPriceSet(trasaPath string, pricePaths []string) (string, error) {
	if len(pricePaths) == 0 {
		return "", fmt.Errorf("set de preturi gol")
	}
	trasaFingerprint, err := fingerprintFile(trasaPath)
	if err != nil {
		return "", err
	}
	var priceFingerprints []string
	for _, pricePath := range pricePaths {
		priceFingerprint, err := fingerprintFile(pricePath)
		if err != nil {
			return "", err
		}
		priceFingerprints = append(priceFingerprints, priceFingerprint)
	}
	sort.Strings(priceFingerprints)
	hash := sha256.New()
	_, _ = hash.Write([]byte("price-set-v2\x00"))
	_, _ = hash.Write([]byte(trasaFingerprint))
	for _, fingerprint := range priceFingerprints {
		_, _ = hash.Write([]byte("\x00"))
		_, _ = hash.Write([]byte(fingerprint))
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func fingerprintPriceSetForDate(trasaPath string, pricePaths []string, targetDate string) (string, error) {
	base, err := fingerprintPriceSet(trasaPath, pricePaths)
	if err != nil {
		return "", err
	}
	day, err := time.Parse("02/01/2006", strings.TrimSpace(targetDate))
	if err != nil {
		return "", fmt.Errorf("data tinta invalida pentru starea raportului %q", targetDate)
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte("price-set-date-v1\x00"))
	_, _ = hash.Write([]byte(base))
	_, _ = hash.Write([]byte("\x00"))
	_, _ = hash.Write([]byte(day.Format("02/01/2006")))
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func priceSourceNames(paths []string) string {
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		names = append(names, filepath.Base(path))
	}
	sort.Strings(names)
	return strings.Join(names, " + ")
}
