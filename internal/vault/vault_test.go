package vault

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"securechat/internal/profilelock"
)

func TestCleanupRequiresOwnership(t *testing.T) {
	v, err := Create(filepath.Join(t.TempDir(), "vault"), "test password", func(*Vault) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if lock, err := profilelock.AcquireAttachments(v.files); !errors.Is(err, profilelock.ErrInUse) {
		if lock != nil {
			lock.Close()
		}
		t.Fatal("a second vault could lock the same files", err)
	}
	unused, _, err := v.PutBlob(bytes.NewBufferString("unused"))
	if err != nil {
		t.Fatal(err)
	}
	unknown := RandomID()
	if err := v.files.WriteFile(unknown, make([]byte, 128), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.CollectUnusedFiles(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := v.files.Stat(unknown); err != nil {
		t.Fatal("deleted an unauthenticated file", err)
	}
	if _, err := v.files.Stat(unused); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed to collect an unused blob", err)
	}
	// Replace a successfully authenticated file with one of the same size
	// and timestamp before the final cleanup step.
	id, _, err := v.PutBlob(bytes.NewBufferString("original"))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := v.readBlob(id, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.files.Rename(id, "original"); err != nil {
		t.Fatal(err)
	}
	if err := v.files.WriteFile(id, make([]byte, opened.Size()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.files.Chtimes(id, opened.ModTime(), opened.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := v.removeUnchangedBlob(id, opened); err != nil {
		t.Fatal(err)
	}
	if _, err := v.files.Stat(id); err != nil {
		t.Fatal("removed a replacement that was never authenticated", err)
	}
}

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
	if other, err := Open(path, "password"); !errors.Is(err, profilelock.ErrInUse) {
		if other != nil {
			other.Close()
		}
		t.Fatal("expected an exclusive vault lock", err)
	}
	if err = v.DB.Exec("INSERT INTO entries VALUES (?)", marker); err != nil {
		t.Fatal(err)
	}
	id, _, err := v.PutBlob(bytes.NewReader(marker))
	if err != nil {
		t.Fatal(err)
	}
	reader, writer := io.Pipe()
	reader.Close()
	if err := v.ReadBlob(id, writer); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("lost destination error", err)
	}
	writer.Close()
	if _, err := v.BlobSize(id); err != nil {
		t.Fatal("output failure marked an intact file damaged", err)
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
	err := SaveSelected(t.Context(), path, nil, nil, func(w io.Writer) error {
		if err := SaveSelected(t.Context(), path, nil, nil, func(other io.Writer) error {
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
	if err := SaveSelected(t.Context(), path, nil, selected, write); err == nil {
		t.Fatal("overwrote a modified file")
	}
	check("changed")
	selected = selectFile()
	if err := SaveSelected(t.Context(), path, nil, selected, write); err != nil {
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
			results <- SaveSelected(t.Context(), path, nil, selected, func(w io.Writer) error {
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

func TestSaveSelectedCancelBeforeCommit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	var selected os.FileInfo
	for _, exists := range []bool{false, true} {
		if exists {
			if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			selected, err = os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		err := SaveSelected(ctx, path, nil, selected, func(w io.Writer) error {
			_, err := io.WriteString(w, "new")
			cancel()
			return err
		})
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("commit returned %v after cancellation", err)
		}
		b, err := os.ReadFile(path)
		if exists && (err != nil || string(b) != "keep") || !exists && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancelled save changed destination: %q %v", b, err)
		}
	}
}

func TestMovedFolderDuringSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "selected")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	err := SaveSelected(t.Context(), filepath.Join(dir, "out"), nil, nil, func(w io.Writer) error {
		if err := os.Rename(dir, dir+".old"); err != nil {
			if errors.Is(err, os.ErrPermission) || runtime.GOOS == "windows" {
				t.Skip("open folder cannot be moved on this system")
			}
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		_, err := io.WriteString(w, "sample")
		return err
	})
	if err == nil {
		t.Fatal("published in a replaced directory")
	}
	for _, folder := range []string{dir, dir + ".old"} {
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
			t.Fatal("unexpected output", entries, err)
		}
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
