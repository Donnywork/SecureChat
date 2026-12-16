package vault

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tink-crypto/tink-go/v2/streamingaead/subtle"
	"securechat/internal/profilelock"
	"securechat/internal/storage"
)

// All operations on a vault run under the owning service's session lock.
type Vault struct {
	Dir    string
	DB     *storage.DB
	master []byte
	lock   *os.File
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
	key := derived(master, "database")
	defer clear(key)
	db, err := storage.Open(filepath.Join(v.Dir, "history"), key, create)
	if err != nil {
		return err
	}
	v.DB = db
	v.master = append([]byte(nil), master...)
	return nil
}
func (v *Vault) Close() {
	if v.DB != nil {
		v.DB.Close()
		v.DB = nil
	}
	clear(v.master)
	v.master = nil
	if v.lock != nil {
		v.lock.Close()
		v.lock = nil
	}
}
func (v *Vault) ChangePassword(old, next string) error {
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

// BlobSize reads only the stored length. Backup review never decrypts file contents for sizing.
func (v *Vault) BlobSize(id string) (int64, error) {
	n, err := v.StoredBlobSize(id)
	if err != nil {
		return 0, err
	}
	if n < StreamSize(0) || n > StreamSize(MaxAttachment+(8<<20)) {
		return 0, errors.New("invalid stored file size")
	}
	segments := (n + streamSegment - 1) / streamSegment
	plain := n - streamHeader - segments*streamTag
	if StreamSize(plain) != n {
		return 0, errors.New("invalid stored file segment")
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
	if !ValidID(id) {
		return 0, errors.New("invalid attachment identifier")
	}
	a, err := v.blobCipher()
	if err != nil {
		return 0, err
	}
	var n int64
	err = Atomic(filepath.Join(v.Dir, "files", id), func(w io.Writer) error {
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
	if !ValidID(id) {
		return 0, errors.New("invalid attachment identifier")
	}
	info, err := os.Lstat(filepath.Join(v.Dir, "files", id))
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("expected a regular attachment file")
	}
	return info.Size(), nil
}

func (v *Vault) ReadBlob(id string, w io.Writer) error {
	if !ValidID(id) {
		return errors.New("invalid attachment identifier")
	}
	a, err := v.blobCipher()
	if err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(v.Dir, "files", id))
	if err != nil {
		return err
	}
	defer f.Close()
	r, err := a.NewDecryptingReader(f, []byte(id))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}
func ValidID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' || s[14] != '4' || !strings.ContainsRune("89ab", rune(s[19])) {
		return false
	}
	p := strings.ReplaceAll(s, "-", "")
	_, err := hex.DecodeString(p)
	return err == nil && len(p) == 32 && p == strings.ToLower(p)
}
