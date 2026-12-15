package vault

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

func lockDestination(path string) (func(), error) {
	// Coordinate profiles without holding the destination open during
	// MoveFileEx. The named object exists only while a process holds it.
	id := sha256.Sum256([]byte(strings.ToLower(path)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\SecureChat.Backup.%x", id))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 { // ERROR_ALREADY_EXISTS also returns a handle.
			windows.CloseHandle(h)
		}
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}

func publishNewFile(from, to string) error { return publish(from, to, false) }

// Flushing a read-only directory handle is unsupported on Windows. Publish
// with a write-through move on the same volume after the file has been synced.
func publish(from, to string, replaceFile bool) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replaceFile {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(src, dst, flags)
}
