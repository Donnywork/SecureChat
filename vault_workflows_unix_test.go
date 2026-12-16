//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"securechat/internal/profilelock"
)

func TestMovedVaultKeepsWindowLockUntilQuit(t *testing.T) {
	root := t.TempDir()
	owner := backupDesktop(t, "Owner", filepath.Join(t.TempDir(), "backup"))
	owner.Lock()
	lock, err := profilelock.Acquire(owner.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(owner.path, moved); err != nil {
		t.Fatal(err)
	}
	launched := false
	d := &Desktop{
		dataRoot: root, path: filepath.Join(root, "vault"),
		pickVaultFile: func() (string, error) { return filepath.Join(moved, "bootstrap"), nil },
		launchWindow:  func(...string) error { launched = true; return nil },
	}
	if err := d.ChooseVault(); err == nil || launched {
		t.Fatal("opened a moved vault while its original window still held the lock")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.ChooseVault(); err != nil || !launched {
		t.Fatal("could not reopen the moved vault after quitting", err)
	}
}

func TestManagedProfileRejectsSharedAttachmentDirectory(t *testing.T) {
	all := filepath.Join(t.TempDir(), "backup")
	a, b := backupDesktop(t, "First", all), backupDesktop(t, "Second", all)
	peer := b.session.Self.ID
	if err := a.session.Accept(b.session.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Attach(peer, "note", strings.NewReader("hello"), 5); err != nil {
		t.Fatal(err)
	}
	if err := a.session.Post(peer); err != nil {
		t.Fatal(err)
	}
	b.Lock()
	linked := filepath.Join(b.path, "files")
	if err := os.Rename(linked, linked+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(a.path, "files"), linked); err != nil {
		t.Fatal(err)
	}
	if err := b.Open("", "test password", "", false); err == nil {
		t.Fatal("opened a redirected attachment directory")
	}
	a.Lock()
	if err := b.Open("", "test password", "", false); err == nil {
		t.Fatal("accepted a redirected directory when the owner was closed")
	}
	if err := a.Open("", "test password", "", false); err != nil {
		t.Fatal(err)
	}
	rows, err := a.session.Messages(peer)
	if err != nil || len(rows) != 1 || rows[0].MissingEnvelope {
		t.Fatal("lost the original export", err)
	}
	var data strings.Builder
	if err := a.session.Vault.ReadBlob(rows[0].Files[0].Blob, &data); err != nil || data.String() != "hello" {
		t.Fatal("lost the original attachment", err)
	}
}

func TestManagedProfilesCannotShareUnlockedVault(t *testing.T) {
	root := t.TempDir()
	first, err := resolveProfile(root, "first")
	if err != nil {
		t.Fatal(err)
	}
	alias, err := resolveProfile(root, "alias")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []launchProfile{first, alias} {
		lock, err := profilelock.Acquire(p.dir)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
	}
	const password = "test password"
	owner := &Desktop{path: first.vault, emit: func(string, ...any) bool { return true }}
	if err := owner.Open("Owner", password, password, true); err != nil {
		t.Fatal(err)
	}
	defer owner.closeSession()
	id := owner.session.Self.ID
	if err := os.Symlink(first.vault, alias.vault); err != nil {
		t.Fatal(err)
	}
	second := &Desktop{path: alias.vault}
	defer second.closeSession()
	if err := second.Open("", password, "", false); !errors.Is(err, profilelock.ErrInUse) {
		t.Fatal("expected the shared vault to be busy", err)
	}
	owner.Lock()
	if err := second.Open("", password, "", false); err != nil {
		t.Fatal("locking the first session did not release the vault", err)
	}
	if second.session.Self.ID != id {
		t.Fatal("alias opened a different identity")
	}
	if err := owner.Open("", password, "", false); !errors.Is(err, profilelock.ErrInUse) {
		t.Fatal("opening through an alias did not lock the vault", err)
	}
}

func TestReviewRestoreRejectsPipe(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe.pqbackup")
	if err := unix.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	d := &Desktop{path: filepath.Join(dir, "vault"), ctx: t.Context(),
		pickFile: func(string) (string, error) { return pipe, nil }}
	result := make(chan error, 1)
	go func() {
		_, err := d.ReviewRestore("test password")
		result <- err
	}()
	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "regular file") || d.staging != "" {
			t.Fatal("expected a regular file error before staging", err)
		}
	case <-time.After(3 * time.Second):
		// Unblock a regressed reader so the test can finish.
		if f, err := os.OpenFile(pipe, os.O_WRONLY|unix.O_NONBLOCK, 0); err == nil {
			f.Close()
			<-result
		}
		t.Fatal("restore waited for a pipe writer")
	}
}

func TestPasswordChangeWarnsAfterRename(t *testing.T) {
	d := backupDesktop(t, "Owner", filepath.Join(t.TempDir(), "backup"))
	const old, next = "test password", "new master password"
	if warning, err := d.Password("wrong", next, next); err == nil || warning != "" {
		t.Fatal("mistook a failed change for a committed one", warning, err)
	}
	// Permit file replacement and lookup but deny opening the directory
	// for the final sync. A privileged test runner may bypass the mode.
	if err := os.Chmod(d.path, 0300); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(d.path, 0700)
	if f, err := os.Open(d.path); err == nil {
		f.Close()
		t.Skip("directory remains readable")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	if warning, err := d.Password(old, next, next); err != nil || !strings.Contains(warning, "new master password is active") {
		t.Fatal("missing committed password warning", warning, err)
	}
	if err := os.Chmod(d.path, 0700); err != nil {
		t.Fatal(err)
	}
	d.Lock()
	if err := d.Open("", old, "", false); err == nil {
		t.Fatal("old password still works")
	}
	if err := d.Open("", next, "", false); err != nil {
		t.Fatal("new password did not unlock the vault", err)
	}
}
