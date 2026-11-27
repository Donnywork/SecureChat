# Post-Quantum Encrypted Desktop Chat Application

## 1. Objective

Build a local-first desktop application for exchanging encrypted and digitally signed messages, documents, images, videos, and arbitrary files.

The application should provide a polished, ChatGPT-style conversation interface. Instead of sending messages through a server, users exchange encrypted files through external channels and import them using drag-and-drop.

The application must work entirely offline.

**Out of scope:** mobile, web applications, relay servers, cloud synchronization, group chats, multi-device synchronization, and password recovery.

## 2. Technology Stack

| Component            | Technology                |
| -------------------- | ------------------------- |
| Frontend             | React + TypeScript + MUI  |
| Desktop framework    | Wails                     |
| Application logic    | Go                        |
| Local database       | SQLite + SQLCipher        |
| Cryptographic bridge | Thin C wrapper + CGO      |
| Cryptographic engine | OpenSSL libcrypto         |
| Build automation     | Makefile + GitHub Actions |

Use stable, mutually compatible dependency versions and pin them.

Most application code should be written in Go and TypeScript. C should only be used to expose the necessary OpenSSL APIs.

Target macOS, Windows, and Linux. Prioritize macOS ARM64 for development and initial validation.

## 3. Cryptographic Architecture

### Message encryption

Use standardized OpenSSL CMS digital envelopes with the following configuration:

| Component           | Algorithm / Format    |
| ------------------- | --------------------- |
| Key encapsulation   | ML-KEM-768            |
| Digital signature   | ML-DSA-65             |
| Payload encryption  | AES-256-GCM           |
| Key wrapping        | AES-256-Wrap          |
| Signed container    | CMS SignedData        |
| Encrypted container | CMS AuthEnvelopedData |
| Public certificates | X.509                 |
| Private keys        | PKCS#8                |
| CMS serialization   | DER                   |

Use sign-then-encrypt:

```text
Message + Metadata + Attachments
                ↓
         ML-DSA-65 Sign
                ↓
          CMS SignedData
                ↓
    ML-KEM-768 + AES-256-GCM
                ↓
      CMS AuthEnvelopedData
                ↓
         Encrypted File
```

Select a security-patched OpenSSL release, version 3.6 or later.

Verify support for the exact CMS configuration, including actual algorithm identifiers. Do not assume primitive-level support implies CMS-level support.

Never silently substitute algorithms or downgrade security.

### Local storage encryption

Use a separate key hierarchy for local data protection:

```text
Master Password
       ↓
Argon2id + Random Salt
       ↓
Key Encryption Key
       ↓
AES-256-GCM Protected Master Key
       ↓
Random 256-bit Master Key
       ↓
HKDF-SHA256
       ↓
Database / Private Keys / Attachments
```

The password must not directly serve as an encryption key.

Use established cryptographic libraries. Do not implement cryptographic primitives from scratch.

## 4. First Launch and Vault Management

On first launch:

1. Ask the user to create and confirm a master password.
2. Initialize the encrypted local vault.
3. Ask for a display name.
4. Generate two independent key pairs:
   - ML-KEM-768 for encryption and decryption.
   - ML-DSA-65 for signing and verification.
5. Generate the corresponding X.509 certificates.
6. Open the main application.

Support one personal identity per vault.

Protect the randomly generated master key using an Argon2id-derived key and AES-256-GCM. Use domain-separated HKDF keys for different storage purposes.

Store only the necessary encrypted master key and bootstrap metadata outside the encrypted vault.

### Vault lifecycle

- Require the password whenever the application is reopened.
- Support manual locking and configurable automatic locking.
- Clear accessible decrypted state when locked.
- Support password changes by rewrapping the master key, without re-encrypting the entire vault.
- Make initialization and password changes atomic and crash-safe.
- Benchmark Argon2id parameters on target hardware.

There is no password reset or recovery mechanism. Clearly communicate this during onboarding.

## 5. Identity and Contact Management

### Public identity

Each identity contains:

- Stable identity ID.
- Display name.
- ML-KEM encryption certificate.
- ML-DSA signing certificate.
- Public key fingerprints.
- Creation timestamp.

Use an authenticated association between the signing and encryption certificates. Validate the certificate profile against OpenSSL's actual verification behavior.

Do not require a centralized certificate authority.

Allow users to export their public identity as a versioned, digitally signed identity bundle:

```text
alice.pqidentity
```

Support file export and copying a textual representation.

Public identity exports must never contain private keys or other vault secrets.

### Contacts

Allow users to import public identities through drag-and-drop, file selection, or pasted text.

Support these trust states:

- Unverified
- Verified
- Key changed
- Blocked

Allow users to verify fingerprints through an independent channel.

A valid cryptographic signature does not establish the sender's real-world identity.

Never identify contacts solely by display name or silently replace their public keys. Preserve historical public keys for verification of older messages.

Automatic key rotation is outside the MVP scope.

## 6. User Interface

Build a clean, modern desktop interface inspired by ChatGPT, using MUI components and a consistent design system.

```text
+-----------------------------------------------------------+
| Secure Chat                              Vault: Unlocked  |
+----------------+------------------------------------------+
| + New Chat     | Alice                      Verified      |
|                |------------------------------------------|
| Conversations  |                                          |
|                | 09:00 Alice                              |
| Alice       2  | Good morning!                            |
| Bob            |                                          |
| Charlie        | 09:45 Alice                              |
|                | Here is the document.                    |
|                | [ document.pdf ]                         |
| Contacts       | Signature valid                          |
| My Identity    |                                          |
| Import         |                    Thanks!  10:00        |
| Settings       |------------------------------------------|
| Lock Vault     | + Write a message...      Encrypt/Export |
+----------------+------------------------------------------+
```

### Main features

- Onboarding and password unlock screens.
- Conversation sidebar and search.
- Contact and identity management.
- Incoming and outgoing message bubbles.
- Safe Markdown and code block rendering.
- Image previews and file attachment cards.
- Message timestamps and date separators.
- Signature verification and contact trust indicators.
- Multiline composer with drag-and-drop attachments.
- Native file selection and save dialogs.
- Light and dark themes.
- Settings, password management, and encrypted backups.

Use responsive layouts and maintain consistent typography, spacing, and accessibility.

Large cryptographic operations must not freeze the UI. Provide progress feedback and cancellation where feasible.

Do not load remote resources from messages or render executable untrusted HTML.

## 7. Message Format

Define a minimal, versioned application message package contained inside CMS SignedData.

Include:

- Format version.
- Unique message ID.
- Sender identity and signing key fingerprint.
- Sender's signed public identity bundle.
- Intended recipient identity and encryption key fingerprint.
- Creation timestamp.
- Message text.
- Attachment metadata and contents.

All security-relevant fields and attachment contents must be covered by the digital signature.

Bind the intended recipient to the signed content so that a forwarded and re-encrypted message cannot be misrepresented as having originally been sent to another person.

Use an established serialization or archive format suitable for binary attachments. Do not create a custom cryptographic envelope.

Document the message and identity formats before implementation.

## 8. Outgoing Messages

When a user composes a message:

1. Retrieve and validate the contact's encryption certificate.
2. Construct the message package with a unique ID and creation timestamp.
3. Sign it using the local ML-DSA private key.
4. Encrypt it using the recipient's ML-KEM public key and AES-256-GCM.
5. Export the resulting CMS envelope.
6. Persist the outgoing message in encrypted conversation history.

Example:

```text
message-<uuid>.pqmsg
```

Support:

- Encrypted file export.
- ASCII-armored text export for convenient copying and pasting.
- Re-exporting existing messages without creating duplicates.
- Encrypted draft persistence.
- Multiple attachments.

Do not expose sensitive metadata through exported filenames.

Handle failed or cancelled exports without losing the draft.

Use states such as Draft, Encrypted, and Exported. Do not claim that a message was delivered or read.

## 9. Incoming Messages and Drag-and-Drop

Dragging an encrypted message anywhere into the application should automatically:

1. Detect and validate the file format.
2. Enforce the required cryptographic algorithms.
3. Decrypt using the local private key.
4. Authenticate the ciphertext.
5. Verify the sender's digital signature.
6. Validate the sender identity and intended recipient.
7. Check the sender's trust status.
8. Detect duplicate or conflicting messages.
9. Resolve the correct conversation.
10. Persist the message and attachments in encrypted storage.
11. Update the conversation in chronological order.

The currently open conversation must not determine where imported messages are stored.

### Conversation routing

Maintain one conversation per contact, identified by stable identity information rather than display name.

- Known contacts: automatically import into their existing conversation or create one.
- Unknown senders: display their identity and fingerprint, and require acceptance before creating a contact.
- Accepted but unverified contacts: continue importing with a visible unverified status.
- Blocked senders or unexpected key changes: do not automatically import.

Only expose message plaintext after successful authenticated decryption and signature verification, subject to the applicable trust checks.

### Drag-and-drop behavior

| Dropped content        | Behavior                                   |
| ---------------------- | ------------------------------------------ |
| Public identity        | Preview and import contact                 |
| Encrypted message      | Decrypt, verify, and route to conversation |
| Ordinary file          | Attach to active draft                     |
| Multiple files         | Classify and process independently         |
| Invalid encrypted file | Reject with an actionable error            |

Inspect actual file contents rather than relying solely on file extensions.

Support batch import, including messages belonging to different contacts.

Report successful imports, skipped duplicates, pending approvals, and failures.

Preserve active drafts when importing messages into other conversations.

## 10. Chronological Ordering and Deduplication

Users may import messages hours, days, or months after their original creation.

Messages must always appear according to their original signed creation timestamps, regardless of import order.

Store three separate timestamps:

| Field         | Purpose                               |
| ------------- | ------------------------------------- |
| `created_at`  | Signed original message creation time |
| `imported_at` | Local incoming import time            |
| `exported_at` | Local outgoing export time            |

Store timestamps in normalized UTC and display them in the user's local timezone.

Use deterministic ordering:

```sql
ORDER BY
    created_at ASC,
    sender_identity_id ASC,
    message_id ASC
```

Example:

```text
Import order:       C → A → B

Conversation:
09:00  Message A
09:45  Message B
10:30  Message C
```

Incoming and outgoing messages must be interleaved chronologically.

Order conversations in the sidebar by their latest message creation timestamp. Importing an older message must not incorrectly move that conversation to the top.

Use separate new-import indicators for historical messages.

Preserve scroll position when older messages are inserted.

Warn about suspicious future timestamps, but do not rewrite signed timestamps. A sender-provided timestamp is not a trusted timestamp.

### Deduplication

Use the validated sender identity, signed message ID, and authenticated content digest.

- Identical message imported again: skip.
- Same message ID with conflicting signed content: reject.
- Same text with different legitimate message IDs: treat as distinct messages.
- Independently re-encrypted copies of the same message: recognize as duplicates.

Enforce uniqueness at the database level and use transactional imports.

## 11. Encrypted Local Storage

All application-owned sensitive persistent data must be encrypted, including:

- Private keys and identity information.
- Contacts and trust records.
- Conversation history.
- Message contents and drafts.
- Attachment contents and filenames.
- Search indexes and sensitive settings.

Use SQLCipher for structured data and authenticated encrypted files for large attachments.

Use opaque attachment filenames.

Ensure SQLCipher and the OpenSSL wrapper use compatible native cryptographic dependencies.

Protect database journals, WAL files, temporary storage, WebView caches, and attachment previews.

Never write plaintext private keys, messages, or decrypted attachments to unintended persistent storage.

Do not expose master keys or private keys through frontend bindings.

When users explicitly export a decrypted attachment, inform them that the resulting file is outside the encrypted vault.

## 12. Encrypted Backup and Restore

Provide backup management in Settings.

### Export backup

Allow the user to select which information to include:

- Contacts and trust records.
- All or selected conversations.
- Attachments.
- Drafts.
- Application settings.

Include the user's identity, private keys, and necessary identity metadata in every restorable backup.

Default to including all data.

Automatically include dependencies required to restore selected conversations, such as relevant contacts and historical verification keys.

Show the selected contents and estimated backup size before exporting.

Export a single portable encrypted backup file:

```text
backup-<date>.pqbackup
```

Requirements:

- Require the current master password before exporting.
- Protect the backup using that password, a fresh Argon2id salt, and an independently generated backup encryption key.
- Use an established authenticated encryption implementation suitable for large files.
- Authenticate backup format metadata and contents.
- Include format versioning.
- Never create an intermediate plaintext backup archive.
- Support progress reporting and cancellation.

### Restore backup

Provide a Restore Backup option on the first-launch screen.

The user must:

1. Select an encrypted backup file.
2. Enter the password used when the backup was created.
3. Successfully authenticate and decrypt the backup.
4. Review the backup contents.
5. Restore the identity and selected data into a new encrypted vault.

Preserve original identities, message IDs, timestamps, contacts, trust records, and conversation ordering.

Reject tampered, corrupted, or unsupported backups.

Restore operations must be transactional or otherwise crash-safe.

For the MVP, restore only into a new vault. Do not implement merging into an existing vault.

There is no recovery mechanism if the backup password is lost.

Explain that changing the current vault password does not change the password protecting previously exported backups.

## 13. Implementation Roadmap

### Phase 0 — Architecture review

Inspect the existing repository and development environment.

Use independent subagents, if available, to review:

- Cryptographic architecture and CMS compatibility.
- Vault storage and backup security.
- Application architecture and desktop portability.

Resolve contradictions and identify material decisions requiring user approval before implementing them.

Document a concise threat model and architecture.

### Phase 1 — Standalone OpenSSL CLI

Build a standalone OpenSSL executable from pinned official upstream source.

Starting configuration for Apple Silicon:

```bash
./Configure darwin64-arm64-cc \
  no-shared \
  no-module \
  no-dso \
  no-legacy \
  no-autoload-config

make -j"$(sysctl -n hw.ncpu)"
make test
```

Validate the build flags against the selected release.

Demonstrate the complete workflow:

- ML-KEM and ML-DSA key generation.
- Certificate generation.
- CMS signing and verification.
- CMS encryption and decryption.
- Sign-then-encrypt and decrypt-then-verify.

Inspect CMS algorithm identifiers and verify binary round trips.

Confirm that the executable runs without separately installed OpenSSL libraries.

Document streaming, memory usage, and large-file limitations.

### Phase 2 — Native wrapper and Go bindings

Build a thin C wrapper around public OpenSSL EVP and CMS APIs.

Expose functionality for:

- Key and certificate generation.
- Certificate validation and fingerprinting.
- Encryption and decryption.
- Signing and verification.
- Sign-and-encrypt.
- Decrypt-and-verify.
- Envelope inspection.

Implement idiomatic Go bindings using CGO.

Use explicit native memory ownership, structured errors, and secure resource cleanup.

The production application must call libcrypto directly rather than invoke the OpenSSL CLI.

Retain the CLI for development and interoperability testing.

### Phase 3 — Vault and identity

Implement:

- Password initialization and unlocking.
- Encrypted database and attachment storage.
- Identity generation.
- Public identity exchange.
- Contact trust management.
- Password changes and vault locking.

### Phase 4 — Desktop application

Implement the Wails application, React/MUI interface, conversations, composer, contact management, and attachment handling.

### Phase 5 — Message exchange

Implement encrypted message export, global drag-and-drop import, automatic conversation routing, chronological ordering, and deduplication.

### Phase 6 — Backup and restore

Implement selective encrypted backup exports and restoration into a new vault.

### Phase 7 — Testing and distribution

Complete security testing, interoperability testing, performance measurements, and desktop packaging.

Validate each phase before proceeding. Use small, logically organized Git commits.

## 14. Security Requirements

- Never implement cryptographic primitives from scratch.
- Never silently downgrade algorithms.
- Never trust embedded certificates without identity validation.
- Never persist plaintext passwords, master keys, or private keys.
- Never release unauthenticated or signature-invalid plaintext.
- Never log sensitive information.
- Enforce parser, KDF, attachment, and resource limits.
- Prevent path traversal and unsafe archive extraction.
- Restrict frontend bindings and filesystem access.
- Disable unintended network requests and analytics.
- Use secure randomness and appropriate filesystem permissions.
- Clean up sensitive memory where practical.
- Pin dependencies and document security update procedures.

Document limitations involving OS swap, crash dumps, clipboard history, external viewers, and compromised endpoints.

Do not claim forward secrecy, anonymity, trusted timestamping, or complete metadata confidentiality.

## 15. Testing and Acceptance Criteria

Implement automated tests covering:

**Cryptography**

- CLI/native library interoperability.
- Incorrect recipient and signing keys.
- Tampered ciphertext and invalid signatures.
- Malformed CMS containers.
- Algorithm downgrade rejection.
- Binary content preservation.

**Vault**

- Correct and incorrect passwords.
- Password changes and interrupted operations.
- Locking and reopening.
- Encrypted storage persistence.
- Absence of unintended persistent plaintext.

**Messaging**

- Automatic routing to the correct contact.
- Out-of-order imports.
- Identical timestamps and timezone handling.
- Incoming/outgoing chronological ordering.
- Duplicate and conflicting messages.
- Unknown senders and changed keys.
- Batch imports across conversations.
- Draft preservation.
- Ordering after application restart.

**Backup**

- Full and selective backup exports.
- Restoration into a clean vault.
- Incorrect backup password.
- Tampered and corrupted backups.
- Restored identity can decrypt previously received messages addressed to its retained keys.
- Restored conversation history retains original ordering.
- Attachment contents remain byte-for-byte identical.

**Performance and native security**

- Test empty files, text, images, documents, and large binary files, including 1 GiB files.
- Measure throughput, peak memory usage, and binary size.
- Run native sanitizers, parser fuzzing, and Go race detection where applicable.

### End-to-end demonstration

Create separate Alice and Bob vaults.

1. Exchange public identities.
2. Verify contact fingerprints.
3. Alice exports three signed encrypted messages with attachments.
4. Bob imports them in reverse order.
5. All messages appear automatically in Alice's conversation in chronological order.
6. Bob replies and Alice imports the reply.
7. Bob exports an encrypted backup.
8. Restore Bob's backup into a clean application profile.
9. Confirm that identity, selected conversations, attachments, and decryption capabilities are preserved.

## 16. Repository and Distribution

Suggested structure:

```text
secure-chat/
├── frontend/
├── internal/
│   ├── crypto/
│   ├── vault/
│   ├── identity/
│   ├── contacts/
│   ├── messaging/
│   ├── storage/
│   ├── attachments/
│   └── backup/
├── native/
├── third_party/
├── scripts/
├── tests/
├── docs/
├── .github/workflows/
├── main.go
├── Makefile
└── README.md
```

Adapt the structure to the existing repository.

Provide reproducible commands for development, testing, building, and distribution.

The final application must run without separately installed OpenSSL, Go, or Node.js. Bundle frontend assets and required cryptographic libraries.

Provide platform-native packages, required license notices, dependency versions, and artifact checksums.

Document OS-level dependencies and macOS signing/notarization requirements.

Clearly distinguish tested platforms from planned platforms.

## 17. Engineering Principles

Prioritize security, correctness, maintainability, and user experience.

Avoid unnecessary abstraction, infrastructure, and dependencies.

Keep modules focused and interfaces straightforward.

Do not fabricate test results or mark untested functionality as complete.

Stop and report significant cryptographic compatibility problems rather than silently changing the specified security architecture.

The final deliverable should be a standalone, polished desktop application that enables two users to securely exchange messages and arbitrary files without requiring any server.
