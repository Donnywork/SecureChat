package profilelock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVaultLockRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "absent")
	if err := os.Symlink(target, filepath.Join(dir, ".vault.lock")); err != nil {
		t.Skip("symlinks unavailable", err)
	}
	if lock, err := AcquireVault(dir); err == nil {
		lock.Close()
		t.Fatal("accepted symlink as vault lock")
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created the lock outside the vault", err)
	}
}

func TestExclusiveAcrossProcesses(t *testing.T) {
	const childRoot = "SECURECHAT_TEST_LOCK_ROOT"
	const abruptExit = 42
	if root := os.Getenv(childRoot); root != "" {
		if f, err := AcquireVault(filepath.Join(root, "alice")); !errors.Is(err, ErrInUse) {
			if f != nil {
				f.Close()
			}
			t.Fatalf("second process opening Alice's vault: got %v, want ErrInUse", err)
		}
		if f, err := Acquire(filepath.Join(root, "alice")); !errors.Is(err, ErrInUse) {
			if f != nil {
				f.Close()
			}
			t.Fatalf("second process opening Alice: got %v, want ErrInUse", err)
		}
		if _, err := Acquire(filepath.Join(root, "bob")); err != nil {
			t.Fatalf("second process opening Bob: %v", err)
		}
		os.Exit(abruptExit) // Simulate process exit without explicit lock cleanup.
	}
	root := t.TempDir()
	alice, err := Acquire(filepath.Join(root, "alice"))
	if err != nil {
		t.Fatal(err)
	}
	defer alice.Close()
	// A portable vault needs both locks in the same directory.
	vault, err := AcquireVault(filepath.Join(root, "alice"))
	if err != nil {
		t.Fatal(err)
	}
	defer vault.Close()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestExclusiveAcrossProcesses$")
	cmd.Env = append(os.Environ(), childRoot+"="+root)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != abruptExit {
		t.Fatalf("child process: %v\n%s", err, out)
	}
	bob, err := Acquire(filepath.Join(root, "bob"))
	if err != nil {
		t.Fatalf("reopening Bob after process exit: %v", err)
	}
	bob.Close()
}
