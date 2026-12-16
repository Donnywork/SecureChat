package crypto

import (
	"bytes"
	"encoding/asn1"
	"slices"

	"golang.org/x/crypto/cryptobyte"
	der "golang.org/x/crypto/cryptobyte/asn1"
)

// The public CMS APIs omit getters for several received algorithms. Inspect
// their exact positions in the same DER that the native operation consumes.
const MaxPackage = 1<<30 + 4<<20
const maxCert = 32 << 10
const (
	dataOID   = "1.2.840.113549.1.7.1"
	signedOID = "1.2.840.113549.1.7.2"
	authOID   = "1.2.840.113549.1.9.16.1.23"
	digestOID = "2.16.840.1.101.3.4.2.3"
)

type ExchangeKind int

const (
	UnknownExchange ExchangeKind = iota
	SignedIdentity
	EncryptedMessage
)

// ExchangePrefix reports the CMS type and declared total DER length so the
// importer can apply the appropriate bound before reading the complete file.
// Full CMS validation still follows classification.
func ExchangePrefix(prefix []byte) (ExchangeKind, int64) {
	if len(prefix) < 2 || prefix[0] != byte(der.SEQUENCE) {
		return UnknownExchange, 0
	}
	start := len(prefix)
	length := uint32(prefix[1])
	prefix = prefix[2:]
	if length >= 128 {
		width := int(length & 0x7f)
		// Four length octets cover the largest supported exchange.
		if width == 0 || width > 4 || len(prefix) < width || prefix[0] == 0 {
			return UnknownExchange, 0
		}
		length = 0
		for _, b := range prefix[:width] {
			length = length<<8 | uint32(b)
		}
		if length < 128 {
			return UnknownExchange, 0
		}
		prefix = prefix[width:]
	}
	size := int64(start-len(prefix)) + int64(length)
	fields := cryptobyte.String(prefix[:min(int64(length), int64(len(prefix)))])
	signed := fields
	if oid(&signed, signedOID) {
		return SignedIdentity, size
	}
	if oid(&fields, authOID) {
		return EncryptedMessage, size
	}
	return UnknownExchange, 0
}

func oid(s *cryptobyte.String, allowed ...string) bool {
	var id asn1.ObjectIdentifier
	// All profile OIDs fit in a short-form length. Bound allocation in the decoder.
	return len(*s) >= 2 && (*s)[1] <= 32 && s.ReadASN1ObjectIdentifier(&id) && slices.Contains(allowed, id.String())
}

func integer(s *cryptobyte.String, want int) bool {
	var n int
	return s.ReadASN1Integer(&n) && n == want
}
func algorithm(s *cryptobyte.String, id string) bool {
	var a cryptobyte.String
	return s.ReadASN1(&a, der.SEQUENCE) && oid(&a, id) && a.Empty()
}
func field(s *cryptobyte.String, tag der.Tag, min, max int) bool {
	var b cryptobyte.String
	return s.ReadASN1(&b, tag) && len(b) >= min && len(b) <= max
}
func body(raw []byte, id string) (cryptobyte.String, bool) {
	s := cryptobyte.String(raw)
	var outer, explicit, inner cryptobyte.String
	ok := len(s) <= MaxPackage+2*maxCert && s.ReadASN1(&outer, der.SEQUENCE) && s.Empty() && oid(&outer, id) && outer.ReadASN1(&explicit, 0xa0) && outer.Empty() && explicit.ReadASN1(&inner, der.SEQUENCE) && explicit.Empty()
	return inner, ok
}

func InspectEnvelope(raw []byte) bool {
	a, ok := body(raw, authOID)
	var recipients, other, kem, enc, alg, gcm cryptobyte.String
	return ok && integer(&a, 0) && a.ReadASN1(&recipients, der.SET) && recipients.ReadASN1(&other, 0xa4) && recipients.Empty() &&
		oid(&other, "1.2.840.113549.1.9.16.13.3") && other.ReadASN1(&kem, der.SEQUENCE) && other.Empty() && integer(&kem, 0) &&
		field(&kem, 0x80, 20, 20) && algorithm(&kem, "2.16.840.1.101.3.4.4.2") && field(&kem, der.OCTET_STRING, 1088, 1088) &&
		algorithm(&kem, "1.2.840.113549.1.9.16.3.28") && integer(&kem, 32) && algorithm(&kem, "2.16.840.1.101.3.4.1.45") &&
		field(&kem, der.OCTET_STRING, 40, 40) && kem.Empty() && a.ReadASN1(&enc, der.SEQUENCE) && oid(&enc, dataOID) && enc.ReadASN1(&alg, der.SEQUENCE) &&
		oid(&alg, "2.16.840.1.101.3.4.1.46") && alg.ReadASN1(&gcm, der.SEQUENCE) && alg.Empty() && field(&gcm, der.OCTET_STRING, 12, 12) && integer(&gcm, 16) && gcm.Empty() &&
		field(&enc, 0x80, 1, MaxPackage+maxCert) && enc.Empty() && field(&a, der.OCTET_STRING, 16, 16) && a.Empty()
}

func attributes(s cryptobyte.String) bool {
	var prev, elem cryptobyte.String
	var count int
	for !s.Empty() {
		if count >= 3 || !s.ReadASN1Element(&elem, der.SEQUENCE) || bytes.Compare(prev, elem) >= 0 {
			return false
		}
		prev = elem
		count++
	}
	return count >= 2
}

func signedProfile(raw []byte) bool {
	s, ok := body(raw, signedOID)
	var digests, enc, explicit, certs, signers, si, attrs cryptobyte.String
	return ok && integer(&s, 1) && s.ReadASN1(&digests, der.SET) && algorithm(&digests, digestOID) && digests.Empty() &&
		s.ReadASN1(&enc, der.SEQUENCE) && oid(&enc, dataOID) && enc.ReadASN1(&explicit, 0xa0) && enc.Empty() && field(&explicit, der.OCTET_STRING, 0, MaxPackage) && explicit.Empty() &&
		s.ReadASN1(&certs, 0xa0) && field(&certs, der.SEQUENCE, 1, maxCert) && certs.Empty() && s.ReadASN1(&signers, der.SET) && s.Empty() &&
		signers.ReadASN1(&si, der.SEQUENCE) && signers.Empty() && integer(&si, 1) && field(&si, der.SEQUENCE, 1, 1024) && algorithm(&si, digestOID) &&
		si.ReadASN1(&attrs, 0xa0) && len(attrs) <= 512 && attributes(attrs) && algorithm(&si, "2.16.840.1.101.3.4.3.18") && field(&si, der.OCTET_STRING, 3309, 3309) && si.Empty()
}
