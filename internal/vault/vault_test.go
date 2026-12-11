package vault

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault")
	_, err := Create(path, "pass", func(v *Vault) error { return errors.New("interrupted") })
	if err == nil {
		t.Fatal("initialization should fail")
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("interrupted initialization published vault")
	}
	marker := []byte("distinctive secret attachment or message content")
	v, err := Create(path, "password", func(v *Vault) error { return v.DB.Exec("CREATE TABLE entries (body BLOB NOT NULL)") })
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err = v.DB.Exec("INSERT INTO entries VALUES (?)", marker); err != nil {
		t.Fatal(err)
	}
	id, _, err := v.PutBlob(bytes.NewReader(marker))
	if err != nil {
		t.Fatal(err)
	}
	if err = v.ChangePassword("wrong", "next"); err == nil {
		t.Fatal("accepted wrong password")
	}
	before, _ := os.ReadFile(filepath.Join(path, "history"))
	if err = v.ChangePassword("password", "next"); err != nil {
		t.Fatal(err)
	}
	v.Close()
	if _, err = Open(path, "password"); err == nil {
		t.Fatal("accepted old password")
	}
	v, err = Open(path, "next")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	after, _ := os.ReadFile(filepath.Join(path, "history"))
	if !bytes.Equal(before, after) || bytes.Contains(after, marker) || bytes.HasPrefix(after, []byte("SQLite format")) {
		t.Fatal("database encryption or rewrap failed")
	}
	var dst bytes.Buffer
	if err = v.ReadBlob(id, &dst); err != nil || !bytes.Equal(dst.Bytes(), marker) {
		t.Fatal("lost attachment", err)
	}
	file := filepath.Join(path, "files", id)
	data, _ := os.ReadFile(file)
	if bytes.Contains(data, marker) {
		t.Fatal("plaintext blob")
	}
	if err = os.WriteFile(file, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if err = v.ReadBlob(id, io.Discard); err == nil {
		t.Fatal("accepted truncated attachment")
	}
	if err = v.ReadBlob("../bootstrap", io.Discard); err == nil {
		t.Fatal("accepted invalid blob ID")
	}
}
func BenchmarkPasswordKey(b *testing.B) {
	salt := make([]byte, 16)
	for b.Loop() {
		clear(passwordKey("benchmark password", salt))
	}
}

func TestStreamSizeAtSegmentBoundaries(t *testing.T) {
	v, err := Create(filepath.Join(t.TempDir(), "vault"), "test password", func(*Vault) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	first := streamSegment - streamHeader - streamTag
	for _, n := range []int{0, 1, first - 1, first, first + 1, first + streamSegment - streamTag, 2 * streamSegment} {
		id, _, err := v.PutBlob(bytes.NewReader(make([]byte, n)))
		if err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(filepath.Join(v.Dir, "files", id))
		if err != nil {
			t.Fatal(err)
		}
		plain, err := v.BlobSize(id)
		if err != nil || plain != int64(n) || st.Size() != StreamSize(int64(n)) {
			t.Fatalf("plaintext %d, encrypted %d, inferred %d: %v", n, st.Size(), plain, err)
		}
	}
}
