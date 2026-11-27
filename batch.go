package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"securechat/internal/chat"
	pq "securechat/internal/crypto"
)

// Versioned prefix, one byte of count, then the original self-delimiting CMS
// DER envelopes. Export streams ciphertext directly from the vault.
const batchMagic = "PQBATCH1"

func writeMessages(c *chat.Chat, blobs []string, w io.Writer) error {
	if len(blobs) > 1 {
		if _, err := w.Write(append([]byte(batchMagic), byte(len(blobs)))); err != nil {
			return err
		}
	}
	for _, blob := range blobs {
		if err := c.Vault.ReadBlob(blob, w); err != nil {
			return err
		}
	}
	return nil
}

type envelopeSpan struct {
	offset int64
	size   int64
}

func batchIndex(r io.ReaderAt, size int64) ([]envelopeSpan, error) {
	invalid := errors.New("invalid or incomplete message bundle")
	var header [len(batchMagic) + 1]byte
	if _, err := r.ReadAt(header[:], 0); err != nil || string(header[:len(batchMagic)]) != batchMagic {
		return nil, invalid
	}
	count := int(header[len(batchMagic)])
	if count < 1 || count > chat.MaxBatchMessages {
		return nil, invalid
	}
	pos := int64(len(header))
	spans := make([]envelopeSpan, 0, count)
	for range count {
		// CMS envelopes use a definite DER SEQUENCE length (up to 4 octets).
		var tag [6]byte
		if _, err := r.ReadAt(tag[:], pos); err != nil || tag[0] != 0x30 {
			return nil, invalid
		}
		n := int64(tag[1])
		headerLen := int64(2)
		if n >= 128 {
			width := int(n - 128)
			if width < 1 || width > 4 || tag[2] == 0 {
				return nil, invalid
			}
			n = 0
			for _, b := range tag[2 : 2+width] {
				n = n<<8 | int64(b)
			}
			if n < 128 {
				return nil, invalid
			}
			headerLen += int64(width)
		}
		length := headerLen + n
		if length < 6 || length > pq.MaxPackage+65536 || length > size-pos {
			return nil, invalid
		}
		spans = append(spans, envelopeSpan{pos, length})
		pos += length
	}
	if pos != size {
		return nil, invalid
	}
	return spans, nil
}

func (d *Desktop) importMessageBundle(c *chat.Chat, r io.ReaderAt, size int64) (string, error) {
	spans, err := batchIndex(r, size)
	if err != nil {
		return "", err
	}
	counts := map[string]int{}
	var order []string
	for i, span := range spans {
		env := make([]byte, int(span.size))
		_, err := r.ReadAt(env, span.offset)
		var result string
		if err == nil && pq.InspectEnvelope(env) {
			result, err = d.receiveEnvelope(c, env)
		} else {
			err = errors.New("invalid encrypted message")
		}
		if err != nil {
			result = fmt.Sprintf("Message %d: %s", i+1, err)
		}
		if counts[result] == 0 {
			order = append(order, result)
		}
		counts[result]++
	}
	var summary []string
	for _, result := range order {
		summary = append(summary, fmt.Sprintf("%s (%d)", result, counts[result]))
	}
	return strings.Join(summary, "\n"), nil
}
