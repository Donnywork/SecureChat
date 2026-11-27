// Package crypto implements the fixed exchange profile. A verified signer is
// a candidate identity until the application checks its bundle and local pins.
package crypto

/*
#cgo CFLAGS: -I${SRCDIR}/../../build/native/include
#cgo LDFLAGS: ${SRCDIR}/../../build/native/lib/libcrypto.a
#cgo windows LDFLAGS: -lws2_32 -lcrypt32 -lgdi32 -ladvapi32 -luser32 -lbcrypt
#include "bridge.h"
static void release(pq_buf b) { OPENSSL_clear_free(b.p, b.n > 0 ? (size_t)b.n : 0); }
*/
import "C"

import (
	"encoding/hex"
	"errors"
	"unsafe"
)

type Keys struct{ SignCert, KEMCert, SignKey, KEMKey []byte }

var (
	ErrCertificate = errors.New("invalid identity certificate profile or chain")
	ErrProfile     = errors.New("unsupported CMS profile or size")
	ErrSignature   = errors.New("signature verification failed")
	ErrDecrypt     = errors.New("message authentication or recipient check failed")
)

func buf(b []byte) C.pq_buf {
	return C.pq_buf{p: (*C.uchar)(unsafe.Pointer(unsafe.SliceData(b))), n: C.int(len(b))}
}
func copyOut(b C.pq_buf) []byte { return C.GoBytes(unsafe.Pointer(b.p), b.n) }

func Generate() (Keys, error) {
	var id C.pq_identity
	ok := C.pq_generate(&id)
	defer C.release(id.sign)
	defer C.release(id.kem)
	defer C.release(id.sign_key)
	defer C.release(id.kem_key)
	if ok != 1 {
		return Keys{}, errors.New("identity generation failed")
	}
	return Keys{copyOut(id.sign), copyOut(id.kem), copyOut(id.sign_key), copyOut(id.kem_key)}, nil
}

func Validate(sign, kem []byte) (string, string, error) {
	return validate(sign, kem, 0)
}

func ValidateArchived(sign, kem []byte) (string, string, error) { return validate(sign, kem, 1) }

func validate(sign, kem []byte, archived C.int) (string, string, error) {
	var a, b [32]byte
	if len(sign) == 0 || len(kem) == 0 || len(sign) > maxCert || len(kem) > maxCert || C.pq_validate(buf(sign), buf(kem), buf(a[:]).p, buf(b[:]).p, archived) != 1 {
		return "", "", ErrCertificate
	}
	return hex.EncodeToString(a[:]), hex.EncodeToString(b[:]), nil
}

func Sign(cert, key, data []byte) ([]byte, error) {
	if len(data) > MaxPackage || len(cert) > maxCert || len(key) > maxCert {
		return nil, ErrProfile
	}
	var out C.pq_buf
	ok := C.pq_sign(buf(cert), buf(key), buf(data), &out)
	defer C.release(out)
	if ok != 1 {
		return nil, errors.New("signing failed")
	}
	result := copyOut(out)
	if !signedProfile(result) {
		clear(result)
		return nil, ErrProfile
	}
	return result, nil
}

func Verify(data []byte) (content, signer []byte, err error) {
	return verify(data, 0)
}
func VerifyArchived(data []byte) (content, signer []byte, err error) { return verify(data, 1) }
func KeyMatches(cert, priv []byte) bool {
	return len(cert) <= maxCert && len(priv) <= maxCert && C.pq_key_matches(buf(cert), buf(priv)) == 1
}
func verify(data []byte, archived C.int) (content, signer []byte, err error) {
	if !signedProfile(data) {
		return nil, nil, ErrProfile
	}
	var out, cert C.pq_buf
	ok := C.pq_verify(buf(data), &out, &cert, archived)
	defer C.release(out)
	defer C.release(cert)
	if ok != 1 {
		return nil, nil, ErrSignature
	}
	return copyOut(out), copyOut(cert), nil
}

func Encrypt(cert, signed []byte) ([]byte, error) {
	if len(cert) > maxCert || !signedProfile(signed) {
		return nil, ErrProfile
	}
	var out C.pq_buf
	ok := C.pq_encrypt(buf(cert), buf(signed), &out)
	defer C.release(out)
	if ok != 1 {
		return nil, errors.New("encryption failed")
	}
	result := copyOut(out)
	if !InspectEnvelope(result) {
		return nil, ErrProfile
	}
	return result, nil
}

func Seal(sender Keys, recipient, payload []byte) ([]byte, error) {
	signed, err := Sign(sender.SignCert, sender.SignKey, payload)
	if err != nil {
		return nil, err
	}
	defer clear(signed)
	return Encrypt(recipient, signed)
}

func Open(recipient Keys, envelope []byte) (content, signer []byte, err error) {
	if len(recipient.KEMKey) > maxCert || len(recipient.KEMCert) > maxCert || !InspectEnvelope(envelope) {
		return nil, nil, ErrProfile
	}
	var out C.pq_buf
	ok := C.pq_decrypt(buf(recipient.KEMCert), buf(recipient.KEMKey), buf(envelope), &out)
	defer C.release(out)
	if ok != 1 {
		return nil, nil, ErrDecrypt
	}
	return Verify(unsafe.Slice((*byte)(unsafe.Pointer(out.p)), int(out.n)))
}
