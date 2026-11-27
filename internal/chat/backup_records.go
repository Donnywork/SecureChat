package chat

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"strconv"
	"time"

	"securechat/internal/vault"
)

var errRecord = errors.New("inconsistent backup record")

// A backup authenticates its author's bytes. Validate the same identity and
// file associations required of a live vault before publishing those bytes.
// The returned sizes bind each attachment record to its archive member.
func (b *backupData) validateRecords(self Contact) (map[string]int64, error) {
	type pin struct{ id, sign, kem string }
	type identityRecord struct {
		name   string
		bundle []byte
	}
	history := make(map[pin]identityRecord, len(b.History))
	for _, r := range b.History {
		if len(r) != 4 {
			return nil, errRecord
		}
		_, c, err := inspectIdentity(r[3], true)
		if err != nil || c.ID == self.ID || c.ID != string(r[0]) || c.SignFP != string(r[1]) || c.KEMFP != string(r[2]) {
			return nil, errRecord
		}
		history[pin{c.ID, c.SignFP, c.KEMFP}] = identityRecord{c.Name, r[3]}
	}
	contacts := make(map[string]bool, len(b.Contacts))
	for _, r := range b.Contacts {
		if len(r) != 6 || !safeName(string(r[1]), 128) {
			return nil, errRecord
		}
		p := pin{string(r[0]), string(r[2]), string(r[3])}
		record, ok := history[p]
		if !ok || string(r[1]) != record.name || !bytes.Equal(r[5], record.bundle) {
			return nil, errRecord
		}
		switch string(r[4]) {
		case "Verified", "Unverified", "Key changed", "Blocked":
		default:
			return nil, errRecord
		}
		contacts[p.id] = true
	}
	signingKeys := make(map[[2]string]bool, len(history))
	for p := range history {
		if !contacts[p.id] {
			return nil, errRecord
		}
		signingKeys[[2]string{p.id, p.sign}] = true
	}
	signingKeys[[2]string{self.ID, self.SignFP}] = true
	files := map[string]int64{}
	addFiles := func(list []Attachment) error {
		if len(list) > 64 {
			return errRecord
		}
		remaining := int64(vault.MaxAttachment)
		for _, f := range list {
			if !f.FileInfo.valid(remaining) {
				return errRecord
			}
			remaining -= f.Size
			if f.Blob == "" {
				continue
			}
			if size, seen := files[f.Blob]; !vault.ValidID(f.Blob) || seen && size != f.Size {
				return errRecord
			}
			files[f.Blob] = f.Size
		}
		return nil
	}
	prepared := map[string]string{}
	for _, r := range b.Messages {
		var m Message
		if len(r) != 8 || decode(r[5], &m) != nil || len(r[4]) != sha256.Size {
			return nil, errRecord
		}
		if !contacts[string(r[2])] || !signingKeys[[2]string{m.Sender, m.SignFP}] || m.Sender != string(r[0]) {
			return nil, errRecord
		}
		if !vault.ValidID(m.ID) || m.ID != string(r[1]) || !storedTime(m.Created) || m.Created != string(r[3]) {
			return nil, errRecord
		}
		if len(m.Text) > 1<<20 || addFiles(m.Files) != nil {
			return nil, errRecord
		}
		fresh, env := string(r[7]), string(r[6])
		if m.Sender == self.ID {
			validState := (m.State == "Exported" && storedTime(m.Exported)) || (m.State == "Encrypted" && m.Exported == "")
			if fresh != "0" || m.Imported != "" || !validState {
				return nil, errRecord
			}
			if env != "" {
				if _, seen := files[env]; seen || !vault.ValidID(env) {
					return nil, errRecord
				}
				files[env] = -1 // Cached CMS envelope length is recorded by the archive.
				if m.State == "Encrypted" {
					prepared[m.ID] = string(r[2])
				}
			}
		} else if m.Sender != string(r[2]) || env != "" || m.State != "Signature valid" || !storedTime(m.Imported) || m.Exported != "" || (fresh != "0" && fresh != "1") {
			return nil, errRecord
		}
	}
	for _, r := range b.Drafts {
		var d Draft
		if len(r) != 2 || !contacts[string(r[0])] || decode(r[1], &d) != nil {
			return nil, errRecord
		}
		if len(d.Text) > 1<<20 || addFiles(d.Files) != nil || d.Prepared != "" && prepared[d.Prepared] != string(r[0]) {
			return nil, errRecord
		}
	}
	for _, r := range b.Settings {
		if len(r) != 2 {
			return nil, errRecord
		}
		switch string(r[0]) {
		case "theme":
			if string(r[1]) != "light" && string(r[1]) != "dark" {
				return nil, errRecord
			}
		case "minutes":
			n, err := strconv.Atoi(string(r[1]))
			if err != nil || n < 0 || n > 240 {
				return nil, errRecord
			}
		default:
			return nil, errRecord
		}
	}
	if len(files) != len(b.Files) {
		return nil, errRecord
	}
	for i, id := range b.Files {
		if _, ok := files[id]; !ok || i > 0 && b.Files[i-1] >= id {
			return nil, errRecord
		}
	}
	return files, nil
}

func storedTime(s string) bool {
	t, err := time.Parse(utcLayout, s)
	return err == nil && t.Format(utcLayout) == s
}
