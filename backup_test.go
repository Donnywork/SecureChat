package main

import (
	"bytes"
	"context"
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
		if _, err := d.Estimate(s); err != nil {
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
		if _, err := d.Estimate(s); err != nil {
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
	if err := d.Text(peer.Self.ID, "one"); err != nil {
		t.Fatal(err)
	}
	review()
	if err := d.Text(peer.Self.ID, "two"); err != nil {
		t.Fatal(err)
	}
	reject(s)
	review()
	if err := d.Backup("wrong", s, path); err == nil {
		t.Fatal("accepted wrong password")
	}
	if err := d.Backup("test password", s, path); err != nil {
		t.Fatal("could not retry the reviewed save", err)
	}
}
