package watcher

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vif_watcher/config"
	"vif_watcher/logger"
)

const (
	transferSC2Fixture = "transfer 17-20 sc1--sc2 (fisier de transfer).pdf"
	transferSC3Fixture = "transfer 17-20 sc1--sc3 (fisier de transfer).pdf"
	trasaFixture       = "nr abator si lot samcom 17-20(fisier de unde luam nr abator pentru lotul respectiv plus in caz de nevoie lot samcom).pdf"
)

func TestProcessingLockRejectsSecondProcessor(t *testing.T) {
	key := filepath.Join(t.TempDir(), "input")
	first, acquired, err := tryAcquireProcessingLock(key)
	if err != nil || !acquired {
		t.Fatalf("first lock: acquired=%v err=%v", acquired, err)
	}
	defer first.release()
	second, acquired, err := tryAcquireProcessingLock(key)
	if err != nil {
		t.Fatal(err)
	}
	if acquired {
		second.release()
		t.Fatal("second processor acquired the same lock")
	}
}

func TestTruncatedPDFMovesToErrors(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.InputFolder, "transfer_incomplet.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\npartial-data-without-eof"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true})
	if err == nil {
		t.Fatal("truncated PDF did not produce an error")
	}
	if _, statErr := os.Stat(filepath.Join(cfg.ErrorFolder, filepath.Base(path))); statErr != nil {
		t.Fatalf("truncated PDF was not moved to errors: %v", statErr)
	}
}

func TestObservedStabilityRequiresUnchangedFile(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	w.observeChanges = true
	path := filepath.Join(cfg.InputFolder, "observed.pdf")
	if err := os.WriteFile(path, []byte("first"), 0644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	now := time.Now()
	if w.isStable(path, info, now, false) {
		t.Fatal("newly observed file was considered stable")
	}
	observation := w.observations[path]
	observation.firstSeen = now.Add(-2 * time.Second)
	w.observations[path] = observation
	if !w.isStable(path, info, now, false) {
		t.Fatal("unchanged observed file did not become stable")
	}
	if err := os.WriteFile(path, []byte("changed-size"), 0644); err != nil {
		t.Fatal(err)
	}
	changed, _ := os.Stat(path)
	if w.isStable(path, changed, now, false) {
		t.Fatal("changed file remained stable")
	}
}

func TestFutureTimestampDoesNotBlockOnce(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	path := filepath.Join(cfg.InputFolder, "future.pdf")
	if err := os.WriteFile(path, []byte("complete placeholder"), 0644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if !w.isStable(path, info, time.Now(), false) {
		t.Fatal("future timestamp blocked one-shot processing")
	}
}

func TestSuccessfulProcessingIsIdempotent(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	transfer := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	trasa := copyFixture(t, trasaFixture, cfg.InputFolder)

	outputs, err := w.ProcessFiles([]string{transfer}, []string{trasa}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 1 {
		t.Fatalf("outputs = %d", len(outputs))
	}
	firstOutput := outputs[0]
	if _, err := os.Stat(firstOutput); err != nil {
		t.Fatal(err)
	}

	transfer = copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	trasa = copyFixture(t, trasaFixture, cfg.InputFolder)
	outputs, err = w.ProcessFiles([]string{transfer}, []string{trasa}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 1 || outputs[0] != firstOutput {
		t.Fatalf("duplicate generated a different output: %v", outputs)
	}
	pdfs, err := filepath.Glob(filepath.Join(cfg.OutputFolder, "*.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pdfs) != 1 {
		t.Fatalf("output PDFs after duplicate = %d", len(pdfs))
	}
	if leftovers, _ := filepath.Glob(filepath.Join(cfg.OutputFolder, ".vif-report-*.tmp")); len(leftovers) != 0 {
		t.Fatalf("temporary report files left behind: %v", leftovers)
	}
}

func TestTraceabilityWaitsForBothTransferTypes(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	trasa := copyFixture(t, trasaFixture, cfg.InputFolder)
	transferSC2 := copyFixture(t, transferSC2Fixture, cfg.InputFolder)

	if _, err := w.ProcessFiles([]string{transferSC2}, []string{trasa}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trasa); err != nil {
		t.Fatalf("traceability was removed after only SC1->SC2: %v", err)
	}
	if _, err := os.Stat(transferSC2); !os.IsNotExist(err) {
		t.Fatalf("completed SC1->SC2 transfer remained in input: %v", err)
	}
	assertProcessedPDFs(t, cfg.ProcessedFolder, transferSC2Fixture)

	transferSC3 := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	if _, err := w.ProcessFiles([]string{transferSC3}, []string{trasa}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trasa); !os.IsNotExist(err) {
		t.Fatalf("traceability remained in input after both transfers: %v", err)
	}
	assertProcessedPDFs(t, cfg.ProcessedFolder, transferSC2Fixture, transferSC3Fixture, trasaFixture)
}

func TestNextSuccessfulRunReplacesPreviousSourceBackup(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))

	day3TransferSC2 := copyFixtureAs(t, transferSC2Fixture, "ziua-3-transfer-sc1-sc2.pdf", cfg.InputFolder)
	day3TransferSC3 := copyFixtureAs(t, transferSC3Fixture, "ziua-3-transfer-sc1-sc3.pdf", cfg.InputFolder)
	day123Trasa := copyFixtureAs(t, trasaFixture, "ziua-1-2-3-trasabilitate.pdf", cfg.InputFolder)
	if _, err := w.ProcessFiles([]string{day3TransferSC2, day3TransferSC3}, []string{day123Trasa}, true); err != nil {
		t.Fatal(err)
	}
	assertProcessedPDFs(t, cfg.ProcessedFolder, "ziua-1-2-3-trasabilitate.pdf", "ziua-3-transfer-sc1-sc2.pdf", "ziua-3-transfer-sc1-sc3.pdf")

	day4TransferSC2 := copyFixtureAs(t, transferSC2Fixture, "ziua-4-transfer-sc1-sc2.pdf", cfg.InputFolder)
	day4TransferSC3 := copyFixtureAs(t, transferSC3Fixture, "ziua-4-transfer-sc1-sc3.pdf", cfg.InputFolder)
	day234Trasa := copyModifiedFixtureAs(t, trasaFixture, "ziua-2-3-4-trasabilitate.pdf", cfg.InputFolder)
	if _, err := w.ProcessFiles([]string{day4TransferSC2, day4TransferSC3}, []string{day234Trasa}, true); err != nil {
		t.Fatal(err)
	}
	assertProcessedPDFs(t, cfg.ProcessedFolder, "ziua-2-3-4-trasabilitate.pdf", "ziua-4-transfer-sc1-sc2.pdf", "ziua-4-transfer-sc1-sc3.pdf")
	if _, err := os.Stat(filepath.Join(cfg.ProcessedFolder, ".vif-state")); err != nil {
		t.Fatalf("persistent duplicate state was removed: %v", err)
	}
}

func TestCompletedTransferIsRecoveredWithoutTrasabilitate(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	transfer := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	trasa := copyFixture(t, trasaFixture, cfg.InputFolder)
	if _, err := w.ProcessFiles([]string{transfer}, []string{trasa}, true); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(trasa); err != nil {
		t.Fatal(err)
	}
	remaining := copyFixtureAs(t, transferSC3Fixture, "transfer-ramas-dupa-intrerupere.pdf", cfg.InputFolder)
	if _, err := w.ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(remaining); !os.IsNotExist(err) {
		t.Fatalf("completed transfer remained in input: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(cfg.ErrorFolder, "*.pdf")); len(matches) != 0 {
		t.Fatalf("completed transfer was moved to errors: %v", matches)
	}
}

func TestCompletedTraceabilityIsArchivedAfterRestart(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	trasa := copyFixture(t, trasaFixture, cfg.InputFolder)
	transferSC2 := copyFixture(t, transferSC2Fixture, cfg.InputFolder)
	transferSC3 := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	if _, err := w.ProcessFiles([]string{transferSC2, transferSC3}, []string{trasa}, true); err != nil {
		t.Fatal(err)
	}

	leftBehind := copyFixture(t, trasaFixture, cfg.InputFolder)
	if _, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftBehind); !os.IsNotExist(err) {
		t.Fatalf("completed traceability remained after restart: %v", err)
	}
}

func TestOutputFailurePreservesInputs(t *testing.T) {
	cfg := testConfig(t)
	badOutput := filepath.Join(filepath.Dir(cfg.OutputFolder), "output-is-a-file")
	if err := os.WriteFile(badOutput, []byte("occupied"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg.OutputFolder = badOutput
	transfer := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	trasa := copyFixture(t, trasaFixture, cfg.InputFolder)
	if _, err := New(cfg, logger.New("")).ProcessFiles([]string{transfer}, []string{trasa}, true); err == nil {
		t.Fatal("processing unexpectedly succeeded with output path occupied by a file")
	}
	if _, err := os.Stat(transfer); err != nil {
		t.Fatalf("transfer was lost after output failure: %v", err)
	}
	if _, err := os.Stat(trasa); err != nil {
		t.Fatalf("trasa was lost after output failure: %v", err)
	}
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	cfg := config.Defaults(root)
	cfg.PollIntervalSec = 1
	cfg.FileStableSec = 1
	cfg.TransferWaitMinutes = 1
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func copyFixture(t *testing.T, name, destDir string) string {
	return copyFixtureAs(t, name, name, destDir)
}

func copyFixtureAs(t *testing.T, fixtureName, destName, destDir string) string {
	t.Helper()
	src := filepath.Join("..", "fisiere de test", fixtureName)
	raw, err := os.ReadFile(src)
	if os.IsNotExist(err) {
		t.Skipf("fixture local absent: %s", src)
	}
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(destDir, destName)
	if err := os.WriteFile(dest, raw, 0644); err != nil {
		t.Fatal(err)
	}
	return dest
}

func copyModifiedFixtureAs(t *testing.T, fixtureName, destName, destDir string) string {
	t.Helper()
	dest := copyFixtureAs(t, fixtureName, destName, destDir)
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	eof := bytes.LastIndex(raw, []byte("%%EOF"))
	if eof < 0 {
		t.Fatal("fixture has no PDF EOF marker")
	}
	modified := make([]byte, 0, len(raw)+24)
	modified = append(modified, raw[:eof]...)
	modified = append(modified, []byte("% distinct test batch\n")...)
	modified = append(modified, raw[eof:]...)
	if err := os.WriteFile(dest, modified, 0644); err != nil {
		t.Fatal(err)
	}
	return dest
}

func assertProcessedPDFs(t *testing.T, dir string, expected ...string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != len(expected) {
		t.Fatalf("processed PDFs = %v, expected %v", paths, expected)
	}
	for _, name := range expected {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected processed file %s: %v", name, err)
		}
	}
}
