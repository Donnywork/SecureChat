package chat

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"securechat/internal/vault"
)

func TestBackupRestore(t *testing.T) {
	a, b := person(t, "Alice"), person(t, "Bob")
	must(t, a.Accept(b.Bundle))
	must(t, b.Accept(a.Bundle))
	packet := send(t, a, b, "first")
	_, err := b.Receive(packet)
	must(t, err)
	_ = send(t, b, a, "reply")
	for _, attachments := range []bool{true, false} {
		s := Selection{Conversations: []string{a.Self.ID}, Attachments: attachments}
		var backup bytes.Buffer
		must(t, b.Backup(context.Background(), "test password", s, &backup, nil))
		p := filepath.Join(t.TempDir(), "restored")
		_, err = Restore(context.Background(), p, "wrong", bytes.NewReader(backup.Bytes()), nil)
		if err == nil {
			t.Fatal("accepted wrong backup password")
		}
		_, err = Restore(context.Background(), p, "test password", bytes.NewReader(backup.Bytes()[:backup.Len()-1]), nil)
		if err == nil {
			t.Fatal("accepted truncated backup")
		}
		summary, err := Restore(context.Background(), p, "test password", bytes.NewReader(backup.Bytes()), nil)
		must(t, err)
		if summary.Contacts != 1 || summary.Messages != 2 || !attachments && summary.Files != 0 {
			t.Fatal(summary)
		}
		v, err := vault.Open(p, "test password")
		must(t, err)
		restored, err := Load(v)
		must(t, err)
		r, err := restored.Receive(packet)
		must(t, err)
		if (attachments && r.Status != "Duplicate") || (!attachments && r.Status != "Attachments restored") {
			t.Fatal(r.Status)
		}
		ms, err := restored.Messages(a.Self.ID)
		must(t, err)
		if ms[0].Text != "first" || ms[1].Text != "reply" {
			t.Fatal("incorrect restored order")
		}
		if attachments {
			var f bytes.Buffer
			must(t, v.ReadBlob(ms[0].Files[0].Blob, &f))
			if !bytes.Equal(f.Bytes(), []byte{0, 255}) {
				t.Fatal("restored attachment changed")
			}
		}
		restored.Close()
	}
}
