package main

import (
	"bytes"
	"testing"
)

func TestBatchBoundaries(t *testing.T) {
	// The index must reject the whole container before import if a later
	// member is missing, a length exceeds the policy, or bytes trail the file.
	member := []byte{0x30, 4, 1, 2, 3, 4}
	beforeLast := append(append([]byte(batchMagic), 2), member...)
	check := func(last []byte, valid bool) {
		t.Helper()
		data := append(bytes.Clone(beforeLast), last...)
		spans, err := batchIndex(bytes.NewReader(data), int64(len(data)))
		if (err == nil) != valid {
			t.Fatalf("unexpected index result %v", err)
		}
		if valid && (len(spans) != 2 || spans[1].offset != int64(len(beforeLast)) || spans[1].size != int64(len(last))) {
			t.Fatal(spans)
		}
	}
	check(member, true)
	check(append([]byte{0x30, 0x81, 0x80}, make([]byte, 128)...), true)
	check(nil, false)
	check(member[:5], false)
	check(append(bytes.Clone(member), 0), false)
	check([]byte{0x30, 0x84, 0xff, 0xff, 0xff, 0xff}, false)
	check([]byte{0x30, 0x80, 1, 2, 0, 0}, false)
}
