package watcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (w *Watcher) archiveSharedBatch(paths []string, state *sharedBatchStateRef) error {
	if state == nil {
		return fmt.Errorf("starea setului comun lipseste")
	}
	if state.state.Archived {
		state.state.Archived = false
		state.state.ArchivePrepared = false
		state.state.ArchiveEntries = nil
	}
	if len(state.state.ArchiveEntries) == 0 {
		entries, err := planSharedArchive(paths, w.cfg.ProcessedFolder)
		if err != nil {
			return err
		}
		state.state.ArchiveEntries = entries
		if err := saveSharedBatchState(state); err != nil {
			return fmt.Errorf("nu pot salva planul de arhivare: %w", err)
		}
	}
	if err := finishSharedArchive(state); err != nil {
		return err
	}
	w.log.Infof("Set complet arhivat si verificat: Trasabilitate + pret si transferurile %s", strings.Join(state.state.CompletedTypes, ", "))
	return nil
}

func (w *Watcher) recoverSharedArchives() error {
	stateDir := filepath.Join(w.cfg.ProcessedFolder, ".vif-state")
	entries, err := os.ReadDir(stateDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "batch_") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(stateDir, entry.Name())
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			errs = append(errs, readErr)
			continue
		}
		var state sharedBatchState
		if jsonErr := json.Unmarshal(raw, &state); jsonErr != nil {
			quarantine := path + ".invalid-" + time.Now().Format("20060102_150405")
			if renameErr := os.Rename(path, quarantine); renameErr != nil {
				errs = append(errs, fmt.Errorf("stare de arhivare invalida %s (%v), nu poate fi izolata: %w", path, jsonErr, renameErr))
			} else {
				w.log.Warnf("Stare de arhivare corupta izolata; serviciul continua: %s", quarantine)
			}
			continue
		}
		if state.Archived || len(state.ArchiveEntries) == 0 {
			continue
		}
		ref := &sharedBatchStateRef{path: path, state: state}
		if finishErr := finishSharedArchive(ref); finishErr != nil {
			errs = append(errs, fmt.Errorf("nu pot relua arhivarea %s: %w", entry.Name(), finishErr))
			continue
		}
		w.log.Infof("Arhivare incompleta reluata cu succes: %s", entry.Name())
	}
	return errors.Join(errs...)
}

func planSharedArchive(paths []string, processedDir string) ([]sharedArchiveEntry, error) {
	if err := os.MkdirAll(processedDir, 0755); err != nil {
		return nil, err
	}
	unique := map[string]bool{}
	reserved := map[string]bool{}
	var entries []sharedArchiveEntry
	for _, rawPath := range paths {
		path, err := filepath.Abs(rawPath)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(filepath.Clean(path))
		if unique[key] {
			continue
		}
		unique[key] = true
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("nu pot pregati arhivarea %s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("sursa de arhivat nu este fisier: %s", path)
		}
		fingerprint, err := fingerprintFile(path)
		if err != nil {
			return nil, err
		}
		destination := nextPlannedArchivePath(processedDir, filepath.Base(path), reserved)
		reserved[strings.ToLower(filepath.Clean(destination))] = true
		entries = append(entries, sharedArchiveEntry{
			SourcePath: path, DestinationPath: destination, Fingerprint: fingerprint,
		})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("setul de arhivare nu contine surse")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].SourcePath < entries[j].SourcePath })
	return entries, nil
}

func nextPlannedArchivePath(dir, base string, reserved map[string]bool) string {
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	for index := 0; ; index++ {
		candidateName := base
		if index > 0 {
			candidateName = fmt.Sprintf("%s_archive_%02d%s", name, index, ext)
		}
		candidate := filepath.Join(dir, candidateName)
		if reserved[strings.ToLower(filepath.Clean(candidate))] {
			continue
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func finishSharedArchive(ref *sharedBatchStateRef) error {
	for index := range ref.state.ArchiveEntries {
		entry := &ref.state.ArchiveEntries[index]
		valid, err := archiveCopyMatches(*entry)
		if err != nil {
			return err
		}
		if valid {
			continue
		}
		if _, err := os.Stat(entry.SourcePath); err != nil {
			return fmt.Errorf("copia arhivata lipseste sau este invalida, iar sursa nu mai exista: %s", entry.SourcePath)
		}
		if _, err := os.Stat(entry.DestinationPath); err == nil {
			entry.DestinationPath = nextUniquePath(filepath.Dir(entry.DestinationPath), filepath.Base(entry.DestinationPath))
			if err := saveSharedBatchState(ref); err != nil {
				return err
			}
		}
		if err := copyVerified(entry.SourcePath, entry.DestinationPath, entry.Fingerprint); err != nil {
			return fmt.Errorf("nu pot pregati copia arhivata pentru %s: %w", entry.SourcePath, err)
		}
	}

	for _, entry := range ref.state.ArchiveEntries {
		valid, err := archiveCopyMatches(entry)
		if err != nil || !valid {
			return fmt.Errorf("copia arhivata nu poate fi verificata pentru %s: %w", entry.SourcePath, err)
		}
		if _, err := os.Stat(entry.SourcePath); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		fingerprint, err := fingerprintFile(entry.SourcePath)
		if err != nil || fingerprint != entry.Fingerprint {
			return fmt.Errorf("sursa s-a modificat inainte de arhivare: %s", entry.SourcePath)
		}
	}

	ref.state.ArchivePrepared = true
	if err := saveSharedBatchState(ref); err != nil {
		return err
	}

	var removeErrs []error
	for _, entry := range ref.state.ArchiveEntries {
		if err := os.Remove(entry.SourcePath); err != nil && !os.IsNotExist(err) {
			removeErrs = append(removeErrs, fmt.Errorf("copia este sigura, dar sursa nu poate fi eliminata %s: %w", entry.SourcePath, err))
		}
	}
	if len(removeErrs) > 0 {
		return errors.Join(removeErrs...)
	}
	ref.state.Archived = true
	return saveSharedBatchState(ref)
}

func archiveCopyMatches(entry sharedArchiveEntry) (bool, error) {
	if _, err := os.Stat(entry.DestinationPath); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	fingerprint, err := fingerprintFile(entry.DestinationPath)
	if err != nil {
		return false, err
	}
	return fingerprint == entry.Fingerprint, nil
}

func copyVerified(source, destination, expectedFingerprint string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".vif-archive-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err = io.Copy(tmp, in); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	fingerprint, err := fingerprintFile(tmpPath)
	if err != nil {
		return err
	}
	if fingerprint != expectedFingerprint {
		return fmt.Errorf("amprenta copiei nu corespunde sursei")
	}
	return os.Rename(tmpPath, destination)
}
