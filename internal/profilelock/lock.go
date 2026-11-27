// Package profilelock gives a desktop process exclusive use of a profile,
// including before a vault exists and while the vault is locked.
package profilelock

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrInUse = errors.New("this profile is already open")

// Acquire is nonblocking. Close the returned handle to release the lock.
// Leave the file in place so every process locks the same filesystem object.
func Acquire(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
