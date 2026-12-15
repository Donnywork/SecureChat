package chat

import (
	"bytes"
	"errors"
	"io"
	"os"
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
	must(t, a.Post(b.Self.ID))
	rows, err := a.Messages(b.Self.ID)
	must(t, err)
	ids := []string{rows[len(rows)-1].ID}
	err = a.ExportMessages(b.Self.ID, ids, func([]string) error { return errors.New("cancel") })
	if err == nil {
		t.Fatal("failed export accepted")
	}
	rows, err = a.Messages(b.Self.ID)
	must(t, err)
	if last := rows[len(rows)-1]; last.Text != text || last.Exported != "" {
		t.Fatal("cancel changed queued message")
	}
	var out bytes.Buffer
	must(t, a.ExportMessages(b.Self.ID, ids, func(blobs []string) error { return a.Vault.ReadBlob(blobs[0], &out) }))
	return out.Bytes()
}

func TestPostPreviouslyPreparedDraft(t *testing.T) {
	a, peer := person(t, "Sender"), person(t, "Recipient")
	id := peer.Self.ID
	must(t, a.Accept(peer.Bundle))
	must(t, a.SetText(id, "already encrypted"))
	must(t, a.Post(id))
	rows, err := a.Messages(id)
	must(t, err)
	must(t, a.saveDraft(id, Draft{Text: rows[0].Text, Prepared: rows[0].ID}))
	must(t, a.Post(id))
	rows, err = a.Messages(id)
	must(t, err)
	d, err := a.Draft(id)
	must(t, err)
	if len(rows) != 1 || d.Prepared != "" || d.Text != "" {
		t.Fatal("posting a legacy draft should clear it and keep the original message")
	}
}

func TestReimportRepairsMissingAttachment(t *testing.T) {
	a, b := person(t, "Sender"), person(t, "Recipient")
	must(t, a.Accept(b.Bundle))
	must(t, b.Accept(a.Bundle))
	must(t, a.Attach(b.Self.ID, "empty.txt", bytes.NewReader(nil), 0))
	packet := send(t, a, b, "two files")
	_, err := b.Receive(packet)
	must(t, err)
	before, err := b.Messages(a.Self.ID)
	must(t, err)
	original := before[0].Files
	must(t, os.Remove(filepath.Join(b.Vault.Dir, "files", original[1].Blob)))
	result, err := b.Receive(packet)
	must(t, err)
	after, err := b.Messages(a.Self.ID)
	must(t, err)
	if result.Status != "Attachments restored" || len(after) != 1 || after[0].Files[0] != original[0] {
		t.Fatal("reimport changed the timeline or replaced an intact attachment")
	}
	var recovered bytes.Buffer
	must(t, b.Vault.ReadBlob(after[0].Files[1].Blob, &recovered))
	if !bytes.Equal(recovered.Bytes(), []byte{0, 255}) {
		t.Fatal("recovered attachment differs")
	}
	_, err = b.Estimate(Selection{All: true, Attachments: true})
	must(t, err)
	result, err = b.Receive(packet)
	must(t, err)
	if result.Status != "Duplicate" {
		t.Fatal(result.Status)
	}
}

func TestExportSelectionIsScopedToRecipient(t *testing.T) {
	a, b, c := person(t, "Alice"), person(t, "Bob"), person(t, "Carol")
	for _, peer := range []*Chat{b, c} {
		must(t, a.Accept(peer.Bundle))
		must(t, a.SetText(peer.Self.ID, peer.Self.Name))
		must(t, a.Post(peer.Self.ID))
	}
	bob, err := a.Messages(b.Self.ID)
	must(t, err)
	carol, err := a.Messages(c.Self.ID)
	must(t, err)
	for _, ids := range [][]string{{bob[0].ID, carol[0].ID}, {bob[0].ID, bob[0].ID}} {
		if err := a.ExportMessages(b.Self.ID, ids, func([]string) error { t.Fatal("published invalid selection"); return nil }); err == nil {
			t.Fatal("accepted invalid selection")
		}
	}
	must(t, a.Trust(b.Self.ID, "Blocked", b.Self.SignFP, b.Self.KEMFP))
	if err := a.ExportMessages(b.Self.ID, []string{bob[0].ID}, func([]string) error { t.Fatal("exported for a blocked recipient"); return nil }); err == nil {
		t.Fatal("accepted blocked contact")
	}
	rows, err := a.Messages(b.Self.ID)
	must(t, err)
	if rows[0].Exported != "" {
		t.Fatal("marked rejected selection exported")
	}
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

func TestReimportRepairsDamagedAttachment(t *testing.T) {
	a, b := person(t, "Sender"), person(t, "Recipient")
	must(t, a.Accept(b.Bundle))
	must(t, b.Accept(a.Bundle))
	packet := send(t, a, b, "repair")
	_, err := b.Receive(packet)
	must(t, err)
	for _, damage := range []string{"truncated", "modified", "wrong contents"} {
		t.Run(damage, func(t *testing.T) {
			messages, err := b.Messages(a.Self.ID)
			must(t, err)
			id := messages[0].Files[0].Blob
			path := filepath.Join(b.Vault.Dir, "files", id)
			switch damage {
			case "truncated":
				must(t, os.Truncate(path, 0))
			case "modified":
				data, err := os.ReadFile(path)
				must(t, err)
				data[len(data)-1] ^= 1
				must(t, os.WriteFile(path, data, 0600))
			case "wrong contents":
				_, err := b.Vault.RestoreBlob(id, bytes.NewReader([]byte{1, 2}))
				must(t, err)
			}
			result, err := b.Receive(packet)
			must(t, err)
			after, err := b.Messages(a.Self.ID)
			must(t, err)
			if len(after) != 1 || result.Status != "Attachments restored" || after[0].Files[0].Blob == id {
				t.Fatal("damaged attachment not repaired", result.Status)
			}
			var got bytes.Buffer
			must(t, b.Vault.ReadBlob(after[0].Files[0].Blob, &got))
			if !bytes.Equal(got.Bytes(), []byte{0, 255}) {
				t.Fatal("incorrect recovered bytes")
			}
		})
	}
	must(t, b.Backup(t.Context(), "test password", Selection{All: true, Attachments: true}, io.Discard, nil))
}
