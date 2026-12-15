---
title: "Design decisions"
description: "Why Secure Chat signs individual messages, pins contact keys, and restores backups into fresh vaults."
weight: 15
---

## A file is the unit of delivery

Alice can add a message while Bob is offline. At that point her vault already holds the signed, encrypted envelope for Bob. Export copies the selected envelopes into a file and then records the export time. **Exported** means Alice saved a copy. Only Bob’s import puts the message in his conversation. [Message creation](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/messages.go#L143) · [Export](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/export.go#L13)

Each message keeps its signature inside a batch. Once the importer checks the batch boundaries, it can report an invalid member and continue with the others. Bob can also import files twice or out of order. His vault identifies a message by its sender and message ID, then compares a SHA-256 fingerprint of the signed content to distinguish an exact repeat from conflicting content. The batch’s grouping and order have no signature of their own. [Batch importer](https://github.com/Donnywork/SecureChat/blob/main/batch.go#L83) · [Exchange formats](formats.md)

## Trust is tied to two public keys

A valid signature proves the signer had the corresponding private key. To associate that key with a person, Bob accepts Alice’s public identity and compares her signing and encryption fingerprints with her over an independent channel. **Verified** records Bob’s decision in his vault. **Signature valid** on a message records a separate cryptographic check. If either key changes for the same identity ID, Secure Chat retains the original keys, marks the contact **Key changed**, and stops outgoing messages to that contact. [Contact trust policy](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go#L217) · [Routing and identity tests](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/routing_test.go)

## The password protects a stable vault key

A vault has a random master key. Separate keys derived from it protect the SQLCipher database, identity private keys, and attachment files. Changing the password replaces the small `bootstrap` file that wraps the master key. The cost of a password change therefore stays independent of the size of the message history. An older copy of the bootstrap can still unwrap the same master key with its old password. [Vault key handling](https://github.com/Donnywork/SecureChat/blob/main/internal/vault/vault.go#L91)

Encrypted attachment files are written before the database commits their references. If the app stops between those writes, a file can remain on disk with no reference. On the next unlock, the app compares the file directory with references from messages and drafts and removes unused files. [File cleanup](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/identity.go#L173)

## A backup preserves one identity and a selection of its history

Every backup carries the owner’s identity and private keys so the restored vault can decrypt future messages addressed to the same person. If Bob backs up a conversation while excluding attachments, the snapshot also drops any cached outgoing envelope containing those bytes. Bob can still read the restored text. Reimporting an original incoming message can repair missing or damaged attachments without adding another timeline entry. [Backup selection](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/backup.go#L108) · [Backup and restore tests](https://github.com/Donnywork/SecureChat/blob/main/internal/chat/backup_test.go)

Restore builds an encrypted staging vault and authenticates the archive through its end before showing the summary. Confirmation publishes the staged vault to an unused destination. The original and restored profiles now hold the same identity, and each keeps its own subsequent history. [Restore workflow](https://github.com/Donnywork/SecureChat/blob/main/desktop.go#L368) · [Recovery guide](../backup.md)

## An export belongs to the vault session that opened it

Alice can open a native save dialog and then lock the vault or switch contacts before choosing a path. The Go desktop service remembers the session and active conversation when it opens the export dialog. On return it checks both again and cancels a stale selection. This keeps a file chosen for one contact from being written in the context of another. [Save dialog](https://github.com/Donnywork/SecureChat/blob/main/files.go#L29) · [Architecture](architecture.md)
