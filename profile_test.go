package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileLaunchArgs(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		name    string
		invalid bool
	}{
		{},
		{args: []string{"--profile", ""}, invalid: true},
		{args: []string{"--profile="}, invalid: true},
		{args: []string{"--profile"}, invalid: true},
		{args: []string{"--profiel=alice"}, invalid: true},
		{args: []string{"-profile=alice", "--profile=bob"}, invalid: true},
		{args: []string{"--profile", "alice"}, name: "alice"},
		{args: []string{"--profile=bob"}, name: "bob"},
		{args: []string{"alice"}, invalid: true},
		{args: []string{"--vault="}, invalid: true},
		{args: []string{"--vault", "one", "--vault", "two"}, invalid: true},
		{args: []string{"--vault", "bootstrap", "--profile", "alice"}, invalid: true},
		{args: []string{"--vault", "bootstrap", "--restore"}, invalid: true},
	} {
		opts, err := launchArgs(tc.args, io.Discard)
		name := opts.profile
		if (err != nil) != tc.invalid || name != tc.name {
			t.Errorf("%q: got %q, %v", tc.args, name, err)
		}
	}
}

func TestLocalProfiles(t *testing.T) {
	root := t.TempDir()
	primary, err := resolveProfile(root, "")
	if err != nil || primary.dir != root || primary.lockID != "org.securechat.desktop" {
		t.Fatal("default vault location or instance lock changed", err)
	}
	open := func(name string) (*Desktop, launchProfile) {
		t.Helper()
		p, err := resolveProfile(root, name)
		if err != nil {
			t.Fatal(err)
		}
		d := &Desktop{path: filepath.Join(p.dir, "vault"), dataRoot: root}
		password := "test password for " + name
		if err := d.Open(name, password, password, true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.closeSession)
		return d, p
	}
	alice, a := open("alice")
	bob, b := open("bob")
	if a.lockID == b.lockID || a.lockID == primary.lockID || a.dir == b.dir || a.title == b.title || alice.session.Self.ID == bob.session.Self.ID {
		t.Fatal("test profiles share a directory, lock, title or identity")
	}
	if err := bob.session.Accept(alice.session.Bundle); err != nil {
		t.Fatal(err)
	}
	id := bob.session.Self.ID
	bob.closeSession()
	if err := bob.Open("", "test password for alice", "", false); err == nil {
		t.Fatal("Alice's password opened Bob's vault")
	}
	if err := bob.Open("", "test password for bob", "", false); err != nil {
		t.Fatal(err)
	}
	contacts, err := bob.session.Contacts()
	if err != nil || bob.session.Self.ID != id || len(contacts) != 1 || contacts[0].ID != alice.session.Self.ID {
		t.Fatal("Bob's identity or contacts changed on reopen", err)
	}
	contacts, err = alice.session.Contacts()
	if err != nil || len(contacts) != 0 {
		t.Fatal("Bob's contact leaked into Alice's vault", err)
	}
}

func TestInvalidProfileNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".", "..", "Alice", "../bob", `a\b`, "alice.", "alice ", "a:b", "012", strings.Repeat("a", 33)} {
		if _, err := resolveProfile(root, name); err == nil {
			t.Errorf("accepted profile name %q", name)
		}
	}
}
