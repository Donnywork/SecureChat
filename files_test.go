package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"image"
	"image/png"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
	d := Desktop{session: bob, active: alice.Self.ID}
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
		return write(name, postEnvelope(t, sender, bob.Self.ID))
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
	want := []string{"Imported · Alice", "invalid identity or encrypted message", "Imported · Carol", "Duplicate · Alice", "Approval required"}
	for range files {
		want = append(want, "Attached to draft")
	}
	if !slices.Equal(report, want) {
		t.Fatalf("batch report %q", report)
	}
	packetBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	renamed := d.importBatch([]string{
		write("message.pqbackup", packetBytes),
		write("identity.pqbatch", carol.Bundle),
		write("armor.pqbatch", pem.EncodeToMemory(&pem.Block{Type: "PQ MESSAGE", Bytes: packetBytes})),
		write("backup.pqbatch", []byte(vault.BackupMagic)),
		write("identity.bin", append(bytes.Clone(carol.Bundle), make([]byte, chat.MaxIdentity)...)),
		write("truncated.bin", packetBytes[:len(packetBytes)-1]),
		write("broken.pqidentity", []byte("invalid")),
	})
	if !slices.Equal(renamed, []string{
		"Duplicate · Alice", "Approval required", "Duplicate · Alice",
		"choose Restore a backup in Backup or on the lock screen",
		"exchange file exceeds size limit", "exchange file length does not match its header",
		"invalid identity or encrypted message",
	}) {
		t.Fatal("incorrect routing or size checks for renamed files", renamed)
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
	if _, err := alice.Receive(postEnvelope(t, bob, alice.Self.ID)); err != nil {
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

	// Simulate a Select between two members of a drop without relying on
	// scheduling. Both ordinary files must land in the original draft.
	target := d.captureImport()
	d.importInto(target, []string{write("before.txt", []byte("before"))})
	if err := d.Select(carol.Self.ID); err != nil {
		t.Fatal(err)
	}
	d.importInto(target, []string{write("after.txt", []byte("after"))})
	for id, want := range map[string]int{alice.Self.ID: 2, carol.Self.ID: 0} {
		draft, err := bob.Draft(id)
		if err != nil || len(draft.Files) != want {
			t.Fatalf("drop split across conversations: wanted %d files, got %d, %v", want, len(draft.Files), err)
		}
	}
	d.session = alice
	if got := d.importInto(target, []string{first, other}); !slices.Equal(got, []string{"cancelled"}) {
		t.Fatalf("continued importing in a different session: %q", got)
	}
}

func postEnvelope(t *testing.T, sender *chat.Chat, peer string) []byte {
	t.Helper()
	if err := sender.Post(peer); err != nil {
		t.Fatal(err)
	}
	rows, err := sender.Messages(peer)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = sender.ExportMessages(peer, []string{rows[len(rows)-1].ID}, func(blobs []string) error {
		return sender.Vault.ReadBlob(blobs[0], &out)
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestApprovalRetriesOnlyFailedMessages(t *testing.T) {
	newDesktop := func(name string) *Desktop {
		d := &Desktop{path: filepath.Join(t.TempDir(), "vault")}
		if err := d.Open(name, "test password", "test password", true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.closeSession)
		return d
	}
	sender, recipient := newDesktop("Sender").session, newDesktop("Recipient")
	peer := recipient.session.Self.ID
	if err := sender.Accept(recipient.session.Bundle); err != nil {
		t.Fatal(err)
	}
	var firstSize int
	for _, text := range []string{"first", "second"} {
		if err := sender.SetText(peer, text); err != nil {
			t.Fatal(err)
		}
		envelope := postEnvelope(t, sender, peer)
		if firstSize == 0 {
			firstSize = len(envelope)
		}
		if _, err := recipient.receiveEnvelope(recipient.session, envelope); err != nil {
			t.Fatal(err)
		}
	}
	p := recipient.pending[0]
	firstID := p.blobs[0]
	first := filepath.Join(recipient.path, "files", firstID)
	if err := os.Rename(first, first+".unavailable"); err != nil {
		t.Fatal(err)
	}
	if err := recipient.Decide(p.Token, true); err == nil {
		t.Fatal("expected retryable approval error")
	}
	if len(recipient.pending) != 1 || !slices.Equal(recipient.pending[0].blobs, []string{firstID}) || recipient.pending[0].bytes != int64(firstSize) {
		t.Fatal("failed message was not retained independently")
	}
	if err := os.Rename(first+".unavailable", first); err != nil {
		t.Fatal(err)
	}
	if err := recipient.Decide(p.Token, true); err != nil {
		t.Fatal(err)
	}
	rows, err := recipient.session.Messages(sender.Self.ID)
	if err != nil || len(rows) != 2 || len(recipient.pending) != 0 {
		t.Fatal("approval retry lost a message", err)
	}
}

func TestArmorMatchesObjectType(t *testing.T) {
	var sender, recipient Desktop
	for d, name := range map[*Desktop]string{&sender: "Sender", &recipient: "Recipient"} {
		d.path = filepath.Join(t.TempDir(), "vault")
		if err := d.Open(name, "test password", "test password", true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.closeSession)
	}
	peer := recipient.session.Self.ID
	if err := sender.session.Accept(recipient.session.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := sender.Text(peer, "hello"); err != nil {
		t.Fatal(err)
	}
	message := postEnvelope(t, sender.session, peer)
	identity := sender.session.Bundle
	paste := func(label string, data []byte) error {
		_, err := recipient.Paste(string(pem.EncodeToMemory(&pem.Block{Type: label, Bytes: data})))
		return err
	}
	if paste("PQ MESSAGE", identity) == nil || paste("PQ IDENTITY", message) == nil || len(recipient.pending) != 0 {
		t.Fatal("accepted mislabeled text")
	}
	if err := paste("PQ IDENTITY", identity); err != nil {
		t.Fatal(err)
	}
	if err := paste("PQ MESSAGE", message); err != nil {
		t.Fatal(err)
	}
	if len(recipient.pending) != 1 || len(recipient.pending[0].blobs) != 1 {
		t.Fatal("expected one identity review with one attached message")
	}
}

func TestSaveDialogCanOutliveSession(t *testing.T) {
	d := &Desktop{path: filepath.Join(t.TempDir(), "vault")}
	if err := d.Open("Owner", "test password", "test password", true); err != nil {
		t.Fatal(err)
	}
	defer d.closeSession()
	output := filepath.Join(t.TempDir(), "backup.pqbackup")
	d.saveDialog = func(string, string) (string, error) {
		if !d.mu.TryLock() {
			t.Fatal("dialog blocks the inactivity timer")
		}
		d.closeSession()
		d.mu.Unlock()
		// Reopening the same vault must not authorize the previous session's dialog.
		return output, d.Open("", "test password", "", false)
	}
	destination, err := d.ChooseBackupDestination()
	if !errors.Is(err, errCancel) {
		t.Fatal("stale dialog was not cancelled", err)
	}
	if destination != "" || d.Backup("test password", chat.Selection{All: true}, output) == nil {
		t.Fatal("stale dialog authorized a backup")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale dialog published a backup", err)
	}
}

func TestExportChecksChosenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export")
	d := backupDesktop(t, "Owner", path)
	peer := backupDesktop(t, "Peer", path).session
	id := peer.Self.ID
	if err := d.session.Accept(peer.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := d.Select(id); err != nil {
		t.Fatal(err)
	}
	if err := d.session.Attach(id, "document", bytes.NewBufferString("doc"), 3); err != nil {
		t.Fatal(err)
	}
	view, err := d.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Post(id, view.Draft.Text, view.Draft.Files); err != nil {
		t.Fatal(err)
	}
	list, err := d.session.Messages(id)
	if err != nil || len(list) != 1 {
		t.Fatal("missing message", err)
	}
	// Another profile takes the chosen name while the writer is streaming.
	err = d.backupTarget.save(t.Context(), d.dataRoot, func(w io.Writer) error {
		return os.WriteFile(path, []byte("other"), 0600)
	})
	if err == nil {
		t.Fatal("replaced a file that appeared after selection")
	}
	for _, save := range []func() error{
		func() error { return d.SaveAttachment(list[0].Files[0].Blob) },
		func() error { _, err := d.ExportSelection(id, []string{list[0].ID}); return err },
	} {
		d.confirmReplace = func(string, os.FileInfo) bool { return false }
		if err := save(); err != errCancel {
			t.Fatal("missing replacement confirmation", err)
		}
		d.confirmReplace = func(string, os.FileInfo) bool {
			if err := os.WriteFile(path, []byte("changed again"), 0600); err != nil {
				t.Fatal(err)
			}
			return true
		}
		if err := save(); err == nil {
			t.Fatal("export overwrote a changed file")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "changed again" {
			t.Fatal("lost intervening file", err)
		}
		d.confirmReplace = func(string, os.FileInfo) bool { return true }
		if err := save(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPostWaitsForAllDropsOnDraft(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	d := backupDesktop(t, "Owner", path)
	peer := backupDesktop(t, "Peer", path).session
	id := peer.Self.ID
	if err := d.session.Accept(peer.Bundle); err != nil {
		t.Fatal(err)
	}
	if err := d.Select(id); err != nil {
		t.Fatal(err)
	}
	if err := d.Text(id, "whole batch"); err != nil {
		t.Fatal(err)
	}
	target := d.captureImport()
	first, second := d.beginImport(target), d.beginImport(target)
	attach := func(name string) {
		t.Helper()
		if err := d.session.Attach(id, name, bytes.NewReader(nil), 0); err != nil {
			t.Fatal(err)
		}
	}
	attach("first")
	first()
	if err := d.Post(id, "whole batch", nil); err == nil {
		t.Fatal("posted before both drops finished")
	}
	attach("second")
	second()
	if err := d.Post(id, "whole batch", nil); err == nil {
		t.Fatal("posted files before the composer refreshed")
	}
	view, err := d.State()
	if err != nil || len(view.Draft.Files) != 2 || len(view.Messages) != 0 {
		t.Fatal("stale post changed the draft or timeline", err)
	}
	reordered := slices.Clone(view.Draft.Files)
	slices.Reverse(reordered)
	if err := d.Post(id, view.Draft.Text, reordered); err == nil {
		t.Fatal("posted a different file order")
	}
	if err := d.Post(id, "old text", view.Draft.Files); err == nil {
		t.Fatal("posted text not shown in the composer")
	}
	other := d.beginImport(importTarget{session: peer, contact: id})
	defer other()
	if err := d.Post(id, view.Draft.Text, view.Draft.Files); err != nil {
		t.Fatal(err)
	}
	messages, err := d.session.Messages(id)
	if err != nil || len(messages) != 1 || len(messages[0].Files) != 2 || messages[0].Text != "whole batch" {
		t.Fatal("drop split across two drafts", err)
	}
}

func TestBackupThumbnailUsesCatalogAndExpiresOnLock(t *testing.T) {
	d := &Desktop{path: filepath.Join(t.TempDir(), "vault"), emit: func(string, ...any) bool { return true }}
	peer := &Desktop{path: filepath.Join(t.TempDir(), "vault")}
	for _, user := range []*Desktop{d, peer} {
		if err := user.Open("User", "test password", "test password", true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(user.closeSession)
	}
	if err := d.session.Accept(peer.session.Bundle); err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 320, 80))); err != nil {
		t.Fatal(err)
	}
	peerID := peer.session.Self.ID
	if err := d.session.Attach(peerID, "photo.png", &picture, int64(picture.Len())); err != nil {
		t.Fatal(err)
	}
	catalog, err := d.BackupCatalog(nil)
	if err != nil || len(catalog.Files) != 1 {
		t.Fatal(catalog, err)
	}
	id := catalog.Files[0].Blob
	uri, err := d.BackupThumbnail(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, typ, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || typ != "jpeg" || cfg.Width != 240 || cfg.Height != 60 {
		t.Fatal("unexpected thumbnail", cfg, typ, err)
	}
	if _, err := d.BackupThumbnail(vault.RandomID()); err == nil {
		t.Fatal("previewed an unlisted blob")
	}
	d.Lock()
	if _, err := d.BackupThumbnail(id); !errors.Is(err, errLocked) {
		t.Fatal("thumbnail after locking", err)
	}
	if err := d.Open("", "test password", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.BackupThumbnail(id); err == nil {
		t.Fatal("thumbnail catalog survived lock")
	}
}
