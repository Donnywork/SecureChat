#!/bin/sh
# Build only from the release archive whose digest was reviewed for this tree.
set -eu
cd "$(dirname "$0")/.."
root=$PWD/build
version=4.1.0
sha=50c17baf54cb008f6ce42d50deb4b28050a1aad711636cabd4b241c7e90cc2fd
name=openssl-$version
archive=$root/downloads/$name.tar.gz
mkdir -p "$root/downloads"
if [ ! -f "$archive" ]; then
    curl --fail --location --retry 3 "https://github.com/openssl/openssl/releases/download/$name/$name.tar.gz" -o "$archive.part"
    mv "$archive.part" "$archive"
fi
printf '%s  %s\n' "$sha" "$archive" | shasum -a 256 -c -
source=$root/$name-sc1
recipe=$(cat scripts/openssl-fixes.lock scripts/build-openssl.sh | shasum -a 256 | cut -d ' ' -f 1)
stage=$(mktemp -d "$root/openssl-src.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
if [ ! -f "$source/.recipe" ] || [ "$(cat "$source/.recipe")" != "$recipe" ]; then
    tar -xzf "$archive" -C "$stage"
    mkdir -p "$root/downloads/openssl-fixes"
    while read -r advisory commit digest; do
        fix=$root/downloads/openssl-fixes/$commit
        if [ ! -f "$fix" ]; then
            curl -fL --retry 3 "https://github.com/openssl/openssl/commit/$commit.diff" -o "$fix.part"
            mv "$fix.part" "$fix"
        fi
        printf '%s  %s\n' "$digest" "$fix" | shasum -a 256 -c -
        # The QUIC API integration test in the 124709 fix depends on an
        # unreleased test harness. Apply all implementation and unit-test hunks.
        awk '/^diff --git / { include = ($3 != "a/test/quicapitest.c") } include' "$fix" >"$stage/fix.diff"
        (cd "$stage/$name" && patch --batch -F 0 -p1 <"$stage/fix.diff")
    done < scripts/openssl-fixes.lock
    printf '%s\n' "$recipe" >"$stage/$name/.recipe"
    if [ -d "$source" ]; then mv "$source" "$stage/previous-build"; fi
    mv "$stage/$name" "$source"
fi
cd "$source"
case "$(uname -s)-$(uname -m)" in
    Darwin-arm64) target=darwin64-arm64-cc ;;
    Darwin-x86_64) target=darwin64-x86_64-cc ;;
    Linux-x86_64) target=linux-x86_64 ;;
    Linux-aarch64) target=linux-aarch64 ;;
    MINGW*-x86_64|MSYS*-x86_64) target=mingw64 ;;
    *) echo 'Unsupported build host' >&2; exit 1 ;;
esac
# OpenSSL compiles its prefix into libcrypto. Keep local staging paths separate.
prefix=/opt/secure-chat
./Configure "$target" --prefix="$prefix" --libdir=lib no-shared no-module no-dso no-legacy no-autoload-config
make -j"${JOBS:-8}"
make install_sw DESTDIR="$stage/install"
mkdir -p "$root/native"
cp -R "$stage/install$prefix/." "$root/native/"
