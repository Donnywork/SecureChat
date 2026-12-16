package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"securechat/internal/profilelock"
	"securechat/internal/vault"
)

var profileName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

type launchProfile struct {
	dir, vault, lockID, title string
}

func resolveProfile(dataRoot, name string) (launchProfile, error) {
	p := launchProfile{dir: dataRoot, vault: filepath.Join(dataRoot, "vault"), lockID: "org.securechat.desktop", title: "Secure Chat"}
	if name == "" {
		return p, nil
	}
	if !profileName.MatchString(name) {
		return launchProfile{}, errors.New("profile must be 1–32 characters, start with a lowercase letter and use only lowercase letters, digits or hyphens")
	}
	// The prefix also keeps Windows device names such as 'con' usable.
	p.dir = filepath.Join(dataRoot, "profiles", "profile-"+name)
	p.vault = filepath.Join(p.dir, "vault")
	p.lockID += ".profile." + name
	p.title += " — " + name
	return p, nil
}

// A vault chosen in a file dialog must use the same instance lock as its CLI profile.
func profileForVault(dataRoot, file string) (launchProfile, error) {
	if !filepath.IsAbs(file) {
		return launchProfile{}, errors.New("choose the bootstrap file inside a vault")
	}
	file, err := filepath.EvalSymlinks(file)
	if err != nil {
		return launchProfile{}, err
	}
	dir := filepath.Dir(file)
	if filepath.Base(file) != "bootstrap" || !vault.HasHeader(dir) {
		return launchProfile{}, errors.New("choose the bootstrap file inside a Secure Chat vault")
	}
	if staged, err := markedRestore(filepath.Dir(dir)); err != nil {
		return launchProfile{}, err
	} else if staged {
		return launchProfile{}, errors.New("finish the restore before opening this vault")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return launchProfile{}, err
	}
	history, err := os.Lstat(filepath.Join(dir, "history"))
	if err != nil || !history.Mode().IsRegular() {
		return launchProfile{}, errors.New("the vault folder is missing its history database")
	}
	files, err := os.Lstat(filepath.Join(dir, "files"))
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil && !files.IsDir() {
		return launchProfile{}, errors.New("the vault requires its own attachment directory, without a link")
	}

	// Match the physical directory even when a profile is reached through an alias.
	primary, _ := resolveProfile(dataRoot, "")
	if managed, err := os.Stat(primary.vault); err == nil && os.SameFile(info, managed) {
		return primary, nil
	}
	entries, err := os.ReadDir(filepath.Join(dataRoot, "profiles"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return launchProfile{}, err
	}
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), "profile-")
		if !ok || !profileName.MatchString(name) {
			continue
		}
		p, _ := resolveProfile(dataRoot, name)
		if managed, err := os.Stat(p.vault); err == nil && os.SameFile(info, managed) {
			return p, nil
		}
	}
	return launchProfile{
		dir: dir, vault: dir, title: "Secure Chat — " + dir,
		lockID: fmt.Sprintf("org.securechat.desktop.vault.v%x", sha256.Sum256([]byte(dir))),
	}, nil
}

func (d *Desktop) ChooseVault() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session != nil {
		return errors.New("lock the current vault before choosing another")
	}
	file, err := d.pickUnlocked(d.pickVaultFile)
	if err != nil || file == "" {
		return err
	}
	p, err := profileForVault(d.dataRoot, file)
	if err != nil {
		return err
	}
	if current, err := os.Stat(d.path); err == nil {
		selected, err := os.Stat(p.vault)
		if err == nil && os.SameFile(current, selected) {
			return errors.New("enter this vault’s master password in the current window")
		}
	}
	return d.openWindow(p, "--vault", file)
}

func (d *Desktop) StartRestore(name string) error {
	if name == "" {
		return errors.New("enter an unused profile name")
	}
	p, err := resolveProfile(d.dataRoot, name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(p.vault); !errors.Is(err, os.ErrNotExist) {
		return errors.New("choose an unused profile name for the restored vault")
	}
	return d.openWindow(p, "--profile", name, "--restore")
}

func (d *Desktop) openWindow(p launchProfile, args ...string) error {
	// Give the caller feedback about an occupied destination. The new process
	// acquires the same lock for its lifetime and checks the vault again.
	lock, err := profilelock.Acquire(p.dir)
	if errors.Is(err, profilelock.ErrInUse) {
		return errors.New("this vault is open in another window")
	}
	if err != nil {
		return err
	}
	if err := lock.Close(); err != nil {
		return err
	}
	return d.launchWindow(args...)
}
