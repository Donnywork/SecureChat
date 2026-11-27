#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build/packages
python3 - <<'PY'
from pathlib import Path

binary = Path('build/secure-chat').read_bytes()
for directory in (Path.cwd(), Path.home()):
    for prefix in {str(directory), directory.as_posix()}:
        if any((prefix + sep).encode(codec) in binary for sep in ('/', '\\') for codec in ('utf-8', 'utf-16-le')):
            raise SystemExit('executable contains a local build path')
PY
stage=$(mktemp -d build/package.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT
python3 scripts/notices.py "$stage/notices"
case "$(uname -s)" in
 Darwin)
    app="$stage/image/Secure Chat.app"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    cp packaging/Info.plist "$app/Contents/"
    cp build/secure-chat "$app/Contents/MacOS/"
    mv "$stage/notices" "$app/Contents/Resources/"
    codesign --force --sign "${MAC_SIGN_ID:--}" --options runtime "$app"
    codesign --verify --deep --strict "$app"
    artifact="SecureChat-macos-$(uname -m).dmg"
    hdiutil create -ov -format UDZO -volname 'Secure Chat' -srcfolder "$stage/image" "build/packages/$artifact"
    hdiutil verify "build/packages/$artifact"
    ;;
 Linux)
    dest=$stage/debian; arch=$(dpkg --print-architecture)
    mkdir -p "$dest/DEBIAN" "$dest/usr/bin" "$dest/usr/share/applications" "$dest/usr/share/doc/secure-chat"
    cp build/secure-chat "$dest/usr/bin/"
    cp packaging/secure-chat.desktop "$dest/usr/share/applications/"
    mv "$stage/notices" "$dest/usr/share/doc/secure-chat/"
    cat >"$dest/DEBIAN/control" <<EOF
Package: secure-chat
Version: 0.1.0
Architecture: $arch
Maintainer: Secure Chat project
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Description: Offline signed and encrypted desktop messaging
EOF
    artifact="secure-chat_0.1.0_$arch.deb"
    dpkg-deb --root-owner-group --build "$dest" "build/packages/$artifact"
    ;;
 MINGW*|MSYS*)
    SC_PACKAGE_STAGE="${stage##*/}" makensis packaging/windows.nsi
    artifact=SecureChat-windows-x64.exe
    ;;
 *) exit 1 ;;
esac
(cd build/packages && shasum -a 256 "$artifact" >"$artifact.sha256" && cat "$artifact.sha256")
