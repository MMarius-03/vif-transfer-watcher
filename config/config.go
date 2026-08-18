package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	InputFolder           string   `json:"input_folder"`
	TraceInputFolder      string   `json:"trace_input_folder"`
	OutputFolder          string   `json:"output_folder"`
	ProcessedFolder       string   `json:"processed_folder"`
	ErrorFolder           string   `json:"error_folder"`
	LogFolder             string   `json:"log_folder"`
	PollIntervalSec       int      `json:"poll_interval_sec"`
	FileStableSec         int      `json:"file_stable_sec"`
	TransferWaitMinutes   int      `json:"transfer_wait_minutes"`
	PriceInputFolder      string   `json:"price_input_folder"`
	PriceOutputFolder     string   `json:"price_output_folder"`
	PriceProcessedFolder  string   `json:"price_processed_folder"`
	PriceErrorFolder      string   `json:"price_error_folder"`
	PriceWaitMinutes      int      `json:"price_wait_minutes"`
	MaxPDFSizeMB          int      `json:"max_pdf_size_mb"`
	PDFParseTimeoutSec    int      `json:"pdf_parse_timeout_sec"`
	CleanupPreviousRun    bool     `json:"cleanup_previous_run"`
	RequiredTransferTypes []string `json:"required_transfer_types"`
	TransferPattern       string   `json:"transfer_pattern"`
	TrasabilitatePattern  string   `json:"trasabilitate_pattern"`
}

func Defaults(baseDir string) Config {
	return Config{
		InputFolder:           filepath.Join(baseDir, "fisiere transfer intrare"),
		TraceInputFolder:      filepath.Join(baseDir, "fisiere trasabilitate intrare"),
		OutputFolder:          filepath.Join(baseDir, "rapoarte finale"),
		ProcessedFolder:       filepath.Join(baseDir, "processed"),
		ErrorFolder:           filepath.Join(baseDir, "errors"),
		LogFolder:             filepath.Join(baseDir, "logs"),
		PollIntervalSec:       10,
		FileStableSec:         5,
		TransferWaitMinutes:   30,
		PriceInputFolder:      filepath.Join(baseDir, "fisiere pret intrare"),
		PriceWaitMinutes:      30,
		MaxPDFSizeMB:          200,
		PDFParseTimeoutSec:    90,
		CleanupPreviousRun:    false,
		RequiredTransferTypes: []string{"TR1_2", "TR1_3"},
		TransferPattern:       "*.pdf",
		TrasabilitatePattern:  "*.pdf",
	}
}

func Load(path string) (Config, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Config{}, "", err
	}

	configPath := path
	if configPath == "" {
		// A Windows Service often starts in System32. Prefer the configuration
		// installed next to the executable so its working directory cannot alter it.
		if exe, exeErr := os.Executable(); exeErr == nil {
			exeConfig := filepath.Join(filepath.Dir(exe), "config.json")
			if _, statErr := os.Stat(exeConfig); statErr == nil {
				configPath = exeConfig
			}
		}
		if configPath == "" {
			cwdConfig := filepath.Join(cwd, "config.json")
			if _, statErr := os.Stat(cwdConfig); statErr == nil {
				configPath = cwdConfig
			}
		}
	}

	if configPath == "" {
		cfg := Defaults(cwd)
		if err := cfg.Validate(); err != nil {
			return Config{}, "", err
		}
		return cfg, cwd, nil
	}
	configPath, err = filepath.Abs(configPath)
	if err != nil {
		return Config{}, "", err
	}
	baseDir := filepath.Dir(configPath)
	cfg := Defaults(baseDir)

	raw, err := os.ReadFile(configPath)
	if err != nil {
		return Config{}, "", err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, "", err
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return Config{}, "", err
	}
	cfg.resolve(baseDir)
	cfg.applyDefaults(baseDir)
	if err := cfg.Validate(); err != nil {
		return Config{}, "", fmt.Errorf("config invalid %s: %w", configPath, err)
	}
	return cfg, baseDir, nil
}

func (c *Config) EnsureDirs() error {
	if err := c.Validate(); err != nil {
		return err
	}
	for _, dir := range []string{
		c.InputFolder, c.TraceInputFolder, c.PriceInputFolder, c.OutputFolder,
		c.ProcessedFolder, c.ErrorFolder,
		c.LogFolder,
	} {
		if dir == "" {
			return errors.New("config contains an empty folder path")
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) applyDefaults(baseDir string) {
	def := Defaults(baseDir)
	if c.InputFolder == "" {
		c.InputFolder = def.InputFolder
	}
	if c.TraceInputFolder == "" {
		c.TraceInputFolder = def.TraceInputFolder
	}
	if c.OutputFolder == "" {
		c.OutputFolder = def.OutputFolder
	}
	if c.ProcessedFolder == "" {
		c.ProcessedFolder = def.ProcessedFolder
	}
	if c.ErrorFolder == "" {
		c.ErrorFolder = def.ErrorFolder
	}
	if c.LogFolder == "" {
		c.LogFolder = def.LogFolder
	}
	if c.PollIntervalSec <= 0 {
		c.PollIntervalSec = def.PollIntervalSec
	}
	if c.FileStableSec <= 0 {
		c.FileStableSec = def.FileStableSec
	}
	if c.TransferWaitMinutes <= 0 {
		c.TransferWaitMinutes = def.TransferWaitMinutes
	}
	if c.PriceInputFolder == "" {
		c.PriceInputFolder = def.PriceInputFolder
	}
	if c.PriceWaitMinutes <= 0 {
		c.PriceWaitMinutes = def.PriceWaitMinutes
	}
	if c.MaxPDFSizeMB <= 0 {
		c.MaxPDFSizeMB = def.MaxPDFSizeMB
	}
	if c.PDFParseTimeoutSec <= 0 {
		c.PDFParseTimeoutSec = def.PDFParseTimeoutSec
	}
	if len(c.RequiredTransferTypes) == 0 {
		c.RequiredTransferTypes = append([]string(nil), def.RequiredTransferTypes...)
	}
	if c.TransferPattern == "" {
		c.TransferPattern = def.TransferPattern
	}
	if c.TrasabilitatePattern == "" {
		c.TrasabilitatePattern = def.TrasabilitatePattern
	}
}

func (c Config) Validate() error {
	if c.PollIntervalSec < 1 || c.PollIntervalSec > 3600 {
		return fmt.Errorf("poll_interval_sec trebuie sa fie intre 1 si 3600")
	}
	if c.FileStableSec < 1 || c.FileStableSec > 3600 {
		return fmt.Errorf("file_stable_sec trebuie sa fie intre 1 si 3600")
	}
	if c.TransferWaitMinutes < 1 || c.TransferWaitMinutes > 7*24*60 {
		return fmt.Errorf("transfer_wait_minutes trebuie sa fie intre 1 si 10080")
	}
	if c.PriceWaitMinutes < 1 || c.PriceWaitMinutes > 7*24*60 {
		return fmt.Errorf("price_wait_minutes trebuie sa fie intre 1 si 10080")
	}
	if c.MaxPDFSizeMB < 1 || c.MaxPDFSizeMB > 2048 {
		return fmt.Errorf("max_pdf_size_mb trebuie sa fie intre 1 si 2048")
	}
	if c.PDFParseTimeoutSec < 5 || c.PDFParseTimeoutSec > 3600 {
		return fmt.Errorf("pdf_parse_timeout_sec trebuie sa fie intre 5 si 3600")
	}
	seenTypes := make(map[string]bool, len(c.RequiredTransferTypes))
	for _, transferType := range c.RequiredTransferTypes {
		transferType = strings.ToUpper(strings.TrimSpace(transferType))
		if transferType == "" {
			return fmt.Errorf("required_transfer_types contine o valoare goala")
		}
		if seenTypes[transferType] {
			return fmt.Errorf("required_transfer_types contine duplicatul %s", transferType)
		}
		seenTypes[transferType] = true
	}

	paths := map[string]string{
		"input_folder": c.InputFolder, "trace_input_folder": c.TraceInputFolder,
		"price_input_folder": c.PriceInputFolder, "output_folder": c.OutputFolder,
		"processed_folder": c.ProcessedFolder, "error_folder": c.ErrorFolder,
		"log_folder": c.LogFolder,
	}
	seen := make(map[string]string, len(paths))
	for label, path := range paths {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("%s este gol", label)
		}
		key := strings.ToLower(filepath.Clean(path))
		if previous, ok := seen[key]; ok {
			return fmt.Errorf("%s si %s indica acelasi folder", previous, label)
		}
		seen[key] = label
	}
	return nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return errors.New("config.json contine mai multe valori JSON")
}

func (c *Config) resolve(baseDir string) {
	c.InputFolder = resolvePath(baseDir, c.InputFolder)
	c.TraceInputFolder = resolvePath(baseDir, c.TraceInputFolder)
	c.OutputFolder = resolvePath(baseDir, c.OutputFolder)
	c.ProcessedFolder = resolvePath(baseDir, c.ProcessedFolder)
	c.ErrorFolder = resolvePath(baseDir, c.ErrorFolder)
	c.PriceInputFolder = resolvePath(baseDir, c.PriceInputFolder)
	c.PriceOutputFolder = resolvePath(baseDir, c.PriceOutputFolder)
	c.PriceProcessedFolder = resolvePath(baseDir, c.PriceProcessedFolder)
	c.PriceErrorFolder = resolvePath(baseDir, c.PriceErrorFolder)
	c.LogFolder = resolvePath(baseDir, c.LogFolder)
}

func resolvePath(baseDir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Clean(filepath.Join(baseDir, path))
}
