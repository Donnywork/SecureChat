// Package profilelock gives a desktop process exclusive use of a profile,
// including before a vault exists and while the vault is locked.
package profilelock

import (
	"errors"
	"os"
)

var ErrInUse = errors.New("this vault is already open in another window")

// Acquire is nonblocking. Close the returned handle to release the lock.
// Leave the file in place so every process locks the same filesystem object.
func Acquire(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return acquire(dir, ".instance.lock")
}

// AcquireVault locks an existing physical vault, including when multiple
// profile directories refer to it. A portable profile already holds its
// .instance.lock in this same directory, so use a separate file.
func AcquireVault(dir string) (*os.File, error) {
	return acquire(dir, ".vault.lock")
}

func acquire(dir, name string) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return acquireIn(root, name)
}

// AcquireAttachments coordinates physical attachment directories even when
// different database directories refer to the same storage.
func AcquireAttachments(root *os.Root) (*os.File, error) {
	return acquireIn(root, ".attachments.lock")
}

func acquireIn(root *os.Root, name string) (*os.File, error) {
	// An existing lock in a moved vault must not redirect file creation.
	if info, err := root.Lstat(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else if err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("lock is not a regular file")
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	current, err := root.Lstat(name)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		f.Close()
		return nil, errors.New("lock file changed or is not a regular file")
	}
	return f, nil
}
