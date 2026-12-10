# Secure Chat

Secure Chat is an offline desktop app for exchanging signed, encrypted messages and files. Each person keeps a password-protected vault on their own device.

**[Read the handbook](https://donnywork.github.io/SecureChat/) · [简体中文](https://donnywork.github.io/SecureChat/zh/)**

| Task | Markdown guide |
| --- | --- |
| Install the app | [Downloads and checksum verification](docs/content/docs/install.md) |
| Try Alice and Bob on one computer | [Send your first message](docs/content/docs/getting-started.md) |
| Restore a backup or start fresh | [Vaults and backups](docs/content/docs/backup.md) |
| Build the desktop app | [Toolchain and Make targets](docs/content/docs/development/build.md) |
| Test a real installer | [Desktop acceptance checklist](docs/content/docs/development/acceptance.md) |
| Review security and file formats | [Threat model](docs/content/docs/reference/architecture.md) · [Exchange formats](docs/content/docs/reference/formats.md) · [Project requirements](project.md) |

## Build and run

```sh
make build                 # writes ./build/secure-chat
make launch PROFILE=bob    # opens the existing build
make fmt-check lint check smoke
```

Installers for Linux, macOS, and Windows on AMD64 and ARM64 are available from [Desktop CI](https://github.com/Donnywork/SecureChat/actions/workflows/desktop.yml) and published [releases](https://github.com/Donnywork/SecureChat/releases).

## Preview the documentation

With Go 1.27.5 and Hugo 0.171.0 installed, run `make serve` and open the address Hugo prints (usually [localhost:1313](http://localhost:1313/)). Use `make docs` to generate the static site in `docs/public/`. The [Pages workflow](.github/workflows/pages.yml) checks documentation PRs and deploys changes from `main`.
