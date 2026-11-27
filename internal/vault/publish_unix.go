//go:build !windows

package vault

import (
	"os"
	"path/filepath"
)

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func publish(from, to string, replaceFile bool) error {
	if !replaceFile {
		if err := syncDirectory(from); err != nil {
			return err
		}
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(to))
}
