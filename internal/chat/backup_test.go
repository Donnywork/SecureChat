package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
		snapshot, _, err := b.snapshot(s, true)
		must(t, err)
		manifest, err := json.Marshal(snapshot)
		must(t, err)
		wantBytes := int64(len(manifest) + 1024)
		clear(manifest)
		for _, id := range snapshot.Files {
			info, err := os.Stat(filepath.Join(b.Vault.Dir, "files", id))
			must(t, err)
			wantBytes += info.Size()
		}
		estimate, err := b.Estimate(s)
		must(t, err)
		if estimate.Bytes != wantBytes {
			t.Fatalf("estimate %d bytes, want %d", estimate.Bytes, wantBytes)
		}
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
		if summary.Bytes != int64(backup.Len()) {
			t.Fatalf("restore reports %d bytes for %d-byte backup", summary.Bytes, backup.Len())
		}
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

func TestClearedDrafts(t *testing.T) {
	owner, peer := person(t, "Owner"), person(t, "Peer")
	must(t, owner.Accept(peer.Bundle))
	id := peer.Self.ID
	checkRows := func(want int) {
		t.Helper()
		rows, err := owner.Vault.DB.Query("SELECT body FROM drafts")
		must(t, err)
		if len(rows) != want {
			t.Fatalf("wanted %d draft rows, found %d", want, len(rows))
		}
	}
	must(t, owner.SetText(id, "hello"))
	must(t, owner.SetText(id, ""))
	checkRows(0)
	must(t, owner.Attach(id, "empty", strings.NewReader(""), 0))
	must(t, owner.SetText(id, "hello"))
	must(t, owner.SetText(id, ""))
	checkRows(1)
	d, err := owner.Draft(id)
	must(t, err)
	must(t, owner.RemoveFile(id, 0, d.Files[0].Blob))
	checkRows(0)
	// A cleared draft from an older version must also be excluded.
	raw, err := json.Marshal(Draft{})
	must(t, err)
	must(t, owner.Vault.DB.Exec("INSERT INTO drafts VALUES (?,?)", id, raw))
	for _, retain := range []bool{true, false} {
		b, summary, err := owner.snapshot(Selection{All: true, Drafts: true}, retain)
		must(t, err)
		if summary.Drafts != 0 || len(b.Drafts) != 0 {
			t.Fatal("backup includes a cleared draft")
		}
	}
}

func TestRestoreIdentityOnlySize(t *testing.T) {
	owner := person(t, "Owner")
	var buf bytes.Buffer
	must(t, owner.Backup(context.Background(), "test password", Selection{}, &buf, nil))
	want := int64(buf.Len())
	got, err := Restore(context.Background(), filepath.Join(t.TempDir(), "vault"), "test password", &buf, nil)
	must(t, err)
	if got.Files != 0 || got.Bytes != want {
		t.Fatalf("identity-only restore: %+v, want %d bytes", got, want)
	}
}

func TestSelectiveBackupScopesDraftsAndKeepsEmptyConversation(t *testing.T) {
	owner, chosen, other := person(t, "Owner"), person(t, "Chosen"), person(t, "Other")
	must(t, owner.Accept(chosen.Bundle))
	must(t, owner.Accept(other.Bundle))
	must(t, owner.Trust(chosen.Self.ID, "Verified", chosen.Self.SignFP, chosen.Self.KEMFP))
	must(t, owner.SetText(other.Self.ID, "unselected draft"))
	must(t, owner.Attach(other.Self.ID, "file.txt", strings.NewReader("file"), 4))
	s := Selection{Conversations: []string{chosen.Self.ID}, Drafts: true, Attachments: true}
	var backup bytes.Buffer
	must(t, owner.Backup(context.Background(), "test password", s, &backup, nil))
	path := filepath.Join(t.TempDir(), "restored")
	summary, err := Restore(context.Background(), path, "test password", &backup, nil)
	must(t, err)
	if summary.Contacts != 1 || summary.Drafts != 0 || summary.Files != 0 {
		t.Fatal("unexpected selective backup contents", summary)
	}
	v, err := vault.Open(path, "test password")
	must(t, err)
	restored, err := Load(v)
	must(t, err)
	defer restored.Close()
	contacts, err := restored.Contacts()
	must(t, err)
	if len(contacts) != 1 || contacts[0].ID != chosen.Self.ID || contacts[0].Trust != "Verified" {
		t.Fatal("selected empty conversation lost its verified contact")
	}
}

func TestBackupSelectionResourceLimit(t *testing.T) {
	owner, small, large := person(t, "Owner"), person(t, "Small conversation"), person(t, "Large conversation")
	must(t, owner.Accept(small.Bundle))
	must(t, owner.Accept(large.Bundle))
	_ = send(t, owner, small, "keep this message")
	db := owner.Vault.DB
	message := Message{Sender: owner.Self.ID, SignFP: owner.Self.SignFP, State: "Encrypted", Text: strings.Repeat("x", 1<<20)}
	// 48 MiB of text alone consumes 64 MiB after the backup encodes its rows as base64.
	must(t, db.Transaction(func() error {
		for i := range 48 {
			message.ID = vault.RandomID()
			message.Created = fmt.Sprintf("2026-01-01T00:00:%02d.000000000Z", i)
			if err := owner.insert(large.Self.ID, message, [32]byte{}, "", 0); err != nil {
				return err
			}
		}
		return nil
	}))
	// Accessing the final body raises a SQLite error. A small selection must skip
	// it in SQL, and an oversized selection must stop stepping before it reaches it.
	message.ID, message.Created, message.Text = vault.RandomID(), "2026-01-02T00:00:00.000000000Z", "sentinel"
	must(t, owner.insert(large.Self.ID, message, [32]byte{}, "", 0))
	must(t, db.Exec("ALTER TABLE messages RENAME TO stored_messages"))
	must(t, db.Exec(`CREATE VIEW messages AS SELECT sender,id,contact,created,digest,
		CASE WHEN created='2026-01-02T00:00:00.000000000Z' THEN json_extract('invalid','$') ELSE body END AS body,
		envelope,fresh FROM stored_messages`))
	t.Run("small selection", func(t *testing.T) {
		s := Selection{Conversations: []string{small.Self.ID}, Attachments: true}
		estimate, err := owner.Estimate(s)
		must(t, err)
		if estimate.Messages != 1 || estimate.Contacts != 1 || estimate.Bytes >= 1<<20 {
			t.Fatal(estimate)
		}
		var out bytes.Buffer
		must(t, owner.Backup(context.Background(), "test password", s, &out, nil))
		restored, err := Restore(context.Background(), filepath.Join(t.TempDir(), "vault"), "test password", &out, nil)
		must(t, err)
		if restored.Messages != 1 || restored.Contacts != 1 {
			t.Fatal(restored)
		}
		t.Logf("estimated %d bytes and restored one selected message", estimate.Bytes)
	})
	t.Run("oversized selection", func(t *testing.T) {
		s := Selection{Conversations: []string{large.Self.ID}}
		if _, err := owner.Estimate(s); !errors.Is(err, errManifestLimit) {
			t.Fatalf("estimate error = %v, want %v", err, errManifestLimit)
		}
		var out bytes.Buffer
		if err := owner.Backup(context.Background(), "test password", s, &out, nil); !errors.Is(err, errManifestLimit) || out.Len() != 0 {
			t.Fatalf("export wrote %d bytes, error = %v", out.Len(), err)
		}
	})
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
			b, _, err := bob.snapshot(selection, true)
			must(t, err)
			corrupt(&b)
			if _, err = b.validateRecords(bob.Self); err == nil {
				t.Fatal("accepted inconsistent records")
			}
		})
	}
}
