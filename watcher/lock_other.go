//go:build !windows

package watcher

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type processingLock struct {
	path string
	file *os.File
}

func tryAcquireOSLock(key string) (*processingLock, bool, error) {
	hash := sha256.Sum256([]byte(strings.ToLower(key)))
	path := filepath.Join(os.TempDir(), fmt.Sprintf("vif-watcher-%x.lock", hash[:12]))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &processingLock{path: path, file: file}, true, nil
}

func (l *processingLock) release() {
	if l == nil {
		return
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	_ = os.Remove(l.path)
}
