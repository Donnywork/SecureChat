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

Use Go 1.27.3 with CGO, Node 24.22.3 and pnpm 11.21.0 (`corepack enable pnpm`), Python 3, a C compiler, make, Perl, curl, patch, tar, and shasum. The initial build downloads and verifies dependencies. Subsequent app launches work offline. On macOS install Xcode Command Line Tools. On Ubuntu install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev tcl-dev`. The Windows recipe uses MSYS2 UCRT64, GNU make, GCC, Tcl, and NSIS.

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
| macOS ARM64 | Built and launched on macOS 26.7.3. Native WebView onboarding, identity, lock and reopen checks passed. The DMG uses an ad-hoc signature. |
| Ubuntu 24.04 ARM64 | Installed the Debian package in a local container. Go race tests passed. Native GTK/WebKit onboarding, lock and reopen passed on a virtual display with networking disconnected. |
| Windows x64 | Cross-built with MinGW and packaged with NSIS. Native Windows execution and WebView2 behavior still require a Windows host. |

For public macOS distribution, set `MAC_SIGN_ID` to a Developer ID Application identity when packaging. Submit the DMG using `xcrun notarytool submit` with an authorized keychain profile, staple the accepted ticket with `xcrun stapler staple`, and regenerate the checksum. The build host has no distribution signing identity. The GitHub Actions packaging workflow runs on manual dispatch.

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

The build uses the official OpenSSL 4.1.0 release archive with all twelve upstream implementation fixes listed for 4.1 through November 24, 2026. Each fix has a pinned upstream commit and SHA-256 digest. One later QUIC API integration-test hunk depends on an unreleased test harness. The pinned release suite plus applicable upstream unit-test changes passed 3,209 tests. OpenSSL scheduled 4.1.1 for December 1. On upgrade, replace the release pin, retire superseded patches, rebuild both native libraries, and repeat the CMS and packaging checks. [Patch manifest](scripts/openssl-fixes.lock) · [OpenSSL advisories](https://openssl-library.org/news/vulnerabilities-4.1/) · [Official releases](https://openssl-library.org/source/)

The remaining dependency versions and integrity hashes are in `go.mod`, `go.sum`, `frontend/pnpm-lock.yaml`, and `scripts/build-sqlcipher.sh`. Review security advisories and the small WebView privacy integrations when updating dependencies. [Threat model and architecture](docs/architecture.md) · [Wire profile](docs/formats.md) · [Project requirements](project.md)
