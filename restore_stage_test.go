package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"securechat/internal/chat"
	"securechat/internal/vault"
)

func TestInterruptedRestoreCleanup(t *testing.T) {
	const password = "test password"
	file := filepath.Join(t.TempDir(), "backup")
	source := backupDesktop(t, "Owner", file)
	if _, err := source.ReviewBackup(chat.Selection{}); err != nil {
		t.Fatal(err)
	}
	if err := source.Backup(password, chat.Selection{}, file); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profile := func() *Desktop {
		return &Desktop{path: filepath.Join(root, "vault"), ctx: t.Context(),
			emit:     func(string, ...any) bool { return true },
			pickFile: func(string) (string, error) { return file, nil }}
	}
	interrupted := profile()
	if _, err := interrupted.ReviewRestore(password); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Dir(interrupted.staging)
	if _, err := os.Stat(filepath.Join(interrupted.staging, "bootstrap")); err != nil {
		t.Fatal(err)
	}
	if _, err := profileForVault(root, filepath.Join(interrupted.staging, "bootstrap")); err == nil {
		t.Fatal("accepted an unconfirmed restore as a portable vault")
	}
	// A portable vault in this folder has its own lock, not the profile lock.
	portable := &Desktop{path: filepath.Join(root, "moved"), portable: true}
	portable.start(t.Context())
	if _, err := os.Stat(stage); err != nil {
		t.Fatal("opening a portable vault disturbed another profile's restore", err)
	}
	// Simulate restarting before confirming the restore or running shutdown.
	d := profile()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.start(ctx)
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatal("old staging directory survived restart", err)
	}
	for _, accept := range []bool{false, true} {
		if _, err := d.ReviewRestore(password); err != nil {
			t.Fatal(err)
		}
		stage = filepath.Dir(d.staging)
		if err := d.FinishRestore(accept); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(stage); !os.IsNotExist(err) {
			t.Fatal("restore left a staging directory", err)
		}
	}
	if err := d.Open("", password, "", false); err != nil {
		t.Fatal(err)
	}
	defer func() { d.mu.Lock(); defer d.mu.Unlock(); d.closeSession() }()
	if d.session.Self.ID != source.session.Self.ID {
		t.Fatal("published a different identity")
	}
	if _, err := os.Stat(filepath.Join(d.path, restoreMarker)); !os.IsNotExist(err) {
		t.Fatal("marker moved into the live vault", err)
	}
}

func TestCleanupKeepsUnmarkedDirectories(t *testing.T) {
	root := t.TempDir()
	d := Desktop{path: filepath.Join(root, "vault")}
	legacy := filepath.Join(root, restorePrefix+vault.RandomID())
	unrelated := filepath.Join(root, restorePrefix+"personal")
	for _, dir := range []string{legacy, unrelated} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "keep"), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.cleanRestores(); err != nil {
		t.Fatal(err)
	}
	view, err := d.State()
	if err != nil || view.RestoreWarning == "" {
		t.Fatal("missing warning", err)
	}
	if err := os.WriteFile(filepath.Join(legacy, restoreMarker), []byte(vault.RandomID()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.cleanRestores(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{legacy, unrelated} {
		if _, err := os.Stat(filepath.Join(dir, "keep")); err != nil {
			t.Fatal("cleanup removed an unrecognised directory", err)
		}
	}
}
