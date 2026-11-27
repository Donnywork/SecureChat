package chat

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

type Selection struct {
	Contacts      bool     `json:"contacts"`
	All           bool     `json:"all"`
	Conversations []string `json:"conversations"`
	Attachments   bool     `json:"attachments"`
	Drafts        bool     `json:"drafts"`
	Settings      bool     `json:"settings"`
}
type Summary struct {
	Name     string `json:"name"`
	Contacts int    `json:"contacts"`
	Messages int    `json:"messages"`
	Drafts   int    `json:"drafts"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
}
type backupData struct {
	Version                                       int
	Identity                                      []byte
	Keys                                          pq.Keys
	Contacts, History, Messages, Drafts, Settings [][][]byte
	Files                                         []string
}

const maxManifest = 64 << 20

func (c *Chat) snapshot(s Selection) (backupData, Summary, error) {
	b := backupData{Version: 1, Identity: c.Bundle, Keys: c.keys}
	summary := Summary{Name: c.Self.Name}
	selected := map[string]bool{}
	for _, id := range s.Conversations {
		selected[id] = true
	}
	files := map[string]bool{}
	needed := map[string]bool{}
	db := c.Vault.DB
	include := func(f []Attachment) {
		for i := range f {
			if s.Attachments && f[i].Blob != "" {
				files[f[i].Blob] = true
			} else {
				f[i].Blob = ""
			}
		}
	}
	rows, err := db.Query("SELECT * FROM messages ORDER BY contact,created,sender,id")
	if err != nil {
		return b, summary, err
	}
	for _, r := range rows {
		contact := string(r[2])
		if !s.All && !selected[contact] {
			continue
		}
		needed[contact] = true
		var m Message
		if err = decode(r[5], &m); err != nil {
			return b, summary, err
		}
		include(m.Files)
		if len(r[6]) > 0 {
			if s.Attachments || len(m.Files) == 0 {
				files[string(r[6])] = true
			} else {
				r[6] = nil
			}
		}
		r[5], err = json.Marshal(m)
		if err != nil {
			return b, summary, err
		}
		b.Messages = append(b.Messages, r)
	}
	if s.Drafts {
		rows, err = db.Query("SELECT * FROM drafts ORDER BY contact")
		if err != nil {
			return b, summary, err
		}
		for _, r := range rows {
			var d Draft
			if err = decode(r[1], &d); err != nil {
				return b, summary, err
			}
			include(d.Files)
			if !s.All && !selected[string(r[0])] || (!s.Attachments && len(d.Files) > 0) {
				d.Prepared = ""
			}
			r[1], err = json.Marshal(d)
			if err != nil {
				return b, summary, err
			}
			needed[string(r[0])] = true
			b.Drafts = append(b.Drafts, r)
		}
	}
	for _, table := range []struct {
		query string
		dest  *[][][]byte
	}{{"SELECT * FROM contacts ORDER BY id", &b.Contacts}, {"SELECT * FROM history ORDER BY id,sign_fp,kem_fp", &b.History}} {
		rows, err = db.Query(table.query)
		if err != nil {
			return b, summary, err
		}
		for _, r := range rows {
			if s.Contacts || needed[string(r[0])] {
				*table.dest = append(*table.dest, r)
			}
		}
	}
	if s.Settings {
		b.Settings, err = db.Query("SELECT * FROM settings ORDER BY id")
		if err != nil {
			return b, summary, err
		}
	}
	for id := range files {
		if !vault.ValidID(id) {
			return b, summary, errors.New("invalid stored file identifier")
		}
		stat, err := os.Stat(filepath.Join(c.Vault.Dir, "files", id))
		if err != nil {
			return b, summary, err
		}
		summary.Bytes += stat.Size()
		b.Files = append(b.Files, id)
	}
	sort.Strings(b.Files)
	raw, err := json.Marshal(b)
	if err != nil {
		return b, summary, err
	}
	defer clear(raw)
	if len(raw) > maxManifest {
		return b, summary, errors.New("selection exceeds 64 MiB metadata limit")
	}
	summary.Bytes += int64(len(raw)) + 1024
	summary.Contacts = len(b.Contacts)
	summary.Messages = len(b.Messages)
	summary.Drafts = len(b.Drafts)
	summary.Files = len(b.Files)
	return b, summary, nil
}
func (c *Chat) Estimate(s Selection) (Summary, error) {
	_, summary, err := c.snapshot(s)
	return summary, err
}

type counter int64

func (n *counter) Write(p []byte) (int, error) { *n += counter(len(p)); return len(p), nil }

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
	if err := c.Vault.CheckPassword(password); err != nil {
		return err
	}
	return c.Vault.DB.Transaction(func() error {
		b, _, err := c.snapshot(s)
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
		if err = writeHeader("backup.json", int64(len(meta))); err != nil {
			return err
		}
		if _, err = t.Write(meta); err != nil {
			return err
		}
		for _, id := range b.Files {
			var n counter
			if err = c.Vault.ReadBlob(id, &progressWriter{ctx: ctx, dst: &n}); err != nil {
				return err
			}
			if err = writeHeader(id, int64(n)); err != nil {
				return err
			}
			if err = c.Vault.ReadBlob(id, t); err != nil {
				return err
			}
		}
		if err = t.Close(); err != nil {
			return err
		}
		return ew.Close()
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
	if b.Version != 1 {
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
			summary.Bytes += size
		}
		if _, err = t.Next(); err != io.EOF || stream.n != offset+1024 {
			return errors.New("unexpected backup entry")
		}
		var tail [1]byte
		if n, err := io.ReadFull(r, tail[:]); n != 0 || err != io.EOF {
			return errors.New("backup stream did not authenticate through EOF")
		}
		return v.DB.Transaction(func() error { return restoreRows(v, b) })
	})
	if err != nil {
		return Summary{}, err
	}
	v.Close()
	summary.Name = self.Name
	summary.Contacts = len(b.Contacts)
	summary.Messages = len(b.Messages)
	summary.Drafts = len(b.Drafts)
	summary.Files = len(b.Files)
	return summary, nil
}
func restoreRows(v *vault.Vault, b backupData) error {
	// Preserve original SQLite storage classes, especially TEXT primary keys.
	for _, table := range []struct {
		rows       [][][]byte
		sql, types string
	}{{b.Contacts, "INSERT INTO contacts VALUES (?,?,?,?,?,?)", "tttttb"}, {b.History, "INSERT INTO history VALUES (?,?,?,?)", "tttb"}, {b.Messages, "INSERT INTO messages VALUES (?,?,?,?,?,?,?,?)", "ttttbbti"}, {b.Drafts, "INSERT INTO drafts VALUES (?,?)", "tb"}, {b.Settings, "INSERT INTO settings VALUES (?,?)", "tt"}} {
		for _, row := range table.rows {
			if len(row) != len(table.types) {
				return errors.New("inconsistent backup record")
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
