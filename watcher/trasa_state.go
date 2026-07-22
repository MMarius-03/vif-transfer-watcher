package watcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type trasaUsageState struct {
	Fingerprint    string   `json:"fingerprint"`
	SourceName     string   `json:"source_name"`
	CleanupDone    bool     `json:"cleanup_done"`
	CompletedTypes []string `json:"completed_transfer_types"`
	UpdatedAt      string   `json:"updated_at"`
}

type trasaStateRef struct {
	path  string
	state trasaUsageState
}

func loadTrasaStates(paths []string, stateRoot string) ([]trasaStateRef, error) {
	stateDir := filepath.Join(stateRoot, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return nil, err
	}
	refs := make([]trasaStateRef, 0, len(paths))
	for _, sourcePath := range paths {
		fingerprint, err := fingerprintFile(sourcePath)
		if err != nil {
			return nil, err
		}
		statePath := filepath.Join(stateDir, "trasa_"+fingerprint+".json")
		state := trasaUsageState{Fingerprint: fingerprint, SourceName: filepath.Base(sourcePath)}
		if raw, err := os.ReadFile(statePath); err == nil {
			if err := json.Unmarshal(raw, &state); err != nil {
				return nil, fmt.Errorf("stare trasabilitate invalida %s: %w", statePath, err)
			}
			if state.Fingerprint != fingerprint {
				return nil, fmt.Errorf("amprenta nu corespunde in starea %s", statePath)
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		refs = append(refs, trasaStateRef{path: statePath, state: state})
	}
	return refs, nil
}

func trasaStatesNeedCleanup(refs []trasaStateRef) bool {
	for _, ref := range refs {
		if !ref.state.CleanupDone {
			return true
		}
	}
	return false
}

func markTrasaCleanupDone(refs []trasaStateRef) error {
	for i := range refs {
		refs[i].state.CleanupDone = true
		if err := saveTrasaState(&refs[i]); err != nil {
			return err
		}
	}
	return nil
}

func markTrasaTransferTypes(refs []trasaStateRef, transferTypes []string) error {
	for i := range refs {
		completed := make(map[string]bool, len(refs[i].state.CompletedTypes)+len(transferTypes))
		for _, value := range refs[i].state.CompletedTypes {
			completed[normalizeTransferType(value)] = true
		}
		for _, value := range transferTypes {
			completed[normalizeTransferType(value)] = true
		}
		refs[i].state.CompletedTypes = refs[i].state.CompletedTypes[:0]
		for value := range completed {
			if value != "" {
				refs[i].state.CompletedTypes = append(refs[i].state.CompletedTypes, value)
			}
		}
		sort.Strings(refs[i].state.CompletedTypes)
		if err := saveTrasaState(&refs[i]); err != nil {
			return err
		}
	}
	return nil
}

func trasaStatesComplete(refs []trasaStateRef, required []string) bool {
	if len(refs) == 0 {
		return false
	}
	for _, ref := range refs {
		completed := make(map[string]bool, len(ref.state.CompletedTypes))
		for _, value := range ref.state.CompletedTypes {
			completed[normalizeTransferType(value)] = true
		}
		for _, value := range required {
			if !completed[normalizeTransferType(value)] {
				return false
			}
		}
	}
	return true
}

func pendingTransferTypes(refs []trasaStateRef, required []string) []string {
	var pending []string
	for _, requiredType := range required {
		normalized := normalizeTransferType(requiredType)
		completeEverywhere := len(refs) > 0
		for _, ref := range refs {
			found := false
			for _, completedType := range ref.state.CompletedTypes {
				if normalizeTransferType(completedType) == normalized {
					found = true
					break
				}
			}
			if !found {
				completeEverywhere = false
				break
			}
		}
		if !completeEverywhere {
			pending = append(pending, normalized)
		}
	}
	return pending
}

func saveTrasaState(ref *trasaStateRef) error {
	ref.state.UpdatedAt = time.Now().Format(time.RFC3339)
	raw, err := json.MarshalIndent(ref.state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(ref.path), ".vif-trasa-state-*.tmp")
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

func normalizeTransferType(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}
