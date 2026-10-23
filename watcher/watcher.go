package watcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vif_watcher/config"
	"vif_watcher/correlator"
	"vif_watcher/logger"
	"vif_watcher/model"
	"vif_watcher/parser"
	"vif_watcher/reporter"
)

type Watcher struct {
	cfg            config.Config
	log            *logger.Logger
	observations   map[string]fileObservation
	observeChanges bool
}

type fileObservation struct {
	size      int64
	modTime   time.Time
	firstSeen time.Time
}

type ProcessOptions struct {
	MoveFiles       bool
	IgnoreStability bool
}

func New(cfg config.Config, log *logger.Logger) *Watcher {
	parser.ConfigureLimits(cfg.MaxPDFSizeMB, cfg.PDFParseTimeoutSec)
	return &Watcher{cfg: cfg, log: log, observations: make(map[string]fileObservation)}
}

func (w *Watcher) Run(ctx context.Context) error {
	if err := w.cfg.EnsureDirs(); err != nil {
		return err
	}
	w.observeChanges = true
	w.log.Infof("Watcher pornit. Transferuri: %s; trasabilitate: %s; preturi: %s; rezultate: %s", w.cfg.InputFolder, w.cfg.TraceInputFolder, w.cfg.PriceInputFolder, w.cfg.OutputFolder)
	ticker := time.NewTicker(time.Duration(w.cfg.PollIntervalSec) * time.Second)
	defer ticker.Stop()
	for {
		if _, err := w.processAvailableSafely(ProcessOptions{MoveFiles: true}); err != nil {
			w.log.Errorf("Procesare esuata: %v", err)
		}
		select {
		case <-ctx.Done():
			w.log.Infof("Watcher oprit")
			return nil
		case <-ticker.C:
		}
	}
}

func (w *Watcher) processAvailableSafely(opts ProcessOptions) (outputs []string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("eroare interna recuperata; serviciul continua: %v", recovered)
		}
	}()
	return w.ProcessAvailable(opts)
}

func (w *Watcher) ProcessAvailable(opts ProcessOptions) ([]string, error) {
	transferOutputs, transferErr := w.ProcessSharedAvailable(opts)
	if len(transferOutputs) > 0 {
		return transferOutputs, transferErr
	}
	priceOutputs, priceErr := w.ProcessPricesAvailable(opts)
	return append(transferOutputs, priceOutputs...), errors.Join(transferErr, priceErr)
}

func (w *Watcher) processTransferAvailable(opts ProcessOptions) ([]string, error) {
	lock, acquired, err := tryAcquireProcessingLock(w.cfg.InputFolder)
	if err != nil {
		return nil, fmt.Errorf("nu pot obtine blocarea procesarii: %w", err)
	}
	if !acquired {
		w.log.Infof("Alta instanta proceseaza deja acest folder; ciclul curent este omis")
		return nil, nil
	}
	defer lock.release()
	return w.processAvailable(opts)
}

func (w *Watcher) processAvailable(opts ProcessOptions) ([]string, error) {
	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(w.cfg.InputFolder)
	if err != nil {
		return nil, err
	}

	var transfers, trasas []string
	var scanErrors []error
	now := time.Now()
	present := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			continue
		}
		path := filepath.Join(w.cfg.InputFolder, entry.Name())
		present[path] = true
		info, err := entry.Info()
		if err != nil {
			w.log.Warnf("Nu pot citi info fisier %s: %v", path, err)
			scanErrors = append(scanErrors, err)
			continue
		}
		if !w.isStable(path, info, now, opts.IgnoreStability) {
			continue
		}
		if err := validatePDFEnvelope(path, int64(w.cfg.MaxPDFSizeMB)*1024*1024); err != nil {
			wrapped := fmt.Errorf("PDF invalid %s: %w", path, err)
			w.log.Errorf("%v", wrapped)
			if opts.MoveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					wrapped = errors.Join(wrapped, fmt.Errorf("nu pot muta in errors: %w", moveErr))
				}
			}
			scanErrors = append(scanErrors, wrapped)
			continue
		}

		fileType, err := parser.ClassifyPDF(path)
		if err != nil {
			wrapped := fmt.Errorf("PDF ilizibil %s: %w", path, err)
			w.log.Errorf("%v", wrapped)
			if opts.MoveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					wrapped = errors.Join(wrapped, fmt.Errorf("nu pot muta in errors: %w", moveErr))
				}
			}
			scanErrors = append(scanErrors, wrapped)
			continue
		}
		switch fileType {
		case model.TypeTransfer:
			transfers = append(transfers, path)
		case model.TypeTrasabilitate:
			trasas = append(trasas, path)
		default:
			w.log.Warnf("Fisier neidentificabil ignorat: %s", path)
		}
	}
	w.cleanupObservations(w.cfg.InputFolder, present)

	if len(transfers) == 0 {
		if opts.MoveFiles {
			archiveErr := w.archiveCompletedTrasas(trasas)
			return nil, errors.Join(append(scanErrors, archiveErr)...)
		}
		return nil, errors.Join(scanErrors...)
	}
	if len(trasas) == 0 {
		waitErr := w.handleTransfersWithoutTrasabilitate(transfers, opts.MoveFiles)
		return nil, errors.Join(append(scanErrors, waitErr)...)
	}

	outputs, processErr := w.processFiles(transfers, trasas, opts.MoveFiles)
	return outputs, errors.Join(append(scanErrors, processErr)...)
}

func (w *Watcher) isStable(path string, info os.FileInfo, now time.Time, ignore bool) bool {
	if ignore {
		return true
	}
	stableFor := time.Duration(w.cfg.FileStableSec) * time.Second
	if !w.observeChanges {
		// A clock mismatch or a copied timestamp in the future must not block a
		// complete PDF forever. Envelope and before/after checks still protect it.
		return info.ModTime().After(now) || now.Sub(info.ModTime()) >= stableFor
	}
	current := fileObservation{size: info.Size(), modTime: info.ModTime(), firstSeen: now}
	previous, ok := w.observations[path]
	if !ok || previous.size != current.size || !previous.modTime.Equal(current.modTime) {
		w.observations[path] = current
		return false
	}
	return now.Sub(previous.firstSeen) >= stableFor
}

func (w *Watcher) ProcessFiles(transfers, trasas []string, moveFiles bool) ([]string, error) {
	lock, acquired, err := tryAcquireProcessingLock(w.cfg.InputFolder)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("alta instanta proceseaza deja folderul %s", w.cfg.InputFolder)
	}
	defer lock.release()
	return w.processFiles(transfers, trasas, moveFiles)
}

func (w *Watcher) processFiles(transfers, trasas []string, moveFiles bool) ([]string, error) {
	if len(transfers) == 0 || len(trasas) == 0 {
		return nil, fmt.Errorf("procesarea necesita cel putin un transfer si o trasabilitate")
	}
	if err := w.cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	start := time.Now()
	w.log.Infof("Pereche completa gasita. Transferuri: %d, trasabilitati: %d", len(transfers), len(trasas))

	var trasaReports []model.TrasabilitateReport
	for _, path := range trasas {
		before, err := readFileVersion(path)
		if err != nil {
			return nil, err
		}
		report, parseErr := parser.ParseTrasabilitatePDF(path)
		unchanged, versionErr := sameFileVersion(path, before)
		if versionErr != nil || !unchanged {
			return nil, fmt.Errorf("trasabilitatea s-a modificat in timpul citirii, reincerc la ciclul urmator: %s", path)
		}
		if parseErr != nil {
			w.log.Errorf("Trasabilitate esuata %s: %v", path, parseErr)
			if moveFiles {
				if moveErr := moveUnique(path, w.cfg.ErrorFolder); moveErr != nil {
					return nil, errors.Join(parseErr, moveErr)
				}
			}
			return nil, parseErr
		}
		w.log.Infof("Trasabilitate: %s -> %d loturi extrase", filepath.Base(path), len(report.Lines))
		trasaReports = append(trasaReports, report)
	}
	mergedTrasa := parser.MergeTrasabilitate(trasaReports...)
	var trasaStates []trasaStateRef
	if moveFiles {
		loadedStates, err := loadTrasaStates(trasas, w.cfg.ProcessedFolder)
		if err != nil {
			return nil, fmt.Errorf("nu pot incarca starea trasabilitatii: %w", err)
		}
		trasaStates = loadedStates
	}

	gen := reporter.New()
	var outputs []string
	var processErrors []error
	var successfulTransfers []string
	var successfulTransferTypes []string
	retryNeeded := false
	for _, transferPath := range transfers {
		before, err := readFileVersion(transferPath)
		if err != nil {
			processErrors = append(processErrors, err)
			retryNeeded = true
			continue
		}
		transfer, parseErr := parser.ParseTransferPDF(transferPath)
		unchanged, versionErr := sameFileVersion(transferPath, before)
		if versionErr != nil || !unchanged {
			err := fmt.Errorf("transferul s-a modificat in timpul citirii, reincerc: %s", transferPath)
			w.log.Warnf("%v", err)
			processErrors = append(processErrors, err)
			retryNeeded = true
			continue
		}
		if parseErr != nil {
			w.log.Errorf("Transfer esuat %s: %v", transferPath, parseErr)
			if moveFiles {
				if moveErr := moveUnique(transferPath, w.cfg.ErrorFolder); moveErr != nil {
					parseErr = errors.Join(parseErr, moveErr)
					retryNeeded = true
				}
			}
			processErrors = append(processErrors, parseErr)
			continue
		}
		if transfer.OriginalRows > 0 && transfer.OriginalRows != transfer.LineCount() {
			w.log.Warnf("Transfer %s: PDF-ul declara %d linii, au fost extrase %d; continui cu liniile extrase", filepath.Base(transferPath), transfer.OriginalRows, transfer.LineCount())
		}

		result, err := correlator.Correlate(transfer, mergedTrasa)
		if err != nil {
			w.log.Errorf("Corelare refuzata pentru %s: %v", transferPath, err)
			processErrors = append(processErrors, err)
			retryNeeded = true
			continue
		}
		w.log.Infof("Transfer: %s -> %d loturi extrase, JOIN %d/%d OK", filepath.Base(transferPath), transfer.LineCount(), result.OKCount, transfer.LineCount())
		if result.MissingCount > 0 {
			w.log.Warnf("%s: %d loturi lipsa in trasabilitate", filepath.Base(transferPath), result.MissingCount)
		}

		var outPath string
		if moveFiles {
			reservation, _, duplicate, reserveErr := reserveOutput(transferPath, w.cfg.ProcessedFolder, w.cfg.OutputFolder, result)
			if reserveErr != nil {
				w.log.Errorf("Nu pot rezerva iesirea pentru %s: %v", transferPath, reserveErr)
				processErrors = append(processErrors, reserveErr)
				retryNeeded = true
				continue
			}
			outPath = reservation.OutputPath
			if duplicate {
				w.log.Infof("Duplicat detectat; raportul existent ramane: %s", outPath)
			} else if _, err = gen.GenerateTo(result, outPath); err != nil {
				w.log.Errorf("Generare PDF esuata %s: %v", transferPath, err)
				processErrors = append(processErrors, err)
				retryNeeded = true
				continue
			}
		} else {
			outPath, err = gen.Generate(result, w.cfg.OutputFolder)
			if err != nil {
				processErrors = append(processErrors, err)
				retryNeeded = true
				continue
			}
		}
		outputs = append(outputs, outPath)
		w.log.Infof("PDF disponibil: %s", outPath)
		if moveFiles {
			successfulTransfers = append(successfulTransfers, transferPath)
			successfulTransferTypes = append(successfulTransferTypes, transfer.TipCod)
		}
	}

	if moveFiles && !retryNeeded {
		if w.cfg.CleanupPreviousRun && len(successfulTransfers) > 0 && trasaStatesNeedCleanup(trasaStates) {
			removed, err := cleanupProcessedPDFs(w.cfg.ProcessedFolder)
			if err != nil {
				wrapped := fmt.Errorf("curatarea rularii precedente a esuat: %w", err)
				w.log.Errorf("%v", wrapped)
				processErrors = append(processErrors, wrapped)
				retryNeeded = true
			} else if removed > 0 {
				w.log.Infof("Rularea precedenta curatata: %d fisiere sursa sterse din processed", removed)
			}
			if !retryNeeded {
				if err := markTrasaCleanupDone(trasaStates); err != nil {
					wrapped := fmt.Errorf("nu pot salva curatarea lotului de trasabilitate: %w", err)
					w.log.Errorf("%v", wrapped)
					processErrors = append(processErrors, wrapped)
					retryNeeded = true
				}
			}
		}
	}

	if moveFiles && !retryNeeded && len(successfulTransfers) > 0 {
		if err := markTrasaTransferTypes(trasaStates, successfulTransferTypes); err != nil {
			wrapped := fmt.Errorf("nu pot salva transferurile finalizate pentru trasabilitate: %w", err)
			w.log.Errorf("%v", wrapped)
			processErrors = append(processErrors, wrapped)
			retryNeeded = true
		}
	}

	if moveFiles && !retryNeeded {
		for _, path := range successfulTransfers {
			if err := moveUnique(path, w.cfg.ProcessedFolder); err != nil {
				wrapped := fmt.Errorf("nu pot muta transferul in processed: %w", err)
				w.log.Errorf("%v", wrapped)
				processErrors = append(processErrors, wrapped)
				retryNeeded = true
			}
		}
	}

	if moveFiles && !retryNeeded {
		if trasaStatesComplete(trasaStates, w.cfg.RequiredTransferTypes) {
			for _, path := range trasas {
				if err := moveUnique(path, w.cfg.ProcessedFolder); err != nil {
					wrapped := fmt.Errorf("nu pot muta trasabilitatea in processed: %w", err)
					w.log.Errorf("%v", wrapped)
					processErrors = append(processErrors, wrapped)
					retryNeeded = true
				}
			}
		} else if len(successfulTransfers) > 0 {
			pending := pendingTransferTypes(trasaStates, w.cfg.RequiredTransferTypes)
			w.log.Infof("Trasabilitatea ramane in input; astept transferurile: %s", strings.Join(pending, ", "))
		}
	}
	if len(processErrors) > 0 {
		return outputs, errors.Join(processErrors...)
	}
	w.log.Infof("Procesare finalizata in %.1fs", time.Since(start).Seconds())
	return outputs, nil
}

func (w *Watcher) archiveCompletedTrasas(trasas []string) error {
	var errs []error
	for _, path := range trasas {
		states, err := loadTrasaStates([]string{path}, w.cfg.ProcessedFolder)
		if err != nil {
			errs = append(errs, fmt.Errorf("nu pot incarca starea trasabilitatii %s: %w", path, err))
			continue
		}
		if !trasaStatesComplete(states, w.cfg.RequiredTransferTypes) {
			continue
		}
		if err := moveUnique(path, w.cfg.ProcessedFolder); err != nil {
			errs = append(errs, fmt.Errorf("nu pot recupera arhivarea trasabilitatii %s: %w", path, err))
			continue
		}
		w.log.Infof("Trasabilitate arhivata dupa reluarea programului: %s", filepath.Base(path))
	}
	return errors.Join(errs...)
}

func (w *Watcher) handleTransfersWithoutTrasabilitate(transfers []string, moveFiles bool) error {
	limit := time.Duration(w.cfg.TransferWaitMinutes) * time.Minute
	var errs []error
	for _, path := range transfers {
		if moveFiles {
			outPath, completed, receiptErr := completedReceiptOutput(path, w.cfg.ProcessedFolder, int64(w.cfg.MaxPDFSizeMB)*1024*1024)
			if receiptErr != nil {
				w.log.Warnf("Nu pot verifica reluarea transferului %s: %v", path, receiptErr)
				errs = append(errs, receiptErr)
				continue
			}
			if completed {
				if err := moveUnique(path, w.cfg.ProcessedFolder); err != nil {
					errs = append(errs, err)
					continue
				}
				w.log.Infof("Transfer recuperat dupa intrerupere; raportul exista deja: %s", outPath)
				continue
			}
		}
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
			w.log.Errorf("Transfer fara trasabilitate dupa %s: %s", limit, path)
			if moveFiles {
				if err := moveUnique(path, w.cfg.ErrorFolder); err != nil {
					errs = append(errs, err)
				}
			}
		} else {
			w.log.Infof("Transfer detectat, astept trasabilitate: %s", path)
		}
	}
	return errors.Join(errs...)
}
