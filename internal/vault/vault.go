package vault

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tink-crypto/tink-go/v2/streamingaead/subtle"
	"securechat/internal/profilelock"
	"securechat/internal/storage"
)

// All operations on a vault run under the owning service's session lock.
type Vault struct {
	Dir       string
	DB        *storage.DB
	master    []byte
	lock      *os.File
	files     *os.Root
	filesLock *os.File
	recovery  bool
	damaged   map[string]os.FileInfo // Authentication failures observed in this session.
}

func RandomID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func Create(path, password string, initialize func(*Vault) error) (*Vault, error) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("vault already exists or is inaccessible")
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(parent, ".initializing-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	master := make([]byte, 32)
	rand.Read(master)
	defer clear(master)
	header, err := Wrap(vaultMagic, password, master)
	if err != nil {
		return nil, err
	}
	if err = Atomic(filepath.Join(stage, "bootstrap"), func(w io.Writer) error { _, err := w.Write(header); return err }); err != nil {
		return nil, err
	}
	if err = os.Mkdir(filepath.Join(stage, "files"), 0700); err != nil {
		return nil, err
	}
	v, err := openLocked(stage, func(v *Vault) error { return v.openMaster(master, true) })
	if err != nil {
		return nil, err
	}
	defer v.Close()
	if err = initialize(v); err != nil {
		return nil, err
	}
	v.Close()
	if err = PublishVault(stage, path); err != nil {
		return nil, err
	}
	return openLocked(path, func(v *Vault) error { return v.openMaster(master, false) })
}

func PublishVault(stage, path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return errors.New("destination vault already exists or is inaccessible")
	}
	return publish(stage, path, false)
}
func Open(path, password string) (*Vault, error) {
	return openLocked(path, func(v *Vault) error {
		header, err := readHeader(v.Dir)
		if err != nil {
			return err
		}
		master, err := Unwrap(vaultMagic, password, header)
		if err != nil {
			return err
		}
		defer clear(master)
		return v.openMaster(master, false)
	})
}

// Resolve the directory once so the database, bootstrap and attachments all
// use the path we locked, even if a profile symlink is subsequently changed.
func openLocked(path string, open func(*Vault) error) (*Vault, error) {
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	// Avoid creating a lock file in an unrelated directory if the vault moved.
	if info, err := os.Lstat(filepath.Join(dir, "bootstrap")); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, ErrUnlock
	}
	lock, err := profilelock.AcquireVault(dir)
	if err != nil {
		return nil, err
	}
	v := &Vault{Dir: dir, lock: lock}
	if err := open(v); err != nil {
		v.Close()
		return nil, err
	}
	return v, nil
}
func (v *Vault) openMaster(master []byte, create bool) error {
	if err := v.openFiles(!create); err != nil {
		return err
	}
	key := derived(master, "database")
	defer clear(key)
	path := filepath.Join(v.Dir, "history")
	var err error
	if v.recovery {
		v.DB, err = storage.OpenReadOnly(path, key)
	} else {
		v.DB, err = storage.Open(path, key, create)
	}
	if err != nil {
		return err
	}
	v.master = append([]byte(nil), master...)
	return nil
}

func (v *Vault) Recovery() bool { return v.recovery }

var ErrRecovery = errors.New("the attachment folder is missing, this vault is open for read-only recovery")

func (v *Vault) openFiles(allowRecovery bool) error {
	dir := filepath.Join(v.Dir, "files")
	info, err := os.Lstat(dir)
	// Never recreate a missing folder. The original storage may be offline.
	// A link (including a dangling one), permission error or busy lock is fatal.
	if allowRecovery && errors.Is(err, os.ErrNotExist) {
		v.recovery = true
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the vault requires its own attachment directory, without a link")
	}
	v.files, err = os.OpenRoot(dir)
	if err != nil {
		return err
	}
	current, err := v.files.Stat(".")
	if err != nil || !os.SameFile(info, current) {
		return errors.New("attachment directory changed while opening the vault")
	}
	v.filesLock, err = profilelock.AcquireAttachments(v.files)
	return err
}

// Reclaim only authenticated blobs from this vault. Never delete a file on
// the strength of its name alone, including unrecognized partial files.
func (v *Vault) CollectUnusedFiles(keep map[string]bool) error {
	if v.recovery {
		return nil
	}
	entries, err := fs.ReadDir(v.files.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		id := entry.Name()
		if keep[id] || !ValidID(id) || !entry.Type().IsRegular() {
			continue
		}
		if err := v.RemoveBlob(id); err != nil {
			return err
		}
	}
	return nil
}

func (v *Vault) RemoveBlob(id string) error {
	if v.recovery {
		return ErrRecovery
	}
	if !ValidID(id) {
		return errors.New("invalid attachment identifier")
	}
	opened, err := v.readBlob(id, io.Discard)
	if err != nil {
		// Unrecognized or damaged files may belong to another vault.
		return nil
	}
	return v.removeUnchangedBlob(id, opened)
}

func (v *Vault) removeUnchangedBlob(id string, opened os.FileInfo) error {
	// A sync or restore may have replaced the file during authentication.
	current, err := v.files.Lstat(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !sameBlob(current, opened) {
		return nil
	}
	return v.files.Remove(id)
}

func sameBlob(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (v *Vault) Close() {
	if v.DB != nil {
		v.DB.Close()
		v.DB = nil
	}
	clear(v.master)
	v.master = nil
	v.damaged = nil
	if v.filesLock != nil {
		v.filesLock.Close()
		v.filesLock = nil
	}
	if v.files != nil {
		v.files.Close()
		v.files = nil
	}
	if v.lock != nil {
		v.lock.Close()
		v.lock = nil
	}
}
func (v *Vault) ChangePassword(old, next string) error {
	if v.recovery {
		return ErrRecovery
	}
	if err := v.CheckPassword(old); err != nil {
		return err
	}
	header, err := Wrap(vaultMagic, next, v.master)
	if err != nil {
		return err
	}
	return Atomic(filepath.Join(v.Dir, "bootstrap"), func(w io.Writer) error { _, err := w.Write(header); return err })
}
func (v *Vault) PrivateKeys(data []byte, encrypt bool) ([]byte, error) {
	if len(v.master) != 32 {
		return nil, ErrUnlock
	}
	key := derived(v.master, "private-keys")
	defer clear(key)
	a, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if encrypt {
		return a.Seal(nil, nil, data, nil), nil
	}
	return a.Open(nil, nil, data, nil)
}

const (
	streamSegment = 1 << 20
	streamKeySize = 32
	streamHeader  = 1 + streamKeySize + subtle.AESGCMHKDFNoncePrefixSizeInBytes
	streamTag     = subtle.AESGCMHKDFTagSizeInBytes
)

// StreamSize includes the Tink header and one authentication tag per segment.
func StreamSize(plaintext int64) int64 {
	payload := plaintext + streamHeader
	segments := (payload + streamSegment - streamTag - 1) / (streamSegment - streamTag)
	return payload + segments*streamTag
}

var ErrDamagedBlob = errors.New("stored file is damaged")

// BlobSize uses metadata only. If authentication failed on a previous read,
// remember that result until the file changes or a fresh read succeeds.
func (v *Vault) BlobSize(id string) (int64, error) {
	info, err := v.blobInfo(id)
	if err != nil {
		return 0, err
	}
	if bad := v.damaged[id]; bad != nil && sameBlob(info, bad) {
		return 0, ErrDamagedBlob
	}
	return plainSize(info.Size())
}

func plainSize(n int64) (int64, error) {
	if n < StreamSize(0) || n > StreamSize(MaxAttachment+(8<<20)) {
		return 0, ErrDamagedBlob
	}
	segments := (n + streamSegment - 1) / streamSegment
	plain := n - streamHeader - segments*streamTag
	if StreamSize(plain) != n {
		return 0, ErrDamagedBlob
	}
	return plain, nil
}

func Stream(key []byte) (*subtle.AESGCMHKDF, error) {
	return subtle.NewAESGCMHKDF(key, "SHA256", streamKeySize, streamSegment, 0)
}
func (v *Vault) blobCipher() (*subtle.AESGCMHKDF, error) {
	if len(v.master) != 32 {
		return nil, ErrUnlock
	}
	key := derived(v.master, "attachments")
	return Stream(key)
}

const MaxAttachment = 1 << 30

func (v *Vault) PutBlob(src io.Reader) (string, int64, error) {
	id := RandomID()
	n, err := v.RestoreBlob(id, src)
	return id, n, err
}

func (v *Vault) RestoreBlob(id string, src io.Reader) (int64, error) {
	if v.recovery {
		return 0, ErrRecovery
	}
	if !ValidID(id) {
		return 0, errors.New("invalid attachment identifier")
	}
	a, err := v.blobCipher()
	if err != nil {
		return 0, err
	}
	dir := filepath.Join(v.Dir, "files")
	current, err := os.Lstat(dir)
	opened, statErr := v.files.Stat(".")
	if err != nil || statErr != nil || !current.IsDir() || !os.SameFile(current, opened) {
		return 0, errors.New("attachment directory changed, reopen the vault")
	}
	existing, err := v.files.Lstat(id)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	// Pin creation and cleanup to the same folder throughout a long write.
	// SaveSelected rechecks the destination before publishing the file.
	var n int64
	err = SaveSelected(context.Background(), filepath.Join(dir, id), opened, existing, func(w io.Writer) error {
		ew, err := a.NewEncryptingWriter(w, []byte(id))
		if err != nil {
			return err
		}
		n, err = io.Copy(ew, io.LimitReader(src, MaxAttachment+(8<<20)+1))
		if err != nil {
			return err
		}
		if n > MaxAttachment+(8<<20) {
			return errors.New("file exceeds size limit")
		}
		return ew.Close()
	})
	return n, err
}

// StoredBlobSize checks the file type without assuming the ciphertext is intact.
func (v *Vault) StoredBlobSize(id string) (int64, error) {
	info, err := v.blobInfo(id)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (v *Vault) blobInfo(id string) (os.FileInfo, error) {
	if !ValidID(id) {
		return nil, errors.New("invalid attachment identifier")
	}
	if v.recovery {
		return nil, os.ErrNotExist
	}
	info, err := v.files.Lstat(id)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular attachment file")
	}
	return info, nil
}

// Keep file I/O and destination errors separate from stream authentication
// errors. A cancelled backup or a full disk must never mark a file damaged.
type observedReader struct {
	io.Reader
	err error
}

func (r *observedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

func (v *Vault) ReadBlob(id string, w io.Writer) error {
	_, err := v.readBlob(id, w)
	return err
}

func (v *Vault) readBlob(id string, w io.Writer) (os.FileInfo, error) {
	info, err := v.blobInfo(id)
	if err != nil {
		return nil, err
	}
	if _, err := plainSize(info.Size()); err != nil {
		return nil, err
	}
	a, err := v.blobCipher()
	if err != nil {
		return nil, err
	}
	f, err := v.files.Open(id)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !sameBlob(info, opened) {
		return nil, errors.New("attachment changed while opening it")
	}
	source := &observedReader{Reader: f}
	r, err := a.NewDecryptingReader(source, []byte(id))
	if err == nil {
		plain := &observedReader{Reader: r}
		_, err = io.Copy(w, plain)
		if err == nil {
			delete(v.damaged, id)
			return opened, nil
		}
		if plain.err == nil {
			return nil, err
		}
	}
	if source.err != nil {
		return nil, source.err
	}
	if v.damaged == nil {
		v.damaged = make(map[string]os.FileInfo)
	}
	v.damaged[id] = opened
	return nil, ErrDamagedBlob
}
func ValidID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || s[14] != '4' || !strings.ContainsRune("89ab", rune(s[19])) {
		return false
	}
	p := strings.ReplaceAll(s, "-", "")
	_, err := hex.DecodeString(p)
	return err == nil && len(p) == 32 && p == strings.ToLower(p)
}
