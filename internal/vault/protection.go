package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/argon2"
)

const vaultMagic = "PQVAULT\x01"
const BackupMagic = "PQBACKU\x01"
const HeaderSize = 8 + 16 + 12 + 32 + 16

var ErrUnlock = errors.New("incorrect password or damaged encrypted header")

func derived(master []byte, domain string) []byte {
	k, err := hkdf.Key(sha256.New, master, nil, "securechat/v1/"+domain, 32)
	if err != nil {
		panic(err)
	}
	return k
}
func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Version 1 fixes the KDF costs so a file cannot request a larger allocation.
func passwordKey(password string, salt []byte) []byte {
	p := []byte(password)
	defer clear(p)
	return argon2.IDKey(p, salt, 3, 64*1024, 4, 32)
}
func Wrap(magic, password string, key []byte) ([]byte, error) {
	if len(password) == 0 || len(password) > 1024 || len(key) != 32 || len(magic) != 8 {
		return nil, errors.New("invalid password or key length")
	}
	header := make([]byte, 24, HeaderSize)
	copy(header, magic)
	rand.Read(header[8:])
	k := passwordKey(password, header[8:])
	defer clear(k)
	a, err := gcm(k)
	if err != nil {
		return nil, err
	}
	return a.Seal(header, nil, key, header), nil
}
func Unwrap(magic, password string, header []byte) ([]byte, error) {
	if len(header) != HeaderSize || string(header[:8]) != magic || len(password) == 0 || len(password) > 1024 {
		return nil, ErrUnlock
	}
	k := passwordKey(password, header[8:24])
	defer clear(k)
	a, err := gcm(k)
	if err != nil {
		return nil, err
	}
	key, err := a.Open(nil, nil, header[24:], header[:24])
	if err != nil {
		return nil, ErrUnlock
	}
	return key, nil
}
func Atomic(path string, write func(io.Writer) error) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = write(f); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return publish(f.Name(), path, true)
}
func readHeader(dir string) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, "bootstrap"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, HeaderSize+1))
}

// HasHeader recognizes an existing vault without reading its contents or asking for a password.
func HasHeader(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, "bootstrap"))
	if err != nil || !info.Mode().IsRegular() || info.Size() != HeaderSize {
		return false
	}
	header, err := readHeader(dir)
	return err == nil && len(header) == HeaderSize && string(header[:8]) == vaultMagic
}

func (v *Vault) CheckPassword(password string) error {
	header, err := readHeader(v.Dir)
	if err != nil {
		return err
	}
	master, err := Unwrap(vaultMagic, password, header)
	defer clear(master)
	if err != nil || !bytes.Equal(master, v.master) {
		return ErrUnlock
	}
	return nil
}
