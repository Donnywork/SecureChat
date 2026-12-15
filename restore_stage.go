package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"securechat/internal/vault"
)

const (
	restorePrefix  = ".restore-"
	restoreMarker  = ".securechat-restore"
	cleanupWarning = "An interrupted restore could not be removed. Check the profile folder before restoring again."
	legacyWarning  = "This profile has an unmarked .restore- folder. It may contain a vault from an interrupted restore. Check the folder before removing it."
)

// Keep the marker outside the staged vault so it can never move into a live
// vault. This also contains any interrupted .initializing- work inside the
// marked directory. Write the marker before creating any encrypted data.
func newRestoreStage(parent string) (string, error) {
	id := vault.RandomID()
	dir := filepath.Join(parent, restorePrefix+id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	if err := vault.Atomic(filepath.Join(dir, restoreMarker), func(w io.Writer) error {
		_, err := io.WriteString(w, id)
		return err
	}); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return filepath.Join(dir, "vault"), nil
}

func markedRestore(dir string) (bool, error) {
	id, ok := strings.CutPrefix(filepath.Base(dir), restorePrefix)
	if !ok || !vault.ValidID(id) {
		return false, nil
	}
	path := filepath.Join(dir, restoreMarker)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(len(id)) {
		return false, nil
	}
	b, err := os.ReadFile(path)
	return string(b) == id, err
}

// The caller owns the profile lock. Unmarked legacy vaults and unrelated
// directories must never be removed just because their names match.
func (d *Desktop) cleanRestores() error {
	parent := filepath.Dir(d.path)
	d.restoreWarning = ""
	entries, err := os.ReadDir(parent)
	if err != nil {
		d.restoreWarning = cleanupWarning
		return err
	}
	for _, entry := range entries {
		id, ok := strings.CutPrefix(entry.Name(), restorePrefix)
		if !ok || !vault.ValidID(id) || !entry.IsDir() {
			continue
		}
		dir := filepath.Join(parent, entry.Name())
		marked, err := markedRestore(dir)
		if err == nil && !marked {
			d.restoreWarning = legacyWarning
			continue
		}
		if err == nil {
			err = os.RemoveAll(dir)
		}
		if err != nil {
			d.restoreWarning = cleanupWarning
			return err
		}
	}
	return nil
}

func (d *Desktop) discardRestore() error {
	if d.staging == "" {
		return nil
	}
	dir := filepath.Dir(d.staging)
	d.staging = ""
	marked, err := markedRestore(dir)
	if err == nil && marked {
		err = os.RemoveAll(dir)
	}
	if !marked || err != nil {
		d.restoreWarning = cleanupWarning
		return errors.New(cleanupWarning)
	}
	return nil
}
