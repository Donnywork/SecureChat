package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"securechat/internal/storage"
	"securechat/internal/vault"
)

func TestBackupRejectsExternalDraftAfterReview(t *testing.T) {
	owner, peer := person(t, "Owner"), person(t, "Peer")
	// Give the fixture a scratch SQLCipher database with a known test key.
	// A second connection models a writer that predates the vault lock.
	path := filepath.Join(t.TempDir(), "history")
	key := make([]byte, 32)
	db, err := storage.Open(path, key, true)
	must(t, err)
	owner.Vault.DB.Close()
	owner.Vault.DB = db
	must(t, InitWithKeys(owner.Vault, owner.Bundle, owner.keys))
	must(t, owner.Accept(peer.Bundle))
	writer, err := storage.Open(path, key, false)
	must(t, err)
	defer writer.Close()
	other := &Chat{Vault: &vault.Vault{DB: writer}}

	s := Selection{Conversations: []string{peer.Self.ID}, Drafts: true}
	catalog, err := owner.BackupCatalog(nil)
	must(t, err)
	s.Revision = &catalog.Revision
	review, err := owner.Estimate(s)
	must(t, err)
	if review.Drafts != 0 || review.Revision != catalog.Revision {
		t.Fatal("unexpected initial review", review)
	}
	must(t, other.SetText(peer.Self.ID, "private draft added after review"))
	var out bytes.Buffer
	if err := owner.Backup(t.Context(), "test password", s, &out, nil); !errors.Is(err, ErrBackupChanged) || out.Len() != 0 {
		t.Fatalf("stale review wrote %d bytes, error %v", out.Len(), err)
	}
	if _, err := owner.Estimate(s); !errors.Is(err, ErrBackupChanged) {
		t.Fatal("accepted stale catalog", err)
	}
	s.Revision = nil
	fresh, err := owner.Estimate(s)
	must(t, err)
	if fresh.Drafts != 1 || fresh.Revision == review.Revision {
		t.Fatal("new review missed the external draft", fresh)
	}
	s.Revision = &fresh.Revision
	must(t, owner.Backup(t.Context(), "test password", s, &out, nil))
}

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
		estimate, err := b.Estimate(s)
		must(t, err)
		var backup bytes.Buffer
		must(t, b.Backup(context.Background(), "test password", s, &backup, nil))
		if estimate.Bytes != int64(backup.Len()) {
			t.Fatalf("estimated %d bytes, wrote %d", estimate.Bytes, backup.Len())
		}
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
		b, summary, err := owner.snapshot(t.Context(), Selection{All: true, Drafts: true}, retain, nil)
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
	message := Message{Sender: owner.Self.ID, SignFP: owner.Self.SignFP, State: "Encrypted"}
	payload := strings.Repeat("x", (1<<20)-2)
	// 48 MiB of text alone consumes 64 MiB after the backup encodes its rows as base64.
	must(t, db.Transaction(func() error {
		for i := range 48 {
			message.Text = fmt.Sprintf("%02d", i) + payload
			message.ID = vault.RandomID()
			message.Created = fmt.Sprintf("2026-01-01T00:00:%02d.000000000Z", i)
			if err := owner.insert(large.Self.ID, message, [32]byte{}, "", 0); err != nil {
				return err
			}
		}
		return nil
	}))
	t.Run("large conversation round trip", func(t *testing.T) {
		s := Selection{Conversations: []string{large.Self.ID, small.Self.ID}, Attachments: true}
		estimate, err := owner.Estimate(s)
		must(t, err)
		if !estimate.StreamedText || estimate.Messages != 49 || estimate.Attachments != 1 {
			t.Fatal(estimate)
		}
		s.Revision = &estimate.Revision
		out, err := os.CreateTemp(t.TempDir(), "backup")
		must(t, err)
		defer out.Close()
		must(t, owner.Backup(t.Context(), "test password", s, out, nil))
		info, err := out.Stat()
		must(t, err)
		if estimate.Bytes != info.Size() {
			t.Fatalf("estimated %d bytes, wrote %d", estimate.Bytes, info.Size())
		}
		_, err = out.Seek(0, 0)
		must(t, err)
		path := filepath.Join(t.TempDir(), "restored")
		restored, err := Restore(t.Context(), path, "test password", out, nil)
		must(t, err)
		if !restored.StreamedText || restored.Bytes != estimate.Bytes || restored.Messages != 49 || restored.Attachments != 1 {
			t.Fatal(restored)
		}
		v, err := vault.Open(path, "test password")
		must(t, err)
		defer v.Close()
		count := 0
		must(t, v.DB.Scan("SELECT body FROM messages WHERE contact=? ORDER BY created", 0, func(row [][]byte) error {
			var m Message
			if decode(row[0], &m) != nil || m.Text != fmt.Sprintf("%02d", count)+payload {
				return fmt.Errorf("incorrect text for message %d", count)
			}
			count++
			return nil
		}, large.Self.ID))
		if count != 48 {
			t.Fatal(count)
		}
		rows, err := v.DB.Query("SELECT body FROM messages WHERE contact=?", small.Self.ID)
		must(t, err)
		var m Message
		if len(rows) != 1 || decode(rows[0][0], &m) != nil || m.Text != "keep this message" || len(m.Files) != 1 {
			t.Fatal("lost the second conversation or its attachment")
		}
		var file bytes.Buffer
		must(t, v.ReadBlob(m.Files[0].Blob, &file))
		if !bytes.Equal(file.Bytes(), []byte{0, 255}) {
			t.Fatal("changed attachment contents")
		}
		broken := filepath.Join(t.TempDir(), "truncated")
		if _, err := Restore(t.Context(), broken, "test password", io.NewSectionReader(out, 0, info.Size()-1), nil); err == nil {
			t.Fatal("restored an incomplete encrypted text stream")
		}
		if _, err := os.Lstat(broken); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("published a partial vault", err)
		}
	})
	// A small selection must skip the invalid row in SQL. The v1 scan must
	// stop before reaching it, and the streaming retry must reject it.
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
		if estimate.StreamedText || estimate.Messages != 1 || estimate.Contacts != 1 || estimate.Bytes >= 1<<20 {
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
		if _, _, err := owner.snapshotVersion(t.Context(), s, false, nil, 1); !errors.Is(err, errManifestLimit) {
			t.Fatalf("estimate error = %v, want %v", err, errManifestLimit)
		}
		var out bytes.Buffer
		if err := owner.Backup(t.Context(), "test password", s, &out, nil); err == nil || errors.Is(err, errManifestLimit) || out.Len() != 0 {
			t.Fatalf("export wrote %d bytes, error = %v", out.Len(), err)
		}
	})
}

func TestBackupRejectsInconsistentRecords(t *testing.T) {
	owner := person(t, "Owner")
	must(t, owner.Vault.DB.Exec("INSERT INTO settings VALUES ('minutes','-1')"))
	var out bytes.Buffer
	err := owner.Backup(t.Context(), "test password", Selection{Settings: true}, &out, nil)
	if !errors.Is(err, errRecord) || out.Len() != 0 {
		t.Fatal("wrote backup that restore would reject", err, out.Len())
	}
	must(t, owner.Backup(t.Context(), "test password", Selection{}, &out, nil))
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
			b, _, err := bob.snapshot(t.Context(), selection, true, nil)
			must(t, err)
			corrupt(&b)
			if _, err = b.validateRecords(bob.Self); err == nil {
				t.Fatal("accepted inconsistent records")
			}
		})
	}
}

func TestBackupPicksIndividualFilesAndClosesEnvelopeDependencies(t *testing.T) {
	owner, alice, bob := person(t, "Owner"), person(t, "Alice"), person(t, "Bob")
	for _, p := range []*Chat{alice, bob} {
		must(t, owner.Accept(p.Bundle))
	}
	peer := alice.Self.ID
	must(t, owner.Attach(peer, "empty.txt", strings.NewReader(""), 0))
	content := strings.Repeat("x", (1<<20)+23)
	must(t, owner.Attach(peer, "large.bin", strings.NewReader(content), int64(len(content))))
	must(t, owner.Post(peer))
	msgs, err := owner.Messages(peer)
	must(t, err)
	m := msgs[0]
	must(t, owner.saveDraft(peer, Draft{Text: "old client draft", Prepared: m.ID}))
	must(t, owner.Attach(bob.Self.ID, "other.txt", strings.NewReader("z"), 1))
	catalog, err := owner.BackupCatalog(nil)
	must(t, err)
	if len(catalog.Files) != 3 || catalog.ConversationBytes[peer] <= catalog.ConversationBytes[bob.Self.ID] {
		t.Fatal("incomplete inventory", catalog)
	}
	// A shared file in another conversation has its own choice but occupies one archive member.
	must(t, owner.saveDraft(bob.Self.ID, Draft{Files: []Attachment{m.Files[1]}}))
	s := Selection{Conversations: []string{peer}, Drafts: true, Attachments: true, Revision: &catalog.Revision}
	if _, err := owner.Estimate(s); err == nil {
		t.Fatal("review accepted stale file inventory")
	}
	s.Revision = nil
	catalog, err = owner.BackupCatalog(nil)
	must(t, err)
	if catalog.ConversationBytes[bob.Self.ID] < int64(len(content)) || len(catalog.Files) != 3 || !catalog.Files[2].Draft || catalog.Files[2].Contact != bob.Self.ID {
		t.Fatal("shared draft attachment unavailable in second conversation", catalog.Files)
	}
	selection := []FileChoice{{Contact: peer, Blob: m.Files[1].Blob}}
	for _, tc := range []struct {
		name      string
		picks     []FileChoice
		wantFiles int
		complete  bool
	}{
		{"legacy all", nil, 3, true},
		{"explicit none", []FileChoice{}, 0, false},
		{"one file", selection, 1, false},
		{"other conversation", []FileChoice{{Contact: bob.Self.ID, Blob: m.Files[1].Blob}}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.PickedFiles = tc.picks
			est, err := owner.Estimate(s)
			must(t, err)
			var archive bytes.Buffer
			must(t, owner.Backup(t.Context(), "test password", s, &archive, nil))
			if est.Bytes != int64(archive.Len()) || est.Files != tc.wantFiles || est.ConversationBytes[peer] == 0 || est.ConversationBytes[bob.Self.ID] != 0 {
				t.Fatal("estimate differs from archive or selected peer", est, archive.Len())
			}
			dst := filepath.Join(t.TempDir(), "vault")
			result, err := Restore(t.Context(), dst, "test password", &archive, nil)
			must(t, err)
			v, err := vault.Open(dst, "test password")
			must(t, err)
			c, err := Load(v)
			must(t, err)
			defer c.Close()
			d, err := c.Draft(peer)
			must(t, err)
			if (d.Prepared != "") != tc.complete || result.Bytes != est.Bytes || result.Attachments != est.Attachments {
				t.Fatal("restore lost selection or kept a stale prepared message", result, est, d)
			}
			row, err := c.Vault.DB.Query("SELECT envelope FROM messages")
			must(t, err)
			if (len(row[0][0]) != 0) != tc.complete {
				t.Fatal("excluded content survived in cached envelope")
			}
			got, err := c.Messages(peer)
			must(t, err)
			for i, f := range got[0].Files {
				want := tc.complete || tc.name == "one file" && i == 1
				if (f.Blob != "") != want || f.FileInfo != m.Files[i].FileInfo {
					t.Fatal("restored attachment mismatch", f)
				}
				if !want {
					if _, err := os.Stat(filepath.Join(dst, "files", m.Files[i].Blob)); !os.IsNotExist(err) {
						t.Fatal("omitted blob written", err)
					}
				}
			}
		})
	}
	s.Revision = &catalog.Revision
	must(t, owner.SetText(peer, "changed after review"))
	var out bytes.Buffer
	if err := owner.Backup(t.Context(), "test password", s, &out, nil); err == nil || out.Len() != 0 {
		t.Fatal("stale review wrote a backup", err)
	}
}

func TestBackupCanExcludeMissingAttachment(t *testing.T) {
	owner, peer := person(t, "Owner"), person(t, "Contact")
	must(t, owner.Accept(peer.Bundle))
	id := peer.Self.ID
	must(t, owner.Attach(id, "unavailable.txt", strings.NewReader("missing"), 7))
	draft, err := owner.Draft(id)
	must(t, err)
	blob := filepath.Join(owner.Vault.Dir, "files", draft.Files[0].Blob)
	must(t, os.Rename(blob, blob+".unavailable"))

	catalog, err := owner.BackupCatalog(nil)
	must(t, err)
	if !catalog.UnknownSizes[id] || len(catalog.Files) != 1 {
		t.Fatal("missing attachment cannot be identified in the picker", catalog)
	}
	s := Selection{Conversations: []string{id}, Drafts: true, Attachments: true, Revision: &catalog.Revision}
	if _, err := owner.Estimate(s); !os.IsNotExist(err) {
		t.Fatal("estimated an unavailable attachment", err)
	}
	s.PickedFiles = []FileChoice{}
	est, err := owner.Estimate(s)
	must(t, err)
	var out bytes.Buffer
	must(t, owner.Backup(t.Context(), "test password", s, &out, nil))
	if est.Bytes != int64(out.Len()) || est.Attachments != 0 || est.Drafts != 1 {
		t.Fatal("unexpected export after omitting the missing file", est, out.Len())
	}
}

func TestBackupRecoversHistoryWithMissingEnvelope(t *testing.T) {
	owner, peer := person(t, "Owner"), person(t, "Contact")
	must(t, owner.Accept(peer.Bundle))
	id := peer.Self.ID
	for _, text := range []string{"recover this text", "still exportable"} {
		must(t, owner.SetText(id, text))
		must(t, owner.Post(id))
	}
	messages, err := owner.Messages(id)
	must(t, err)
	must(t, owner.saveDraft(id, Draft{Text: "unfinished", Prepared: messages[0].ID}))
	rows, err := owner.Vault.DB.Query("SELECT envelope FROM messages ORDER BY created,sender,id")
	must(t, err)
	blob := string(rows[0][0])
	path := filepath.Join(owner.Vault.Dir, "files", blob)
	must(t, os.Rename(path, path+".lost"))

	live, err := owner.Messages(id)
	must(t, err)
	if !live[0].MissingEnvelope || live[1].MissingEnvelope {
		t.Fatal("live timeline did not distinguish the missing export")
	}
	if err := owner.ExportMessages(id, []string{live[0].ID}, func([]string) error {
		t.Fatal("tried to publish a missing export")
		return nil
	}); err == nil {
		t.Fatal("accepted a missing export")
	}
	catalog, err := owner.BackupCatalog(nil)
	must(t, err)
	if len(catalog.Files) != 0 || len(catalog.MissingEnvelopes) != 1 || catalog.MissingEnvelopes[0] != (FileChoice{id, blob}) {
		t.Fatal("missing outgoing copy not identified", catalog)
	}
	s := Selection{Conversations: []string{id}, Drafts: true, Attachments: true, PickedFiles: []FileChoice{}, Revision: &catalog.Revision}
	if _, err := owner.Estimate(s); !errors.Is(err, ErrBackupChanged) {
		t.Fatal("silently dropped an unreviewed outgoing copy", err)
	}
	s.OmitEnvelopes = catalog.MissingEnvelopes
	est, err := owner.Estimate(s)
	must(t, err)
	if len(est.MissingExports) != 1 || est.MissingExports[0] != (MissingExport{id, messages[0].Created}) || est.Files != 1 {
		t.Fatal("review does not identify the affected message", est)
	}
	// Changes outside the database do not increment the SQLite revision.
	var out bytes.Buffer
	other := filepath.Join(owner.Vault.Dir, "files", string(rows[1][0]))
	must(t, os.Rename(other, other+".lost"))
	if err := owner.Backup(t.Context(), "test password", s, &out, nil); !errors.Is(err, ErrBackupChanged) || out.Len() != 0 {
		t.Fatal("silently omitted a second copy that disappeared after review", err)
	}
	must(t, os.Rename(other+".lost", other))
	must(t, os.Rename(path+".lost", path))
	if err := owner.Backup(t.Context(), "test password", s, &out, nil); !errors.Is(err, ErrBackupChanged) || out.Len() != 0 {
		t.Fatal("omitted a copy that is now available", err)
	}
	must(t, os.Rename(path, path+".lost"))
	must(t, owner.Backup(t.Context(), "test password", s, &out, nil))
	if est.Bytes != int64(out.Len()) {
		t.Fatal("size estimate differs from saved backup")
	}
	dst := filepath.Join(t.TempDir(), "restored")
	_, err = Restore(t.Context(), dst, "test password", &out, nil)
	must(t, err)
	v, err := vault.Open(dst, "test password")
	must(t, err)
	restored, err := Load(v)
	must(t, err)
	defer restored.Close()
	history, err := restored.Messages(id)
	must(t, err)
	draft, err := restored.Draft(id)
	must(t, err)
	if len(history) != 2 || history[0].Text != messages[0].Text || !history[0].MissingEnvelope || history[1].MissingEnvelope || draft.Text != "unfinished" || draft.Prepared != "" {
		t.Fatal("incorrect recovered history or draft", history, draft)
	}
	if err := restored.ExportMessages(id, []string{history[0].ID}, func([]string) error {
		t.Fatal("published a missing message")
		return nil
	}); err == nil {
		t.Fatal("accepted an unavailable message")
	}
	must(t, restored.ExportMessages(id, []string{history[1].ID}, func(blobs []string) error {
		var envelope bytes.Buffer
		return v.ReadBlob(blobs[0], &envelope)
	}))
}
