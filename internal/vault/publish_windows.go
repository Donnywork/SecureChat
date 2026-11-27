package vault

import "golang.org/x/sys/windows"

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
