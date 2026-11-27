//go:build large

package chat

import (
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"testing"

	"securechat/internal/vault"
)

// Opt-in because definite-length CMS holds several copies of a 1 GiB input.
func TestGiBAttachment(t *testing.T) {
	a, b := person(t, "Alice"), person(t, "Bob")
	must(t, a.Accept(b.Bundle))
	must(t, b.Accept(a.Bundle))
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "synthetic.bin"))
	must(t, err)
	defer f.Close()
	must(t, f.Truncate(vault.MaxAttachment))
	_, err = f.WriteAt([]byte("last byte marker"), vault.MaxAttachment-16)
	must(t, err)
	original := sha256.New()
	must(t, a.Attach(b.Self.ID, "synthetic.bin", io.TeeReader(f, original), vault.MaxAttachment))
	must(t, a.Post(b.Self.ID))
	messages, err := a.Messages(b.Self.ID)
	must(t, err)
	path := filepath.Join(dir, "test.pqmsg")
	must(t, a.ExportMessages(b.Self.ID, []string{messages[0].ID}, func(blobs []string) error {
		return vault.Atomic(path, func(w io.Writer) error { return a.Vault.ReadBlob(blobs[0], w) })
	}))
	packet, err := os.ReadFile(path)
	must(t, err)
	result, err := b.Receive(packet)
	must(t, err)
	if result.Status != "Imported" {
		t.Fatal(result.Status)
	}
	messages, err = b.Messages(a.Self.ID)
	must(t, err)
	received := sha256.New()
	must(t, b.Vault.ReadBlob(messages[0].Files[0].Blob, received))
	if string(original.Sum(nil)) != string(received.Sum(nil)) {
		t.Fatal("large attachment digest mismatch")
	}
	t.Logf("received %d bytes, sha256 %x", messages[0].Files[0].Size, received.Sum(nil))
}
