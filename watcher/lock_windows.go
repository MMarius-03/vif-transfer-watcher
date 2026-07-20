//go:build windows

package watcher

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

type processingLock struct {
	handle windows.Handle
}

func tryAcquireOSLock(key string) (*processingLock, bool, error) {
	hash := sha256.Sum256([]byte(strings.ToLower(key)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\VIFTransferWatcher_%x", hash[:12]))
	if err != nil {
		return nil, false, err
	}
	handle, createErr := windows.CreateMutex(nil, false, name)
	if handle == 0 {
		return nil, false, createErr
	}
	event, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return nil, false, err
	}
	switch event {
	case windows.WAIT_OBJECT_0, windows.WAIT_ABANDONED:
		return &processingLock{handle: handle}, true, nil
	case uint32(windows.WAIT_TIMEOUT):
		_ = windows.CloseHandle(handle)
		return nil, false, nil
	default:
		_ = windows.CloseHandle(handle)
		return nil, false, fmt.Errorf("rezultat neasteptat la blocarea procesarii: 0x%x", event)
	}
}

func (l *processingLock) release() {
	if l == nil || l.handle == 0 {
		return
	}
	_ = windows.ReleaseMutex(l.handle)
	_ = windows.CloseHandle(l.handle)
	l.handle = 0
}
