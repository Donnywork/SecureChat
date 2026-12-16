package chat

import (
	"encoding/json"
	"errors"
	"slices"
)

const MaxBatchMessages = 128

func (c *Chat) exportAvailable(blob string) bool {
	if blob == "" {
		return false
	}
	_, err := c.Vault.BlobSize(blob)
	return err == nil
}

// ExportMessages validates the entire selection before publishing one file.
// A failed or cancelled publication leaves every message available for retry.
func (c *Chat) ExportMessages(contact string, ids []string, publish func(blobs []string) error) error {
	if len(ids) == 0 || len(ids) > MaxBatchMessages {
		return errors.New("choose between 1 and 128 messages")
	}
	peer, _, err := c.contact(contact)
	if err != nil {
		return err
	}
	if peer.Trust != "Verified" && peer.Trust != "Unverified" {
		return errors.New("contact is unavailable for export")
	}
	blobs := make([]string, 0, len(ids))
	updates := make([]Message, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return errors.New("duplicate export selection")
		}
		seen[id] = true
		rows, err := c.Vault.DB.Query("SELECT body,envelope FROM messages WHERE contact=? AND sender=? AND id=?", contact, c.Self.ID, id)
		if err != nil {
			return err
		}
		if len(rows) != 1 || !c.exportAvailable(string(rows[0][1])) {
			return errors.New("complete outgoing message unavailable in this conversation")
		}
		var m Message
		if err := decode(rows[0][0], &m); err != nil {
			return err
		}
		if m.Exported == "" {
			updates = append(updates, m)
		}
		blobs = append(blobs, string(rows[0][1]))
	}
	if err := publish(blobs); err != nil {
		return err
	}
	return c.Vault.DB.Transaction(func() error {
		at := timestamp()
		for _, m := range updates {
			m.State, m.Exported = "Exported", at
			body, err := json.Marshal(m)
			if err != nil {
				return err
			}
			if err := c.Vault.DB.Exec("UPDATE messages SET body=? WHERE sender=? AND id=?", body, c.Self.ID, m.ID); err != nil {
				return err
			}
		}
		d, err := c.Draft(contact)
		if err == nil && slices.Contains(ids, d.Prepared) {
			return c.Vault.DB.Exec("DELETE FROM drafts WHERE contact=?", contact)
		}
		return err
	})
}
