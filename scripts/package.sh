#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build/packages
version=$(cat version.txt)
platform=$(go env GOOS)
arch=$(go env GOARCH)
metadata=$(go version -m build/secure-chat)
printf '%s\n' "$metadata" | grep -Eq "[[:space:]]GOOS=$platform$"
printf '%s\n' "$metadata" | grep -Eq "[[:space:]]GOARCH=$arch$"
python3 - <<'PY'
import json
from pathlib import Path
import plistlib
import re

version = Path('version.txt').read_text().strip()
plist = plistlib.loads(Path('packaging/Info.plist').read_bytes())
if not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+', version) or any(value != version for value in (
        plist['CFBundleShortVersionString'], plist['CFBundleVersion'],
        json.loads(Path('frontend/package.json').read_text())['version'],
        json.loads(Path('.release-please-manifest.json').read_text())['.'])):
    raise SystemExit('release versions disagree across package metadata')
binary = Path('build/secure-chat').read_bytes()
for directory in (Path.cwd(), Path.home()):
    for prefix in {str(directory), directory.as_posix()}:
        if any((prefix + sep).encode(codec) in binary for sep in ('/', '\\') for codec in ('utf-8', 'utf-16-le')):
            raise SystemExit('executable contains a local build path')
PY
stage=$(mktemp -d build/package.XXXXXXXX)
trap 'rm -rf "$stage"' EXIT
python3 scripts/notices.py "$stage/notices"
case "$platform" in
 darwin)
    app="$stage/image/Secure Chat.app"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    cp packaging/Info.plist "$app/Contents/"
    cp build/secure-chat "$app/Contents/MacOS/"
    mv "$stage/notices" "$app/Contents/Resources/"
    codesign --force --sign "${MAC_SIGN_ID:--}" --options runtime "$app"
    codesign --verify --deep --strict "$app"
    case "$arch" in
        amd64) arch=x86_64 ;;
        arm64) ;;
        *) echo 'Unsupported macOS architecture' >&2; exit 1 ;;
    esac
    artifact="SecureChat-macos-$arch.dmg"
    hdiutil create -ov -format UDZO -volname 'Secure Chat' -srcfolder "$stage/image" "build/packages/$artifact"
    hdiutil verify "build/packages/$artifact"
    ;;
 linux)
    dest=$stage/debian
    mkdir -p "$dest/DEBIAN" "$dest/usr/bin" "$dest/usr/share/applications" "$dest/usr/share/doc/secure-chat"
    cp build/secure-chat "$dest/usr/bin/"
    cp packaging/secure-chat.desktop "$dest/usr/share/applications/"
    mv "$stage/notices" "$dest/usr/share/doc/secure-chat/"
    cat >"$dest/DEBIAN/control" <<EOF
Package: secure-chat
Version: $version
Architecture: $arch
Maintainer: Secure Chat project
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Description: Offline signed and encrypted desktop messaging
EOF
    artifact="secure-chat_${version}_$arch.deb"
    dpkg-deb --root-owner-group --build "$dest" "build/packages/$artifact"
    ;;
 windows)
    case "$arch" in
        amd64) arch=x64 ;;
        arm64) arch=arm64 ;;
        *) echo 'Unsupported Windows architecture' >&2; exit 1 ;;
    esac
    artifact="SecureChat-windows-$arch.exe"
    SC_PACKAGE_STAGE="${stage##*/}" SC_INSTALLER="$artifact" SC_VERSION="$version" makensis packaging/windows.nsi
    ;;
 *) exit 1 ;;
esac
(cd build/packages && shasum -a 256 "$artifact" >"$artifact.sha256" && cat "$artifact.sha256")
