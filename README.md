# Secure Chat

Secure Chat is an offline desktop app for exchanging signed and encrypted messages and files. Each person keeps a password-protected vault on their own device. The app exports `.pqmsg` files for transfer over a channel of your choice.

[Getting started: install and run Alice and Bob on one machine](docs/getting-started.md) · [Acceptance guide: offline exchange, verification, and recovery](docs/acceptance.md)

## Try a conversation

1. Create a vault and save the master password. Losing the password means losing access to that vault.
2. Open **My identity** and share the `.pqidentity` file or copy the public identity as text. Drop the other person's identity into the app or use **Import → Paste text**, accept it, and compare both fingerprints through an independent channel before marking the contact verified.
3. In a conversation, press **Enter** or click **Add to chat** for each message. Attach files to any message and keep writing. When ready, choose **Export messages…**, select the messages, and save one encrypted file. The recipient can drop it into their window to read each message separately.
4. Drop incoming messages anywhere in the window. The signed sender and recipient determine their conversation. The timeline uses the original signed timestamps. Each bubble shows its local export or signature status.
5. Open **Backup** to choose conversations, attachments, drafts, and settings. Choose a save location, review the estimate, and enter the current password to save. Restore from the first-launch screen into a fresh profile. Earlier backups keep their original passwords.

## Build and run

Use Go 1.27.5 with CGO, Node 26.15.0 LTS and pnpm 12.28.0 (`npm install --global pnpm@12.28.0`), Python 3, a C compiler, make, Perl, curl, tar, and shasum. The initial build downloads and verifies dependencies. Subsequent app launches work offline. On macOS install Xcode Command Line Tools. On Ubuntu install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev tcl-dev`. The Windows recipe uses MSYS2 UCRT64, GNU make, GCC, Tcl, and NSIS.

```sh
make help
make run
make launch PROFILE=bob
make check
make package
make verify-package
```

`make build` writes the executable to `./build/secure-chat`. `make run` builds and opens the app. `make launch` reuses the existing build. Both launch targets accept `PROFILE` to open a named vault in the foreground. `make smoke` runs the native desktop test in a graphical session.

`make package` produces a platform-native package, bundled license notices, and a SHA-256 checksum under `build/packages/`. The executables contain the frontend, SQLCipher, and libcrypto. Linux uses system GTK3 and WebKitGTK 4.1. Windows needs a current WebView2 runtime. For an offline Windows installation, stage Microsoft's Evergreen Standalone Installer in advance.

Open the `.dmg` and copy Secure Chat to Applications on macOS. On Ubuntu, install the `.deb` with `sudo apt install ./secure-chat_0.1.0_arm64.deb` from its directory. The Windows installer creates a per-user Start menu shortcut.

| Local build | Validation |
| --- | --- |
| macOS ARM64 | With Wails 3.1.0, the native smoke test exercised import, multi-message export, the AppKit folder and backup pickers, and restore. The ad-hoc signed DMG and its checksum passed verification. The build targets macOS 13 or later. |
| Linux ARM64 | The Go race tests, CMS round trip, sanitizers, and GTK3/WebKit smoke test passed in a Debian container. The GUI test used a virtual display with WebKit’s process sandbox disabled for that run. The earlier Ubuntu 24.04 offline installer test used Wails 2. |
| Windows x64 | The Wails 3.1.0 WebView2 integration cross-compiled. The previous installer used Wails 2. The upgraded app still needs native Windows installation and UI testing. |

For public macOS distribution, set `MAC_SIGN_ID` to a Developer ID Application identity when packaging. Submit the DMG using `xcrun notarytool submit` with an authorized keychain profile, staple the accepted ticket with `xcrun stapler staple`, and regenerate the checksum. The build host has no distribution signing identity.

## Continuous integration and releases

Pull requests and pushes to `main` run formatting, lint, type checks, the Go tests, CMS interoperability, the C sanitizers, and a Linux desktop smoke test. You can run the same checks locally with `make fmt-check lint check smoke`. The six packaging jobs each run Go tests, perform a CMS round trip, verify the executable architecture, and check the installer checksum. Windows ARM64 runs the regular Go test suite because Go's race detector supports AMD64 on Windows.

| Platform | AMD64 | ARM64 |
| --- | --- | --- |
| Linux | Debian package | Debian package |
| macOS | Intel DMG | Apple silicon DMG |
| Windows | x64 NSIS installer | ARM64 app in an NSIS installer |

Release Please opens a version and changelog PR on `main` for Conventional Commits such as `fix: …` and `feat: …`. Enable **Settings → Actions → General → Allow GitHub Actions to create and approve pull requests** for the default token, or supply a suitably scoped `RELEASE_PLEASE_TOKEN`. Merging the release PR creates a draft. The release workflow builds the draft's exact commit and publishes it after all six installers and their SHA-256 files pass verification. To retry a draft, run the **Release** workflow on `main` with its existing tag. **Desktop CI** can also be run manually to build downloadable workflow artifacts.

## Verification

```sh
make openssl-test cms-test
make test sanitize smoke
go test ./internal/crypto -run '^$' -fuzz FuzzProfile -fuzztime=10s
go test ./internal/vault -run '^$' -bench BenchmarkPasswordKey
go test -v -tags large ./internal/chat -run '^TestGiBAttachment$' -count=1
```

The native exchange test checks bidirectional CLI interoperability and rejection of invalid signatures, wrong recipients, tampering, and cipher changes. The Alice/Bob tests exercise identity acceptance, historical ordering, deduplication, conflicting IDs, encrypted drafts, and full and selective restore. `make sanitize` instruments the C bridge with ASan and UBSan. `make smoke` launches a separate test build with a temporary vault.

The mixed-file test routes envelopes from two contacts in one batch, reports a damaged file and a duplicate, and verifies empty, text, PNG, document, and DER certificate attachments byte for byte. The restore tests check contact pins, preserved draft and theme selections, and rejection of tampered or internally inconsistent backups.

Each installer has a matching `.sha256` file in `build/packages/`. Use `go version -m` on the unpacked executable to inspect its source revision and working-tree status.

On an Apple M5 Pro with 48 GiB RAM, the 1 GiB Go attachment exchange took 14.53 seconds, about 70 MiB/s end to end. The receiver verified the original file digest. Maximum resident memory was 11,106,025,472 bytes. The standalone CLI round trip took 13.09 seconds and peaked at 6,197,051,392 bytes. Definite-length CMS DER buffers large inputs. Operations run serially, with a 1 GiB total attachment limit. Tink streams local file and backup encryption in 1 MiB segments. The backup manifest limit is 64 MiB. The Argon2id benchmark measured 33 ms for 64 MiB, three passes and four lanes on this host.

## Cryptography and maintenance

The build verifies the SHA-256 digests of the OpenSSL 4.1.1 and SQLCipher 4.21.0 release archives before compiling them. The desktop app uses Wails 3.1.0. [OpenSSL releases](https://openssl-library.org/source/) · [SQLCipher releases](https://github.com/sqlcipher/sqlcipher/releases) · [Wails release](https://github.com/wailsapp/wails/releases/tag/v3.1.0)

The remaining dependency versions and integrity hashes are in `go.mod`, `go.sum`, `frontend/pnpm-lock.yaml`, and `scripts/build-sqlcipher.sh`. Review security advisories and the small WebView privacy integrations when updating dependencies. [Threat model and architecture](docs/architecture.md) · [Wire profile](docs/formats.md) · [Project requirements](project.md)
