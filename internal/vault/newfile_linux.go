package vault

import (
	"path/filepath"

	"golang.org/x/sys/unix"
)

func publishNewFile(from, to string) error {
	if err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(to))
}
