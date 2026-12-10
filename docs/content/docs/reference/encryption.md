---
title: "How encryption works"
description: "What happens when Alice sends Bob a photo, and which password opens a backup."
weight: 12
---

## Before sending: exchange public identities

Alice gives Bob her public identity file (`.pqidentity`). It contains her name and two public keys. Her **public signing key** lets Bob check her signatures. Her **public encryption key** lets Bob send a message that her corresponding private key can open. Alice keeps both private keys in her vault. The identity file is signed and can be shared openly.

A fingerprint is a digest calculated from a public key. Matching fingerprints tell Alice and Bob they are looking at the same key. Alice and Bob compare both fingerprints through an independent channel, such as a call, then mark each other **Verified**. This ties the keys they received to people they recognize.

## What happens to a photo?

```mermaid
sequenceDiagram
    accTitle: Alice sends a photo to Bob
    accDescr: Alice signs the text and photo and encrypts them for Bob. A USB drive carries the encrypted file. Bob unlocks his vault, decrypts the file, and verifies Alice's signature.
    participant A as Alice’s app
    participant F as USB drive
    participant B as Bob’s app
    A->>A: Sign text and photo
    A->>A: Encrypt for Bob
    A->>F: Save encrypted file
    F->>B: Bob imports file
    B->>B: Decrypt and verify
    B->>B: Save in Bob’s vault
```

1. **Alice adds the photo to the chat.** Her app signs the text, attachment contents and intended recipient together. It encrypts the signed package for Bob using his public encryption key. This happens when Alice clicks **Add to chat**.
2. **Alice exports a copy.** The USB drive carries an encrypted `.pqmsg`. Someone who copies that file can see its size and an identifier for the recipient’s key. That identifier lets them recognize other messages addressed to the same key. The text, photo and attachment name are inside the encrypted package. A `.pqbatch` can also reveal how many messages it carries.
3. **Bob opens it.** Bob unlocks his vault with **his own password**. His app uses his private key to decrypt the file, checks Alice’s signature and confirms it was addressed to him. **Signature valid** means the signed content matches the signer’s key. **Verified** means Bob separately confirmed whose keys they are.

## What protects each copy?

| Copy | What protects it | What that means for you |
| --- | --- | --- |
| Your locked vault | The app generates a random vault key. Your master password unlocks that key, which protects chat history, stored identity keys and attachments through separate derived keys. | You can change your password without rewriting your history. The app cannot recover a forgotten password. |
| An exported message | The sender’s signature protects integrity. Encryption for the recipient protects the contents during transfer. | Bob can read Alice’s file with his own identity. They never need to exchange master passwords. |
| A backup (`.pqbackup`) | Each backup gets a new random encryption key, protected by the vault password **at the time of export**. The backup includes the identity’s private keys. | Keep that password with your recovery plan. A backup made before a password change still opens with the old password. |
| A photo saved from the attachment menu | **Save → Choose destination** writes a readable copy to the chosen location. | Anyone with access to that copy can view it. Locking Secure Chat protects the vault copy. |

Under the hood, OpenSSL uses ML-DSA-65 for signatures, ML-KEM-768 to establish a secret for Bob, and AES-256-GCM to encrypt the signed contents. On disk, Argon2id derives the key that unlocks the vault key, and SQLCipher encrypts the history database. See [exchange file formats](formats.md) for the message layout. For protection limits on an unlocked device, see the [threat model](threat-model.md).
