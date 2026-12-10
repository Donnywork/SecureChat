#!/bin/sh
# Build only from the release archive whose digest was reviewed for this tree.
set -eu
cd "$(dirname "$0")/.."
root=$PWD/build
version=4.1.1
sha=cb6a1080edd2f71fd0cf785d57df479fe67998aa166151f407cb50e50db8fc62
name=openssl-$version
archive=$root/downloads/$name.tar.gz
mkdir -p "$root/downloads"
if [ ! -f "$archive" ]; then
    curl --fail --location --retry 3 "https://github.com/openssl/openssl/releases/download/$name/$name.tar.gz" -o "$archive.part"
    mv "$archive.part" "$archive"
fi
printf '%s  %s\n' "$sha" "$archive" | shasum -a 256 -c -
source=$root/$name
recipe=$({ cat scripts/build-openssl.sh; echo "${MACOSX_DEPLOYMENT_TARGET:-}"; } | shasum -a 256 | cut -d ' ' -f 1)
stage=$(mktemp -d "$root/openssl-src.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
if [ ! -f "$source/.recipe" ] || [ "$(cat "$source/.recipe")" != "$recipe" ]; then
    tar -xzf "$archive" -C "$stage"
    printf '%s\n' "$recipe" >"$stage/$name/.recipe"
    if [ -d "$source" ]; then mv "$source" "$stage/previous-build"; fi
    mv "$stage/$name" "$source"
fi
cd "$source"
case "${MSYSTEM:-$(uname -s)}-$(uname -m)" in
    Darwin-arm64) target=darwin64-arm64-cc ;;
    Darwin-x86_64) target=darwin64-x86_64-cc ;;
    Linux-x86_64) target=linux-x86_64 ;;
    Linux-aarch64) target=linux-aarch64 ;;
    CLANGARM64-*) target=mingwarm64 ;;
    UCRT64-x86_64|MINGW*-x86_64|MSYS*-x86_64) target=mingw64 ;;
    *) echo 'Unsupported build host' >&2; exit 1 ;;
esac
# OpenSSL compiles its prefix into libcrypto. Keep local staging paths separate.
prefix=/opt/secure-chat
./Configure "$target" --prefix="$prefix" --libdir=lib no-shared no-module no-dso no-legacy no-autoload-config
# install_sw builds the libraries and CLI. The upstream test target builds its own test programs.
make -j"${JOBS:-8}" install_sw DESTDIR="$stage/install"
mkdir -p "$root/native"
cp -R "$stage/install$prefix/." "$root/native/"
