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
if [ ! -f "$root/$name/Configure" ]; then
    tar -xzf "$archive" -C "$root"
fi
cd "$root/$name"
case "$(uname -s)-$(uname -m)" in
    Darwin-arm64) target=darwin64-arm64-cc ;;
    Darwin-x86_64) target=darwin64-x86_64-cc ;;
    Linux-x86_64) target=linux-x86_64 ;;
    Linux-aarch64) target=linux-aarch64 ;;
    MINGW*-x86_64|MSYS*-x86_64) target=mingw64 ;;
    *) echo 'Unsupported build host' >&2; exit 1 ;;
esac
./Configure "$target" --prefix="$root/native" --libdir=lib no-shared no-module no-dso no-legacy no-autoload-config
make -j"${JOBS:-8}"
make install_sw
