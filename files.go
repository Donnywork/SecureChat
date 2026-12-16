package main

import (
	"bytes"
	"context"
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
	"syscall"

	"securechat/internal/chat"
	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

var errCancel = errors.New("cancelled")

const maxArmor = 16 << 20

// Called with d.mu held. A native dialog can outlive its session or conversation.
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

type saveTarget struct {
	path      string
	directory os.FileInfo
	file      os.FileInfo // nil means the user chose an unused name.
}

func (d *Desktop) chooseSave(title, name string) (saveTarget, error) {
	var target saveTarget
	_, err := d.pickUnlocked(func() (string, error) {
		path, err := d.saveDialog(title, name)
		if err != nil {
			return "", err
		}
		if path == "" {
			return "", errCancel
		}
		// Observe the destination before waiting for the session mutex. A
		// long-running import can hold it while another profile saves.
		dir, err := exportDirectory(d.dataRoot, path)
		if err != nil {
			return "", err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return "", err
		}
		defer root.Close()
		parent, err := root.Stat(".")
		if err != nil {
			return "", err
		}
		// Stat the open handle so Windows captures the file ID immediately.
		f, file, err := openRegularFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if f != nil {
			f.Close()
		}
		target = saveTarget{path: path, directory: parent, file: file}
		return path, nil
	})
	if err == nil && target.file != nil {
		// Native choosers differ in whether they ask about an overwrite.
		// Bind approval to the specific file we will check again at commit.
		_, err = d.pickUnlocked(func() (string, error) {
			if d.confirmReplace == nil || !d.confirmReplace(target.path, target.file) {
				return "", errCancel
			}
			return target.path, nil
		})
	}
	if err != nil {
		return saveTarget{}, err
	}
	return target, nil
}

func (target saveTarget) save(ctx context.Context, dataRoot string, write func(io.Writer) error) error {
	dir, err := exportDirectory(dataRoot, target.path)
	if err != nil {
		return err
	}
	return vault.SaveSelected(ctx, filepath.Join(dir, filepath.Base(target.path)), target.directory, target.file, write)
}

func exportDirectory(dataRoot, path string) (string, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	root, err := os.Stat(dataRoot)
	if err != nil {
		return "", err
	}
	// A volume alias can have a different absolute path even after symlink resolution.
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil {
			return "", err
		}
		if os.SameFile(root, info) || vault.HasHeader(current) {
			return "", errors.New("choose a destination outside the vault profile")
		}
		if current == filepath.Dir(current) {
			break
		}
	}
	return dir, nil
}

func saveOutsideProfiles(dataRoot, path string, write func(io.Writer) error) error {
	return (saveTarget{path: path}).save(context.Background(), dataRoot, write)
}

func (d *Desktop) ChooseIdentityFolder() (string, error) {
	var folder string
	err := d.with(func(_ *chat.Chat) error {
		start := d.identityFolder
		if start == "" {
			start = filepath.Dir(d.exchangeDir)
		}
		chosen, err := d.pickUnlocked(func() (string, error) {
			return d.pickFolder("Choose a folder for your public identity", start)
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
		if !d.copyText(string(pem.EncodeToMemory(&pem.Block{Type: "PQ IDENTITY", Bytes: c.Bundle}))) {
			return errors.New("could not copy the public identity")
		}
		return nil
	})
}
func (d *Desktop) Post(contact, text string, files []chat.Attachment) error {
	return d.with(func(c *chat.Chat) error {
		if d.active != contact {
			return errors.New("select the intended conversation first")
		}
		if d.imports[importTarget{c, contact}] > 0 {
			return errors.New("wait for the file import to finish, then review the attachments and try again")
		}
		return c.PostReviewed(contact, chat.Draft{Text: text, Files: files})
	})
}

func (d *Desktop) ExportSelection(contact string, ids []string) (string, error) {
	var path string
	err := d.with(func(c *chat.Chat) error {
		if d.active != contact {
			return errors.New("select the intended conversation first")
		}
		if len(ids) == 0 || len(ids) > chat.MaxBatchMessages || !vault.ValidID(ids[0]) {
			return errors.New("invalid message selection")
		}
		name := "message-" + ids[0] + ".pqmsg"
		if len(ids) > 1 {
			name = "messages-" + vault.RandomID() + ".pqbatch"
		}
		target, err := d.chooseSave("Export encrypted messages", name)
		if err != nil {
			return err
		}
		path = target.path
		return c.ExportMessages(contact, ids, func(blobs []string) error {
			return target.save(context.Background(), d.dataRoot, func(w io.Writer) error { return writeMessages(c, blobs, w) })
		})
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

// A drop can outlive the active conversation. Only ordinary files use the
// captured draft. Signed messages still route by their verified sender.
type importTarget struct {
	session *chat.Chat
	contact string
}

func (d *Desktop) captureImport() importTarget {
	d.mu.Lock()
	defer d.mu.Unlock()
	return importTarget{d.session, d.active}
}

func (d *Desktop) Pick() error {
	target := d.captureImport()
	if target.session == nil {
		return errLocked
	}
	paths, err := d.pickFiles("Import messages, identities or draft attachments")
	if err != nil {
		return err
	}
	d.importAndReport(target, paths)
	return nil
}

func (d *Desktop) AttachFiles(contact string) (string, error) {
	target := d.captureImport()
	if target.session == nil {
		return "", errLocked
	}
	if target.contact != contact || contact == "" {
		return "", errors.New("select the intended conversation and try again")
	}
	paths, err := d.pickFiles("Choose files for one message")
	if err != nil || len(paths) == 0 {
		return "", err
	}
	var report string
	err = d.with(func(c *chat.Chat) error {
		if c != target.session || d.active != contact {
			return errCancel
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
	d.importAndReport(d.captureImport(), paths)
}

func (d *Desktop) importAndReport(target importTarget, paths []string) {
	if len(paths) == 0 || target.session == nil {
		return
	}
	results := d.importInto(target, paths)
	for i := range results {
		if i < 128 {
			results[i] = filepath.Base(paths[i]) + " — " + results[i]
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session == target.session {
		if d.session.Vault.Recovery() {
			d.emit("import-blocked")
			return
		}
		d.emit("imports", strings.Join(results, "\n"))
	}
}

func (d *Desktop) importBatch(paths []string) []string {
	return d.importInto(d.captureImport(), paths)
}

// Keep the mutex available between files for lock and navigation. Overlapping
// drops can only release the draft for posting once the last one finishes.
func (d *Desktop) beginImport(target importTarget) func() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.imports == nil {
		d.imports = make(map[importTarget]int)
	}
	d.imports[target]++
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.imports[target]--
		if d.imports[target] == 0 {
			delete(d.imports, target)
		}
	}
}

func (d *Desktop) importInto(target importTarget, paths []string) []string {
	finish := d.beginImport(target)
	defer finish()
	reports := []string{}
	for i, path := range paths {
		if i >= 128 {
			reports = append(reports, "Batch limited to 128 files")
			break
		}
		var status string
		err := d.with(func(c *chat.Chat) error {
			if c != target.session {
				return errCancel
			}
			var err error
			status, err = d.importPath(c, target.contact, path)
			return err
		})
		if errors.Is(err, errCancel) || errors.Is(err, errLocked) {
			return append(reports, err.Error())
		}
		if err != nil {
			status = err.Error()
		}
		reports = append(reports, status)
	}
	return reports
}
func openRegularFile(path string) (*os.File, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("choose a regular file")
	}
	// A regular file can be replaced with a FIFO between Lstat and Open.
	// Avoid waiting for a writer before we can verify the opened file.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, nil, errors.New("file changed while opening")
	}
	return f, opened, nil
}

func (d *Desktop) importPath(c *chat.Chat, contact, path string) (string, error) {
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
	if bytes.HasPrefix(prefix, []byte(batchMagic)) {
		return d.importMessageBundle(c, f, info.Size())
	}
	if bytes.HasPrefix(prefix, []byte(vault.BackupMagic)) {
		return "", errors.New("choose Restore a backup in Backup or on the lock screen")
	}
	kind, declared := pq.ExchangePrefix(prefix)
	armor := bytes.HasPrefix(bytes.TrimSpace(prefix), []byte("-----BEGIN PQ "))
	max := int64(pq.MaxPackage + 65536)
	switch {
	case armor:
		max = maxArmor * 2
	case kind == pq.SignedIdentity:
		max = chat.MaxIdentity
	case kind == pq.UnknownExchange:
		// Reserved suffixes keep damaged exchanges out of the draft, but
		// must never override recognizable content in a renamed file.
		switch strings.ToLower(filepath.Ext(path)) {
		case ".pqbackup":
			return "", errors.New("choose Restore a backup in Backup or on the lock screen")
		case ".pqbatch":
			return "", errors.New("invalid or incomplete message bundle")
		case ".pqmsg", ".pqidentity":
			return "", errors.New("invalid identity or encrypted message")
		}
		if contact == "" {
			return "", errors.New("select a conversation to attach this file")
		}
		return "Attached to draft", c.Attach(contact, filepath.Base(path), f, info.Size())
	}
	if info.Size() > max {
		return "", errors.New("exchange file exceeds size limit")
	}
	if !armor && declared != info.Size() {
		return "", errors.New("exchange file length does not match its header")
	}
	data := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(f, data); err != nil {
		return "", err
	}
	var trailing [1]byte
	if n, err := f.Read(trailing[:]); n != 0 || err != io.EOF {
		return "", errors.New("exchange file changed during import")
	}
	if armor {
		return d.armor(c, data)
	}
	if kind == pq.EncryptedMessage {
		return d.receiveEnvelope(c, data)
	}
	return d.importIdentity(c, data)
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
		return "", errors.New("paste the complete encrypted message or public identity, including the BEGIN and END lines")
	}
	if b.Type == "PQ MESSAGE" {
		return d.receiveEnvelope(c, b.Bytes)
	}
	return d.importIdentity(c, b.Bytes)
}
func (d *Desktop) importIdentity(c *chat.Chat, data []byte) (string, error) {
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
			_ = c.Vault.RemoveBlob(blob)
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
		target, err := d.chooseSave("Save file", f.Name)
		if err != nil {
			return err
		}
		return target.save(context.Background(), d.dataRoot, func(w io.Writer) error { return c.Vault.ReadBlob(blob, w) })
	})
}
func (d *Desktop) Preview(blob string) (string, error) {
	var uri string
	err := d.with(func(c *chat.Chat) error {
		f, err := d.findFile(c, blob)
		if err != nil {
			return err
		}
		uri, err = attachmentImage(c.Vault, f, false)
		return err
	})
	return uri, err
}

func (d *Desktop) BackupThumbnail(blob string) (string, error) {
	var uri string
	err := d.with(func(c *chat.Chat) error {
		f, ok := d.backupImages[blob]
		if !ok {
			return errors.New("attachment is unavailable for backup preview")
		}
		var err error
		uri, err = attachmentImage(c.Vault, f, true)
		return err
	})
	return uri, err
}

const maxPreviewBytes = 4 << 20

type previewWriter struct{ dst *bytes.Buffer }

func (w previewWriter) Write(chunk []byte) (int, error) {
	if len(chunk) > maxPreviewBytes-w.dst.Len() {
		return 0, errors.New("preview limited to 4 MiB")
	}
	return w.dst.Write(chunk)
}

func attachmentImage(v *vault.Vault, f chat.Attachment, thumbnail bool) (string, error) {
	n, err := v.BlobSize(f.Blob)
	if err != nil {
		return "", err
	}
	if n != f.Size || n > maxPreviewBytes {
		return "", errors.New("preview supports images up to 4 MiB")
	}
	var b bytes.Buffer
	if err := v.ReadBlob(f.Blob, previewWriter{&b}); err != nil {
		return "", err
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(b.Bytes()))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 4_000_000 {
		return "", errors.New("preview supports small JPEG and PNG images")
	}
	img, _, err := image.Decode(&b)
	if err != nil {
		return "", err
	}
	if longest := max(config.Width, config.Height); thumbnail && longest > 240 {
		w, h := max(1, config.Width*240/longest), max(1, config.Height*240/longest)
		small := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				small.Set(x, y, img.At(x*config.Width/w, y*config.Height/h))
			}
		}
		img = small
	}
	b.Reset()
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 70}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}
