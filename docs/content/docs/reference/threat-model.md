---
title: "Threat model"
description: "What the vault and message checks protect, and what an observer or an unlocked device can still reveal."
weight: 30
---

Alice and Bob transfer encrypted files over an untrusted channel. A contact may send arbitrary inputs. An attacker may copy a locked profile or backup, replay a valid message, change its outer envelope, or substitute an identity at first contact. Trust starts with an independent comparison of both public key fingerprints. A self-signature only establishes possession of the signing key.

## Boundaries

* The embedded React UI handles presentation, transient text, and bounded previews. Go owns file dialogs, the vault lifecycle, trust decisions, the database, and background work. The native wrapper calls the bundled libcrypto. The CLI uses throwaway inputs for development tests only.
* Import takes one immutable input through size and structure checks, authenticated decryption, signature and identity checks, recipient binding, and local trust policy. Only fingerprint and identity information can reach the approval screen before acceptance. Approval revalidates the original envelope under the session lock. A database transaction detects conflicts and commits the message. Never publish provisional output from a CMS decrypt or verify BIO.
* A random vault master key survives password changes. The bootstrap header contains the format marker and random salt. AES-GCM authenticates the header when wrapping the master key. The format fixes the Argon2id settings in code. HKDF separates database, PKCS#8, and attachment keys. Key SQLCipher before any schema reads, require its cipher version, and force memory-only temporary storage. Store blobs under opaque IDs. Durably publish immutable encrypted files before committing their references. An interruption can leave a reclaimable unreferenced file.
* Vault creation and restore build a private sibling directory, sync its contents, and publish only a complete vault. Change passwords by durable atomic replacement of the bootstrap. Locking cancels pending work, invalidates handles, closes SQLCipher, and clears accessible plaintext. An old bootstrap copy remains susceptible to its old password. A backup retains its own password.
* A selective backup takes a consistent snapshot with the necessary identity, private keys, and historical contact keys. Encrypt the stream under a fresh random key wrapped with a separately salted password key. Authenticate through EOF before preview or publication. Omitting attachments must also omit any signed packages and cached envelopes containing them. Expose omissions explicitly when restoring or re-exporting.
* Treat every attachment name as display text. Persist no message data in browser storage. Bundle assets, disable remote Markdown content and navigation, and avoid serving plaintext through cacheable URLs. Verify plaintext residue after exit and simulated interruption on each target.

## Limits

Malware on an unlocked endpoint can read plaintext. OS swap, crash dumps, clipboard managers, external viewers, backups made by the OS, and user-selected plaintext exports can retain data. File sizes, traffic timing, recipient identifiers, and filesystem activity can be observable. Compromise of long-lived keys can expose earlier messages. A signed creation time reflects the sender's clock. There is no password recovery.

## Target hosts

The Wails 3.1.0 build passed native window smoke tests on macOS ARM64 and under GTK3 on Debian ARM64. The earlier Ubuntu offline and profile-residue checks used Wails 2. Native Windows runtime validation and distribution signing remain outstanding. [Build and validation](../development/build.md)
