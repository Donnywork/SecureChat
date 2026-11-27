package main

import (
	"bytes"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	rt "github.com/wailsapp/wails/v2/pkg/runtime"
	"securechat/internal/chat"
	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

var errCancel = errors.New("cancelled")

const maxArmor = 16 << 20

// Called inside with. A native dialog can outlive its session or conversation.
func (d *Desktop) pickUnlocked(pick func() (string, error)) (path string, err error) {
	session, active := d.session, d.active
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		if d.session != session || d.active != active {
			path, err = "", errCancel
		}
	}()
	return pick()
}

func (d *Desktop) savePath(title, name string) (string, error) {
	path, err := d.pickUnlocked(func() (string, error) {
		return d.saveDialog(d.ctx, rt.SaveDialogOptions{Title: title, DefaultFilename: name, CanCreateDirectories: true})
	})
	if err == nil && path == "" {
		err = errCancel
	}
	return path, err
}

func saveOutsideProfiles(dataRoot, path string, write func(io.Writer) error) error {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	root, err := os.Stat(dataRoot)
	if err != nil {
		return err
	}
	// A volume alias can have a different absolute path even after symlink resolution.
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil {
			return err
		}
		if os.SameFile(root, info) {
			return errors.New("choose a destination outside the vault profile")
		}
		if current == filepath.Dir(current) {
			break
		}
	}
	return vault.Atomic(filepath.Join(dir, filepath.Base(path)), write)
}

func (d *Desktop) ChooseIdentityFolder() (string, error) {
	var folder string
	err := d.with(func(_ *chat.Chat) error {
		start := d.identityFolder
		if start == "" {
			start = filepath.Dir(d.exchangeDir)
		}
		chosen, err := d.pickUnlocked(func() (string, error) {
			return d.pickFolder(d.ctx, rt.OpenDialogOptions{Title: "Choose a folder for your public identity", DefaultDirectory: start, CanCreateDirectories: true})
		})
		if err == nil && chosen != "" {
			d.identityFolder = chosen
			folder = chosen
		}
		return err
	})
	return folder, err
}

// Only a preset or a folder picked through the native dialog may receive an export.
func (d *Desktop) ExportIdentity(location string) (string, error) {
	var path string
	err := d.with(func(c *chat.Chat) error {
		dir := d.exchangeDir
		switch location {
		case "exports":
			if err := os.MkdirAll(dir, 0700); err != nil {
				return err
			}
		case "chosen":
			dir = d.identityFolder
			if dir == "" {
				return errors.New("choose a folder first")
			}
		case "downloads":
			dir = filepath.Join(filepath.Dir(d.exchangeDir), "Downloads")
		default:
			return errors.New("unknown export destination")
		}
		path = filepath.Join(dir, "identity-"+vault.RandomID()+".pqidentity")
		return saveOutsideProfiles(d.dataRoot, path, func(w io.Writer) error { _, err := w.Write(c.Bundle); return err })
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

func (d *Desktop) CopyIdentity() error {
	return d.with(func(c *chat.Chat) error {
		return rt.ClipboardSetText(d.ctx, string(pem.EncodeToMemory(&pem.Block{Type: "PQ IDENTITY", Bytes: c.Bundle})))
	})
}
func (d *Desktop) Post(contact string) error {
	return d.with(func(c *chat.Chat) error {
		if d.active != contact {
			return errors.New("select the intended conversation first")
		}
		return c.Post(contact)
	})
}

func (d *Desktop) ExportSelection(contact string, ids []string, copyText bool) (string, error) {
	var path string
	err := d.with(func(c *chat.Chat) error {
		if d.active != contact {
			return errors.New("select the intended conversation first")
		}
		if !copyText {
			if len(ids) == 0 || len(ids) > chat.MaxBatchMessages || !vault.ValidID(ids[0]) {
				return errors.New("invalid message selection")
			}
			name := "message-" + ids[0] + ".pqmsg"
			if len(ids) > 1 {
				name = "messages-" + vault.RandomID() + ".pqbatch"
			}
			var err error
			path, err = d.savePath("Export encrypted messages", name)
			if err != nil {
				return err
			}
		}
		return c.ExportMessages(contact, ids, func(blobs []string) error {
			if copyText {
				if len(blobs) != 1 {
					return errors.New("select one message to copy as text")
				}
				blob := blobs[0]
				info, err := os.Stat(filepath.Join(c.Vault.Dir, "files", blob))
				if err != nil {
					return err
				}
				if info.Size() > maxArmor {
					return errors.New("use file export for messages over 16 MiB")
				}
				var buf bytes.Buffer
				if err = c.Vault.ReadBlob(blob, &buf); err != nil {
					return err
				}
				return rt.ClipboardSetText(d.ctx, string(pem.EncodeToMemory(&pem.Block{Type: "PQ MESSAGE", Bytes: buf.Bytes()})))
			}
			return saveOutsideProfiles(d.dataRoot, path, func(w io.Writer) error { return writeMessages(c, blobs, w) })
		})
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

func (d *Desktop) Pick() error {
	paths, err := d.pickFiles(d.ctx, rt.OpenDialogOptions{Title: "Import messages, identities or draft attachments"})
	if err != nil {
		return err
	}
	d.importPaths(paths)
	return nil
}

func (d *Desktop) AttachFiles(contact string) (string, error) {
	paths, err := d.pickFiles(d.ctx, rt.OpenDialogOptions{Title: "Choose files for one message"})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	var report string
	err = d.with(func(c *chat.Chat) error {
		if d.active != contact || contact == "" {
			return errors.New("select the intended conversation and try again")
		}
		report = attachFiles(c, contact, paths)
		return nil
	})
	return report, err
}

func attachFiles(c *chat.Chat, contact string, paths []string) string {
	var failed []string
	added := 0
	for i, path := range paths {
		if i >= 64 {
			failed = append(failed, "One message can contain up to 64 attachments")
			break
		}
		f, info, err := openRegularFile(path)
		if err == nil {
			err = c.Attach(contact, filepath.Base(path), f, info.Size())
			f.Close()
		}
		if err != nil {
			failed = append(failed, filepath.Base(path)+": "+err.Error())
		} else {
			added++
		}
	}
	return strings.Join(append([]string{fmt.Sprintf("Attached %d of %d", added, len(paths))}, failed...), " · ")
}
func (d *Desktop) importPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	results := d.importBatch(paths)
	for i := range results {
		if i < 128 {
			results[i] = filepath.Base(paths[i]) + " — " + results[i]
		}
	}
	rt.EventsEmit(d.ctx, "imports", strings.Join(results, "\n"))
}

func (d *Desktop) importBatch(paths []string) []string {
	reports := []string{}
	for i, path := range paths {
		if i >= 128 {
			reports = append(reports, "Batch limited to 128 files")
			break
		}
		var status string
		err := d.with(func(c *chat.Chat) error { var err error; status, err = d.importPath(c, path); return err })
		if err != nil {
			status = err.Error()
		}
		reports = append(reports, status)
	}
	return reports
}
func openRegularFile(path string) (*os.File, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, errors.New("choose a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, nil, errors.New("file changed before import")
	}
	return f, opened, nil
}

func (d *Desktop) importPath(c *chat.Chat, path string) (string, error) {
	f, info, err := openRegularFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var head [64]byte
	n, err := f.ReadAt(head[:], 0)
	if err != nil && err != io.EOF {
		return "", err
	}
	prefix := head[:n]
	ext := strings.ToLower(filepath.Ext(path))
	if bytes.HasPrefix(prefix, []byte(batchMagic)) || ext == ".pqbatch" {
		return d.importMessageBundle(c, f, info.Size())
	}
	armor := bytes.HasPrefix(prefix, []byte("-----BEGIN PQ "))
	if ext == ".pqbackup" || bytes.HasPrefix(prefix, []byte(vault.BackupMagic)) {
		return "", errors.New("restore a backup from the first-launch screen")
	}
	if !pq.HasExchangePrefix(prefix) && !armor && ext != ".pqmsg" && ext != ".pqidentity" {
		if d.active == "" {
			return "", errors.New("select a conversation to attach this file")
		}
		return "Attached to draft", c.Attach(d.active, filepath.Base(path), f, info.Size())
	}
	max := int64(pq.MaxPackage + 65536)
	if armor {
		max = maxArmor * 2
	}
	if info.Size() > max {
		return "", errors.New("exchange file exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > max {
		return "", errors.New("exchange file exceeds size limit")
	}
	if armor {
		return d.armor(c, data)
	}
	return d.exchange(c, data)
}
func (d *Desktop) Paste(text string) (string, error) {
	var s string
	err := d.with(func(c *chat.Chat) error { var err error; s, err = d.armor(c, []byte(text)); return err })
	return s, err
}
func (d *Desktop) armor(c *chat.Chat, text []byte) (string, error) {
	if len(text) > maxArmor*2 {
		return "", errors.New("text exceeds import limit")
	}
	b, rest := pem.Decode(bytes.TrimSpace(text))
	if b == nil || len(bytes.TrimSpace(rest)) != 0 || (b.Type != "PQ IDENTITY" && b.Type != "PQ MESSAGE") {
		return "", errors.New("paste an armored PQ identity or message")
	}
	return d.exchange(c, b.Bytes)
}
func (d *Desktop) exchange(c *chat.Chat, data []byte) (string, error) {
	if pq.InspectEnvelope(data) {
		return d.receiveEnvelope(c, data)
	}
	_, who, err := chat.InspectIdentity(data)
	if err != nil {
		return "", errors.New("invalid identity or encrypted message")
	}
	return d.reviewIncoming(c, who, data, nil)
}

func (d *Desktop) receiveEnvelope(c *chat.Chat, data []byte) (string, error) {
	r, err := c.Receive(data)
	if err != nil {
		return "", err
	}
	if r.Status != "Approval required" {
		return r.Status + " · " + r.Candidate.Name, nil
	}
	return d.reviewIncoming(c, r.Candidate, r.Bundle, data)
}

func (d *Desktop) reviewIncoming(c *chat.Chat, who chat.Contact, bundle, env []byte) (string, error) {
	group := slices.IndexFunc(d.pending, func(p approval) bool { return bytes.Equal(p.bundle, bundle) })
	if group < 0 && len(d.pending) >= 8 {
		return "", errors.New("review pending identities before importing more")
	}
	var blob string
	if len(env) > 0 {
		bytesPending := int64(len(env))
		for _, p := range d.pending {
			bytesPending += p.bytes
		}
		if bytesPending > 8*int64(pq.MaxPackage+65536) || (group >= 0 && len(d.pending[group].blobs) >= chat.MaxBatchMessages) {
			return "", errors.New("review pending identities before importing more")
		}
		var err error
		blob, _, err = c.Vault.PutBlob(bytes.NewReader(env))
		if err != nil {
			return "", err
		}
	}
	if group < 0 {
		group = len(d.pending)
		d.pending = append(d.pending, approval{Candidate: who, Token: vault.RandomID(), bundle: bundle})
	}
	if blob != "" {
		d.pending[group].blobs = append(d.pending[group].blobs, blob)
		d.pending[group].bytes += int64(len(env))
	}
	return "Approval required", nil
}
func (d *Desktop) Decide(id string, accept bool) error {
	return d.with(func(c *chat.Chat) error {
		index := slices.IndexFunc(d.pending, func(p approval) bool { return p.Token == id })
		if index < 0 {
			return errors.New("approval expired")
		}
		p := &d.pending[index]
		if accept {
			if err := c.Accept(p.bundle); err != nil {
				return err
			}
		}
		var firstErr error
		retry := p.blobs[:0]
		for _, blob := range p.blobs {
			if accept {
				var b bytes.Buffer
				err := c.Vault.ReadBlob(blob, &b)
				if err == nil {
					_, err = c.Receive(b.Bytes())
				}
				if err != nil {
					retry = append(retry, blob)
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				p.bytes -= int64(b.Len())
			}
			os.Remove(filepath.Join(c.Vault.Dir, "files", blob))
		}
		if len(retry) > 0 {
			p.blobs = retry
			return fmt.Errorf("%d message(s) pending retry: %w", len(retry), firstErr)
		}
		d.pending = slices.Delete(d.pending, index, index+1)
		return nil
	})
}
func (c *Desktop) findFile(s *chat.Chat, blob string) (chat.Attachment, error) {
	if !vault.ValidID(blob) {
		return chat.Attachment{}, errors.New("attachment omitted or unavailable")
	}
	messages, err := s.Messages(c.active)
	if err != nil {
		return chat.Attachment{}, err
	}
	for _, m := range messages {
		for _, f := range m.Files {
			if f.Blob == blob {
				return f, nil
			}
		}
	}
	return chat.Attachment{}, errors.New("attachment unavailable")
}
func (d *Desktop) SaveAttachment(blob string) error {
	return d.with(func(c *chat.Chat) error {
		f, err := d.findFile(c, blob)
		if err != nil {
			return err
		}
		path, err := d.savePath("Save file", f.Name)
		if err != nil {
			return err
		}
		return saveOutsideProfiles(d.dataRoot, path, func(w io.Writer) error { return c.Vault.ReadBlob(blob, w) })
	})
}
func (d *Desktop) Preview(blob string) (string, error) {
	var uri string
	err := d.with(func(c *chat.Chat) error {
		f, err := d.findFile(c, blob)
		if err != nil {
			return err
		}
		if f.Size > 4<<20 {
			return errors.New("preview limited to 4 MiB")
		}
		var b bytes.Buffer
		if err = c.Vault.ReadBlob(blob, &b); err != nil {
			return err
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(b.Bytes()))
		if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 4_000_000 {
			return errors.New("preview supports small JPEG and PNG images")
		}
		img, _, err := image.Decode(&b)
		if err != nil {
			return err
		}
		b.Reset()
		if err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 70}); err != nil {
			return err
		}
		uri = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
		return nil
	})
	return uri, err
}
