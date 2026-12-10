---
title: "Build from source"
description: "Build the desktop app, run its tests, or preview this handbook on its own."
weight: 10
---

## Desktop toolchain

Install Go 1.27.5, Node 26.15.0, pnpm 12.28.0, Python 3, a C compiler, Make, Perl, curl, tar, shasum, and Tcl. To install the pinned pnpm, run `npm install --global pnpm@12.28.0`. The Go app calls OpenSSL for message cryptography and SQLCipher for its encrypted database through cgo. The first build downloads and verifies the upstream sources.

| Host | Platform tools |
| --- | --- |
| macOS | Xcode Command Line Tools |
| Ubuntu | `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev tcl-dev` |
| Windows | MSYS2 UCRT64 with GCC for x64, CLANGARM64 with Clang for Arm, and NSIS for packaging. See the [exact CI packages](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/desktop.yml). |

```sh
make build
make launch PROFILE=bob
make check
make package verify-package
```

Run commands from the repository root. `make build` writes `./build/secure-chat`. `make run` builds and opens the app. `make launch` opens the existing executable. `make package` writes a native installer and its checksum to `build/packages/`.

## Tests and releases

Run `make fmt-check lint check smoke` on a graphical build host. These targets include formatting, frontend type checks, Go vet and tests, a CMS command-line round trip, C sanitizers, and a native desktop smoke test. Use the [acceptance checklist](acceptance.md) to test the actual installer and OS dialogs. See the [publication review checklist](https://github.com/Donnywork/SecureChat/blob/main/docs/pre-publication-scan-prompt.md) before distributing a build.

Desktop CI tests and packages AMD64 and ARM64 on Linux, macOS, and Windows. Release Please prepares a version PR from Conventional Commits. Merging it creates a draft. The release workflow verifies all six installers and their checksum files before publishing. See the [release workflow](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/release.yml).

For public macOS distribution, set `MAC_SIGN_ID` to a Developer ID Application identity when packaging. Submit the DMG using `xcrun notarytool submit` with an authorized keychain profile, staple the accepted ticket with `xcrun stapler staple`, and regenerate the checksum. CI uses ad-hoc signing.

## Optional performance checks

On an Apple M5 Pro with 48 GiB RAM, the 1 GiB Go attachment exchange took 14.53 seconds, about 70 MiB/s end to end. The receiver verified the original file digest. Maximum resident memory was 11,106,025,472 bytes. The standalone CLI round trip took 13.09 seconds and peaked at 6,197,051,392 bytes. Definite-length CMS DER buffers large inputs. Operations run serially, with a 1 GiB total attachment limit. Tink streams local file and backup encryption in 1 MiB segments. The backup manifest limit is 64 MiB. The Argon2id benchmark measured 33 ms for 64 MiB, three passes and four lanes on this host.

## Preview the handbook

Install Hugo 0.171.0 and Go 1.27.5, then run `make serve` from the repository root and open the address Hugo prints (usually [localhost:1313](http://localhost:1313/)). Use `make serve DOCS_PORT=1414` to choose another port. The first build downloads the Oink theme pinned in `docs/go.mod`. Edit Markdown under `docs/content/`. `make docs` builds the GitHub Pages version in `docs/public/`.

Pull requests build the handbook. Merging changes to the docs into `main` publishes the site via GitHub Actions. The [Pages workflow](https://github.com/Donnywork/SecureChat/blob/main/.github/workflows/pages.yml) can also be run manually on `main`.
