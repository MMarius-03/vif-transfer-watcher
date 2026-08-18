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
	entries, err := os.ReadDir(w.cfg.PriceInputFolder)
	if err != nil {
		return nil, err
	}

	var trasas, prices []string
	var scanErrors []error
	now := time.Now()
	present := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			continue
		}
		path := filepath.Join(w.cfg.PriceInputFolder, entry.Name())
		present[path] = true
		info, err := entry.Info()
		if err != nil {
			w.log.Warnf("Nu pot citi info fisier preturi %s: %v", path, err)
			scanErrors = append(scanErrors, err)
			continue
		}
		if !w.isStable(path, info, now, opts.IgnoreStability) {
			continue
		}
		if err := validatePDFEnvelope(path, int64(w.cfg.MaxPDFSizeMB)*1024*1024); err != nil {
			wrapped := fmt.Errorf("PDF invalid in flux preturi %s: %w", path, err)
			w.log.Errorf("%v", wrapped)
			if opts.MoveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					wrapped = errors.Join(wrapped, fmt.Errorf("nu pot muta in errors preturi: %w", moveErr))
				}
			}
			scanErrors = append(scanErrors, wrapped)
			continue
		}

		fileType, err := parser.ClassifyPDF(path)
		if err != nil {
			wrapped := fmt.Errorf("PDF ilizibil in flux preturi %s: %w", path, err)
			w.log.Errorf("%v", wrapped)
			if opts.MoveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					wrapped = errors.Join(wrapped, fmt.Errorf("nu pot muta in errors preturi: %w", moveErr))
				}
			}
			scanErrors = append(scanErrors, wrapped)
			continue
		}
		switch fileType {
		case model.TypeTrasabilitate:
			trasas = append(trasas, path)
		case model.TypePret:
			prices = append(prices, path)
		default:
			w.log.Warnf("Fisier ignorat in flux preturi: %s (tip %s)", path, fileType.String())
		}
	}
	w.cleanupObservations(w.cfg.PriceInputFolder, present)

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

	output, processErr := w.processPricePair(trasas[0], prices[0], opts.MoveFiles)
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
	return w.processPricePair(trasaPath, pricePath, moveFiles)
}

func (w *Watcher) processPricePair(trasaPath, pricePath string, moveFiles bool) (string, error) {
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
