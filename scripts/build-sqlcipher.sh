#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
root=$PWD/build
name=sqlcipher-4.20.0
archive=$root/downloads/$name.tar.gz
mkdir -p "$root/downloads"
if [ ! -f "$archive" ]; then
    curl --fail --location --retry 3 https://codeload.github.com/sqlcipher/sqlcipher/tar.gz/refs/tags/v4.20.0 -o "$archive.part"
    mv "$archive.part" "$archive"
fi
printf '%s  %s\n' 38705f51b61ac0636a5fd064f9a77fafabc7227b2aa2513f1b14c8bb1102affc "$archive" | shasum -a 256 -c -
tar -xzf "$archive" -C "$root"
cd "$root/$name"
./configure --disable-shared --disable-tcl --with-tempstore=always --disable-load-extension \
    CFLAGS="-O2 -I$root/native/include -DSQLITE_HAS_CODEC -DSQLITE_EXTRA_INIT=sqlcipher_extra_init -DSQLITE_EXTRA_SHUTDOWN=sqlcipher_extra_shutdown" \
    LDFLAGS="$root/native/lib/libcrypto.a"
make -j"${JOBS:-8}" libsqlite3.a
cp sqlite3.h "$root/native/include/"
cp libsqlite3.a "$root/native/lib/libsqlcipher.a"
