package chat

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

type Identity struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created_at"`
	Sign    []byte `json:"sign_cert"`
	KEM     []byte `json:"kem_cert"`
}
type Contact struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	SignFP string `json:"sign_fp"`
	KEMFP  string `json:"kem_fp"`
	Trust  string `json:"trust"`
	Latest string `json:"latest"`
	New    int    `json:"new"`
}
type Chat struct {
	Vault  *vault.Vault
	Self   Contact
	Bundle []byte
	keys   pq.Keys
}

const maxIdentity = 64 << 10
const utcLayout = "2006-01-02T15:04:05.000000000Z"

func timestamp() string { return time.Now().UTC().Format(utcLayout) }

func decode(raw []byte, v any) error {
	if err := jsonv2.Unmarshal(raw, v, jsonv2.RejectUnknownMembers(true)); err != nil {
		return errors.New("invalid package metadata")
	}
	return nil
}
func safeName(name string, max int) bool {
	return strings.TrimSpace(name) != "" && len(name) <= max && utf8.ValidString(name) && strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}
func InspectIdentity(bundle []byte) (Identity, Contact, error) {
	return inspectIdentity(bundle, false)
}
func inspectIdentity(bundle []byte, archived bool) (Identity, Contact, error) {
	var i Identity
	var c Contact
	if len(bundle) > maxIdentity {
		return i, c, pq.ErrProfile
	}
	verify, validate := pq.Verify, pq.Validate
	if archived {
		verify, validate = pq.VerifyArchived, pq.ValidateArchived
	}
	data, signer, err := verify(bundle)
	if err != nil {
		return i, c, err
	}
	if err = decode(data, &i); err != nil {
		return i, c, err
	}
	if i.Version != 1 || !vault.ValidID(i.ID) || !safeName(i.Name, 128) || !bytes.Equal(signer, i.Sign) {
		return i, c, errors.New("invalid signed identity")
	}
	if _, err = time.Parse(time.RFC3339Nano, i.Created); err != nil {
		return i, c, errors.New("invalid identity timestamp")
	}
	s, k, err := validate(i.Sign, i.KEM)
	if err != nil {
		return i, c, err
	}
	return i, Contact{ID: i.ID, Name: i.Name, SignFP: s, KEMFP: k, Trust: "Unverified"}, nil
}

var schema = []string{
	`CREATE TABLE personal(bundle BLOB NOT NULL, keys BLOB NOT NULL)`,
	`CREATE TABLE contacts(id TEXT PRIMARY KEY, name TEXT NOT NULL, sign_fp TEXT NOT NULL, kem_fp TEXT NOT NULL, trust TEXT NOT NULL, bundle BLOB NOT NULL)`,
	`CREATE TABLE history(id TEXT NOT NULL, sign_fp TEXT NOT NULL, kem_fp TEXT NOT NULL, bundle BLOB NOT NULL, PRIMARY KEY(id,sign_fp,kem_fp))`,
	`CREATE TABLE messages(sender TEXT NOT NULL,id TEXT NOT NULL,contact TEXT NOT NULL REFERENCES contacts(id),created TEXT NOT NULL,digest BLOB NOT NULL,body BLOB NOT NULL,envelope TEXT NOT NULL DEFAULT '',fresh INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(sender,id))`,
	`CREATE INDEX timeline ON messages(contact,created,sender,id)`,
	`CREATE TABLE drafts(contact TEXT PRIMARY KEY REFERENCES contacts(id),body BLOB NOT NULL)`,
	`CREATE TABLE settings(id TEXT PRIMARY KEY,value TEXT NOT NULL)`,
}

func Initialize(v *vault.Vault, name string) error {
	if !safeName(name, 128) {
		return errors.New("enter a display name of up to 128 bytes")
	}
	keys, err := pq.Generate()
	if err != nil {
		return err
	}
	defer clear(keys.SignKey)
	defer clear(keys.KEMKey)
	i := Identity{1, vault.RandomID(), name, timestamp(), keys.SignCert, keys.KEMCert}
	data, err := json.Marshal(i)
	if err != nil {
		return err
	}
	bundle, err := pq.Sign(keys.SignCert, keys.SignKey, data)
	if err != nil {
		return err
	}
	if _, _, err = InspectIdentity(bundle); err != nil {
		return err
	}
	return InitWithKeys(v, bundle, keys)
}
func InitWithKeys(v *vault.Vault, bundle []byte, keys pq.Keys) error {
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	defer clear(raw)
	sealed, err := v.PrivateKeys(raw, true)
	if err != nil {
		return err
	}
	return v.DB.Transaction(func() error {
		for _, sql := range schema {
			if err := v.DB.Exec(sql); err != nil {
				return err
			}
		}
		return v.DB.Exec("INSERT INTO personal VALUES (?,?)", bundle, sealed)
	})
}
func Load(v *vault.Vault) (*Chat, error) {
	rows, err := v.DB.Query("SELECT bundle,keys FROM personal")
	if err != nil || len(rows) != 1 {
		return nil, errors.New("missing personal identity")
	}
	bundle := rows[0][0]
	_, self, err := inspectIdentity(bundle, true)
	if err != nil {
		return nil, err
	}
	raw, err := v.PrivateKeys(rows[0][1], false)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	var keys pq.Keys
	if err = decode(raw, &keys); err != nil {
		return nil, err
	}
	c := &Chat{v, self, bundle, keys}
	if err := c.collectUnusedFiles(); err != nil {
		clear(keys.SignKey)
		clear(keys.KEMKey)
		return nil, err
	}
	return c, nil
}

// Only the encrypted database can publish a file reference. A crash before
// commit, a cancelled approval or a removed draft may leave an opaque file.
func (c *Chat) collectUnusedFiles() error {
	rows, err := c.Vault.DB.Query(`SELECT envelope FROM messages WHERE envelope<>'' UNION SELECT json_extract(f.value,'$.blob') FROM messages m,json_each(CAST(m.body AS TEXT),'$.files') f UNION SELECT json_extract(f.value,'$.blob') FROM drafts d,json_each(CAST(d.body AS TEXT),'$.files') f`)
	if err != nil {
		return err
	}
	keep := make(map[string]bool, len(rows))
	for _, row := range rows {
		keep[string(row[0])] = true
	}
	folder := filepath.Join(c.Vault.Dir, "files")
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && !keep[entry.Name()] && (vault.ValidID(entry.Name()) || strings.HasPrefix(entry.Name(), ".pending-")) {
			if err := os.Remove(filepath.Join(folder, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
func (c *Chat) Close() { clear(c.keys.SignKey); clear(c.keys.KEMKey); c.Vault.Close(); *c = Chat{} }
func (c *Chat) Contacts() ([]Contact, error) {
	rows, err := c.Vault.DB.Query(`SELECT c.id,c.name,c.sign_fp,c.kem_fp,c.trust,coalesce(max(m.created),''),count(CASE WHEN m.fresh=1 THEN 1 END) FROM contacts c LEFT JOIN messages m ON m.contact=c.id GROUP BY c.id ORDER BY 6 DESC,c.name,c.id`)
	list := make([]Contact, 0, len(rows))
	for _, r := range rows {
		item := Contact{ID: string(r[0]), Name: string(r[1]), SignFP: string(r[2]), KEMFP: string(r[3]), Trust: string(r[4]), Latest: string(r[5])}
		if err := json.Unmarshal(r[6], &item.New); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, err
}
func (c *Chat) contact(id string) (Contact, []byte, error) {
	rows, err := c.Vault.DB.Query("SELECT name,sign_fp,kem_fp,trust,bundle FROM contacts WHERE id=?", id)
	if err != nil || len(rows) == 0 {
		return Contact{}, nil, err
	}
	r := rows[0]
	return Contact{ID: id, Name: string(r[0]), SignFP: string(r[1]), KEMFP: string(r[2]), Trust: string(r[3])}, r[4], nil
}
func (c *Chat) Accept(bundle []byte) error {
	_, candidate, err := InspectIdentity(bundle)
	if err != nil {
		return err
	}
	if candidate.ID == c.Self.ID {
		return errors.New("this is your own identity")
	}
	old, _, err := c.contact(candidate.ID)
	if err != nil {
		return err
	}
	if old.ID != "" {
		if old.Trust == "Blocked" {
			return errors.New("contact is blocked")
		}
		if old.SignFP != candidate.SignFP || old.KEMFP != candidate.KEMFP {
			if err = c.Vault.DB.Exec("UPDATE contacts SET trust='Key changed' WHERE id=?", old.ID); err != nil {
				return err
			}
			return errors.New("key changed; original keys retained")
		}
		return nil
	}
	return c.Vault.DB.Transaction(func() error {
		if err := c.Vault.DB.Exec("INSERT INTO contacts VALUES (?,?,?,?,?,?)", candidate.ID, candidate.Name, candidate.SignFP, candidate.KEMFP, "Unverified", bundle); err != nil {
			return err
		}
		return c.Vault.DB.Exec("INSERT INTO history VALUES (?,?,?,?)", candidate.ID, candidate.SignFP, candidate.KEMFP, bundle)
	})
}
func (c *Chat) Trust(id, state, sign, kem string) error {
	contact, _, err := c.contact(id)
	if err != nil {
		return err
	}
	if contact.ID == "" || contact.SignFP != sign || contact.KEMFP != kem {
		return errors.New("contact fingerprints do not match")
	}
	switch state {
	case "Verified", "Blocked", "Unverified":
	default:
		return errors.New("unknown trust state")
	}
	return c.Vault.DB.Exec("UPDATE contacts SET trust=? WHERE id=?", state, id)
}
