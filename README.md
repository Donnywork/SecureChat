# Secure Chat

Offline desktop chat using signed, encrypted files. The roadmap and acceptance criteria are in [project.md](project.md). The [architecture](docs/architecture.md) and [wire profile](docs/formats.md) describe the security boundaries and formats.

## Native development

On macOS ARM64, install Xcode Command Line Tools. The native build uses make, Perl, curl, tar, and shasum. The first build downloads the official OpenSSL 4.1.0 release and verifies the pinned SHA-256 before extraction. All native artifacts live in `build/`.

```sh
make openssl
make openssl-test
make cms-test
/usr/bin/time -l sh scripts/cms-roundtrip.sh 1024
otool -L build/native/bin/openssl
```

The CLI probe creates disposable synthetic data, certificates, and keys in a private temporary directory. It validates the certificate chain and compares the verified payload byte-for-byte. Use the built executable. Apple's `/usr/bin/openssl` on the development host is LibreSSL.

On macOS 26.7.3 ARM64, the 1 GiB binary round trip took 13.09 seconds (78 MiB/s end-to-end). The maximum resident set size reported by `time -l` was 6,197,051,392 bytes. The standalone CLI occupied 6.5 MiB and linked only `/usr/lib/libSystem.B.dylib`. OpenSSL buffers definite-length DER. Its `-stream` mode emits indefinite-length BER. Budget several times the input size and process one large operation at a time. Windows and Linux packaging and performance require native validation.

OpenSSL is distributed under Apache-2.0. Its source archive contains `LICENSE.txt`. On dependency updates, review published advisories and the supported-release table, verify the new upstream digest, rebuild from an empty build directory, inspect the linked libraries and run upstream, profile, and interoperability tests. [Official releases](https://openssl-library.org/source/)

As of November 26, 2026, 4.1.0 is the compatibility build. Distribution requires updating to a patched upstream release and repeating these tests. OpenSSL scheduled the release containing the published fixes for December 1. [November 10 advisory](https://openssl-library.org/news/secadv/20261110.txt) · [November 24 advisory](https://openssl-library.org/news/secadv/20261124.txt)
