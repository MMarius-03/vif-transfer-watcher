package parser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ledongthuc/pdf"
)

var (
	maxPDFBytes    atomic.Int64
	parseTimeoutNS atomic.Int64
)

func init() {
	ConfigureLimits(200, 90)
}

func ConfigureLimits(maxSizeMB, timeoutSec int) {
	maxPDFBytes.Store(int64(maxSizeMB) * 1024 * 1024)
	parseTimeoutNS.Store(int64(time.Duration(timeoutSec) * time.Second))
}

func ExtractText(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("calea PDF este un director: %s", path)
	}
	if info.Size() <= 0 {
		return "", errors.New("PDF gol")
	}
	if limit := maxPDFBytes.Load(); limit > 0 && info.Size() > limit {
		return "", fmt.Errorf("PDF prea mare: %.1f MB (limita %.1f MB)", float64(info.Size())/(1024*1024), float64(limit)/(1024*1024))
	}

	timeout := time.Duration(parseTimeoutNS.Load())
	if tool := findPDFToText(); tool != "" {
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, tool, "-layout", path, "-")
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			text := normalizeText(stdout.String())
			if strings.TrimSpace(text) != "" {
				return text, nil
			}
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("extragerea PDF a depasit %s", timeout)
		}
	}
	return extractTextFallback(path, timeout)
}

type extractionResult struct {
	text string
	err  error
}

func extractTextFallback(path string, timeout time.Duration) (string, error) {
	resultCh := make(chan extractionResult, 1)
	go func() {
		result := extractionResult{}
		defer func() {
			if recovered := recover(); recovered != nil {
				result.err = fmt.Errorf("biblioteca PDF a esuat: %v", recovered)
			}
			resultCh <- result
		}()

		f, reader, err := pdf.Open(path)
		if err != nil {
			result.err = err
			return
		}
		defer f.Close()

		plain, err := reader.GetPlainText()
		if err != nil {
			result.err = err
			return
		}
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, plain); err != nil {
			result.err = err
			return
		}
		result.text = normalizeText(buf.String())
		if strings.TrimSpace(result.text) == "" {
			result.err = errors.New("nu s-a extras text din PDF")
		}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case result := <-resultCh:
		return result.text, result.err
	case <-timer.C:
		return "", fmt.Errorf("extragerea PDF a depasit %s", timeout)
	}
}

func ReadPDFPreview(path string, limit int) (string, error) {
	text, err := ExtractText(path)
	if err != nil {
		return "", err
	}
	if limit > 0 && len(text) > limit {
		text = text[:limit]
	}
	return text, nil
}

func normalizeText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\u00a0", " ")
	text = strings.ReplaceAll(text, "\t", " ")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

func findPDFToText() string {
	if path, err := exec.LookPath("pdftotext"); err == nil {
		return path
	}
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "pdftotext.exe"),
			filepath.Join(dir, "poppler", "pdftotext.exe"),
			filepath.Join(dir, "poppler", "bin", "pdftotext.exe"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "pdftotext.exe"),
			filepath.Join(cwd, "poppler", "pdftotext.exe"),
			filepath.Join(cwd, "poppler", "bin", "pdftotext.exe"),
		)
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
