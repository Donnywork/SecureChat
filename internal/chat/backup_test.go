package chat

import (
	"bytes"
	"context"
	"errors"
	"os"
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
	must(t, b.Trust(a.Self.ID, "Verified", a.Self.SignFP, a.Self.KEMFP))
	must(t, b.SetText(a.Self.ID, "unsent"))
	must(t, b.Vault.DB.Exec("INSERT INTO settings VALUES ('theme','dark')"))
	third := person(t, "Charlie")
	must(t, b.Accept(third.Bundle))
	for _, attachments := range []bool{true, false} {
		s := Selection{Conversations: []string{a.Self.ID}, Attachments: attachments, All: attachments, Contacts: attachments, Drafts: attachments, Settings: attachments}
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
		tampered := bytes.Clone(backup.Bytes())
		tampered[len(tampered)/2] ^= 1
		if _, err := Restore(context.Background(), p, "test password", bytes.NewReader(tampered), nil); err == nil {
			t.Fatal("accepted modified backup")
		}
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("failed restore published a vault", err)
		}
		summary, err := Restore(context.Background(), p, "test password", bytes.NewReader(backup.Bytes()), nil)
		must(t, err)
		if summary.Messages != 2 || !attachments && (summary.Files != 0 || summary.Contacts != 1 || summary.Drafts != 0) || attachments && (summary.Contacts != 2 || summary.Drafts != 1) {
			t.Fatal(summary)
		}
		v, err := vault.Open(p, "test password")
		must(t, err)
		restored, err := Load(v)
		must(t, err)
		pin, _, err := restored.contact(a.Self.ID)
		must(t, err)
		if pin.Trust != "Verified" || pin.SignFP != a.Self.SignFP || restored.Self.ID != b.Self.ID {
			t.Fatal("restored identity or trust changed")
		}
		draft, err := restored.Draft(a.Self.ID)
		must(t, err)
		theme, err := v.DB.Query("SELECT value FROM settings WHERE id='theme'")
		must(t, err)
		if attachments && (draft.Text != "unsent" || len(theme) != 1 || string(theme[0][0]) != "dark") || !attachments && (draft.Text != "" || len(theme) != 0) {
			t.Fatal("selection did not preserve draft/settings policy")
		}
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
		{
			var f bytes.Buffer
			must(t, v.ReadBlob(ms[0].Files[0].Blob, &f))
			if !bytes.Equal(f.Bytes(), []byte{0, 255}) {
				t.Fatal("restored attachment changed")
			}
		}
		restored.Close()
	}
}

func TestRestoreRejectsInconsistentRecords(t *testing.T) {
	alice, bob := person(t, "Alice"), person(t, "Bob")
	must(t, bob.Accept(alice.Bundle))
	_ = send(t, bob, alice, "test")
	selection := Selection{All: true, Contacts: true, Attachments: true}
	for name, corrupt := range map[string]func(*backupData){
		"wrong contact pin":  func(b *backupData) { b.Contacts[0][2] = []byte(bob.Self.SignFP) },
		"wrong conversation": func(b *backupData) { b.Messages[0][2] = []byte(bob.Self.ID) },
		"missing attachment": func(b *backupData) { b.Files = b.Files[1:] },
		"invalid settings":   func(b *backupData) { b.Settings = [][][]byte{{[]byte("minutes"), []byte("-1")}} },
	} {
		t.Run(name, func(t *testing.T) {
			b, _, err := bob.snapshot(selection)
			must(t, err)
			corrupt(&b)
			if _, err = b.validateRecords(bob.Self); err == nil {
				t.Fatal("accepted inconsistent records")
			}
		})
	}
}
