package watcher

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vif_watcher/config"
	"vif_watcher/logger"
	"vif_watcher/model"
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

func TestTruncatedPDFStaysInInput(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.InputFolder, "transfer_incomplet.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\npartial-data-without-eof"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true})
	if err == nil {
		t.Fatal("truncated PDF did not produce an error")
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("truncated PDF did not remain in input: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(cfg.ErrorFolder, filepath.Base(path))); !os.IsNotExist(statErr) {
		t.Fatalf("truncated PDF was moved before a complete run: %v", statErr)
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

func TestNextSuccessfulRunRetainsPreviousSourceBackup(t *testing.T) {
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
	assertProcessedPDFs(t, cfg.ProcessedFolder,
		"ziua-1-2-3-trasabilitate.pdf", "ziua-3-transfer-sc1-sc2.pdf", "ziua-3-transfer-sc1-sc3.pdf",
		"ziua-2-3-4-trasabilitate.pdf", "ziua-4-transfer-sc1-sc2.pdf", "ziua-4-transfer-sc1-sc3.pdf")
	if _, err := os.Stat(filepath.Join(cfg.ProcessedFolder, ".vif-state")); err != nil {
		t.Fatalf("persistent duplicate state was removed: %v", err)
	}
}

func TestSharedArchiveRecoveryKeepsVerifiedCopiesAndFinishesRemoval(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	sourceDir := filepath.Join(t.TempDir(), "sources")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	sourceA := writeMinimalPDF(t, filepath.Join(sourceDir, "a.pdf"), "A")
	sourceB := writeMinimalPDF(t, filepath.Join(sourceDir, "b.pdf"), "B")
	stateDir := filepath.Join(cfg.ProcessedFolder, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatal(err)
	}
	ref := &sharedBatchStateRef{
		path:  filepath.Join(stateDir, "batch_recovery.json"),
		state: sharedBatchState{Fingerprint: "recovery", TransferOutputs: map[string]string{}},
	}
	entries, err := planSharedArchive([]string{sourceA, sourceB}, cfg.ProcessedFolder)
	if err != nil {
		t.Fatal(err)
	}
	ref.state.ArchiveEntries = entries
	if err := saveSharedBatchState(ref); err != nil {
		t.Fatal(err)
	}
	if err := copyVerified(entries[0].SourcePath, entries[0].DestinationPath, entries[0].Fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := w.recoverSharedArchives(); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{sourceA, sourceB} {
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatalf("source remained after recovery: %s (%v)", source, err)
		}
	}
	for _, entry := range entries {
		if fingerprint, err := fingerprintFile(entry.DestinationPath); err != nil || fingerprint != entry.Fingerprint {
			t.Fatalf("invalid recovered archive %s: %v", entry.DestinationPath, err)
		}
	}
}

func TestSharedArchiveNeverDeletesPreviousBackups(t *testing.T) {
	cfg := testConfig(t)
	w := New(cfg, logger.New(""))
	oldBackup := writeMinimalPDF(t, filepath.Join(cfg.ProcessedFolder, "old.pdf"), "OLD")
	source := writeMinimalPDF(t, filepath.Join(t.TempDir(), "new.pdf"), "NEW")
	ref := &sharedBatchStateRef{
		path:  filepath.Join(cfg.ProcessedFolder, ".vif-state", "batch_keep.json"),
		state: sharedBatchState{Fingerprint: "keep", TransferOutputs: map[string]string{}},
	}
	if err := os.MkdirAll(filepath.Dir(ref.path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := w.archiveSharedBatch([]string{source}, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldBackup); err != nil {
		t.Fatalf("previous backup was deleted: %v", err)
	}
}

func TestCorruptArchiveStateIsQuarantinedWithoutBlocking(t *testing.T) {
	cfg := testConfig(t)
	stateDir := filepath.Join(cfg.ProcessedFolder, ".vif-state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(stateDir, "batch_corrupt.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := New(cfg, logger.New("")).recoverSharedArchives(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("corrupt state was not quarantined: %v", err)
	}
	quarantined, _ := filepath.Glob(path + ".invalid-*")
	if len(quarantined) != 1 {
		t.Fatalf("quarantined states = %v", quarantined)
	}
}

func TestAutomaticVITA3MultiPriceFlowRealReports(t *testing.T) {
	root := `C:\Users\Marius\Desktop\fisiere pentru teste`
	fixtures := []string{
		"transfer 03 sc1--sc2.pdf", "transfer 03  sc1--sc3.pdf",
		"raport trasabilitate 25__03.pdf", "pret raport nou.pdf", "pret raport 01-03.pdf",
	}
	for _, name := range fixtures {
		if _, err := os.Stat(filepath.Join(root, name)); os.IsNotExist(err) {
			t.Skipf("fixture local absent: %s", name)
		}
	}
	cfg := testConfig(t)
	copyExternalFixture(t, filepath.Join(root, fixtures[0]), cfg.InputFolder)
	copyExternalFixture(t, filepath.Join(root, fixtures[1]), cfg.InputFolder)
	copyExternalFixture(t, filepath.Join(root, fixtures[2]), cfg.TraceInputFolder)
	copyExternalFixture(t, filepath.Join(root, fixtures[3]), cfg.PriceInputFolder)
	copyExternalFixture(t, filepath.Join(root, fixtures[4]), cfg.PriceInputFolder)

	outputs, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 3 {
		t.Fatalf("outputs = %v", outputs)
	}
	for _, name := range []string{
		"Trasabilitate+Pret 03.08.2026.pdf",
		"Transfer 1_2 detaliat 03.08.2026.pdf",
		"Transfer 1_3 detaliat 03.08.2026.pdf",
	} {
		if _, err := os.Stat(filepath.Join(cfg.OutputFolder, name)); err != nil {
			t.Fatalf("missing output %s: %v", name, err)
		}
	}
	assertProcessedPDFs(t, cfg.ProcessedFolder, fixtures...)
}

func TestSharedTransferTargetDateUsesTransferEndDate(t *testing.T) {
	transfers := []parsedTransfer{
		{path: `C:\input\transfer-1-2.pdf`, report: model.TransferReport{DataInceput: "06/08/2026", DataSfarsit: "07/08/2026"}},
		{path: `C:\input\transfer-1-3.pdf`, report: model.TransferReport{DataInceput: "07/08/2026", DataSfarsit: "07/08/2026"}},
	}
	got, err := sharedTransferTargetDate(transfers)
	if err != nil {
		t.Fatal(err)
	}
	if got != "07/08/2026" {
		t.Fatalf("data tinta = %s", got)
	}
}

func TestSharedTransferTargetDateRejectsMixedDays(t *testing.T) {
	transfers := []parsedTransfer{
		{path: `C:\input\transfer-1-2.pdf`, report: model.TransferReport{DataSfarsit: "07/08/2026"}},
		{path: `C:\input\transfer-1-3.pdf`, report: model.TransferReport{DataSfarsit: "08/08/2026"}},
	}
	if _, err := sharedTransferTargetDate(transfers); err == nil {
		t.Fatal("transferurile din zile diferite au fost acceptate")
	}
}

func TestPriceSetFingerprintIncludesTransferDate(t *testing.T) {
	trace := writeMinimalPDF(t, filepath.Join(t.TempDir(), "trace.pdf"), "TRACE")
	price := writeMinimalPDF(t, filepath.Join(t.TempDir(), "price.pdf"), "PRICE")
	first, err := fingerprintPriceSetForDate(trace, []string{price}, "07/08/2026")
	if err != nil {
		t.Fatal(err)
	}
	second, err := fingerprintPriceSetForDate(trace, []string{price}, "08/08/2026")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("starea persistenta este identica pentru doua date de transfer")
	}
}

func TestAutomaticFlowKeepsTransferUntilTraceAndPriceExist(t *testing.T) {
	cfg := testConfig(t)
	remaining := copyFixture(t, transferSC3Fixture, cfg.InputFolder)
	if _, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(remaining); err != nil {
		t.Fatalf("transfer was removed before trace and price existed: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(cfg.ErrorFolder, "*.pdf")); len(matches) != 0 {
		t.Fatalf("completed transfer was moved to errors: %v", matches)
	}
}

func TestAutomaticFlowRejectsTraceabilityInTransferFolder(t *testing.T) {
	cfg := testConfig(t)
	wrongFolder := copyFixture(t, trasaFixture, cfg.InputFolder)
	if _, err := New(cfg, logger.New("")).ProcessAvailable(ProcessOptions{MoveFiles: true, IgnoreStability: true}); err == nil {
		t.Fatal("traceability in transfer folder did not produce an error")
	}
	if _, err := os.Stat(wrongFolder); err != nil {
		t.Fatalf("wrongly placed traceability did not remain in input: %v", err)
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

func writeMinimalPDF(t *testing.T, path, marker string) string {
	t.Helper()
	raw := []byte("%PDF-1.4\n% " + marker + "\n12345678901234567890\n%%EOF\n")
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func copyExternalFixture(t *testing.T, source, destDir string) string {
	t.Helper()
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(destDir, filepath.Base(source))
	if err := os.WriteFile(destination, raw, 0644); err != nil {
		t.Fatal(err)
	}
	return destination
}
