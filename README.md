# Secure Chat

Secure Chat is an offline desktop app for exchanging signed and encrypted messages and files. Each person keeps a password-protected vault on their own device. The app exports `.pqmsg` files for transfer over a channel of your choice.

[Getting started: install and run Alice and Bob on one machine](docs/getting-started.md) · [Acceptance guide: offline exchange, verification, and recovery](docs/acceptance.md)

## Try a conversation

1. Create a vault and save the master password. Losing the password means losing access to that vault.
2. Open **My identity** and share the `.pqidentity` file or its armored text. Drop the other person's identity into the app, accept it, and compare both fingerprints through an independent channel before marking the contact verified.
3. In a conversation, press **Enter** or click **Add to chat** for each message. Attach files to any message and keep writing. When ready, choose **Export messages…**, select the messages, and save one encrypted file. The recipient can drop it into their window to read each message separately.
4. Drop incoming messages anywhere in the window. The signed sender and recipient determine their conversation. The timeline uses the original signed timestamps. Each bubble shows its local export or signature status.
5. Open **Backup** to choose conversations, attachments, drafts, and settings. Review the estimate and enter the current password. Restore from the first-launch screen into a fresh profile. Earlier backups keep their original passwords.

## Build and run

Use Go 1.27.3 with CGO, Node 24.22.3 and npm, Python 3, a C compiler, make, Perl, curl, patch, tar, and shasum. The initial build downloads and verifies dependencies. Subsequent app launches work offline. On macOS install Xcode Command Line Tools. On Ubuntu install `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev tcl-dev`. The Windows recipe uses MSYS2 UCRT64, GNU make, GCC, Tcl, and NSIS.

```sh
make desktop
./build/secure-chat
make package
```

`make package` produces a platform-native package, bundled license notices, and a SHA-256 checksum under `build/packages/`. The executables contain the frontend, SQLCipher, and libcrypto. Linux uses system GTK3 and WebKitGTK 4.1. Windows needs a current WebView2 runtime. For an offline Windows installation, stage Microsoft's Evergreen Standalone Installer in advance.

Open the `.dmg` and copy Secure Chat to Applications on macOS. On Ubuntu, install the `.deb` with `sudo apt install ./secure-chat_0.1.0_arm64.deb` from its directory. The Windows installer creates a per-user Start menu shortcut. Verify the local packages with `(cd build/packages && shasum -a 256 -c *.sha256)`.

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

The macOS package reports source revision `bf8b4fc` and includes the compact sidebar header, local chat posts and multi-message export. The Linux and Windows packages report `442f1d2` and use a single vault per user. All three executables report clean source trees in their Go build information. The macOS ARM64 build output measured 16,922,098 bytes. The signed executable inside the DMG measured 16,841,856 bytes.

| Local package | Bytes | SHA-256 |
| --- | ---: | --- |
| `SecureChat-macos-arm64.dmg` | 8,051,938 | `6247de22b485885c373305e487895eaf4b282a42ab0cbf4eb03f873c6db678fb` |
| `secure-chat_0.1.0_arm64.deb` | 6,446,116 | `27169997d2204a71abbf1ec36cc96b8671b8ab7d147f752698e97930c99e16ce` |
| `SecureChat-windows-x64.exe` | 7,983,051 | `d4a95f6a4c8c9b871392dfcfe82178801ef7bf3a0c0fd47d1947ea604dfe3054` |

On an Apple M5 Pro with 48 GiB RAM, the 1 GiB Go attachment exchange took 14.53 seconds, about 70 MiB/s end to end. The receiver verified the original file digest. Maximum resident memory was 11,106,025,472 bytes. The standalone CLI round trip took 13.09 seconds and peaked at 6,197,051,392 bytes. Definite-length CMS DER buffers large inputs. Operations run serially, with a 1 GiB total attachment limit. Tink streams local file and backup encryption in 1 MiB segments. The backup manifest limit is 64 MiB. The Argon2id benchmark measured 33 ms for 64 MiB, three passes and four lanes on this host.

## Cryptography and maintenance

The build uses the official OpenSSL 4.1.0 release archive with all twelve upstream implementation fixes listed for 4.1 through November 24, 2026. Each fix has a pinned upstream commit and SHA-256 digest. One later QUIC API integration-test hunk depends on an unreleased test harness. The pinned release suite plus applicable upstream unit-test changes passed 3,209 tests. OpenSSL scheduled 4.1.1 for December 1. On upgrade, replace the release pin, retire superseded patches, rebuild both native libraries, and repeat the CMS and packaging checks. [Patch manifest](scripts/openssl-fixes.lock) · [OpenSSL advisories](https://openssl-library.org/news/vulnerabilities-4.1/) · [Official releases](https://openssl-library.org/source/)

The remaining dependency versions and integrity hashes are in `go.mod`, `go.sum`, `frontend/package-lock.json`, and `scripts/build-sqlcipher.sh`. Review security advisories and the small WebView privacy integrations when updating dependencies. [Threat model and architecture](docs/architecture.md) · [Wire profile](docs/formats.md) · [Project requirements](project.md)
