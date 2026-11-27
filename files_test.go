package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"image"
	"image/png"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"securechat/internal/chat"
	"securechat/internal/vault"
)

func TestExportDestination(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "SecureChat")
	sibling := filepath.Join(root, "profiles", "profile-bob", "vault")
	if err := os.MkdirAll(sibling, 0700); err != nil {
		t.Fatal(err)
	}
	blocked := func(t *testing.T, dir string) {
		t.Helper()
		err := saveOutsideProfiles(root, filepath.Join(dir, "example.txt"), func(io.Writer) error {
			t.Fatal("started writing inside protected directory")
			return nil
		})
		if err == nil {
			t.Fatal("accepted protected directory")
		}
	}
	blocked(t, root)
	blocked(t, sibling)
	t.Run("Data volume alias", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("macOS Data volume")
		}
		alias := filepath.Join("/System/Volumes/Data", sibling)
		a, err := os.Stat(alias)
		b, statErr := os.Stat(sibling)
		if err != nil || statErr != nil || !os.SameFile(a, b) {
			t.Skip("test directory has no Data volume alias")
		}
		blocked(t, alias)
	})
	out := filepath.Join(base, "exchange.txt")
	err = saveOutsideProfiles(root, out, func(w io.Writer) error { _, err := io.WriteString(w, "hello"); return err })
	if err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(out); err != nil || string(contents) != "hello" {
		t.Fatalf("external export: %q, %v", contents, err)
	}
}

func TestMixedFileDrop(t *testing.T) {
	var people []*chat.Chat
	for _, name := range []string{"Alice", "Bob", "Carol"} {
		v, err := vault.Create(filepath.Join(t.TempDir(), "vault"), "test password", func(v *vault.Vault) error { return chat.Initialize(v, name) })
		if err != nil {
			t.Fatal(err)
		}
		c, err := chat.Load(v)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		people = append(people, c)
	}
	alice, bob, carol := people[0], people[1], people[2]
	d := Desktop{session: bob, active: alice.Self.ID, pending: map[string]approval{}}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	packet := func(sender *chat.Chat, name string) string {
		t.Helper()
		if err := sender.Accept(bob.Bundle); err != nil {
			t.Fatal(err)
		}
		if err := bob.Accept(sender.Bundle); err != nil {
			t.Fatal(err)
		}
		if err := sender.SetText(bob.Self.ID, sender.Self.Name); err != nil {
			t.Fatal(err)
		}
		id, err := sender.Prepare(bob.Self.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := sender.Export(id, func(blob string) error { return sender.Vault.ReadBlob(blob, &out) }); err != nil {
			t.Fatal(err)
		}
		return write(name, out.Bytes())
	}
	first, other := packet(alice, "message.pqmsg"), packet(carol, "opaque.bin")
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(86400, 0)}
	certificateDER, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	type attachment struct {
		name string
		data []byte
	}
	files := []attachment{
		{"empty", nil},
		{"notes.txt", []byte("hello\r\n")},
		{"image.png", picture.Bytes()},
		{"document.rtf", []byte(`{\rtf1 Sample document}`)},
		{"certificate.der", certificateDER},
	}
	paths := []string{first, write("damaged.pqmsg", []byte("corrupt")), other, first, write("identity.data", carol.Bundle)}
	for _, f := range files {
		paths = append(paths, write(f.name, f.data))
	}
	report := d.importBatch(paths)
	want := []string{"Imported", "invalid identity or encrypted message", "Imported", "Duplicate", "Approval required"}
	for range files {
		want = append(want, "Attached to draft")
	}
	if !slices.Equal(report, want) {
		t.Fatalf("batch report %q", report)
	}
	for _, sender := range []*chat.Chat{alice, carol} {
		m, err := bob.Messages(sender.Self.ID)
		if err != nil || len(m) != 1 || m[0].Text != sender.Self.Name {
			t.Fatal("incorrect conversation", err)
		}
	}
	// An explicit Attach selection can also carry complete encrypted envelopes.
	// Their original bytes must arrive as two attachments in the same reply.
	var selected []string
	for i, original := range []string{first, other} {
		data, err := os.ReadFile(original)
		if err != nil {
			t.Fatal(err)
		}
		name := []string{"one.pqmsg", "two.pqmsg"}[i]
		selected = append(selected, write(name, data))
		files = append(files, attachment{name, data})
	}
	if result := attachFiles(bob, alice.Self.ID, selected); result != "Attached 2 of 2" {
		t.Fatal(result)
	}
	id, err := bob.Prepare(alice.Self.ID)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := bob.Export(id, func(blob string) error { return bob.Vault.ReadBlob(blob, &out) }); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.Receive(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	m, err := alice.Messages(bob.Self.ID)
	if err != nil || len(m) != 2 || len(m[1].Files) != len(files) {
		t.Fatal("missing reply attachments", err)
	}
	for i, f := range m[1].Files {
		var restored bytes.Buffer
		if err := alice.Vault.ReadBlob(f.Blob, &restored); err != nil || f.Name != files[i].name || !bytes.Equal(restored.Bytes(), files[i].data) {
			t.Fatal("attachment changed", i, err)
		}
	}
}
