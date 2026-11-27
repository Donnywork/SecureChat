// Package storage owns a single SQLCipher connection. The vault serializes its
// use, including the lifetime of any transaction.
package storage

/*
#cgo CFLAGS: -I${SRCDIR}/../../build/native/include -DSQLITE_HAS_CODEC
#cgo LDFLAGS: ${SRCDIR}/../../build/native/lib/libsqlcipher.a ${SRCDIR}/../../build/native/lib/libcrypto.a
#cgo linux LDFLAGS: -lm -ldl -lpthread
#cgo windows LDFLAGS: -lws2_32 -lcrypt32 -lgdi32 -ladvapi32 -luser32 -lbcrypt
#include <sqlite3.h>
#include <stdlib.h>
static int bind_text(sqlite3_stmt *s, int i, const char *p, int n) { return sqlite3_bind_text(s,i,p,n,SQLITE_TRANSIENT); }
static int bind_blob(sqlite3_stmt *s, int i, const void *p, int n) { return sqlite3_bind_blob(s,i,p?p:"",n,SQLITE_TRANSIENT); }
*/
import "C"

import (
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"
)

type DB struct{ handle *C.sqlite3 }

func failure(code C.int) error { return fmt.Errorf("encrypted database error %d", int(code)) }

func Open(path string, key []byte, create bool) (*DB, error) {
	if len(key) != 32 {
		return nil, errors.New("invalid database key length")
	}
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_NOFOLLOW)
	if create {
		flags |= C.SQLITE_OPEN_CREATE
	}
	// macOS TMPDIR starts at /var, a symlink to /private/var. Resolve the
	// vault's directory while still rejecting a symlink at the database file.
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	name := C.CString(filepath.Join(dir, filepath.Base(path)))
	defer C.free(unsafe.Pointer(name))
	d := new(DB)
	if rc := C.sqlite3_open_v2(name, &d.handle, flags, nil); rc != C.SQLITE_OK {
		d.Close()
		return nil, failure(rc)
	}
	raw := make([]byte, 67)
	copy(raw, "x'")
	hex.Encode(raw[2:], key)
	raw[66] = '\''
	rc := C.sqlite3_key(d.handle, unsafe.Pointer(&raw[0]), C.int(len(raw)))
	clear(raw)
	if rc != C.SQLITE_OK {
		d.Close()
		return nil, failure(rc)
	}
	for _, query := range []string{"PRAGMA cipher_version", "SELECT count(*) FROM sqlite_schema", "PRAGMA foreign_keys=ON", "PRAGMA trusted_schema=OFF", "PRAGMA synchronous=FULL", "PRAGMA fullfsync=ON", "PRAGMA temp_store=MEMORY"} {
		rows, err := d.Query(query)
		if err != nil {
			d.Close()
			return nil, err
		}
		if query == "PRAGMA cipher_version" && (len(rows) != 1 || !strings.HasPrefix(string(rows[0][0]), "4.20.0 ")) {
			d.Close()
			return nil, errors.New("unexpected SQLCipher version")
		}
	}
	return d, nil
}

func (d *DB) Close() {
	if d.handle != nil {
		C.sqlite3_close_v2(d.handle)
		d.handle = nil
	}
}

// Query copies each column's SQLite byte representation before stepping. User
// data is bound separately. Callers supply static, single-statement SQL.
func (d *DB) Query(sql string, args ...any) ([][][]byte, error) {
	if d.handle == nil {
		return nil, errors.New("database closed")
	}
	q := C.CString(sql)
	defer C.free(unsafe.Pointer(q))
	var st *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(d.handle, q, -1, &st, nil); rc != C.SQLITE_OK {
		return nil, failure(rc)
	}
	defer C.sqlite3_finalize(st)
	if int(C.sqlite3_bind_parameter_count(st)) != len(args) {
		return nil, errors.New("invalid parameter count")
	}
	for i, arg := range args {
		pos := C.int(i + 1)
		var rc C.int
		switch v := arg.(type) {
		case string:
			s := C.CString(v)
			rc = C.bind_text(st, pos, s, C.int(len(v)))
			C.free(unsafe.Pointer(s))
		case []byte:
			rc = C.bind_blob(st, pos, unsafe.Pointer(unsafe.SliceData(v)), C.int(len(v)))
		case int64:
			rc = C.sqlite3_bind_int64(st, pos, C.sqlite3_int64(v))
		case nil:
			rc = C.sqlite3_bind_null(st, pos)
		default:
			return nil, errors.New("invalid parameter type")
		}
		if rc != C.SQLITE_OK {
			return nil, failure(rc)
		}
	}
	var rows [][][]byte
	for {
		switch rc := C.sqlite3_step(st); rc {
		case C.SQLITE_DONE:
			return rows, nil
		case C.SQLITE_ROW:
			row := make([][]byte, int(C.sqlite3_column_count(st)))
			for i := range row {
				p := C.sqlite3_column_blob(st, C.int(i))
				n := C.sqlite3_column_bytes(st, C.int(i))
				row[i] = C.GoBytes(p, n)
			}
			rows = append(rows, row)
		default:
			return nil, failure(rc)
		}
	}
}
func (d *DB) Exec(sql string, args ...any) error { _, err := d.Query(sql, args...); return err }
func (d *DB) Transaction(fn func() error) error {
	if err := d.Exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = d.Exec("ROLLBACK")
		}
	}()
	if err := fn(); err != nil {
		return err
	}
	err := d.Exec("COMMIT")
	committed = err == nil
	return err
}
