package chat

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"testing"

	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

func person(t *testing.T, name string) *Chat {
	t.Helper()
	v, err := vault.Create(filepath.Join(t.TempDir(), "vault"), "test password", func(v *vault.Vault) error { return Initialize(v, name) })
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c.Vault != nil {
			c.Close()
		}
	})
	return c
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func send(t *testing.T, a, b *Chat, text string) []byte {
	t.Helper()
	must(t, a.SetText(b.Self.ID, text))
	must(t, a.Attach(b.Self.ID, "document.bin", bytes.NewReader([]byte{0, 255}), 2))
	id, err := a.Prepare(b.Self.ID)
	must(t, err)
	err = a.Export(id, func(string) error { return errors.New("cancel") })
	if err == nil {
		t.Fatal("failed export accepted")
	}
	draft, err := a.Draft(b.Self.ID)
	must(t, err)
	if draft.Text != text || draft.Prepared != id {
		t.Fatal("lost draft")
	}
	var out bytes.Buffer
	must(t, a.Export(id, func(blob string) error { return a.Vault.ReadBlob(blob, &out) }))
	return out.Bytes()
}

func TestConversationExchange(t *testing.T) {
	a, b := person(t, "Alice"), person(t, "Bob")
	must(t, a.Accept(b.Bundle))
	packets := [][]byte{send(t, a, b, "first"), send(t, a, b, "second"), send(t, a, b, "third")}
	r, err := b.Receive(packets[2])
	must(t, err)
	if r.Status != "Approval required" {
		t.Fatal(r.Status)
	}
	must(t, b.Accept(r.Bundle))
	must(t, b.Trust(a.Self.ID, "Verified", a.Self.SignFP, a.Self.KEMFP))
	must(t, b.SetText(a.Self.ID, "unsent draft"))
	for i := 2; i >= 0; i-- {
		r, err = b.Receive(packets[i])
		must(t, err)
		if r.Status != "Imported" {
			t.Fatal(r.Status)
		}
	}
	r, err = b.Receive(packets[1])
	must(t, err)
	if r.Status != "Duplicate" {
		t.Fatal(r.Status)
	}
	draft, err := b.Draft(a.Self.ID)
	must(t, err)
	if draft.Text != "unsent draft" {
		t.Fatal("import lost draft")
	}
	messages, err := b.Messages(a.Self.ID)
	must(t, err)
	if len(messages) != 3 || messages[0].Text != "first" || messages[2].Text != "third" {
		t.Fatal("incorrect order")
	}
	var file bytes.Buffer
	must(t, b.Vault.ReadBlob(messages[0].Files[0].Blob, &file))
	if !bytes.Equal(file.Bytes(), []byte{0, 255}) {
		t.Fatal("attachment mismatch")
	}
	reply := send(t, b, a, "reply")
	_, err = a.Receive(reply)
	must(t, err)
	path := a.Vault.Dir
	a.Close()
	v, err := vault.Open(path, "test password")
	must(t, err)
	again, err := Load(v)
	must(t, err)
	defer again.Close()
	messages, err = again.Messages(b.Self.ID)
	must(t, err)
	if len(messages) != 4 || messages[3].Text != "reply" {
		t.Fatal("incorrect timeline after restart")
	}
	raw, _, err := pq.Open(b.keys, packets[0])
	must(t, err)
	m, files, err := unpack(raw)
	must(t, err)
	m.Text = "different"
	raw, err = pack(m, func(i int, w io.Writer) error { _, err := w.Write(files[i]); return err })
	must(t, err)
	conflict, err := pq.Seal(again.keys, b.keys.KEMCert, raw)
	must(t, err)
	if _, err = b.Receive(conflict); err == nil {
		t.Fatal("accepted conflicting signed content")
	}
	must(t, b.Trust(again.Self.ID, "Blocked", again.Self.SignFP, again.Self.KEMFP))
	if _, err = b.Receive(packets[0]); err == nil {
		t.Fatal("accepted blocked sender")
	}
}
