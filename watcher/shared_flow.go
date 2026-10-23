package watcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"vif_watcher/correlator"
	"vif_watcher/model"
	"vif_watcher/parser"
	"vif_watcher/reporter"
)

type parsedTransfer struct {
	path   string
	report model.TransferReport
	result model.ResultReport
}

func (w *Watcher) ProcessSharedAvailable(opts ProcessOptions) ([]string, error) {
	lockKey := w.cfg.InputFolder + "|" + w.cfg.TraceInputFolder + "|" + w.cfg.PriceInputFolder
	lock, acquired, err := tryAcquireProcessingLock(lockKey)
	if err != nil {
		return nil, fmt.Errorf("nu pot obtine blocarea setului comun: %w", err)
	}
	if !acquired {
		w.log.Infof("Alta instanta proceseaza deja setul comun; ciclul curent este omis")
		return nil, nil
	}
	defer lock.release()

	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	if err := w.recoverSharedArchives(); err != nil {
		return nil, fmt.Errorf("reluarea arhivarii a esuat: %w", err)
	}
	transfers, transferErr := w.scanSharedRole(w.cfg.InputFolder, model.TypeTransfer, "transfer", opts)
	traces, traceErr := w.scanSharedRole(w.cfg.TraceInputFolder, model.TypeTrasabilitate, "trasabilitate", opts)
	prices, priceErr := w.scanSharedRole(w.cfg.PriceInputFolder, model.TypePret, "pret", opts)
	scanErr := errors.Join(transferErr, traceErr, priceErr)
	if scanErr != nil {
		return nil, scanErr
	}

	if len(traces) == 0 || len(prices) == 0 {
		if len(traces) == 0 {
			w.log.Infof("Astept RAPTRAS2 in %s", w.cfg.TraceInputFolder)
		}
		if len(prices) == 0 {
			w.log.Infof("Astept raport de pret STVACTAA sau VITA3 in %s", w.cfg.PriceInputFolder)
		}
		return nil, scanErr
	}
	if len(traces) != 1 {
		ambiguous := fmt.Errorf("set ambiguu: %d RAPTRAS2; astept exact unul", len(traces))
		w.log.Errorf("%v", ambiguous)
		return nil, errors.Join(scanErr, ambiguous)
	}
	if len(transfers) == 0 {
		w.log.Infof("Astept MVTRMUL1 in %s pentru procesarea rapoartelor de transfer", w.cfg.InputFolder)
		return nil, nil
	}

	outputs, processErr := w.processSharedSet(transfers, traces[0], prices, opts.MoveFiles, true, true)
	return outputs, processErr
}

func (w *Watcher) scanSharedRole(folder string, expected model.FileType, label string, opts ProcessOptions) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var paths []string
	var errs []error
	now := time.Now()
	present := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			continue
		}
		path := filepath.Join(folder, entry.Name())
		present[path] = true
		info, err := entry.Info()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !w.isStable(path, info, now, opts.IgnoreStability) {
			continue
		}
		if err := validatePDFEnvelope(path, int64(w.cfg.MaxPDFSizeMB)*1024*1024); err != nil {
			wrapped := fmt.Errorf("PDF %s invalid %s: %w", label, path, err)
			w.log.Errorf("%v; fisierul ramane pe loc", wrapped)
			errs = append(errs, wrapped)
			continue
		}
		fileType, err := parser.ClassifyPDF(path)
		if err != nil {
			wrapped := fmt.Errorf("nu pot clasifica PDF %s %s: %w", label, path, err)
			w.log.Errorf("%v; fisierul ramane pe loc", wrapped)
			errs = append(errs, wrapped)
			continue
		}
		if fileType != expected {
			wrapped := fmt.Errorf("fisier gresit in folderul %s: %s este %s, astept %s", label, filepath.Base(path), fileType.String(), expected.String())
			w.log.Errorf("%v", wrapped)
			errs = append(errs, wrapped)
			continue
		}
		paths = append(paths, path)
	}
	w.cleanupObservations(folder, present)
	sort.Strings(paths)
	return paths, errors.Join(errs...)
}

func (w *Watcher) ProcessTransferPriceFiles(transfers []string, tracePath string, pricePaths []string) ([]string, error) {
	lockKey := w.cfg.InputFolder + "|manual-transfer-price"
	lock, acquired, err := tryAcquireProcessingLock(lockKey)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("alta instanta proceseaza deja rapoarte de transfer")
	}
	defer lock.release()
	return w.processSharedSet(transfers, tracePath, pricePaths, false, false, true)
}

func (w *Watcher) ProcessPriceCatalogFiles(tracePath string, pricePaths []string) ([]string, error) {
	return w.ProcessPriceCatalogFilesWithTransfers(tracePath, pricePaths, nil)
}

func (w *Watcher) ProcessPriceCatalogFilesWithTransfers(tracePath string, pricePaths, transferPaths []string) ([]string, error) {
	lockKey := w.cfg.PriceInputFolder + "|manual-price-catalog"
	lock, acquired, err := tryAcquireProcessingLock(lockKey)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("alta instanta proceseaza deja raportul de pret")
	}
	defer lock.release()
	targetDate, err := w.latestPriceDateFromTransfers(transferPaths)
	if err != nil {
		return nil, err
	}
	return w.processIndependentPriceSetForDate(tracePath, pricePaths, targetDate)
}

func (w *Watcher) processSharedSet(transferPaths []string, tracePath string, pricePaths []string, moveFiles, generatePrice, generateTransfers bool) ([]string, error) {
	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	if len(transferPaths) == 0 {
		return nil, fmt.Errorf("lipseste raportul de transfer necesar pentru stabilirea datei ambelor rapoarte")
	}

	parsed, parseErrs := w.parseSharedTransfers(transferPaths)
	if err := errors.Join(parseErrs...); err != nil {
		return nil, err
	}
	targetDate, err := sharedTransferTargetDate(parsed)
	if err != nil {
		return nil, err
	}
	w.log.Infof("Data transferurilor a fost stabilita din transfer: %s", targetDate)

	var state *sharedBatchStateRef
	if moveFiles {
		state, err = loadSharedBatchState(tracePath, pricePaths, targetDate, w.cfg.ProcessedFolder)
		if err != nil {
			return nil, err
		}
		if state.canSkipUnchangedIncompleteBatch(transferPaths, w.cfg.RequiredTransferTypes) {
			w.log.Infof("Set neschimbat; iesirile sunt validate, astept transferurile: %s", strings.Join(state.pending(w.cfg.RequiredTransferTypes), ", "))
			return state.existingOutputs(), nil
		}
	}
	trace, err := readStableTrace(tracePath)
	if err != nil {
		return nil, err
	}
	price, err := readStablePrices(pricePaths)
	if err != nil {
		return nil, err
	}

	if generateTransfers {
		for index := range parsed {
			result, correlateErr := correlator.CorrelateTransferPrices(parsed[index].report, trace, price)
			if correlateErr != nil {
				parseErrs = append(parseErrs, fmt.Errorf("corelare %s pentru data %s: %w", filepath.Base(parsed[index].path), targetDate, correlateErr))
				continue
			}
			parsed[index].result = result
		}
		if err := errors.Join(parseErrs...); err != nil {
			return nil, err
		}
	}

	gen := reporter.New()
	var outputs []string
	var processErrs []error
	if generatePrice {
		// The independent Trasabilitate + pret report is keyed by the latest
		// slaughter day in RAPTRAS2. A transfer date is a movement date and may
		// be later than the slaughter date of the LOTs, so it must not filter
		// this report.
		priceDate, priceDateErr := latestTraceDate(trace)
		if priceDateErr != nil {
			return nil, priceDateErr
		}
		priceForTrace := price
		priceForTrace.DataStocului = priceDate
		w.log.Infof("Data Trasabilitate + pret a fost stabilita din trasabilitate: %s", priceDate)
		priceResult, priceResultErr := correlator.CorrelatePrices(trace, priceForTrace)
		if priceResultErr != nil {
			return nil, fmt.Errorf("raport Trasabilitate + pret pentru data sacrificarii %s: %w", priceDate, priceResultErr)
		}
		var output string
		if moveFiles {
			reservation, _, duplicate, reserveErr := reservePriceOutput(tracePath, pricePaths, w.cfg.ProcessedFolder, w.cfg.OutputFolder, priceResult)
			if reserveErr != nil {
				return nil, reserveErr
			}
			output = reservation.OutputPath
			if duplicate {
				w.log.Infof("Raportul Trasabilitate + pret exista deja: %s", output)
			} else if _, err := gen.GeneratePriceTo(priceResult, output); err != nil {
				return nil, err
			}
			if err := state.markPriceOutput(output); err != nil {
				return nil, err
			}
			if err := saveSharedBatchState(state); err != nil {
				return nil, err
			}
		} else {
			output, err = gen.GeneratePrice(priceResult, w.cfg.OutputFolder)
			if err != nil {
				return nil, err
			}
		}
		outputs = append(outputs, output)
		w.log.Infof("PDF Trasabilitate + pret disponibil: %s", output)
	}

	if generateTransfers {
		for _, transfer := range parsed {
			var output string
			if moveFiles {
				reservation, duplicate, reserveErr := reserveTransferPriceOutput(transfer.path, tracePath, pricePaths, w.cfg.ProcessedFolder, w.cfg.OutputFolder, transfer.result)
				if reserveErr != nil {
					processErrs = append(processErrs, reserveErr)
					continue
				}
				output = reservation.OutputPath
				if duplicate {
					w.log.Infof("Raportul transfer cu pret exista deja: %s", output)
				} else if _, err := gen.GenerateTransferPriceTo(transfer.result, output); err != nil {
					processErrs = append(processErrs, err)
					continue
				}
				transferFingerprint, fingerprintErr := fingerprintFile(transfer.path)
				if fingerprintErr != nil {
					processErrs = append(processErrs, fingerprintErr)
					continue
				}
				if err := state.markTransferOutput(transfer.report.TipCod, output, transferFingerprint); err != nil {
					processErrs = append(processErrs, err)
					continue
				}
				if err := saveSharedBatchState(state); err != nil {
					processErrs = append(processErrs, err)
					continue
				}
			} else {
				var err error
				output, err = gen.GenerateTransferPrice(transfer.result, w.cfg.OutputFolder)
				if err != nil {
					processErrs = append(processErrs, err)
					continue
				}
			}
			outputs = append(outputs, output)
			w.log.Infof("PDF Transfer + trasabilitate + pret disponibil: %s", output)
		}
	}

	if moveFiles && len(processErrs) == 0 {
		if state.complete(w.cfg.RequiredTransferTypes) {
			allSources := append([]string{}, transferPaths...)
			allSources = append(allSources, tracePath)
			allSources = append(allSources, pricePaths...)
			if err := w.archiveSharedBatch(allSources, state); err != nil {
				processErrs = append(processErrs, err)
			}
		} else {
			w.log.Infof("Sursele raman in foldere; astept transferurile: %s", strings.Join(state.pending(w.cfg.RequiredTransferTypes), ", "))
		}
	}
	return outputs, errors.Join(processErrs...)
}

func sharedTransferLots(transfers []parsedTransfer) []string {
	seen := map[string]bool{}
	var lots []string
	for _, transfer := range transfers {
		for _, block := range transfer.report.Blocks {
			for _, line := range block.Lines {
				lot := strings.TrimSpace(line.Lot)
				if lot == "" || seen[lot] {
					continue
				}
				seen[lot] = true
				lots = append(lots, lot)
			}
		}
	}
	sort.Strings(lots)
	return lots
}

func (w *Watcher) parseSharedTransfers(paths []string) ([]parsedTransfer, []error) {
	var parsed []parsedTransfer
	var errs []error
	seenTypes := map[string]string{}
	for _, path := range paths {
		before, err := readFileVersion(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		transfer, parseErr := parser.ParseTransferPDF(path)
		unchanged, versionErr := sameFileVersion(path, before)
		if versionErr != nil || !unchanged {
			errs = append(errs, fmt.Errorf("transferul s-a modificat in timpul citirii: %s", path))
			continue
		}
		if parseErr != nil {
			errs = append(errs, fmt.Errorf("transfer %s: %w", filepath.Base(path), parseErr))
			continue
		}
		if transfer.OriginalRows > 0 && transfer.OriginalRows != transfer.LineCount() {
			w.log.Warnf("Transfer %s: PDF-ul declara %d linii, au fost extrase %d; continui cu liniile extrase", filepath.Base(path), transfer.OriginalRows, transfer.LineCount())
		}
		typeCode := normalizeTransferType(transfer.TipCod)
		if previous, ok := seenTypes[typeCode]; ok {
			errs = append(errs, fmt.Errorf("doua transferuri active de tip %s: %s si %s", typeCode, filepath.Base(previous), filepath.Base(path)))
			continue
		}
		seenTypes[typeCode] = path
		parsed = append(parsed, parsedTransfer{path: path, report: transfer})
	}
	return parsed, errs
}

func sharedTransferTargetDate(transfers []parsedTransfer) (string, error) {
	if len(transfers) == 0 {
		return "", fmt.Errorf("nu exista transfer pentru stabilirea datei rapoartelor")
	}
	var target string
	var targetSource string
	for _, transfer := range transfers {
		raw := strings.TrimSpace(transfer.report.DataSfarsit)
		if raw == "" {
			raw = strings.TrimSpace(transfer.report.DataInceput)
		}
		day, err := time.Parse("02/01/2006", raw)
		if err != nil {
			return "", fmt.Errorf("transfer %s are data finala invalida %q", filepath.Base(transfer.path), raw)
		}
		normalized := day.Format("02/01/2006")
		if target == "" {
			target = normalized
			targetSource = filepath.Base(transfer.path)
			continue
		}
		if normalized != target {
			return "", fmt.Errorf("transferurile active au date diferite: %s are %s, iar %s are %s; nu s-a generat niciun raport", targetSource, target, filepath.Base(transfer.path), normalized)
		}
	}
	return target, nil
}

func readStableTrace(path string) (model.TrasabilitateReport, error) {
	before, err := readFileVersion(path)
	if err != nil {
		return model.TrasabilitateReport{}, err
	}
	report, parseErr := parser.ParseTrasabilitatePDF(path)
	unchanged, versionErr := sameFileVersion(path, before)
	if versionErr != nil || !unchanged {
		return model.TrasabilitateReport{}, fmt.Errorf("RAPTRAS2 s-a modificat in timpul citirii: %s", path)
	}
	if parseErr != nil {
		return model.TrasabilitateReport{}, parseErr
	}
	return report, nil
}

func readStablePrices(paths []string) (model.PriceReport, error) {
	if len(paths) == 0 {
		return model.PriceReport{}, fmt.Errorf("nu exista rapoarte de pret")
	}
	reports := make([]model.PriceReport, 0, len(paths))
	for _, path := range paths {
		before, err := readFileVersion(path)
		if err != nil {
			return model.PriceReport{}, err
		}
		report, parseErr := parser.ParsePricePDF(path)
		unchanged, versionErr := sameFileVersion(path, before)
		if versionErr != nil || !unchanged {
			return model.PriceReport{}, fmt.Errorf("raportul de pret s-a modificat in timpul citirii: %s", path)
		}
		if parseErr != nil {
			return model.PriceReport{}, fmt.Errorf("raport pret %s: %w", filepath.Base(path), parseErr)
		}
		reports = append(reports, report)
	}
	return parser.MergePriceReports(reports...)
}
