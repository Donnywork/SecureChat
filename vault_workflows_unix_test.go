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
)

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
