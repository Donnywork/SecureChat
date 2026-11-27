#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build/packages
python3 scripts/notices.py build/notices
case "$(uname -s)" in
 Darwin)
    app='build/package-root/Secure Chat.app'
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
    cp packaging/Info.plist "$app/Contents/"
    cp build/secure-chat "$app/Contents/MacOS/"
    cp -R build/notices "$app/Contents/Resources/"
    codesign --force --sign "${MAC_SIGN_ID:--}" --options runtime "$app"
    codesign --verify --deep --strict "$app"
    artifact="SecureChat-macos-$(uname -m).dmg"
    hdiutil create -ov -format UDZO -volname 'Secure Chat' -srcfolder build/package-root "build/packages/$artifact"
    hdiutil verify "build/packages/$artifact"
    ;;
 Linux)
    dest=build/debian; arch=$(dpkg --print-architecture)
    mkdir -p "$dest/DEBIAN" "$dest/usr/bin" "$dest/usr/share/applications" "$dest/usr/share/doc/secure-chat"
    cp build/secure-chat "$dest/usr/bin/"
    cp packaging/secure-chat.desktop "$dest/usr/share/applications/"
    cp -R build/notices "$dest/usr/share/doc/secure-chat/"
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
    makensis packaging/windows.nsi
    artifact=SecureChat-windows-x64.exe
    ;;
 *) exit 1 ;;
esac
cd build/packages
shasum -a 256 "$artifact" >"$artifact.sha256"
cat "$artifact.sha256"
