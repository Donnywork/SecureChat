package vault

import (
	"path/filepath"

	"golang.org/x/sys/unix"
)

func publishNewFile(from, to string) error {
	if err := unix.RenamexNp(from, to, unix.RENAME_EXCL); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(to))
}
