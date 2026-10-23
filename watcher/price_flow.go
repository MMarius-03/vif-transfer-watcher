package watcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vif_watcher/correlator"
	"vif_watcher/model"
	"vif_watcher/parser"
	"vif_watcher/reporter"
)

func (w *Watcher) ProcessPricesAvailable(opts ProcessOptions) ([]string, error) {
	lock, acquired, err := tryAcquireProcessingLock(w.cfg.PriceInputFolder)
	if err != nil {
		return nil, fmt.Errorf("nu pot obtine blocarea procesarii preturilor: %w", err)
	}
	if !acquired {
		w.log.Infof("Alta instanta proceseaza deja folderul de preturi; ciclul curent este omis")
		return nil, nil
	}
	defer lock.release()
	return w.processPricesAvailable(opts)
}

func (w *Watcher) processPricesAvailable(opts ProcessOptions) ([]string, error) {
	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	trasas, traceErr := w.scanSharedRole(w.cfg.TraceInputFolder, model.TypeTrasabilitate, "trasabilitate", opts)
	prices, priceErr := w.scanSharedRole(w.cfg.PriceInputFolder, model.TypePret, "pret", opts)
	transfers, transferErr := w.scanSharedRole(w.cfg.InputFolder, model.TypeTransfer, "transfer", opts)
	scanErrors := []error{traceErr, priceErr, transferErr}

	if len(trasas) == 0 && len(prices) == 0 {
		return nil, errors.Join(scanErrors...)
	}
	if len(trasas) > 1 || len(prices) > 1 {
		err := fmt.Errorf("pereche preturi ambigua: %d trasabilitati si %d rapoarte pret; las fisierele pe loc", len(trasas), len(prices))
		w.log.Errorf("%v", err)
		return nil, errors.Join(append(scanErrors, err)...)
	}
	if len(trasas) == 0 {
		waitErr := w.handlePriceFilesWithoutPair(prices, "pret", opts.MoveFiles)
		return nil, errors.Join(append(scanErrors, waitErr)...)
	}
	if len(prices) == 0 {
		waitErr := w.handlePriceFilesWithoutPair(trasas, "trasabilitate", opts.MoveFiles)
		return nil, errors.Join(append(scanErrors, waitErr)...)
	}

	transferDate, dateErr := w.latestPriceDateFromTransfers(transfers)
	if dateErr != nil {
		return nil, errors.Join(append(scanErrors, dateErr)...)
	}
	output, processErr := w.processPricePairForDate(trasas[0], prices[0], opts.MoveFiles, transferDate)
	if output == "" {
		return nil, errors.Join(append(scanErrors, processErr)...)
	}
	return []string{output}, errors.Join(append(scanErrors, processErr)...)
}

func (w *Watcher) ProcessPriceFiles(trasaPath, pricePath string, moveFiles bool) (string, error) {
	lock, acquired, err := tryAcquireProcessingLock(w.cfg.PriceInputFolder)
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", fmt.Errorf("alta instanta proceseaza deja folderul %s", w.cfg.PriceInputFolder)
	}
	defer lock.release()
	return w.processPricePairForDate(trasaPath, pricePath, moveFiles, "")
}

// processIndependentPriceSet creates only the Trasabilitate+Pret report. It
// deliberately reads no transfer file and does not use transfer state.
func (w *Watcher) processIndependentPriceSet(tracePath string, pricePaths []string) ([]string, error) {
	return w.processIndependentPriceSetForDate(tracePath, pricePaths, "")
}

func (w *Watcher) processIndependentPriceSetForDate(tracePath string, pricePaths []string, targetDate string) ([]string, error) {
	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	if len(pricePaths) == 0 {
		return nil, fmt.Errorf("lipseste raportul de pret")
	}
	trace, err := readStableTrace(tracePath)
	if err != nil {
		return nil, fmt.Errorf("trasabilitate: %w", err)
	}
	price, err := readStablePrices(pricePaths)
	if err != nil {
		return nil, err
	}
	selectedDate, fallback, selectErr := selectTracePriceDate(trace, targetDate)
	if selectErr != nil {
		return nil, selectErr
	}
	if fallback {
		w.log.Warnf("Data transferului %s nu exista in trasabilitate; folosesc ultima zi de sacrificare %s pentru raportul Trasabilitate + pret", targetDate, selectedDate)
	}
	targetDate = selectedDate
	price.DataStocului = targetDate
	result, err := correlator.CorrelatePrices(trace, price)
	if err != nil {
		return nil, fmt.Errorf("corelare trasabilitate + pret: %w", err)
	}
	out, err := reporter.New().GeneratePrice(result, w.cfg.OutputFolder)
	if err != nil {
		return nil, err
	}
	w.log.Infof("PDF Trasabilitate + pret independent disponibil: %s (%d LOT-uri)", out, len(result.Lines))
	return []string{out}, nil
}

func uniformTraceDate(trace model.TrasabilitateReport) (string, bool) {
	var first string
	for _, line := range trace.Lines {
		raw := strings.TrimSpace(line.DataAbat)
		var parsed time.Time
		var err error
		for _, layout := range []string{"02/01/2006", "02/01/06"} {
			parsed, err = time.Parse(layout, raw)
			if err == nil {
				break
			}
		}
		if err != nil {
			return "", false
		}
		date := parsed.Format("02/01/2006")
		if first == "" {
			first = date
		} else if first != date {
			return "", false
		}
	}
	return first, first != ""
}

func latestTraceDate(trace model.TrasabilitateReport) (string, error) {
	var latest time.Time
	for index, line := range trace.Lines {
		day, err := parseWatcherDate(line.DataAbat)
		if err != nil {
			return "", fmt.Errorf("trasabilitate linia %d are data invalida %q: %w", index+1, line.DataAbat, err)
		}
		if latest.IsZero() || day.After(latest) {
			latest = day
		}
	}
	if latest.IsZero() {
		return "", fmt.Errorf("trasabilitatea nu contine date")
	}
	return latest.Format("02/01/2006"), nil
}

// selectTracePriceDate keeps the optional transfer-date hint useful without
// allowing a movement date that is absent from RAPTRAS2 to block the price
// report. Transfer dates describe stock movement; DataAbat describes slaughter.
func selectTracePriceDate(trace model.TrasabilitateReport, preferred string) (string, bool, error) {
	latest, err := latestTraceDate(trace)
	if err != nil {
		return "", false, err
	}
	preferred = strings.TrimSpace(preferred)
	if preferred == "" {
		return latest, false, nil
	}
	preferredDay, err := parseWatcherDate(preferred)
	if err != nil {
		return "", false, fmt.Errorf("data preferata pentru raportul de pret este invalida %q: %w", preferred, err)
	}
	preferred = preferredDay.Format("02/01/2006")
	for _, line := range trace.Lines {
		day, err := parseWatcherDate(line.DataAbat)
		if err != nil {
			return "", false, err
		}
		if day.Format("02/01/2006") == preferred {
			return preferred, false, nil
		}
	}
	return latest, true, nil
}

func (w *Watcher) latestPriceDateFromTransfers(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	parsed, parseErrs := w.parseSharedTransfers(paths)
	if err := errors.Join(parseErrs...); err != nil {
		return "", err
	}
	return latestPriceDateFromParsedTransfers(parsed)
}

func latestPriceDateFromParsedTransfers(transfers []parsedTransfer) (string, error) {
	if len(transfers) == 0 {
		return "", nil
	}
	var latest time.Time
	for _, transfer := range transfers {
		raw := strings.TrimSpace(transfer.report.DataSfarsit)
		if raw == "" {
			raw = strings.TrimSpace(transfer.report.DataInceput)
		}
		day, err := parseWatcherDate(raw)
		if err != nil {
			return "", fmt.Errorf("transfer %s are data invalida %q: %w", filepath.Base(transfer.path), raw, err)
		}
		if latest.IsZero() || day.After(latest) {
			latest = day
		}
	}
	if latest.IsZero() {
		return "", fmt.Errorf("transferurile nu contin date")
	}
	return latest.Format("02/01/2006"), nil
}

func parseWatcherDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"02/01/2006", "02/01/06"} {
		if day, err := time.Parse(layout, raw); err == nil {
			return day, nil
		}
	}
	return time.Time{}, fmt.Errorf("format asteptat DD/MM/YYYY sau DD/MM/YY")
}

func (w *Watcher) processPricePair(trasaPath, pricePath string, moveFiles bool) (string, error) {
	return w.processPricePairForDate(trasaPath, pricePath, moveFiles, "")
}

func (w *Watcher) processPricePairForDate(trasaPath, pricePath string, moveFiles bool, targetDate string) (string, error) {
	if err := w.cfg.EnsureDirs(); err != nil {
		return "", err
	}
	start := time.Now()
	w.log.Infof("Pereche preturi gasita. Trasabilitate: %s, pret: %s", filepath.Base(trasaPath), filepath.Base(pricePath))

	trasaBefore, err := readFileVersion(trasaPath)
	if err != nil {
		return "", err
	}
	trace, parseTraceErr := parser.ParseTrasabilitatePDF(trasaPath)
	unchanged, versionErr := sameFileVersion(trasaPath, trasaBefore)
	if versionErr != nil || !unchanged {
		return "", fmt.Errorf("trasabilitatea de preturi s-a modificat in timpul citirii, reincerc la ciclul urmator: %s", trasaPath)
	}
	if parseTraceErr != nil {
		w.log.Errorf("Trasabilitate preturi esuata %s: %v", trasaPath, parseTraceErr)
		if moveFiles {
			if moveErr := moveUnique(trasaPath, w.cfg.ErrorFolder); moveErr != nil {
				parseTraceErr = errors.Join(parseTraceErr, moveErr)
			}
		}
		return "", parseTraceErr
	}

	priceBefore, err := readFileVersion(pricePath)
	if err != nil {
		return "", err
	}
	price, parsePriceErr := parser.ParsePricePDF(pricePath)
	unchanged, versionErr = sameFileVersion(pricePath, priceBefore)
	if versionErr != nil || !unchanged {
		return "", fmt.Errorf("raportul de pret s-a modificat in timpul citirii, reincerc la ciclul urmator: %s", pricePath)
	}
	if parsePriceErr != nil {
		w.log.Errorf("Raport pret esuat %s: %v", pricePath, parsePriceErr)
		if moveFiles {
			if moveErr := moveUnique(pricePath, w.cfg.ErrorFolder); moveErr != nil {
				parsePriceErr = errors.Join(parsePriceErr, moveErr)
			}
		}
		return "", parsePriceErr
	}
	selectedDate, fallback, selectErr := selectTracePriceDate(trace, targetDate)
	if selectErr != nil {
		return "", selectErr
	}
	if fallback {
		w.log.Warnf("Data transferului %s nu exista in trasabilitate; folosesc ultima zi de sacrificare %s pentru raportul Trasabilitate + pret", targetDate, selectedDate)
	}
	targetDate = selectedDate
	price.DataStocului = targetDate

	result, err := correlator.CorrelatePrices(trace, price)
	if err != nil {
		w.log.Errorf("Corelare preturi refuzata: %v", err)
		if moveFiles {
			var moveErrs []error
			if moveErr := moveUnique(trasaPath, w.cfg.ErrorFolder); moveErr != nil {
				moveErrs = append(moveErrs, moveErr)
			}
			if moveErr := moveUnique(pricePath, w.cfg.ErrorFolder); moveErr != nil {
				moveErrs = append(moveErrs, moveErr)
			}
			err = errors.Join(append(moveErrs, err)...)
		}
		return "", err
	}
	w.log.Infof("Preturi: %d carcase, %d evaluate, %d fara pret, total %.3f kg", result.TotalCarcase, result.Evaluated, result.Missing, result.TotalKg)
	if unused := unusedPriceCount(result); unused > 0 {
		w.log.Infof("Preturi neutilizate din stoc: %d", unused)
	}
	if result.Missing > 0 {
		w.log.Warnf("Raport preturi cu %d LOT-uri fara pret", result.Missing)
	}

	gen := reporter.New()
	var outPath string
	if moveFiles {
		reservation, _, duplicate, reserveErr := reservePriceOutput(trasaPath, []string{pricePath}, w.cfg.ProcessedFolder, w.cfg.OutputFolder, result)
		if reserveErr != nil {
			return "", reserveErr
		}
		outPath = reservation.OutputPath
		if duplicate {
			w.log.Infof("Duplicat preturi detectat; raportul existent ramane: %s", outPath)
		} else if _, err = gen.GeneratePriceTo(result, outPath); err != nil {
			w.log.Errorf("Generare PDF preturi esuata: %v", err)
			return "", err
		}
		if w.cfg.CleanupPreviousRun {
			if removed, err := cleanupProcessedPDFs(w.cfg.ProcessedFolder); err != nil {
				return outPath, fmt.Errorf("curatarea processed preturi a esuat: %w", err)
			} else if removed > 0 {
				w.log.Infof("Rularea precedenta de preturi curatata: %d fisiere sursa sterse din processed preturi", removed)
			}
		}
		if err := moveUnique(trasaPath, w.cfg.ProcessedFolder); err != nil {
			return outPath, fmt.Errorf("nu pot muta trasabilitatea in processed preturi: %w", err)
		}
		if err := moveUnique(pricePath, w.cfg.ProcessedFolder); err != nil {
			return outPath, fmt.Errorf("nu pot muta raportul pret in processed preturi: %w", err)
		}
	} else {
		outPath, err = gen.GeneratePrice(result, w.cfg.OutputFolder)
		if err != nil {
			return "", err
		}
	}
	w.log.Infof("PDF preturi disponibil: %s", outPath)
	w.log.Infof("Procesare preturi finalizata in %.1fs", time.Since(start).Seconds())
	return outPath, nil
}

func (w *Watcher) handlePriceFilesWithoutPair(paths []string, role string, moveFiles bool) error {
	limit := time.Duration(w.cfg.PriceWaitMinutes) * time.Minute
	var errs []error
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		age := time.Since(info.ModTime())
		if observation, ok := w.observations[path]; ok && time.Since(observation.firstSeen) > age {
			age = time.Since(observation.firstSeen)
		}
		if age >= limit {
			err := fmt.Errorf("fisier %s fara pereche dupa %s: %s", role, limit, path)
			w.log.Errorf("%v", err)
			errs = append(errs, err)
			if moveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					errs = append(errs, moveErr)
				}
			}
		} else {
			w.log.Infof("Fisier %s detectat, astept perechea: %s", role, path)
		}
	}
	return errors.Join(errs...)
}

func (w *Watcher) cleanupObservations(root string, present map[string]bool) {
	root = filepath.Clean(root)
	for path := range w.observations {
		if filepath.Clean(filepath.Dir(path)) == root && !present[path] {
			delete(w.observations, path)
		}
	}
}

func unusedPriceCount(report model.PriceResultReport) int {
	used := map[string]bool{}
	for _, day := range report.Days {
		for _, line := range day.Lines {
			if line.PretLeiKg != nil {
				used[line.Lot] = true
			}
		}
	}
	unused := 0
	for _, line := range report.Price.Lines {
		if !used[line.Lot] {
			unused++
		}
	}
	return unused
}
