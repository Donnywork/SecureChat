package crypto

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExchange(t *testing.T) {
	alice, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	bob, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	fp, _, err := Validate(alice.SignCert, alice.KEMCert)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = Validate(alice.SignCert, bob.KEMCert); err == nil {
		t.Fatal("accepted another identity's KEM key")
	}
	text := []byte{0, '\r', '\n', 0xff}
	env, err := Seal(alice, bob.KEMCert, text)
	if err != nil {
		t.Fatal(err)
	}
	got, cert, err := Open(bob, env)
	if err != nil || !bytes.Equal(cert, alice.SignCert) || !bytes.Equal(text, got) {
		t.Fatalf("round trip: %v", err)
	}
	if got, _, err = Open(alice, env); err == nil || got != nil {
		t.Fatal("wrong recipient produced plaintext")
	}
	tag := bytes.Clone(env)
	tag[len(tag)-1] ^= 1
	if got, _, err = Open(bob, tag); err == nil || got != nil {
		t.Fatal("invalid tag produced plaintext")
	}
	if _, err = Sign(alice.SignCert, bob.SignKey, text); err == nil {
		t.Fatal("accepted mismatched signing key")
	}
	signed, err := Sign(alice.SignCert, alice.SignKey, text)
	if err != nil {
		t.Fatal(err)
	}
	signed[len(signed)-1] ^= 1
	if got, _, err = Verify(signed); err == nil || got != nil {
		t.Fatal("invalid signature produced plaintext")
	}
	weak := bytes.Replace(env, []byte{0x60, 0x86, 0x48, 1, 0x65, 3, 4, 1, 46}, []byte{0x60, 0x86, 0x48, 1, 0x65, 3, 4, 1, 6}, 1)
	if InspectEnvelope(weak) || InspectEnvelope(append(bytes.Clone(env), 0)) || InspectEnvelope(env[:len(env)-1]) {
		t.Fatal("accepted malformed or off-profile envelope")
	}

	cli, err := filepath.Abs("../../build/native/bin/openssl")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(input []byte, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(cli, args...)
		cmd.Dir = dir
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("openssl %s: %v %s", args[0], err, &stderr)
		}
		return out
	}
	for name, pair := range map[string]struct {
		kind string
		data []byte
	}{"sign.pem": {"CERTIFICATE", alice.SignCert}, "kem.pem": {"CERTIFICATE", bob.KEMCert}, "sign.key": {"PRIVATE KEY", alice.SignKey}, "kem.key": {"PRIVATE KEY", bob.KEMKey}} {
		write(name, pem.EncodeToMemory(&pem.Block{Type: pair.kind, Bytes: pair.data}))
	}
	cliSigned := run(env, "cms", "-decrypt", "-binary", "-inform", "DER", "-recip", "kem.pem", "-inkey", "kem.key")
	verified := run(cliSigned, "cms", "-verify", "-binary", "-inform", "DER", "-nointern", "-certfile", "sign.pem", "-CAfile", "sign.pem", "-no-CApath", "-no-CAstore")
	if !bytes.Equal(text, verified) {
		t.Fatal("CLI verify")
	}
	spki := run(run(nil, "x509", "-in", "sign.pem", "-pubkey", "-noout"), "pkey", "-pubin", "-outform", "DER")
	sum := sha256.Sum256(spki)
	if fp != hex.EncodeToString(sum[:]) {
		t.Fatal("SPKI fingerprint disagrees with CLI")
	}
	cliSigned = run(text, "cms", "-sign", "-binary", "-nodetach", "-nosmimecap", "-md", "sha512", "-signer", "sign.pem", "-inkey", "sign.key", "-outform", "DER")
	env = run(cliSigned, "cms", "-encrypt", "-binary", "-aes-256-gcm", "-wrap", "aes-256-wrap", "-keyid", "-recip", "kem.pem", "-recip_kdf", "HKDF-SHA256", "-outform", "DER")
	got, cert, err = Open(bob, env)
	if err != nil || !bytes.Equal(text, got) || !bytes.Equal(cert, alice.SignCert) {
		t.Fatalf("CLI to native: %v", err)
	}
}

func FuzzProfile(f *testing.F) {
	k, err := Generate()
	if err != nil {
		f.Fatal(err)
	}
	signed, err := Sign(k.SignCert, k.SignKey, []byte("content"))
	if err != nil {
		f.Fatal(err)
	}
	envelope, err := Encrypt(k.KEMCert, signed)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(signed)
	f.Add(envelope)
	f.Fuzz(func(t *testing.T, b []byte) { InspectEnvelope(b); signedProfile(b) })
}
