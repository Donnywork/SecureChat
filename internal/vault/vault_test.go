package vault

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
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

func TestSaveSelected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.pqbackup")
	write := func(w io.Writer) error {
		_, err := io.WriteString(w, "new backup")
		return err
	}
	// Another profile publishes first while our backup is still streaming.
	err := SaveSelected(path, nil, func(w io.Writer) error {
		if err := SaveSelected(path, nil, func(other io.Writer) error {
			_, err := io.WriteString(other, "first")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return write(w)
	})
	check := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("backup = %q, want %q, err = %v", got, want, err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatalf("unexpected pending files: %v, %v", entries, err)
		}
	}
	if err == nil {
		t.Fatal("overwrote a new file")
	}
	check("first")
	selectFile := func() os.FileInfo {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	selected := selectFile()
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveSelected(path, selected, write); err == nil {
		t.Fatal("overwrote a modified file")
	}
	check("changed")
	selected = selectFile()
	if err := SaveSelected(path, selected, write); err != nil {
		t.Fatal(err)
	}
	check("new backup")

	// Both replacements were approved for the same file before either
	// writer started. Synchronize just before publication.
	selected = selectFile()
	var ready sync.WaitGroup
	ready.Add(2)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- SaveSelected(path, selected, func(w io.Writer) error {
				err := write(w)
				ready.Done()
				ready.Wait()
				return err
			})
		}()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("expected exactly one replacement, got %v, %v", first, second)
	}
	check("new backup")
}
