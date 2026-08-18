package logger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoggerRemovesOnlyExpiredOwnedLogs(t *testing.T) {
	dir := t.TempDir()
	oldName := "watcher_" + time.Now().AddDate(0, 0, -100).Format("2006-01-02") + ".log"
	recentName := "watcher_" + time.Now().AddDate(0, 0, -10).Format("2006-01-02") + ".log"
	for _, name := range []string{oldName, recentName, "operator.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	New(dir).Infof("cleanup test")
	if _, err := os.Stat(filepath.Join(dir, oldName)); !os.IsNotExist(err) {
		t.Fatalf("expired log was not removed: %v", err)
	}
	for _, name := range []string{recentName, "operator.log"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("unexpired or unrelated log was removed: %s: %v", name, err)
		}
	}
}
