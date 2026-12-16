package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"securechat/internal/chat"
	"securechat/internal/vault"
)

type Desktop struct {
	mu             sync.Mutex
	ctx            context.Context
	launchWindow   func(...string) error
	startRestore   bool
	path           string
	dataRoot       string // Exclude all profiles from user-selected export destinations.
	exchangeDir    string // Shared destination for explicitly exported public identities.
	identityFolder string // Last folder the user selected in the native folder chooser.
	backupTarget   saveTarget
	review         *backupReview
	portable       bool                       // The vault lock does not cover its parent directory.
	backupImages   map[string]chat.Attachment // Preview only attachments listed in this session.
	pickVaultFile  func() (string, error)
	pickFolder     func(title, directory string) (string, error)
	pickFiles      func(title string) ([]string, error)
	saveDialog     func(title, filename string) (string, error)
	confirmReplace func(path string, file os.FileInfo) bool
	pickFile       func(title string) (string, error)
	copyText       func(string) bool
	emit           func(string, ...any) bool
	session        *chat.Chat
	active         string
	imports        map[importTarget]int
	last           time.Time
	minutes        int
	pending        []approval
	staging        string
	restoreWarning string
	jobMu          sync.Mutex
	cancel         context.CancelFunc
}
type backupReview struct {
	selection chat.Selection
	revision  string
}
type approval struct {
	Candidate chat.Contact `json:"candidate"`
	Token     string       `json:"token"`
	bundle    []byte
	blobs     []string
	bytes     int64
}
type View struct {
	Recovery       bool           `json:"recovery,omitempty"`
	Phase          string         `json:"phase"`
	Self           chat.Contact   `json:"self"`
	Contacts       []chat.Contact `json:"contacts"`
	Messages       []chat.Message `json:"messages"`
	Draft          chat.Draft     `json:"draft"`
	Active         string         `json:"active"`
	Minutes        int            `json:"minutes"`
	Theme          string         `json:"theme"`
	Approvals      []approval     `json:"approvals"`
	BackupReviewed bool           `json:"backupReviewed"`
	RestoreWarning string         `json:"restoreWarning,omitempty"`
	StartRestore   bool           `json:"startRestore,omitempty"`
	BackupRevision string         `json:"backupRevision"`
}

var errLocked = errors.New("unlock your vault first")
var errPortableUnavailable = errors.New("This vault is unavailable. Reconnect the drive at its original location. If the vault moved, quit this window first, then use Open another vault in a new window.")

func (d *Desktop) start(ctx context.Context) {
	d.ctx = ctx
	// The profile lock is held before start. Surface cleanup failures at the gate.
	if !d.portable {
		_ = d.cleanRestores()
	}
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				d.mu.Lock()
				if d.session != nil && d.minutes > 0 && time.Since(d.last) >= time.Duration(d.minutes)*time.Minute {
					d.closeSession()
					d.emit("locked")
				}
				d.mu.Unlock()
			}
		}
	}()
}
func (d *Desktop) closeSession() {
	if d.session != nil {
		d.session.Close()
		d.session = nil
	}
	d.active = ""
	d.identityFolder = ""
	d.backupTarget = saveTarget{}
	d.review = nil
	d.backupImages = nil
	d.pending = nil
	_ = d.discardRestore()
}
func (d *Desktop) Lock() {
	d.Cancel()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeSession()
	d.emit("locked")
}
func (d *Desktop) Activity() { d.mu.Lock(); defer d.mu.Unlock(); d.last = time.Now() }
func (d *Desktop) with(fn func(*chat.Chat) error) error {
	return d.read(func(c *chat.Chat) error {
		if c.Vault.Recovery() {
			return vault.ErrRecovery
		}
		return fn(c)
	})
}
func (d *Desktop) read(fn func(*chat.Chat) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session == nil {
		return errLocked
	}
	d.last = time.Now()
	return fn(d.session)
}
func (d *Desktop) Open(name, password, confirm string, create bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session != nil {
		return errors.New("vault already unlocked")
	}
	// A portable window was opened for an existing vault. Losing the volume
	// or moving its directory must never turn this window into first-run setup.
	if d.portable && (create || !vault.HasHeader(d.path)) {
		return errPortableUnavailable
	}
	var v *vault.Vault
	var err error
	if create {
		if password != confirm || len(password) < 10 {
			return errors.New("use at least 10 characters and confirm your password")
		}
		v, err = vault.Create(d.path, password, func(v *vault.Vault) error { return chat.Initialize(v, name) })
	} else {
		v, err = vault.Open(d.path, password)
	}
	if err != nil {
		return err
	}
	c, err := chat.Load(v)
	if err != nil {
		v.Close()
		return err
	}
	d.minutes = 10
	rows, err := v.DB.Query("SELECT value FROM settings WHERE id='minutes'")
	if err != nil {
		c.Close()
		return err
	}
	if len(rows) > 0 {
		d.minutes, _ = strconv.Atoi(string(rows[0][0]))
	}
	d.startRestore = false
	d.session = c
	d.last = time.Now()
	d.pending = nil
	return nil
}
func (d *Desktop) State() (View, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v := View{Phase: "locked", Theme: "system", Minutes: d.minutes}
	if d.session == nil {
		v.RestoreWarning = d.restoreWarning
		if d.portable {
			if !vault.HasHeader(d.path) {
				v.RestoreWarning = errPortableUnavailable.Error()
			}
		} else if _, err := os.Lstat(d.path); errors.Is(err, os.ErrNotExist) {
			v.Phase = "new"
			v.StartRestore = d.startRestore
		}
		return v, nil
	}
	c := d.session
	v.Phase = "open"
	v.Recovery = c.Vault.Recovery()
	var err error
	v.BackupRevision, err = c.Vault.DB.Revision()
	if err != nil {
		d.review = nil
		return v, err
	}
	if d.review != nil && d.review.revision != v.BackupRevision {
		d.review = nil
	}
	v.BackupReviewed = d.review != nil
	v.Active = d.active
	v.Self = c.Self
	if v.Contacts, err = c.Contacts(); err != nil {
		return v, err
	}
	if d.active != "" {
		if v.Messages, err = c.Messages(d.active); err != nil {
			return v, err
		}
		if v.Draft, err = c.Draft(d.active); err != nil {
			return v, err
		}
	}
	rows, err := c.Vault.DB.Query("SELECT value FROM settings WHERE id='theme'")
	if len(rows) > 0 {
		v.Theme = string(rows[0][0])
	}
	for _, p := range d.pending {
		v.Approvals = append(v.Approvals, p)
	}
	return v, err
}
func (d *Desktop) Select(id string) error {
	return d.read(func(c *chat.Chat) error {
		if !vault.ValidID(id) {
			return errors.New("invalid conversation")
		}
		d.active = id
		if c.Vault.Recovery() {
			return nil
		}
		return c.Vault.DB.Exec("UPDATE messages SET fresh=0 WHERE contact=?", id)
	})
}
func (d *Desktop) Text(id, text string) error {
	return d.with(func(c *chat.Chat) error { return c.SetText(id, text) })
}
func (d *Desktop) Remove(id string, index int, blob string) error {
	return d.with(func(c *chat.Chat) error { return c.RemoveFile(id, index, blob) })
}
func (d *Desktop) Trust(id, state, sign, kem string) error {
	return d.with(func(c *chat.Chat) error { return c.Trust(id, state, sign, kem) })
}
func (d *Desktop) Password(old, next, confirm string) (string, error) {
	err := d.with(func(c *chat.Chat) error {
		if next != confirm || len(next) < 10 {
			return errors.New("confirm a new password of at least 10 characters")
		}
		return c.Vault.ChangePassword(old, next)
	})
	if errors.Is(err, vault.ErrPublishedUnsynced) {
		return "Your new master password is active, but the disk could not confirm the change. Keep both passwords until you have restarted and unlocked the vault.", nil
	}
	return "", err
}
func (d *Desktop) Settings(minutes int, theme string) error {
	return d.with(func(c *chat.Chat) error {
		if minutes < 0 || minutes > 240 || (theme != "system" && theme != "light" && theme != "dark") {
			return errors.New("invalid settings")
		}
		err := c.Vault.DB.Transaction(func() error {
			if err := c.Vault.DB.Exec("INSERT OR REPLACE INTO settings VALUES ('minutes',?)", strconv.Itoa(minutes)); err != nil {
				return err
			}
			// An absent override follows the system and keeps backups readable by older releases.
			if theme == "system" {
				return c.Vault.DB.Exec("DELETE FROM settings WHERE id='theme'")
			}
			return c.Vault.DB.Exec("INSERT OR REPLACE INTO settings VALUES ('theme',?)", theme)
		})
		if err == nil {
			d.minutes = minutes
		}
		return err
	})
}
func (d *Desktop) Cancel() {
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	if d.cancel != nil {
		d.cancel()
	}
}
func (d *Desktop) job() (context.Context, func()) {
	ctx, cancel := context.WithCancel(d.ctx)
	d.jobMu.Lock()
	d.cancel = cancel
	d.jobMu.Unlock()
	return ctx, func() { cancel(); d.jobMu.Lock(); d.cancel = nil; d.jobMu.Unlock() }
}
func (d *Desktop) progress() func(int64) {
	var last time.Time
	return func(n int64) {
		if time.Since(last) > 200*time.Millisecond {
			d.emit("progress", n)
			last = time.Now()
		}
	}
}
func (d *Desktop) BackupCatalog(conversations []string) (chat.BackupCatalog, error) {
	var catalog chat.BackupCatalog
	err := d.read(func(c *chat.Chat) error {
		var err error
		catalog, err = c.BackupCatalog(conversations)
		if err != nil {
			return err
		}
		d.backupImages = make(map[string]chat.Attachment)
		for _, f := range catalog.Files {
			if f.Size <= maxPreviewBytes {
				d.backupImages[f.Blob] = f.Attachment
			}
		}
		return nil
	})
	return catalog, err
}

// Estimate updates the live size preview without authorizing a save.
func (d *Desktop) Estimate(s chat.Selection) (chat.Summary, error) {
	var out chat.Summary
	err := d.read(func(c *chat.Chat) error {
		var err error
		out, err = c.Estimate(s)
		return err
	})
	return out, err
}

func (d *Desktop) ReviewBackup(s chat.Selection) (chat.Summary, error) {
	var out chat.Summary
	err := d.read(func(c *chat.Chat) error {
		d.review = nil
		var err error
		out, err = c.Estimate(s)
		if err == nil {
			s.Conversations = slices.Clone(s.Conversations)
			s.PickedFiles = slices.Clone(s.PickedFiles)
			s.OmitEnvelopes = slices.Clone(s.OmitEnvelopes)
			if s.Revision != nil {
				revision := out.Revision
				s.Revision = &revision
			}
			d.review = &backupReview{s, out.Revision}
		}
		return err
	})
	return out, err
}
func (d *Desktop) ChooseBackupDestination() (string, error) {
	var destination string
	err := d.read(func(_ *chat.Chat) error {
		target, err := d.chooseSave("Choose backup save location", "backup-"+time.Now().Format("2006-01-02")+".pqbackup")
		if err != nil {
			return err
		}
		d.backupTarget = target
		destination = target.path
		return nil
	})
	return destination, err
}

func (d *Desktop) Backup(password string, s chat.Selection, destination string) error {
	return d.read(func(c *chat.Chat) error {
		if destination == "" || destination != d.backupTarget.path {
			return errors.New("choose a backup save location first")
		}
		if d.review == nil || !reflect.DeepEqual(d.review.selection, s) {
			d.review = nil
			return errors.New("review the current backup selection before saving")
		}
		// Save the frozen selection. Check its recorded revision inside the
		// transaction even if the caller reviewed without a catalog revision.
		s = d.review.selection
		s.Revision = &d.review.revision
		ctx, end := d.job()
		defer end()
		if err := d.backupTarget.save(ctx, d.dataRoot, func(w io.Writer) error {
			return c.Backup(ctx, password, s, w, d.progress())
		}); err != nil {
			if errors.Is(err, chat.ErrBackupChanged) {
				d.review = nil
			}
			return err
		}
		d.backupTarget = saveTarget{}
		d.review = nil
		return nil
	})
}
func (d *Desktop) ReviewRestore(password string) (chat.Summary, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out chat.Summary
	if _, err := os.Lstat(d.path); d.portable || !errors.Is(err, os.ErrNotExist) {
		return out, errors.New("restore requires a new vault")
	}
	d.closeSession()
	if err := d.cleanRestores(); err != nil {
		return out, errors.New(cleanupWarning)
	}
	file, err := d.pickFile("Open encrypted backup")
	if err != nil || file == "" {
		return out, err
	}
	f, _, err := openRegularFile(file)
	if err != nil {
		return out, err
	}
	defer f.Close()
	ctx, end := d.job()
	defer end()
	d.staging, err = newRestoreStage(filepath.Dir(d.path))
	if err != nil {
		return out, err
	}
	out, err = chat.Restore(ctx, d.staging, password, f, d.progress())
	if err != nil {
		if cleanupErr := d.discardRestore(); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}
	return out, err
}
func (d *Desktop) FinishRestore(accept bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !accept {
		return d.discardRestore()
	}
	if d.portable || d.staging == "" {
		return errors.New("review a backup first")
	}
	if _, err := os.Lstat(d.path); !errors.Is(err, os.ErrNotExist) {
		return errors.New("vault already exists")
	}
	if err := vault.PublishVault(d.staging, d.path); err != nil {
		return err
	}
	// Publication succeeded. A cleanup warning must not suggest retrying it.
	_ = d.discardRestore()
	d.startRestore = false
	return nil
}
