//go:build !windows

package watcher

import "os"

func replaceFile(src, dest string) error {
	return os.Rename(src, dest)
}
