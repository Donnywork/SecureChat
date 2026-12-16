package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"securechat/internal/chat"
	"securechat/internal/vault"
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

func TestBackupDamagedExport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recovery.pqbackup")
	d := backupDesktop(t, "Owner", path)
	peer := backupDesktop(t, "Peer", path).session
	c := d.session
	id := peer.Self.ID
	if err := c.Accept(peer.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := c.SetText(id, "keep this history"); err != nil {
		t.Fatal(err)
	}
	if err := c.Attach(id, "note.txt", bytes.NewBufferString("note"), 4); err != nil {
		t.Fatal(err)
	}
	if err := c.Post(id); err != nil {
		t.Fatal(err)
	}
	rows, err := c.Vault.DB.Query("SELECT envelope FROM messages")
	if err != nil || len(rows) != 1 {
		t.Fatal("expected one export", err)
	}
	blob := string(rows[0][0])
	file := filepath.Join(c.Vault.Dir, "files", blob)
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := chat.Selection{All: true, Attachments: true}
	if _, err := d.ReviewBackup(s); err != nil {
		t.Fatal(err)
	}
	expectStale := func() {
		t.Helper()
		if err := d.Backup("test password", s, path); !errors.Is(err, chat.ErrBackupChanged) || d.review != nil {
			t.Fatal("expected a new review", err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("published a partial backup", files, err)
		}
	}
	damaged := bytes.Clone(original)
	damaged[len(damaged)-1] ^= 1
	if err := os.WriteFile(file, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	expectStale()
	reviewOmission := func() {
		t.Helper()
		catalog, err := d.BackupCatalog(nil)
		if err != nil || len(catalog.MissingEnvelopes) != 1 || catalog.MissingEnvelopes[0].Blob != blob {
			t.Fatal("damaged copy absent from recovery choices", err)
		}
		s.OmitEnvelopes = catalog.MissingEnvelopes
		s.Revision = &catalog.Revision
		review, err := d.ReviewBackup(s)
		if err != nil || len(review.MissingExports) != 1 || review.Attachments != 1 {
			t.Fatal("expected explicit review of the damaged copy", review, err)
		}
	}
	reviewOmission()
	// A repair can preserve both length and timestamp. Recheck before omission.
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	var output bytes.Buffer
	if err := c.Backup(cancelled, "test password", s, &output, nil); !errors.Is(err, context.Canceled) || output.Len() != 0 {
		t.Fatal("cancelled recovery continued into the save", err)
	}
	expectStale()
	if messages, err := c.Messages(id); err != nil || messages[0].MissingEnvelope {
		t.Fatal("repair did not restore export availability", err)
	}
	if err := os.Truncate(file, 1); err != nil {
		t.Fatal(err)
	}
	reviewOmission()
	if err := d.Backup("test password", s, path); err != nil {
		t.Fatal(err)
	}
	archive, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	dst := filepath.Join(t.TempDir(), "restored")
	if _, err := chat.Restore(t.Context(), dst, "test password", archive, nil); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(dst, "test password")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	restored, err := chat.Load(v)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	history, err := restored.Messages(id)
	if err != nil || len(history) != 1 || history[0].Text != "keep this history" || !history[0].MissingEnvelope || len(history[0].Files) != 1 {
		t.Fatal("unexpected recovered history", history, err)
	}
	var note bytes.Buffer
	if err := v.ReadBlob(history[0].Files[0].Blob, &note); err != nil || note.String() != "note" {
		t.Fatal("lost the selected attachment", err)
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
