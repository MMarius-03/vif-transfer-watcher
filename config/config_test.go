package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"input_folder":"in","poll_intervl_sec":10}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err == nil {
		t.Fatal("Load accepted a misspelled configuration field")
	}
}

func TestValidateRejectsSharedFolders(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.OutputFolder = cfg.InputFolder
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted input and output as the same folder")
	}
}

func TestLoadResolvesDefaultsFromConfigFolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"input_folder":"intrare"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.InputFolder != filepath.Join(dir, "intrare") {
		t.Fatalf("InputFolder = %s", cfg.InputFolder)
	}
	if cfg.TraceInputFolder != filepath.Join(dir, "fisiere trasabilitate intrare") {
		t.Fatalf("TraceInputFolder default resolved outside config dir: %s", cfg.TraceInputFolder)
	}
	if cfg.OutputFolder != filepath.Join(dir, "rapoarte finale") {
		t.Fatalf("OutputFolder default resolved outside config dir: %s", cfg.OutputFolder)
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"input_folder":"intrare"}`)...)
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestLoadUsesBothRequiredTransferTypesByDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"input_folder":"intrare"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.RequiredTransferTypes) != 2 || cfg.RequiredTransferTypes[0] != "TR1_2" || cfg.RequiredTransferTypes[1] != "TR1_3" {
		t.Fatalf("RequiredTransferTypes = %v", cfg.RequiredTransferTypes)
	}
}

func TestLoadFillsPriceDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"input_folder":"intrare"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PriceInputFolder != filepath.Join(dir, "fisiere pret intrare") {
		t.Fatalf("PriceInputFolder = %s", cfg.PriceInputFolder)
	}
	if cfg.PriceWaitMinutes != 30 {
		t.Fatalf("PriceWaitMinutes = %d", cfg.PriceWaitMinutes)
	}
}

func TestValidateRejectsSharedPriceFolders(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.PriceInputFolder = cfg.InputFolder
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted transfer input and price input as the same folder")
	}
}

func TestValidateRejectsSharedTraceFolder(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.TraceInputFolder = cfg.InputFolder
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted transfer input and trace input as the same folder")
	}
}

func TestValidateRejectsDuplicateRequiredTransferTypes(t *testing.T) {
	cfg := Defaults(t.TempDir())
	cfg.RequiredTransferTypes = []string{"TR1_2", " tr1_2 "}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted duplicate required transfer types")
	}
}
