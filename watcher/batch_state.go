package watcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type sharedBatchState struct {
	Fingerprint                string               `json:"fingerprint"`
	TraceSource                string               `json:"trace_source"`
	PriceSource                string               `json:"price_source,omitempty"`
	PriceSources               []string             `json:"price_sources,omitempty"`
	PriceOutput                string               `json:"price_output"`
	PriceOutputFingerprint     string               `json:"price_output_fingerprint,omitempty"`
	TransferOutputs            map[string]string    `json:"transfer_outputs"`
	TransferFingerprints       map[string]string    `json:"transfer_fingerprints,omitempty"`
	TransferOutputFingerprints map[string]string    `json:"transfer_output_fingerprints,omitempty"`
	CompletedTypes             []string             `json:"completed_transfer_types"`
	ArchiveEntries             []sharedArchiveEntry `json:"archive_entries,omitempty"`
	ArchivePrepared            bool                 `json:"archive_prepared,omitempty"`
	Archived                   bool                 `json:"archived"`
	UpdatedAt                  string               `json:"updated_at"`
}

type sharedArchiveEntry struct {
	SourcePath      string `json:"source_path"`
	DestinationPath string `json:"destination_path"`
	Fingerprint     string `json:"fingerprint"`
}

type sharedBatchStateRef struct {
	path  string
	state sharedBatchState
}

func loadSharedBatchState(tracePath string, pricePaths []string, targetDate, stateRoot string) (*sharedBatchStateRef, error) {
	fingerprint, err := fingerprintPriceSetForDate(tracePath, pricePaths, targetDate)
	if err != nil {
		return nil, err
	}
	stateDir := filepath.Join(stateRoot, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return nil, err
	}
	statePath := filepath.Join(stateDir, "batch_"+fingerprint+".json")
	state := sharedBatchState{
		Fingerprint:                fingerprint,
		TraceSource:                filepath.Base(tracePath),
		PriceSources:               baseNames(pricePaths),
		TransferOutputs:            map[string]string{},
		TransferFingerprints:       map[string]string{},
		TransferOutputFingerprints: map[string]string{},
	}
	if raw, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(raw, &state); err != nil {
			return nil, fmt.Errorf("stare set comun invalida %s: %w", statePath, err)
		}
		if state.Fingerprint != fingerprint {
			return nil, fmt.Errorf("amprenta nu corespunde in starea %s", statePath)
		}
		if state.TransferOutputs == nil {
			state.TransferOutputs = map[string]string{}
		}
		if state.TransferFingerprints == nil {
			state.TransferFingerprints = map[string]string{}
		}
		if state.TransferOutputFingerprints == nil {
			state.TransferOutputFingerprints = map[string]string{}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return &sharedBatchStateRef{path: statePath, state: state}, nil
}

func (ref *sharedBatchStateRef) markPriceOutput(path string) error {
	fingerprint, err := fingerprintFile(path)
	if err != nil {
		return err
	}
	ref.state.PriceOutput = path
	ref.state.PriceOutputFingerprint = fingerprint
	return nil
}

func (ref *sharedBatchStateRef) markTransferOutput(transferType, path, sourceFingerprint string) error {
	transferType = normalizeTransferType(transferType)
	if transferType == "" {
		return fmt.Errorf("tip transfer gol")
	}
	outputFingerprint, err := fingerprintFile(path)
	if err != nil {
		return err
	}
	ref.state.TransferOutputs[transferType] = path
	ref.state.TransferFingerprints[transferType] = sourceFingerprint
	ref.state.TransferOutputFingerprints[transferType] = outputFingerprint
	seen := map[string]bool{}
	for _, value := range ref.state.CompletedTypes {
		seen[normalizeTransferType(value)] = true
	}
	seen[transferType] = true
	ref.state.CompletedTypes = ref.state.CompletedTypes[:0]
	for value := range seen {
		if value != "" {
			ref.state.CompletedTypes = append(ref.state.CompletedTypes, value)
		}
	}
	sort.Strings(ref.state.CompletedTypes)
	return nil
}

func (ref *sharedBatchStateRef) canSkipUnchangedIncompleteBatch(transferPaths, required []string) bool {
	if ref == nil || ref.complete(required) || !stateOutputMatches(ref.state.PriceOutput, ref.state.PriceOutputFingerprint) {
		return false
	}
	known := map[string]bool{}
	for transferType, fingerprint := range ref.state.TransferFingerprints {
		if fingerprint != "" && stateOutputMatches(ref.state.TransferOutputs[transferType], ref.state.TransferOutputFingerprints[transferType]) {
			known[fingerprint] = true
		}
	}
	for _, path := range transferPaths {
		fingerprint, err := fingerprintFile(path)
		if err != nil || !known[fingerprint] {
			return false
		}
	}
	return true
}

func (ref *sharedBatchStateRef) existingOutputs() []string {
	if ref == nil {
		return nil
	}
	var outputs []string
	if stateOutputMatches(ref.state.PriceOutput, ref.state.PriceOutputFingerprint) {
		outputs = append(outputs, ref.state.PriceOutput)
	}
	var transferTypes []string
	for transferType, path := range ref.state.TransferOutputs {
		if stateOutputMatches(path, ref.state.TransferOutputFingerprints[transferType]) {
			transferTypes = append(transferTypes, transferType)
		}
	}
	sort.Strings(transferTypes)
	for _, transferType := range transferTypes {
		outputs = append(outputs, ref.state.TransferOutputs[transferType])
	}
	return outputs
}

func (ref *sharedBatchStateRef) complete(required []string) bool {
	if ref == nil || !stateOutputMatches(ref.state.PriceOutput, ref.state.PriceOutputFingerprint) {
		return false
	}
	completed := map[string]bool{}
	for _, value := range ref.state.CompletedTypes {
		completed[normalizeTransferType(value)] = true
	}
	for _, value := range required {
		normalized := normalizeTransferType(value)
		if !completed[normalized] || !stateOutputMatches(ref.state.TransferOutputs[normalized], ref.state.TransferOutputFingerprints[normalized]) {
			return false
		}
	}
	return true
}

func (ref *sharedBatchStateRef) pending(required []string) []string {
	completed := map[string]bool{}
	for _, value := range ref.state.CompletedTypes {
		completed[normalizeTransferType(value)] = true
	}
	var pending []string
	for _, value := range required {
		value = normalizeTransferType(value)
		if value != "" && (!completed[value] || !stateOutputMatches(ref.state.TransferOutputs[value], ref.state.TransferOutputFingerprints[value])) {
			pending = append(pending, value)
		}
	}
	return pending
}

func validStateOutput(path string) bool {
	if path == "" {
		return false
	}
	return validatePDFEnvelope(path, 0) == nil
}

func stateOutputMatches(path, expectedFingerprint string) bool {
	if !validStateOutput(path) {
		return false
	}
	if expectedFingerprint == "" {
		return true
	}
	fingerprint, err := fingerprintFile(path)
	return err == nil && fingerprint == expectedFingerprint
}

func baseNames(paths []string) []string {
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		names = append(names, filepath.Base(path))
	}
	sort.Strings(names)
	return names
}

func saveSharedBatchState(ref *sharedBatchStateRef) error {
	ref.state.UpdatedAt = time.Now().Format(time.RFC3339)
	raw, err := json.MarshalIndent(ref.state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(ref.path), ".vif-batch-state-*.tmp")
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
	return replaceFile(tmpPath, ref.path)
}
