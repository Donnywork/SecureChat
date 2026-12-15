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
	path           string
	dataRoot       string      // Exclude all profiles from user-selected export destinations.
	exchangeDir    string      // Shared destination for explicitly exported public identities.
	identityFolder string      // Last folder the user selected in the native folder chooser.
	backupPath     string      // Backup destination selected for the current session.
	backupFile     os.FileInfo // Existing file the user selected for replacement, if any.
	review         *backupReview
	pickFolder     func(title, directory string) (string, error)
	pickFiles      func(title string) ([]string, error)
	saveDialog     func(title, filename string) (string, error)
	pickFile       func(title string) (string, error)
	copyText       func(string) bool
	emit           func(string, ...any) bool
	session        *chat.Chat
	active         string
	last           time.Time
	minutes        int
	pending        []approval
	staging        string
	jobMu          sync.Mutex
	cancel         context.CancelFunc
}
type backupReview struct {
	selection chat.Selection
	changes   int64
}
type approval struct {
	Candidate chat.Contact `json:"candidate"`
	Token     string       `json:"token"`
	bundle    []byte
	blobs     []string
	bytes     int64
}
type View struct {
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
}

var errLocked = errors.New("unlock your vault first")

func (d *Desktop) start(ctx context.Context) {
	d.ctx = ctx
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
	d.backupPath = ""
	d.backupFile = nil
	d.review = nil
	d.pending = nil
	if d.staging != "" {
		os.RemoveAll(d.staging)
		d.staging = ""
	}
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
	d.session = c
	d.last = time.Now()
	d.pending = nil
	return nil
}
func (d *Desktop) State() (View, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v := View{Phase: "locked", Theme: "light", Minutes: d.minutes}
	if d.session == nil {
		if _, err := os.Stat(d.path); errors.Is(err, os.ErrNotExist) {
			v.Phase = "new"
		}
		return v, nil
	}
	c := d.session
	v.Phase = "open"
	v.BackupReviewed = d.review != nil && d.review.changes == c.Vault.DB.TotalChanges()
	v.Active = d.active
	v.Self = c.Self
	var err error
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
	return d.with(func(c *chat.Chat) error {
		if !vault.ValidID(id) {
			return errors.New("invalid conversation")
		}
		d.active = id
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
func (d *Desktop) Password(old, next, confirm string) error {
	return d.with(func(c *chat.Chat) error {
		if next != confirm || len(next) < 10 {
			return errors.New("confirm a new password of at least 10 characters")
		}
		return c.Vault.ChangePassword(old, next)
	})
}
func (d *Desktop) Settings(minutes int, theme string) error {
	return d.with(func(c *chat.Chat) error {
		if minutes < 0 || minutes > 240 || (theme != "light" && theme != "dark") {
			return errors.New("invalid settings")
		}
		err := c.Vault.DB.Exec("INSERT OR REPLACE INTO settings VALUES ('minutes',?),('theme',?)", strconv.Itoa(minutes), theme)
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
func (d *Desktop) Estimate(s chat.Selection) (chat.Summary, error) {
	var out chat.Summary
	err := d.with(func(c *chat.Chat) error {
		d.review = nil
		var err error
		out, err = c.Estimate(s)
		if err == nil {
			s.Conversations = slices.Clone(s.Conversations)
			d.review = &backupReview{s, c.Vault.DB.TotalChanges()}
		}
		return err
	})
	return out, err
}
func (d *Desktop) ChooseBackupDestination() (string, error) {
	var destination string
	err := d.with(func(_ *chat.Chat) error {
		path, err := d.savePath("Choose backup save location", "backup-"+time.Now().Format("2006-01-02")+".pqbackup")
		if err != nil {
			return err
		}
		if _, err := exportDirectory(d.dataRoot, path); err != nil {
			return err
		}
		// Capture the file ID now. Windows path-based stats can defer the
		// identity lookup until os.SameFile is called at publication time.
		f, file, err := openRegularFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if f != nil {
			f.Close()
		}
		d.backupPath = path
		d.backupFile = file
		destination = path
		return nil
	})
	return destination, err
}

func (d *Desktop) Backup(password string, s chat.Selection, destination string) error {
	return d.with(func(c *chat.Chat) error {
		if destination == "" || destination != d.backupPath {
			return errors.New("choose a backup save location first")
		}
		// Hold the session mutex from this check through the snapshot. A drop
		// can change the vault while the user reviews the selected contents.
		if d.review == nil || d.review.changes != c.Vault.DB.TotalChanges() || !reflect.DeepEqual(d.review.selection, s) {
			d.review = nil
			return errors.New("review the current backup selection before saving")
		}
		dir, err := exportDirectory(d.dataRoot, destination)
		if err != nil {
			return err
		}
		ctx, end := d.job()
		defer end()
		if err := vault.SaveSelected(filepath.Join(dir, filepath.Base(destination)), d.backupFile, func(w io.Writer) error {
			return c.Backup(ctx, password, s, w, d.progress())
		}); err != nil {
			return err
		}
		d.backupPath = ""
		d.backupFile = nil
		d.review = nil
		return nil
	})
}
func (d *Desktop) ReviewRestore(password string) (chat.Summary, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out chat.Summary
	if _, err := os.Lstat(d.path); !errors.Is(err, os.ErrNotExist) {
		return out, errors.New("restore requires a new vault")
	}
	d.closeSession()
	file, err := d.pickFile("Open encrypted backup")
	if err != nil || file == "" {
		return out, err
	}
	f, err := os.Open(file)
	if err != nil {
		return out, err
	}
	defer f.Close()
	ctx, end := d.job()
	defer end()
	d.staging = filepath.Join(filepath.Dir(d.path), ".restore-"+vault.RandomID())
	out, err = chat.Restore(ctx, d.staging, password, f, d.progress())
	if err != nil {
		d.closeSession()
	}
	return out, err
}
func (d *Desktop) FinishRestore(accept bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !accept {
		d.closeSession()
		return nil
	}
	if d.staging == "" {
		return errors.New("review a backup first")
	}
	if _, err := os.Lstat(d.path); !errors.Is(err, os.ErrNotExist) {
		return errors.New("vault already exists")
	}
	if err := vault.PublishVault(d.staging, d.path); err != nil {
		return err
	}
	d.staging = ""
	return nil
}
