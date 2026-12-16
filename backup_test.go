package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"securechat/internal/chat"
)

func backupDesktop(t *testing.T, name, destination string) *Desktop {
	t.Helper()
	root := t.TempDir()
	d := &Desktop{
		path: filepath.Join(root, "vault"), dataRoot: root, ctx: context.Background(),
		saveDialog: func(string, string) (string, error) { return destination, nil },
		emit:       func(string, ...any) bool { return true },
	}
	if err := d.Open(name, "test password", "test password", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.closeSession)
	if path, err := d.ChooseBackupDestination(); err != nil || path != destination {
		t.Fatal(path, err)
	}
	return d
}

func TestBackupDestinationConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.pqbackup")
	first := backupDesktop(t, "First", path)
	second := backupDesktop(t, "Second", path)
	s := chat.Selection{All: true}
	for _, d := range []*Desktop{first, second} {
		if _, err := d.ReviewBackup(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.Backup("test password", s, path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Backup("test password", s, path); err == nil {
		t.Fatal("second profile replaced the first profile's backup")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("first backup changed", err)
	}
}

func TestBackupRequiresCurrentReview(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.pqbackup")
	d := backupDesktop(t, "Owner", path)
	peer := backupDesktop(t, "Peer", path).session
	if err := d.session.Accept(peer.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := d.Select(peer.Self.ID); err != nil {
		t.Fatal(err)
	}
	s := chat.Selection{All: true, Drafts: true, Attachments: true}
	review := func() {
		t.Helper()
		if _, err := d.ReviewBackup(s); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(selection chat.Selection) {
		t.Helper()
		if err := d.Backup("test password", selection, path); err == nil {
			t.Fatal("saved an unreviewed backup")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected backup on disk", err)
		}
	}
	if _, err := d.Estimate(s); err != nil {
		t.Fatal(err)
	}
	reject(s)
	review()
	reject(chat.Selection{All: true, Settings: true})
	review()
	file := filepath.Join(dir, "late.txt")
	if err := os.WriteFile(file, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	d.importPaths([]string{file})
	if v, err := d.State(); err != nil || v.BackupReviewed {
		t.Fatal("drop did not invalidate the review", err)
	}
	reject(s)
	catalog, err := d.BackupCatalog(nil)
	if err != nil || len(catalog.Files) != 1 {
		t.Fatal("missing dropped file", err)
	}
	s.PickedFiles = []chat.FileChoice{{Contact: peer.Self.ID, Blob: catalog.Files[0].Blob}}
	s.Revision = &catalog.Revision
	review()
	s.PickedFiles[0].Blob = ""
	reject(s)
	s.PickedFiles = nil
	s.Revision = nil
	if err := d.Text(peer.Self.ID, "one"); err != nil {
		t.Fatal(err)
	}
	review()
	if err := d.Text(peer.Self.ID, "two"); err != nil {
		t.Fatal(err)
	}
	// Save without refreshing State or supplying a catalog revision. The
	// desktop must still enforce the review inside the save transaction.
	if err := d.Backup("test password", s, path); !errors.Is(err, chat.ErrBackupChanged) || d.review != nil {
		t.Fatal("stale review was not invalidated", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "late.txt" {
		t.Fatal("stale save left backup data behind", entries, err)
	}
	review()
	if err := d.Backup("wrong", s, path); err == nil {
		t.Fatal("accepted wrong password")
	}
	if err := d.Backup("test password", s, path); err != nil {
		t.Fatal("could not retry the reviewed save", err)
	}
}

func TestReplaceBackupRequiresApproval(t *testing.T) {
	dir := t.TempDir()
	newPath, existing := filepath.Join(dir, "new"), filepath.Join(dir, "existing")
	d := backupDesktop(t, "Owner", newPath)
	if err := os.WriteFile(existing, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	d.saveDialog = func(string, string) (string, error) { return existing, nil }
	approve := false
	d.confirmReplace = func(path string, file os.FileInfo) bool {
		if path != existing || file.Size() != 3 || !d.mu.TryLock() {
			t.Fatal("wrong file or blocked vault during confirmation")
		}
		d.mu.Unlock()
		return approve
	}
	if _, err := d.ChooseBackupDestination(); err != errCancel || d.backupTarget.path != newPath {
		t.Fatal("cancellation lost the previous destination", err)
	}
	approve = true
	if _, err := d.ChooseBackupDestination(); err != nil {
		t.Fatal(err)
	}
	s := chat.Selection{All: true}
	if _, err := d.ReviewBackup(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Backup("test password", s, existing); err == nil {
		t.Fatal("approval transferred to changed contents")
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "changed" {
		t.Fatal("changed file was lost", err)
	}
	d.confirmReplace = func(string, os.FileInfo) bool { return true }
	if _, err := d.ChooseBackupDestination(); err != nil {
		t.Fatal(err)
	}
	if err := d.Backup("test password", s, existing); err != nil {
		t.Fatal(err)
	}
}

func TestBackupRejectsReplacedFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "selected")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "backup")
	d := backupDesktop(t, "Owner", path)
	s := chat.Selection{All: true}
	if _, err := d.ReviewBackup(s); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := d.Backup("test password", s, path); err == nil {
		t.Fatal("wrote into a replacement folder")
	}
	for _, folder := range []string{dir, dir + ".old"} {
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
			t.Fatal("unexpected output", entries, err)
		}
	}
}
