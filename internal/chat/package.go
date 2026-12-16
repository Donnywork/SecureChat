package chat

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"securechat/internal/vault"
)

type FileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (f FileInfo) valid(remaining int64) bool {
	return safeName(f.Name, 255) && f.Name != "." && f.Name != ".." && !strings.ContainsAny(f.Name, `/\`) && f.Size >= 0 && f.Size <= remaining
}

type manifest struct {
	Version     int        `json:"version"`
	ID          string     `json:"message_id"`
	Sender      string     `json:"sender_id"`
	SignFP      string     `json:"sign_fp"`
	Identity    []byte     `json:"identity"`
	Recipient   string     `json:"recipient_id"`
	KEMFP       string     `json:"kem_fp"`
	Created     string     `json:"created_at"`
	Text        string     `json:"text"`
	Attachments []FileInfo `json:"attachments"`
}

func (m manifest) validate() error {
	if m.Version != 1 || !vault.ValidID(m.ID) || !vault.ValidID(m.Recipient) || !vault.ValidID(m.Sender) || len(m.Attachments) > 64 || len(m.Text) > 1<<20 || !utf8.ValidString(m.Text) || len(m.Identity) > MaxIdentity {
		return errors.New("invalid message metadata")
	}
	// A valid local timestamp can cross a four-digit year boundary in UTC.
	// The timeline and backup records both use fixed-width UTC dates.
	created, err := time.Parse(time.RFC3339Nano, m.Created)
	if err != nil || created.UTC().Year() < 0 || created.UTC().Year() > 9999 {
		return errors.New("invalid signed timestamp")
	}
	var sum int64
	for _, f := range m.Attachments {
		if !f.valid(vault.MaxAttachment - sum) {
			return errors.New("invalid attachment name or size")
		}
		sum += f.Size
	}
	return nil
}

func pack(m manifest, copyFile func(int, io.Writer) error) ([]byte, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	meta, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if len(meta) > 2<<20 {
		return nil, errors.New("encoded message metadata exceeds 2 MiB")
	}
	var buf bytes.Buffer
	t := tar.NewWriter(&buf)
	header := func(name string, n int64) error {
		return t.WriteHeader(&tar.Header{Name: name, Size: n, Mode: 0600, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR})
	}
	if err = header("message.json", int64(len(meta))); err != nil {
		return nil, err
	}
	if _, err = t.Write(meta); err != nil {
		return nil, err
	}
	for i, f := range m.Attachments {
		if err = header(fmt.Sprintf("files/%d", i), f.Size); err != nil {
			return nil, err
		}
		if err = copyFile(i, t); err != nil {
			return nil, err
		}
	}
	if err = t.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// A regular USTAR entry has one 512-byte header and block-padded contents.
func entrySpan(size int64) int64 { return 512 + (size+511)/512*512 }

func unpack(raw []byte) (manifest, [][]byte, error) {
	var m manifest
	invalid := errors.New("invalid message archive")
	r := bytes.NewReader(raw)
	t := tar.NewReader(r)
	var offset int64
	next := func(name string) (int64, error) {
		h, err := t.Next()
		if err != nil || h.Format != tar.FormatUSTAR || h.Typeflag != tar.TypeReg || h.Name != name || h.Size < 0 {
			return 0, invalid
		}
		if int64(len(raw)-r.Len()) != offset+512 || h.Size > int64(r.Len()) {
			return 0, invalid
		}
		offset += entrySpan(h.Size)
		return h.Size, nil
	}
	n, err := next("message.json")
	if err != nil || n > 2<<20 {
		return m, nil, invalid
	}
	meta, err := io.ReadAll(t)
	if err != nil {
		return m, nil, err
	}
	if err = decode(meta, &m); err != nil {
		return m, nil, err
	}
	if err = m.validate(); err != nil {
		return m, nil, err
	}
	files := make([][]byte, 0, len(m.Attachments))
	for i, f := range m.Attachments {
		n, err = next(fmt.Sprintf("files/%d", i))
		if err != nil || n != f.Size || n > int64(r.Len()) {
			return m, nil, invalid
		}
		offset := len(raw) - r.Len()
		files = append(files, raw[offset:offset+int(n)])
	}
	if _, err = t.Next(); err != io.EOF || r.Len() != 0 || int64(len(raw)) != offset+1024 {
		return m, nil, invalid
	}
	return m, files, nil
}
