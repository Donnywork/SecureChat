---
title: "System architecture"
description: "Follow a message from the desktop window to the code and files that handle it."
weight: 10
---

Each participant unlocks a separate profile. They exchange identity or message files through a channel they choose. A public identity or a single encrypted message can also be imported as text. Alice and Bob can use the same installation with two profiles to try the whole exchange on one computer.

## Inside one profile

```mermaid
flowchart TD
    accTitle: Components of one Secure Chat profile
    accDescr: The React window calls the Go desktop service through Wails. Chat uses OpenSSL to seal messages and the vault to store records and files.
    UI["React window"] -->|Wails calls| Desktop["Go desktop service"]
    Desktop --> Chat["Chat session"]
    Chat --> Crypto["OpenSSL via cgo"]
    Chat --> Vault["Local vault"]
    Vault --> DB[("SQLCipher history")]
    Vault --> Files["Encrypted files"]
    Desktop <-->|Import and export| Exchange["Exchange files"]
```

| Component | What it owns | Where to look |
| --- | --- | --- |
| Desktop window | Shows conversations and drafts. Calls Go for operations such as posting and exporting. The release executable embeds the built frontend. | [UI bindings](https://github.com/Donnywork/SecureChat/blob/main/frontend/src/api.ts) · [App startup](https://github.com/Donnywork/SecureChat/blob/main/main.go) |
| Desktop service | Owns the active session, file choosers, drop events, and identity approval prompts. Each profile has a process lock. | [Session lifecycle](https://github.com/Donnywork/SecureChat/blob/main/desktop.go) · [File handling](https://github.com/Donnywork/SecureChat/blob/main/files.go) · [Profile lock](https://github.com/Donnywork/SecureChat/tree/main/internal/profilelock) |
| Chat session | Applies contact trust rules, prepares outgoing messages, checks incoming messages and decides whether to insert, reject, or restore omitted attachments. | [Message handling](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/messages.go) · [Contact trust](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go) |
| Cryptography | Checks the permitted message format, signs and encrypts outgoing data, and decrypts and verifies incoming data. | [Go crypto API](https://github.com/Donnywork/SecureChat/blob/main/internal/crypto/crypto.go) · [OpenSSL bridge](https://github.com/Donnywork/SecureChat/blob/main/internal/crypto/bridge.c) |
| Vault and storage | Opens the encrypted database and reads and writes encrypted files. Message records refer to files by opaque IDs. | [Vault](https://github.com/Donnywork/SecureChat/blob/main/internal/vault/vault.go) · [SQLCipher connection](https://github.com/Donnywork/SecureChat/blob/main/internal/storage/db.go) |

## Vault access and backup review

Each unlocked session holds an exclusive lock in the vault directory. Two profiles that point to the same directory share this lock, even when one uses a symbolic link. Locking the session closes the database and releases the vault lock.

Backup review records both local database writes and commits from other connections. Secure Chat checks that revision again inside the save transaction. If it changed, you must review the selection again before saving.

## From the composer to the other person’s timeline

1. **Add to chat.** The chat session packages the text and attachment bytes, signs them and encrypts the package for the contact. It saves the encrypted envelope in the sender’s vault and commits the message and draft removal together.
2. **Export.** The desktop service asks where to save the file. It writes the stored envelope as a `.pqmsg`, or groups selected envelopes into a `.pqbatch`. The app records the export after the file has been written. The sender chooses how to deliver it.
3. **Import.** The recipient’s app decrypts the envelope, verifies the signature, checks the intended recipient and consults its saved contact fingerprints. A first-time sender goes to identity review. After acceptance, the app checks the held envelope again before storing the message.
4. **Reimport.** The sender ID and message ID identify an existing record. A matching digest keeps a single timeline entry and can restore omitted attachments. Conflicting content under that same ID fails the import.

See [how encryption protects a message](encryption.md) for the two-person walkthrough, or [exchange file formats](formats.md) for the exact bytes. The [routing tests](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/routing_test.go) exercise import with the wrong conversation open.
