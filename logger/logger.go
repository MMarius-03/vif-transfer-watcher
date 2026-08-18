package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	dir            string
	mu             sync.Mutex
	lastCleanupDay string
}

const logRetentionDays = 90

func New(dir string) *Logger {
	return &Logger{dir: dir}
}

func (l *Logger) Infof(format string, args ...any) {
	l.write("INFO", format, args...)
}

func (l *Logger) Warnf(format string, args ...any) {
	l.write("WARN", format, args...)
}

func (l *Logger) Errorf(format string, args ...any) {
	l.write("ERROR", format, args...)
}

func (l *Logger) write(level, format string, args ...any) {
	now := time.Now()
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("[%s] %-5s %s\n", now.Format("2006-01-02 15:04:05"), level, msg)

	fmt.Print(line)

	if l.dir == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(l.dir, 0755); err != nil {
		fmt.Printf("[%s] ERROR cannot create log dir: %v\n", now.Format("2006-01-02 15:04:05"), err)
		return
	}
	dayKey := now.Format("2006-01-02")
	if l.lastCleanupDay != dayKey {
		l.cleanupOldLogs(now)
		l.lastCleanupDay = dayKey
	}
	path := filepath.Join(l.dir, "watcher_"+now.Format("2006-01-02")+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Printf("[%s] ERROR cannot open log file: %v\n", now.Format("2006-01-02 15:04:05"), err)
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

func (l *Logger) cleanupOldLogs(now time.Time) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}
	cutoff := now.AddDate(0, 0, -logRetentionDays)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if len(name) != len("watcher_2006-01-02.log") || name[:8] != "watcher_" || filepath.Ext(name) != ".log" {
			continue
		}
		day, err := time.Parse("2006-01-02", name[8:18])
		if err == nil && day.Before(cutoff) {
			_ = os.Remove(filepath.Join(l.dir, name))
		}
	}
}
