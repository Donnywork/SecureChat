#!/bin/sh
# Interoperability probe with disposable keys and synthetic binary content.
set -eu
# Keep MSYS2 from rewriting OpenSSL's /CN=... test subjects as local paths.
export MSYS2_ARG_CONV_EXCL="/CN=${MSYS2_ARG_CONV_EXCL:+;$MSYS2_ARG_CONV_EXCL}"
umask 077
cd "$(dirname "$0")/.."
ssl=${OPENSSL_BIN:-$PWD/build/native/bin/openssl}
dir=$(mktemp -d "${TMPDIR:-/tmp}/pqchat-cli.XXXXXXXX")
trap 'rm -rf "$dir"' EXIT
cd "$dir"
export OPENSSL_CONF=/dev/null
# MSYS passes OpenSSL subject names verbatim to the native executable.
export MSYS2_ARG_CONV_EXCL='/CN='
"$ssl" version
cat >sign.cnf <<'EOF'
[req]
distinguished_name=dn
[dn]
[sign]
basicConstraints=critical,CA:TRUE,pathlen:0
keyUsage=critical,digitalSignature,keyCertSign
subjectKeyIdentifier=hash
[kem]
basicConstraints=critical,CA:FALSE
keyUsage=critical,keyEncipherment
subjectKeyIdentifier=hash
authorityKeyIdentifier=keyid:always
EOF
"$ssl" genpkey -algorithm ML-DSA-65 -out sign.key
"$ssl" req -new -x509 -key sign.key -subj /CN=sign -config sign.cnf -extensions sign -out sign.pem
"$ssl" genpkey -algorithm ML-KEM-768 -out kem.key
"$ssl" pkey -in kem.key -pubout -out kem.pub
"$ssl" x509 -new -force_pubkey kem.pub -subj /CN=kem -CA sign.pem -CAkey sign.key \
    -set_serial 42 -extfile sign.cnf -extensions kem -out kem.pem
"$ssl" verify -x509_strict -check_ss_sig -trusted sign.pem kem.pem
if [ "$#" -eq 1 ]; then
    # Sparse synthetic file allows explicit large-file measurements.
    dd if=/dev/zero of=input bs=1048576 count=0 seek="$1" 2>/dev/null
else
    printf '\000\r\n\377\342\230\203\000' >input
fi
"$ssl" cms -sign -binary -nodetach -nosmimecap -md sha512 -in input \
    -signer sign.pem -inkey sign.key -outform DER -out signed
"$ssl" cms -encrypt -binary -in signed -aes-256-gcm -wrap aes-256-wrap \
    -keyid -recip kem.pem -recip_kdf HKDF-SHA256 -outform DER -out encrypted
"$ssl" cms -decrypt -binary -inform DER -in encrypted -recip kem.pem -inkey kem.key -out opened
cmp signed opened
"$ssl" cms -verify -binary -inform DER -in opened -nointern -certfile sign.pem -CAfile sign.pem \
    -no-CApath -no-CAstore -out verified
cmp input verified
if [ "$#" -eq 0 ]; then
    for container in signed encrypted; do
        "$ssl" cms -inform DER -in "$container" -cmsout -print >"$container.txt"
    done
    for oid in 1.2.840.113549.1.7.2 2.16.840.1.101.3.4.3.18 2.16.840.1.101.3.4.2.3; do
        grep -F "($oid)" signed.txt
    done
    for oid in 1.2.840.113549.1.9.16.1.23 1.2.840.113549.1.9.16.13.3 2.16.840.1.101.3.4.4.2 1.2.840.113549.1.9.16.3.28 2.16.840.1.101.3.4.1.45 2.16.840.1.101.3.4.1.46; do
        grep -F "($oid)" encrypted.txt
    done
fi
wc -c input encrypted
echo 'Signed bytes and verified payload match.'
