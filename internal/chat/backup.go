package chat

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"unicode/utf8"

	pq "securechat/internal/crypto"
	"securechat/internal/storage"
	"securechat/internal/vault"
)

type Selection struct {
	Contacts      bool         `json:"contacts"`
	All           bool         `json:"all"`
	Conversations []string     `json:"conversations"`
	PickedFiles   []FileChoice `json:"pickedFiles"`             // nil includes all available files when Attachments is enabled.
	OmitEnvelopes []FileChoice `json:"omitEnvelopes,omitempty"` // Only missing or damaged exports identified by the catalog.
	Revision      *string      `json:"revision,omitempty"`
	Attachments   bool         `json:"attachments"`
	Drafts        bool         `json:"drafts"`
	Settings      bool         `json:"settings"`
}
type FileChoice struct {
	Contact string `json:"contact"`
	Blob    string `json:"blob"`
}
type BackupFile struct {
	Attachment
	Contact string `json:"contact"`
	Draft   bool   `json:"draft"`
}
type BackupCatalog struct {
	MissingEnvelopes  []FileChoice     `json:"missingEnvelopes,omitempty"`
	Revision          string           `json:"revision"`
	UnknownSizes      map[string]bool  `json:"unknownSizes,omitempty"`
	Files             []BackupFile     `json:"files"`
	ConversationBytes map[string]int64 `json:"conversationBytes"`
}
type MissingExport struct {
	Contact string `json:"contact"`
	Created string `json:"created"`
}
type Summary struct {
	StreamedText      bool             `json:"streamedText,omitempty"`
	MissingExports    []MissingExport  `json:"missingExports,omitempty"`
	ConversationBytes map[string]int64 `json:"conversationBytes,omitempty"`
	Revision          string           `json:"revision"`
	Attachments       int              `json:"attachments"`
	Name              string           `json:"name"`
	Contacts          int              `json:"contacts"`
	Messages          int              `json:"messages"`
	Drafts            int              `json:"drafts"`
	Files             int              `json:"files"`
	Bytes             int64            `json:"bytes"`
}
type backupData struct {
	Version                                       int
	Identity                                      []byte
	Keys                                          pq.Keys
	Contacts, History, Messages, Drafts, Settings [][][]byte
	Files                                         []string
}

const maxManifest = 64 << 20

var errManifestLimit = errors.New("selection exceeds 64 MiB metadata limit")
var ErrBackupChanged = errors.New("vault contents changed. Review the backup again")

func unavailableExport(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, vault.ErrDamagedBlob)
}

// A backup row is a JSON array of base64 strings. Count without creating a
// second copy of its contents. Omitted (nil) columns encode as null.
func encodedRowSize(row [][]byte) int64 {
	size := int64(2 + max(0, len(row)-1)) // brackets and commas
	for _, col := range row {
		if col == nil {
			size += 4
		} else {
			size += 2 + int64(base64.StdEncoding.EncodedLen(len(col)))
		}
	}
	return size
}

// scanBackupRows binds contact IDs individually, using the timeline and
// primary-key indexes even for selections exceeding SQLite's parameter limit.
// Table, key and order are fixed by the caller, never supplied by the user.
func (c *Chat) scanBackupRows(table, key, order string, all bool, ids map[string]bool, visit func([][]byte) error) error {
	query := "SELECT * FROM " + table
	ordered := " ORDER BY " + order
	read := func(sql string, args ...any) error {
		err := c.Vault.DB.Scan(sql, maxManifest, visit, args...)
		if errors.Is(err, storage.ErrRowTooLarge) {
			return errManifestLimit
		}
		return err
	}
	if all {
		return read(query + ordered)
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		if err := read(query+" WHERE "+key+"=?"+ordered, id); err != nil {
			return err
		}
	}
	return nil
}

func (c *Chat) snapshot(ctx context.Context, s Selection, retainRows bool, catalog *BackupCatalog) (backupData, Summary, error) {
	b, summary, err := c.snapshotVersion(ctx, s, retainRows, catalog, 1)
	if catalog == nil && errors.Is(err, errManifestLimit) {
		// Keep ordinary archives readable by earlier releases. Large histories
		// move text out of the bounded manifest, never out of the encrypted stream.
		return c.snapshotVersion(ctx, s, retainRows, nil, 2)
	}
	return b, summary, err
}

func (c *Chat) snapshotVersion(ctx context.Context, s Selection, retainRows bool, catalog *BackupCatalog, version int) (backupData, Summary, error) {
	b := backupData{Version: version, Identity: c.Bundle, Keys: c.keys}
	summary := Summary{Name: c.Self.Name, ConversationBytes: map[string]int64{}, StreamedText: version == 2}
	base, err := json.Marshal(b)
	if err != nil {
		return b, summary, err
	}
	metadataBytes := int64(len(base))
	clear(base)
	if metadataBytes > maxManifest {
		return b, summary, errManifestLimit
	}
	// The empty snapshot encodes each nil list as null. Its first item
	// replaces null with [item]; later items add a comma and the item.
	reserveItem := func(size int64, count int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if count == 0 {
			size -= 2
		} else {
			size++
		}
		if catalog == nil && size > maxManifest-metadataBytes {
			return errManifestLimit
		}
		metadataBytes += size
		return nil
	}
	addRow := func(dest *[][][]byte, count *int, row [][]byte, peer string) error {
		before := metadataBytes
		if err := reserveItem(encodedRowSize(row), *count); err != nil {
			return err
		}
		if peer != "" {
			summary.ConversationBytes[peer] += metadataBytes - before
		}
		if retainRows {
			*dest = append(*dest, row)
		}
		*count++
		return nil
	}
	selected := map[string]bool{}
	for _, id := range s.Conversations {
		selected[id] = true
	}
	allowed := make(map[FileChoice]bool, len(s.PickedFiles))
	for _, f := range s.PickedFiles {
		allowed[f] = true
	}
	omit := make(map[FileChoice]bool, len(s.OmitEnvelopes))
	for _, f := range s.OmitEnvelopes {
		omit[f] = true
	}
	listed := map[FileChoice]bool{}
	type backupMember struct {
		contact  string
		envelope bool
	}
	files := map[string]backupMember{} // Shared bytes are counted once.
	addFile := func(id, contact string, envelope bool) error {
		if !vault.ValidID(id) {
			return errors.New("invalid stored file identifier")
		}
		if _, seen := files[id]; seen {
			return nil
		}
		before := metadataBytes
		if err := reserveItem(int64(len(id)+2), len(files)); err != nil {
			return err
		}
		summary.ConversationBytes[contact] += metadataBytes - before
		files[id] = backupMember{contact, envelope}
		return nil
	}
	include := func(items []Attachment, contact string, draft bool) (bool, error) {
		complete := true
		for i, f := range items {
			choice := FileChoice{Contact: contact, Blob: f.Blob}
			if f.Blob == "" || !s.Attachments || (s.PickedFiles != nil && !allowed[choice]) {
				items[i].Blob = ""
				complete = false
				continue
			}
			if _, seen := files[f.Blob]; !seen {
				summary.Attachments++
			}
			if catalog != nil && !listed[choice] {
				catalog.Files = append(catalog.Files, BackupFile{Attachment: f, Contact: contact, Draft: draft})
				listed[choice] = true
			}
			if err := addFile(f.Blob, contact, false); err != nil {
				return false, err
			}
		}
		return complete, nil
	}
	omittedEnvelope := map[string]bool{}
	var textBytes int64
	err = c.scanBackupRows("messages", "contact", "contact,created,sender,id", s.All, selected, func(r [][]byte) error {
		var m Message
		if err := decode(r[5], &m); err != nil {
			return err
		}
		if !storedTime(m.Created) || m.Created != string(r[3]) {
			return errors.New("a selected conversation contains a message timestamp that cannot be restored")
		}
		peer := string(r[2])
		if version == 2 {
			if len(m.Text) > 1<<20 {
				return errRecord
			}
			span := entrySpan(int64(len(m.Text)))
			textBytes += span
			summary.ConversationBytes[peer] += span
			m.Text = ""
		}
		complete, err := include(m.Files, peer, false)
		if err != nil {
			return err
		}
		if len(r[6]) > 0 {
			blob := string(r[6])
			if complete && omit[FileChoice{Contact: peer, Blob: blob}] {
				// Reauthenticate a previously damaged copy at save time, even
				// if a repair preserved its size and modification time.
				_, err := c.Vault.BlobSize(blob)
				if retainRows && errors.Is(err, vault.ErrDamagedBlob) {
					if err := ctx.Err(); err != nil {
						return err
					}
					err = c.Vault.ReadBlob(blob, &progressWriter{ctx: ctx, dst: io.Discard})
					if cancelled := ctx.Err(); cancelled != nil {
						return cancelled
					}
				}
				if err == nil {
					return ErrBackupChanged
				} else if !unavailableExport(err) {
					return err
				}
				complete = false
				summary.MissingExports = append(summary.MissingExports, MissingExport{Contact: peer, Created: m.Created})
			}
			if complete {
				if err := addFile(blob, peer, true); err != nil {
					return err
				}
			} else {
				omittedEnvelope[m.ID] = true
				r[6] = nil
			}
		}
		body, err := json.Marshal(m)
		if err != nil {
			return err
		}
		r[5] = body
		return addRow(&b.Messages, &summary.Messages, r, peer)
	})
	if err != nil {
		return b, summary, err
	}
	if s.Drafts {
		err := c.scanBackupRows("drafts", "contact", "contact", s.All, selected, func(r [][]byte) error {
			var d Draft
			if err := decode(r[1], &d); err != nil {
				return err
			}
			if d.empty() { // Older vaults may still contain cleared drafts.
				return nil
			}
			peer := string(r[0])
			complete, err := include(d.Files, peer, true)
			if err != nil {
				return err
			}
			if !complete || omittedEnvelope[d.Prepared] {
				d.Prepared = ""
			}
			body, err := json.Marshal(d)
			if err != nil {
				return err
			}
			r[1] = body
			return addRow(&b.Drafts, &summary.Drafts, r, peer)
		})
		if err != nil {
			return b, summary, err
		}
	}
	var historyCount, settingsCount int
	for _, table := range []struct {
		name, order string
		dest        *[][][]byte
		count       *int
	}{{"contacts", "id", &b.Contacts, &summary.Contacts}, {"history", "id,sign_fp,kem_fp", &b.History, &historyCount}} {
		err := c.scanBackupRows(table.name, "id", table.order, s.Contacts || s.All, selected, func(r [][]byte) error { return addRow(table.dest, table.count, r, "") })
		if err != nil {
			return b, summary, err
		}
	}
	if s.Settings {
		err := c.scanBackupRows("settings", "", "id", true, nil, func(r [][]byte) error { return addRow(&b.Settings, &settingsCount, r, "") })
		if err != nil {
			return b, summary, err
		}
	}
	archiveBytes := entrySpan(metadataBytes) + textBytes + 1024
	for id, file := range files {
		peer := file.contact
		n, err := c.Vault.BlobSize(id)
		if err != nil {
			if file.envelope && unavailableExport(err) {
				if catalog == nil {
					return b, summary, ErrBackupChanged
				}
				catalog.MissingEnvelopes = append(catalog.MissingEnvelopes, FileChoice{Contact: peer, Blob: id})
			}
			if catalog != nil {
				catalog.UnknownSizes[peer] = true
				continue
			}
			return b, summary, err
		}
		member := entrySpan(n)
		archiveBytes += member
		summary.ConversationBytes[peer] += member
		if retainRows {
			b.Files = append(b.Files, id)
		}
	}
	// A shared attachment contributes to the full size of each conversation when
	// viewed on its own. The actual archive and its breakdown count it only once.
	if catalog != nil {
		for _, f := range catalog.Files {
			if files[f.Blob].contact == f.Contact {
				continue
			}
			n, err := c.Vault.BlobSize(f.Blob)
			if err != nil {
				catalog.UnknownSizes[f.Contact] = true
				continue
			}
			summary.ConversationBytes[f.Contact] += entrySpan(n) + int64(len(f.Blob)+3)
		}
	}
	sort.Strings(b.Files)
	summary.Bytes = vault.HeaderSize + vault.StreamSize(archiveBytes)
	summary.Files = len(files)
	return b, summary, nil
}

// The preview reads several tables. Reject a catalog or review that spans a
// commit instead of assigning the final revision to a mixed snapshot.
func (c *Chat) preview(s Selection, catalog *BackupCatalog) (Summary, error) {
	revision, err := c.checkBackupRevision(s.Revision)
	if err != nil {
		return Summary{}, err
	}
	_, summary, err := c.snapshot(context.Background(), s, false, catalog)
	if err != nil {
		return Summary{}, err
	}
	summary.Revision, err = c.checkBackupRevision(&revision)
	return summary, err
}

func (c *Chat) Estimate(s Selection) (Summary, error) {
	return c.preview(s, nil)
}

func (c *Chat) BackupCatalog(conversations []string) (BackupCatalog, error) {
	catalog := BackupCatalog{UnknownSizes: map[string]bool{}}
	summary, err := c.preview(Selection{All: conversations == nil, Conversations: conversations, Attachments: !c.Vault.Recovery(), Drafts: true}, &catalog)
	catalog.Revision = summary.Revision
	catalog.ConversationBytes = summary.ConversationBytes
	return catalog, err
}

func (c *Chat) checkBackupRevision(expected *string) (string, error) {
	revision, err := c.Vault.DB.Revision()
	if err != nil {
		return "", err
	}
	if expected != nil && revision != *expected {
		return "", ErrBackupChanged
	}
	return revision, nil
}

type progressWriter struct {
	ctx      context.Context
	dst      io.Writer
	progress func(int64)
	n        int64
}

func (w *progressWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.dst.Write(p)
	w.n += int64(n)
	if w.progress != nil {
		w.progress(w.n)
	}
	return n, err
}
func (c *Chat) Backup(ctx context.Context, password string, s Selection, out io.Writer, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.Vault.CheckPassword(password); err != nil {
		return err
	}
	return c.Vault.DB.Transaction(func() error {
		if _, err := c.checkBackupRevision(s.Revision); err != nil {
			return err
		}
		b, _, err := c.snapshot(ctx, s, true, nil)
		if err != nil {
			return err
		}
		// Reject records the restore path would refuse before publishing
		// a backup. The sizes also distinguish exports from user attachments.
		sizes, err := b.validateRecords(c.Self)
		if err != nil {
			return err
		}
		var key [32]byte
		rand.Read(key[:])
		defer clear(key[:])
		header, err := vault.Wrap(vault.BackupMagic, password, key[:])
		if err != nil {
			return err
		}
		if _, err = out.Write(header); err != nil {
			return err
		}
		a, err := vault.Stream(key[:])
		if err != nil {
			return err
		}
		ew, err := a.NewEncryptingWriter(&progressWriter{ctx: ctx, dst: out, progress: progress}, header)
		if err != nil {
			return err
		}
		t := tar.NewWriter(ew)
		writeHeader := func(name string, size int64) error {
			return t.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0600, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR})
		}
		meta, err := json.Marshal(b)
		if err != nil {
			return err
		}
		defer clear(meta)
		if len(meta) > maxManifest {
			return errManifestLimit
		}
		if err = writeHeader("backup.json", int64(len(meta))); err != nil {
			return err
		}
		if _, err = t.Write(meta); err != nil {
			return err
		}
		for _, id := range b.Files {
			n, err := c.Vault.BlobSize(id)
			if err != nil {
				if sizes[id] < 0 && unavailableExport(err) {
					return ErrBackupChanged
				}
				return err
			}
			if sizes[id] >= 0 && sizes[id] != n {
				return errors.New("attachment size differs from its backup record")
			}
			if err = writeHeader(id, n); err != nil {
				return err
			}
			if err = c.Vault.ReadBlob(id, t); err != nil {
				if sizes[id] < 0 && unavailableExport(err) {
					return errors.Join(ErrBackupChanged, err)
				}
				return err
			}
		}
		if b.Version == 2 {
			// The same transaction still owns this snapshot. Fetch each text
			// by its primary key, leaving the selected attachment metadata intact.
			for i, row := range b.Messages {
				if err := ctx.Err(); err != nil {
					return err
				}
				rows, err := c.Vault.DB.Query("SELECT body FROM messages WHERE sender=? AND id=?", string(row[0]), string(row[1]))
				if err != nil {
					return err
				}
				var m Message
				if len(rows) != 1 || decode(rows[0][0], &m) != nil || len(m.Text) > 1<<20 {
					return errRecord
				}
				if err := writeHeader("text/"+strconv.Itoa(i), int64(len(m.Text))); err != nil {
					return err
				}
				if _, err := io.WriteString(t, m.Text); err != nil {
					return err
				}
			}
		}
		if err = t.Close(); err != nil {
			return err
		}
		if err := ew.Close(); err != nil {
			return err
		}
		return ctx.Err()
	})
}

// Restore writes only an encrypted sibling staging vault. The caller owns
// the staged directory until the user confirms publication after review.
func Restore(ctx context.Context, path, password string, in io.Reader, progress func(int64)) (Summary, error) {
	var summary Summary
	header := make([]byte, vault.HeaderSize)
	if _, err := io.ReadFull(in, header); err != nil {
		return summary, err
	}
	key, err := vault.Unwrap(vault.BackupMagic, password, header)
	if err != nil {
		return summary, err
	}
	defer clear(key)
	a, err := vault.Stream(key)
	if err != nil {
		return summary, err
	}
	r, err := a.NewDecryptingReader(in, header)
	if err != nil {
		return summary, err
	}
	stream := &progressWriter{ctx: ctx, dst: io.Discard, progress: progress}
	r = io.TeeReader(r, stream)
	t := tar.NewReader(r)
	h, err := t.Next()
	if err != nil || stream.n != 512 || h.Format != tar.FormatUSTAR || h.Name != "backup.json" || h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > maxManifest {
		return summary, errors.New("invalid encrypted backup manifest")
	}
	offset := entrySpan(h.Size)
	raw, err := io.ReadAll(t)
	if err != nil {
		return summary, err
	}
	defer clear(raw)
	var b backupData
	if err = decode(raw, &b); err != nil {
		return summary, err
	}
	defer clear(b.Keys.KEMKey)
	defer clear(b.Keys.SignKey)
	if b.Version != 1 && b.Version != 2 {
		return summary, errors.New("unsupported backup version")
	}
	i, self, err := inspectIdentity(b.Identity, true)
	if err != nil {
		return summary, err
	}
	if !bytes.Equal(i.Sign, b.Keys.SignCert) || !bytes.Equal(i.KEM, b.Keys.KEMCert) {
		return summary, errors.New("backup identity mismatch")
	}
	if !pq.KeyMatches(i.Sign, b.Keys.SignKey) || !pq.KeyMatches(i.KEM, b.Keys.KEMKey) {
		return summary, errors.New("backup private keys do not match identity")
	}
	sizes, err := b.validateRecords(self)
	if err != nil {
		return summary, err
	}
	v, err := vault.Create(path, password, func(v *vault.Vault) error {
		if err := InitWithKeys(v, b.Identity, b.Keys); err != nil {
			return err
		}
		for _, id := range b.Files {
			h, err := t.Next()
			if err != nil || stream.n != offset+512 || h.Format != tar.FormatUSTAR || h.Name != id || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > vault.MaxAttachment+(8<<20) || sizes[id] >= 0 && sizes[id] != h.Size {
				return errors.New("missing or invalid backup attachment")
			}
			offset += entrySpan(h.Size)
			size, err := v.RestoreBlob(id, t)
			if err != nil || size != h.Size {
				return errors.New("incomplete backup attachment")
			}
		}
		return v.DB.Transaction(func() error {
			if err := restoreRows(ctx, v, b, func(i int) ([]byte, error) {
				h, err := t.Next()
				if err != nil || stream.n != offset+512 || h.Format != tar.FormatUSTAR || h.Name != "text/"+strconv.Itoa(i) || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > 1<<20 {
					return nil, errors.New("missing or invalid backup message text")
				}
				offset += entrySpan(h.Size)
				text := make([]byte, h.Size)
				if _, err := io.ReadFull(t, text); err != nil || !utf8.Valid(text) {
					return nil, errors.New("invalid backup message text")
				}
				return text, nil
			}); err != nil {
				return err
			}
			if _, err := t.Next(); err != io.EOF || stream.n != offset+1024 {
				return errors.New("unexpected backup entry")
			}
			var tail [1]byte
			if n, err := io.ReadFull(r, tail[:]); n != 0 || err != io.EOF {
				return errors.New("backup stream did not authenticate through EOF")
			}
			return ctx.Err()
		})
	})
	if err != nil {
		return Summary{}, err
	}
	v.Close()
	summary.StreamedText = b.Version == 2
	summary.Name = self.Name
	summary.Contacts = len(b.Contacts)
	summary.Messages = len(b.Messages)
	summary.Drafts = len(b.Drafts)
	summary.Files = len(b.Files)
	for _, size := range sizes {
		if size >= 0 {
			summary.Attachments++
		}
	}
	summary.Bytes = vault.HeaderSize + vault.StreamSize(stream.n)
	return summary, nil
}
func restoreRows(ctx context.Context, v *vault.Vault, b backupData, readText func(int) ([]byte, error)) error {
	// Preserve original SQLite storage classes, especially TEXT primary keys.
	for _, table := range []struct {
		rows       [][][]byte
		sql, types string
		streamText bool
	}{
		{b.Contacts, "INSERT INTO contacts VALUES (?,?,?,?,?,?)", "tttttb", false},
		{b.History, "INSERT INTO history VALUES (?,?,?,?)", "tttb", false},
		{b.Messages, "INSERT INTO messages VALUES (?,?,?,?,?,?,?,?)", "ttttbbti", b.Version == 2},
		{b.Drafts, "INSERT INTO drafts VALUES (?,?)", "tb", false},
		{b.Settings, "INSERT INTO settings VALUES (?,?)", "tt", false},
	} {
		for index, row := range table.rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(row) != len(table.types) {
				return errors.New("inconsistent backup record")
			}
			if table.streamText {
				var m Message
				if decode(row[5], &m) != nil || m.Text != "" {
					return errRecord
				}
				text, err := readText(index)
				if err != nil {
					return err
				}
				m.Text = string(text)
				clear(text)
				// Keep the large body local to this insert, not in the manifest.
				row = slices.Clone(row)
				row[5], err = json.Marshal(m)
				if err != nil {
					return err
				}
			}
			args := make([]any, len(row))
			for i, typ := range table.types {
				switch typ {
				case 't':
					args[i] = string(row[i])
				case 'b':
					args[i] = row[i]
				case 'i':
					n, err := strconv.ParseInt(string(row[i]), 10, 64)
					if err != nil {
						return err
					}
					args[i] = n
				}
			}
			if err := v.DB.Exec(table.sql, args...); err != nil {
				return err
			}
		}
	}
	return nil
}
