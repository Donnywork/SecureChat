package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"securechat/internal/chat"
	"securechat/internal/profilelock"
	"securechat/internal/vault"
)

func TestMovedPortableVaultStaysLocked(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "portable")
	moved := filepath.Join(root, "renamed")
	const password = "test password"
	creator := &Desktop{path: path}
	if err := creator.Open("Owner", password, password, true); err != nil {
		t.Fatal(err)
	}
	id := creator.session.Self.ID
	creator.closeSession()
	d := &Desktop{path: path, portable: true, emit: func(string, ...any) bool { return true }}
	defer d.closeSession()
	if err := d.Open("", password, "", false); err != nil {
		t.Fatal(err)
	}
	d.Lock()
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if state, err := d.State(); err != nil || state.Phase != "locked" || state.RestoreWarning == "" {
		t.Fatal("moving a portable vault exposed setup", state.Phase, err)
	}
	if err := d.Open("Replacement", password, password, true); !errors.Is(err, errPortableUnavailable) {
		t.Fatal("allowed a replacement identity", err)
	}
	if _, err := d.ReviewRestore(password); err == nil {
		t.Fatal("offered restore at the old location")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("recreated the missing vault directory", err)
	}
	if err := os.Rename(moved, path); err != nil {
		t.Fatal(err)
	}
	if err := d.Open("", password, "", false); err != nil || d.session.Self.ID != id {
		t.Fatal("could not reconnect the original identity", err)
	}
}

func TestChooseVaultFromLockScreen(t *testing.T) {
	root := t.TempDir()
	source, err := resolveProfile(root, "alice")
	if err != nil {
		t.Fatal(err)
	}
	owner := &Desktop{path: source.vault, dataRoot: root, emit: func(string, ...any) bool { return true }}
	const password = "test password"
	if err := owner.Open("Alice", password, password, true); err != nil {
		t.Fatal(err)
	}
	defer owner.closeSession()
	owner.pickVaultFile = func() (string, error) { t.Fatal("picker opened before locking"); return "", nil }
	if owner.ChooseVault() == nil {
		t.Fatal("unlocked session could select a different vault")
	}
	owner.Lock()
	picked := ""
	owner.pickVaultFile = func() (string, error) { return picked, nil }
	var windows int
	var selected launchProfile
	owner.launchWindow = func(args ...string) error {
		opts, err := launchArgs(args, io.Discard)
		if err != nil {
			return err
		}
		windows++
		selected, err = profileForVault(root, opts.vaultFile)
		return err
	}
	if err := owner.ChooseVault(); err != nil || windows != 0 {
		t.Fatal("cancelling the picker changed the window", err)
	}
	for _, name := range []string{"bootstrap", "history"} {
		picked = filepath.Join(source.vault, name)
		if owner.ChooseVault() == nil || windows != 0 {
			t.Fatal("accepted current vault or database file", name)
		}
	}

	bob, err := resolveProfile(root, "bob")
	if err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "moved vault")
	for i, path := range []string{bob.vault, external} {
		peer := &Desktop{path: path}
		if err := peer.Open("Bob", password, password, true); err != nil {
			t.Fatal(err)
		}
		id := peer.session.Self.ID
		peer.closeSession()
		picked = filepath.Join(path, "bootstrap")
		if err := owner.ChooseVault(); err != nil || windows != i+1 {
			t.Fatal("opening selected vault", err)
		}
		if i == 0 && selected != bob {
			t.Fatal("picker used a different profile from --profile bob")
		}
		for _, part := range strings.Split(selected.lockID, ".") {
			if part == "" || part[0] >= '0' && part[0] <= '9' {
				t.Fatalf("invalid D-Bus instance name %q", selected.lockID)
			}
		}
		target := &Desktop{path: selected.vault}
		if err := target.Open("", password, "", false); err != nil {
			t.Fatal(err)
		}
		if target.session.Self.ID != id {
			t.Fatal("opened the wrong identity")
		}
		target.closeSession()
		lock, err := profilelock.Acquire(selected.dir)
		if err != nil {
			t.Fatal(err)
		}
		err = owner.ChooseVault()
		lock.Close()
		if err == nil || windows != i+1 {
			t.Fatal("launched an occupied vault")
		}
	}
	if state, err := owner.State(); err != nil || state.Phase != "locked" || owner.path != source.vault {
		t.Fatal("switching disturbed the source vault", err)
	}
	if _, err := exportDirectory(root, filepath.Join(external, "files", "export.txt")); err == nil {
		t.Fatal("permitted export inside a portable vault")
	}
}

func TestRestoreFromExistingProfile(t *testing.T) {
	root := t.TempDir()
	p, err := resolveProfile(root, "owner")
	if err != nil {
		t.Fatal(err)
	}
	owner := &Desktop{path: p.vault, dataRoot: root, ctx: t.Context(), emit: func(string, ...any) bool { return true }}
	const password = "backup password"
	if err := owner.Open("Owner", password, password, true); err != nil {
		t.Fatal(err)
	}
	defer owner.closeSession()
	id := owner.session.Self.ID
	if state, err := owner.State(); err != nil || state.Theme != "system" {
		t.Fatal("new vault did not follow system", state.Theme, err)
	}
	for _, theme := range []string{"dark", "light", "system"} {
		if err := owner.Settings(12, theme); err != nil {
			t.Fatal(err)
		}
		owner.Lock()
		if err := owner.Open("", password, "", false); err != nil {
			t.Fatal(err)
		}
		if state, err := owner.State(); err != nil || state.Theme != theme {
			t.Fatal("appearance preference lost across unlock", theme, err)
		}
	}
	rows, err := owner.session.Vault.DB.Query("SELECT value FROM settings WHERE id='theme'")
	if err != nil || len(rows) != 0 {
		t.Fatal("system preference should omit the override in v1 vaults and backups", err)
	}
	if owner.Settings(12, "invalid") == nil {
		t.Fatal("accepted invalid theme")
	}

	backup := filepath.Join(t.TempDir(), "archive.pqbackup")
	owner.saveDialog = func(string, string) (string, error) { return backup, nil }
	path, err := owner.ChooseBackupDestination()
	if err != nil {
		t.Fatal(err)
	}
	selection := chat.Selection{All: true, Settings: true}
	if _, err := owner.ReviewBackup(selection); err != nil {
		t.Fatal(err)
	}
	if err := owner.Backup(password, selection, path); err != nil {
		t.Fatal(err)
	}
	if warning, err := owner.Password(password, "new master password", "new master password"); err != nil || warning != "" {
		t.Fatal(warning, err)
	}
	var target *Desktop
	owner.launchWindow = func(args ...string) error {
		opts, err := launchArgs(args, io.Discard)
		if err != nil {
			return err
		}
		profile, err := resolveProfile(root, opts.profile)
		if err != nil {
			return err
		}
		target = &Desktop{path: profile.vault, dataRoot: root, ctx: t.Context(), startRestore: opts.restore, emit: owner.emit,
			pickFile: func(string) (string, error) { return backup, nil }}
		return nil
	}
	for _, name := range []string{"owner", "", "../other"} {
		if owner.StartRestore(name) == nil || target != nil {
			t.Fatal("accepted invalid restore destination", name)
		}
	}
	if err := owner.StartRestore("recovered"); err != nil {
		t.Fatal(err)
	}
	defer target.closeSession()
	if state, err := target.State(); err != nil || state.Phase != "new" || !state.StartRestore || owner.session == nil {
		t.Fatal("restore did not start in the fresh window", err)
	}
	if _, err := target.ReviewRestore("new master password"); !errors.Is(err, vault.ErrUnlock) {
		t.Fatal("old backup accepted the new password", err)
	}
	review := func() {
		t.Helper()
		if summary, err := target.ReviewRestore(password); err != nil || summary.Name != "Owner" {
			t.Fatal("restore review", err)
		}
	}
	review()
	if err := target.FinishRestore(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled restore published a vault", err)
	}
	review()
	if err := target.FinishRestore(true); err != nil {
		t.Fatal(err)
	}
	if err := target.Open("", password, "", false); err != nil {
		t.Fatal(err)
	}
	if state, err := target.State(); err != nil || state.Theme != "system" || state.Self.ID != id || state.Minutes != 12 {
		t.Fatal("restored identity or settings changed", err)
	}
	owner.Lock()
	if err := owner.StartRestore("recovered"); err == nil {
		t.Fatal("accepted a destination that now has a vault")
	}
	if err := owner.Open("", "new master password", "", false); err != nil || owner.session.Self.ID != id {
		t.Fatal("restore changed the original vault", err)
	}
}
