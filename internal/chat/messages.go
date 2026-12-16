package chat

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

type Attachment struct {
	FileInfo
	Blob string `json:"blob"`
}
type Draft struct {
	Text     string       `json:"text"`
	Files    []Attachment `json:"files"`
	Prepared string       `json:"prepared"`
}

func (d Draft) empty() bool {
	return d.Text == "" && len(d.Files) == 0 && d.Prepared == ""
}

type Message struct {
	MissingEnvelope bool         `json:"missingEnvelope,omitempty"` // Derived for the timeline, never stored in the body.
	ID              string       `json:"id"`
	Sender          string       `json:"sender"`
	Created         string       `json:"created"`
	Imported        string       `json:"imported"`
	Exported        string       `json:"exported"`
	Text            string       `json:"text"`
	Files           []Attachment `json:"files"`
	State           string       `json:"state"`
	SignFP          string       `json:"sign_fp"`
}
type Result struct {
	Status    string  `json:"status"`
	Candidate Contact `json:"candidate"`
	Bundle    []byte  `json:"-"`
}

func (c *Chat) Draft(id string) (Draft, error) {
	d := Draft{Files: []Attachment{}}
	rows, err := c.Vault.DB.Query("SELECT body FROM drafts WHERE contact=?", id)
	if err != nil || len(rows) == 0 {
		return d, err
	}
	return d, decode(rows[0][0], &d)
}
func (c *Chat) saveDraft(id string, d Draft) error {
	if d.empty() {
		return c.Vault.DB.Exec("DELETE FROM drafts WHERE contact=?", id)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return c.Vault.DB.Exec("INSERT OR REPLACE INTO drafts VALUES (?,?)", id, raw)
}
func (c *Chat) SetText(id, text string) error {
	if len(text) > 1<<20 {
		return errors.New("message text exceeds 1 MiB")
	}
	d, err := c.Draft(id)
	if err != nil {
		return err
	}
	if d.Text == text {
		return nil
	}
	d.Text = text
	d.Prepared = ""
	return c.saveDraft(id, d)
}
func (c *Chat) Attach(id, name string, src io.Reader, size int64) error {
	d, err := c.Draft(id)
	if err != nil {
		return err
	}
	if !(FileInfo{name, size}).valid(vault.MaxAttachment) || len(d.Files) >= 64 {
		return errors.New("attachment exceeds name, count or size limits")
	}
	total := size
	for _, f := range d.Files {
		total += f.Size
	}
	if total > vault.MaxAttachment {
		return errors.New("attachments exceed 1 GiB")
	}
	blob, n, err := c.Vault.PutBlob(io.LimitReader(src, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return errors.New("file changed during import")
	}
	d.Files = append(d.Files, Attachment{FileInfo{name, n}, blob})
	d.Prepared = ""
	return c.saveDraft(id, d)
}
func (c *Chat) RemoveFile(id string, index int, blob string) error {
	d, err := c.Draft(id)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(d.Files) || d.Files[index].Blob != blob {
		return errors.New("attachment changed, try again")
	}
	d.Files = append(d.Files[:index], d.Files[index+1:]...)
	d.Prepared = ""
	return c.saveDraft(id, d)
}
func (c *Chat) Messages(id string) ([]Message, error) {
	rows, err := c.Vault.DB.Query("SELECT body,envelope FROM messages WHERE contact=? ORDER BY created,sender,id", id)
	if err != nil {
		return nil, err
	}
	messages := make([]Message, 0, len(rows))
	for _, r := range rows {
		var m Message
		if err = decode(r[0], &m); err != nil {
			return nil, err
		}
		m.MissingEnvelope = m.Sender == c.Self.ID && !c.exportAvailable(string(r[1]))
		messages = append(messages, m)
	}
	return messages, nil
}
func (c *Chat) insert(contact string, m Message, sum [32]byte, env string, fresh int64) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return c.Vault.DB.Exec("INSERT INTO messages VALUES (?,?,?,?,?,?,?,?)", m.Sender, m.ID, contact, m.Created, sum[:], raw, env, fresh)
}

// Post places the encrypted message in the conversation and clears its composer
// in the same transaction. Publishing an exchange file is a later action.
func (c *Chat) Post(id string) error {
	return c.post(id, nil)
}

// PostReviewed compares the exact composer contents, including file order
// and opaque blob IDs. A finished drop can still be waiting for a UI refresh.
func (c *Chat) PostReviewed(id string, shown Draft) error {
	return c.post(id, &shown)
}

func (c *Chat) post(id string, shown *Draft) error {
	contact, bundle, err := c.contact(id)
	if err != nil {
		return err
	}
	if contact.Trust != "Verified" && contact.Trust != "Unverified" {
		return errors.New("contact is unavailable for encryption")
	}
	i, pinned, err := InspectIdentity(bundle)
	if err != nil {
		return err
	}
	if pinned.ID != id || pinned.SignFP != contact.SignFP || pinned.KEMFP != contact.KEMFP {
		return errors.New("stored contact fingerprints do not match the signed identity")
	}
	d, err := c.Draft(id)
	if err != nil {
		return err
	}
	if shown != nil && (d.Text != shown.Text || !slices.Equal(d.Files, shown.Files)) {
		return errors.New("draft changed. Review the text and attachments before adding it to the chat")
	}
	if d.Prepared != "" { // A previous release already added this message to the timeline.
		return c.Vault.DB.Exec("DELETE FROM drafts WHERE contact=?", id)
	}
	if len(d.Files) == 0 && d.Text == "" {
		return errors.New("write a message or add a file")
	}
	m := manifest{Version: 1, ID: vault.RandomID(), Sender: c.Self.ID, SignFP: c.Self.SignFP, Identity: c.Bundle, Recipient: id, KEMFP: contact.KEMFP, Created: timestamp(), Text: d.Text, Attachments: []FileInfo{}}
	for _, f := range d.Files {
		m.Attachments = append(m.Attachments, f.FileInfo)
	}
	raw, err := pack(m, func(i int, w io.Writer) error { return c.Vault.ReadBlob(d.Files[i].Blob, w) })
	if err != nil {
		return err
	}
	defer clear(raw)
	envelope, err := pq.Seal(c.keys, i.KEM, raw)
	if err != nil {
		return err
	}
	blob, _, err := c.Vault.PutBlob(bytes.NewReader(envelope))
	if err != nil {
		return err
	}
	msg := Message{ID: m.ID, Sender: m.Sender, Created: m.Created, Text: m.Text, Files: d.Files, State: "Encrypted", SignFP: m.SignFP}
	return c.Vault.DB.Transaction(func() error {
		if err := c.insert(id, msg, sha256.Sum256(raw), blob, 0); err != nil {
			return err
		}
		return c.Vault.DB.Exec("DELETE FROM drafts WHERE contact=?", id)
	})
}

// Compare the authenticated file stream with the signed bytes in place,
// without buffering a second copy of a potentially large attachment.
type attachmentCheck []byte

func (want *attachmentCheck) Write(p []byte) (int, error) {
	if !bytes.HasPrefix(*want, p) {
		return 0, errors.New("attachment differs from signed message")
	}
	*want = (*want)[len(p):]
	return len(p), nil
}

func (c *Chat) attachmentIntact(id string, original []byte) (bool, error) {
	if id == "" {
		return false, nil
	}
	if _, err := c.Vault.StoredBlobSize(id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	want := attachmentCheck(original)
	err := c.Vault.ReadBlob(id, &want)
	var pathErr *os.PathError
	if errors.As(err, &pathErr) && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return err == nil && len(want) == 0, nil
}

func (c *Chat) Receive(env []byte) (Result, error) {
	var result Result
	raw, signer, err := pq.Open(c.keys, env)
	if err != nil {
		return result, err
	}
	defer clear(raw)
	m, files, err := unpack(raw)
	if err != nil {
		return result, err
	}
	i, who, err := InspectIdentity(m.Identity)
	if err != nil {
		return result, err
	}
	if !bytes.Equal(signer, i.Sign) || who.ID != m.Sender || m.SignFP != who.SignFP || m.Recipient != c.Self.ID || m.KEMFP != c.Self.KEMFP || who.ID == c.Self.ID {
		return result, errors.New("signed identity or intended recipient does not match")
	}
	known, _, err := c.contact(who.ID)
	if err != nil {
		return result, err
	}
	if known.ID == "" {
		return Result{"Approval required", who, m.Identity}, nil
	}
	if known.Trust == "Blocked" {
		return result, errors.New("sender is blocked")
	}
	if known.SignFP != who.SignFP || known.KEMFP != who.KEMFP {
		return result, c.Accept(m.Identity)
	}
	if known.Trust == "Key changed" {
		return result, errors.New("review contact fingerprints first")
	}
	result.Candidate = known
	sum := sha256.Sum256(raw)
	created, err := time.Parse(time.RFC3339Nano, m.Created)
	if err != nil {
		return result, err
	}
	msg := Message{ID: m.ID, Sender: m.Sender, Created: created.UTC().Format(utcLayout), Imported: timestamp(), Text: m.Text, SignFP: m.SignFP, State: "Signature valid", Files: []Attachment{}}
	err = c.Vault.DB.Transaction(func() error {
		rows, err := c.Vault.DB.Query("SELECT digest,body FROM messages WHERE sender=? AND id=?", m.Sender, m.ID)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			if !bytes.Equal(sum[:], rows[0][0]) {
				return errors.New("conflicting content for an existing signed message ID")
			}
			result.Status = "Duplicate"
			var stored Message
			if err := decode(rows[0][1], &stored); err != nil {
				return err
			}
			if len(stored.Files) != len(files) {
				return errors.New("stored attachment metadata is inconsistent")
			}
			for i := range stored.Files {
				intact, err := c.attachmentIntact(stored.Files[i].Blob, files[i])
				if err != nil {
					return err
				}
				if intact {
					continue
				}
				blob, _, err := c.Vault.PutBlob(bytes.NewReader(files[i]))
				if err != nil {
					return err
				}
				stored.Files[i] = Attachment{m.Attachments[i], blob}
				result.Status = "Attachments restored"
			}
			if result.Status == "Attachments restored" {
				body, err := json.Marshal(stored)
				if err != nil {
					return err
				}
				return c.Vault.DB.Exec("UPDATE messages SET body=? WHERE sender=? AND id=?", body, m.Sender, m.ID)
			}
			return nil
		}
		for n, f := range m.Attachments {
			id, _, err := c.Vault.PutBlob(bytes.NewReader(files[n]))
			if err != nil {
				return err
			}
			msg.Files = append(msg.Files, Attachment{f, id})
		}
		result.Status = "Imported"
		return c.insert(who.ID, msg, sum, "", 1)
	})
	return result, err
}
