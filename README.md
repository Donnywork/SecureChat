# Secure Chat

Secure Chat is an offline desktop app for Linux, macOS, and Windows. Two people can exchange signed, encrypted messages and attachments by USB drive or any file-transfer channel they already use.

[Install Secure Chat](docs/content/docs/install.md) · [Try your first conversation](docs/content/docs/getting-started.md) · [English handbook](https://donnywork.github.io/SecureChat/) · [简体中文](https://donnywork.github.io/SecureChat/zh/)

## How it works

```mermaid
flowchart LR
    accTitle: Two devices exchanging one encrypted file
    accDescr: Alice and Bob each use Secure Chat with a local encrypted vault. Alice exports an encrypted message file and Bob imports it on his device.
    subgraph alice["Alice's device"]
        direction TB
        A["Secure Chat"] <--> AV[("Encrypted vault")]
    end
    subgraph bob["Bob's device"]
        direction TB
        B["Secure Chat"] <--> BV[("Encrypted vault")]
    end
    alice -->|Export| F["Encrypted message file"]
    F -->|Import| bob
```

Alice and Bob exchange public identities and compare fingerprints. Alice’s app signs her message and encrypts it for Bob. Bob unlocks his own vault, imports the file, and his app verifies Alice’s signature. [How encryption works](docs/content/docs/reference/encryption.md) · [Architecture and design](docs/content/docs/reference/architecture.md)

## Run locally

After installing the [build prerequisites](docs/content/docs/development/build.md), run `make run` to build and open the desktop app. To preview the handbook, run `make serve` and open the URL it prints.
