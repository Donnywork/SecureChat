---
title: "Install Secure Chat"
description: "Choose the installer for your operating system and processor."
weight: 10
---

Download the installer and its matching `.sha256` file from [GitHub Releases](https://github.com/Donnywork/SecureChat/releases). For a development build, download the artifact for your platform from a successful [Desktop CI run](https://github.com/Donnywork/SecureChat/actions/workflows/desktop.yml) and unzip it. Run the checksum check in the download directory before installing.

| Platform | Installer | Installation |
| --- | --- | --- |
| macOS 13 or later | `arm64.dmg` for Apple silicon, `x86_64.dmg` for Intel. See **Apple menu → About This Mac**. | Open the DMG and drag **Secure Chat** to Applications. CI packages are ad-hoc signed. |
| Ubuntu | Choose the `.deb` matching `dpkg --print-architecture` (`amd64` or `arm64`). | Run `sudo apt install ./<filename>.deb`, substituting your filename. For offline use, install the GTK3 and WebKitGTK 4.1 runtime dependencies ahead of time. |
| Windows | `x64.exe` for Intel/AMD, `arm64.exe` for Arm. See **Settings → System → About → System type**. | Run the per-user installer and open **Secure Chat** from Start. For offline use, install Microsoft's Evergreen WebView2 Runtime in advance if needed. |

## Verify the download

Replace the example filename with yours. On Windows, compare the SHA-256 output with the first field in the matching checksum file.

```sh {tab="macOS" group="platform" value="macos"}
shasum -a 256 -c SecureChat-macos-arm64.dmg.sha256
```

```sh {tab="Ubuntu" value="linux"}
sha256sum -c secure-chat_VERSION_amd64.deb.sha256
```

```powershell {tab="Windows" value="windows"}
Get-FileHash .\SecureChat-windows-x64.exe -Algorithm SHA256
Get-Content .\SecureChat-windows-x64.exe.sha256
```

Continue with [your first conversation](getting-started.md). To build an installer yourself, see [Build from source](development/build.md).
