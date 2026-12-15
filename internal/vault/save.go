package vault

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// ErrPublishedUnsynced means the new file is already visible. Only its
// persistence across a crash is uncertain.
var ErrPublishedUnsynced = errors.New("published but could not sync the destination directory")

func Atomic(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := writeSynced(f, write); err != nil {
		return err
	}
	return publish(f.Name(), path, true)
}

func writeSynced(f *os.File, write func(io.Writer) error) error {
	defer f.Close()
	if err := write(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// SaveSelected binds a user-directed save to the selected folder and file.
// A nil file means no replacement was authorized.
func SaveSelected(ctx context.Context, path string, directory, file os.FileInfo, write func(io.Writer) error) error {
	changed := errors.New("destination changed, choose the save location again")
	dir := filepath.Dir(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	parent, err := root.Stat(".")
	if err != nil || directory != nil && !os.SameFile(directory, parent) {
		return changed
	}
	// Use the open directory for creation and cleanup even if it is moved
	// during a long export. No partial file should remain in either folder.
	name := ".pending-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(name)
	if err := writeSynced(f, write); err != nil {
		return err
	}
	if file != nil {
		// Serialize the final comparison and rename across profiles that
		// both selected the same existing file for replacement.
		release, err := lockDestination(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return changed
			}
			return err
		}
		defer release()
		current, err := os.Lstat(path)
		if err != nil || !current.Mode().IsRegular() || !os.SameFile(file, current) ||
			current.Size() != file.Size() || !current.ModTime().Equal(file.ModTime()) {
			return changed
		}
	}
	current, err := os.Stat(dir)
	if err != nil || !os.SameFile(parent, current) {
		return changed
	}
	// A cancel can arrive during the last write, sync or destination check.
	if err := ctx.Err(); err != nil {
		return err
	}
	temp := filepath.Join(dir, name)
	if file != nil {
		return publish(temp, path, true)
	}
	err = publishNewFile(temp, path)
	if errors.Is(err, os.ErrExist) {
		return changed
	}
	return err
}
