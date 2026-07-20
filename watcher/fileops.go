package watcher

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type fileVersion struct {
	size    int64
	modTime time.Time
}

func readFileVersion(path string) (fileVersion, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileVersion{}, err
	}
	return fileVersion{size: info.Size(), modTime: info.ModTime()}, nil
}

func sameFileVersion(path string, before fileVersion) (bool, error) {
	after, err := readFileVersion(path)
	if err != nil {
		return false, err
	}
	return before.size == after.size && before.modTime.Equal(after.modTime), nil
}

func validatePDFEnvelope(path string, maxBytes int64) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < 16 {
		return fmt.Errorf("PDF prea mic sau incomplet (%d bytes)", info.Size())
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return fmt.Errorf("PDF prea mare: %.1f MB (limita %.1f MB)", float64(info.Size())/(1024*1024), float64(maxBytes)/(1024*1024))
	}
	header := make([]byte, 8)
	if _, err := io.ReadFull(file, header); err != nil {
		return err
	}
	if !bytes.HasPrefix(header, []byte("%PDF-")) {
		return fmt.Errorf("semnatura %%PDF lipseste")
	}
	tailSize := int64(4096)
	if info.Size() < tailSize {
		tailSize = info.Size()
	}
	tail := make([]byte, tailSize)
	if _, err := file.ReadAt(tail, info.Size()-tailSize); err != nil && err != io.EOF {
		return err
	}
	if !bytes.Contains(tail, []byte("%%EOF")) {
		return fmt.Errorf("marcajul %%%%EOF lipseste; PDF-ul este trunchiat")
	}
	return nil
}

func fingerprintFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func moveUnique(src, destDir string) error {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}
	dest := nextUniquePath(destDir, filepath.Base(src))
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	return copyThenRemove(src, dest)
}

func nextUniquePath(destDir, base string) string {
	dest := filepath.Join(destDir, base)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return dest
	}
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	stamp := time.Now().Format("20060102_150405")
	for i := 0; ; i++ {
		suffix := stamp
		if i > 0 {
			suffix = fmt.Sprintf("%s_%02d", stamp, i)
		}
		candidate := filepath.Join(destDir, fmt.Sprintf("%s_%s%s", name, suffix, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func cleanupProcessedPDFs(processedDir string) (int, error) {
	entries, err := os.ReadDir(processedDir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			continue
		}
		path := filepath.Join(processedDir, entry.Name())
		if err := os.Remove(path); err != nil {
			return removed, fmt.Errorf("nu pot sterge sursa procesata anterior %s: %w", path, err)
		}
		removed++
	}
	return removed, nil
}

func copyThenRemove(src, dest string) error {
	before, err := readFileVersion(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".vif-move-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	sourceHash := sha256.New()
	if _, err = io.Copy(io.MultiWriter(tmp, sourceHash), in); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	copiedFingerprint, err := fingerprintFile(tmpPath)
	if err != nil {
		return err
	}
	if copiedFingerprint != fmt.Sprintf("%x", sourceHash.Sum(nil)) {
		return fmt.Errorf("verificarea copiei a esuat pentru %s", src)
	}
	unchanged, err := sameFileVersion(src, before)
	if err != nil || !unchanged {
		return fmt.Errorf("sursa s-a modificat in timpul copierii: %s", src)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		if rollbackErr := os.Remove(dest); rollbackErr != nil {
			return fmt.Errorf("copiat in %s, sursa nu a putut fi stearsa (%v), iar copia nu a putut fi retrasa: %w", dest, err, rollbackErr)
		}
		return fmt.Errorf("sursa nu a putut fi stearsa dupa copiere; copia a fost retrasa: %w", err)
	}
	return nil
}
