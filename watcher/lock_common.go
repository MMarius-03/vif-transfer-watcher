package watcher

import (
	"strings"
	"sync"
)

var localLocks sync.Map

type combinedProcessingLock struct {
	osLock    *processingLock
	localLock *sync.Mutex
}

func tryAcquireProcessingLock(key string) (*combinedProcessingLock, bool, error) {
	normalized := strings.ToLower(key)
	value, _ := localLocks.LoadOrStore(normalized, &sync.Mutex{})
	local := value.(*sync.Mutex)
	if !local.TryLock() {
		return nil, false, nil
	}
	osLock, acquired, err := tryAcquireOSLock(key)
	if err != nil || !acquired {
		local.Unlock()
		return nil, acquired, err
	}
	return &combinedProcessingLock{osLock: osLock, localLock: local}, true, nil
}

func (l *combinedProcessingLock) release() {
	if l == nil {
		return
	}
	l.osLock.release()
	l.localLock.Unlock()
}
