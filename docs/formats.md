# Exchange profile v1

This profile describes the application payloads before implementation. Use DER ContentInfo for both exchange objects. Reject trailing bytes, indefinite lengths, detached content, multiple recipients or signers, optional unsigned attributes, and unsupported versions. File suffixes are hints. Text armor is PEM (`PQ IDENTITY` or `PQ MESSAGE`) over exactly the corresponding DER object.

## Identity

`.pqidentity` is attached CMS SignedData over UTF-8 JSON. Fields are `version` (integer 1), `id` (random canonical UUIDv4), `name`, `created_at` (UTC RFC3339), `sign_cert`, and `kem_cert` (base64 DER). Certificates are public X.509v3. Display fingerprints as SHA-256 over DER SubjectPublicKeyInfo in lowercase hex. Recompute fingerprints from validated certificates. Key changes for a previously imported ID require a separate trust decision. Local pins include both fingerprints.

The self-issued ML-DSA-65 signing certificate has critical CA basic constraints with path length zero, critical digitalSignature and keyCertSign usage, and a subject key identifier. Its only allowed child in the application is the supplied ML-KEM-768 end-entity certificate with critical keyEncipherment usage, CA false, SKI, and matching AKI. Verify both certificate signatures and their explicit roles. The CMS signer must be the exact signing certificate named by the signed bundle. Signer verification uses no ambient trust roots. An identity's certificates confer no authority over other identity IDs.

## Message

`.pqmsg` is CMS AuthEnvelopedData over DER CMS SignedData. SignedData carries one attached binary package and the sender signing certificate. Use ML-DSA-65 with signed attributes and SHA-512 message digest. The recipient uses one RFC 9629 KEMRecipientInfo with ML-KEM-768, HKDF-SHA256, a 32-byte KEK, AES-256-Wrap and AES-256-GCM. Inspect actual algorithm positions and parameters before accepting output. Restrict GCM to a 12-byte IV and 16-byte tag. The signed package binds the sender and recipient.

Package encoding is uncompressed USTAR. The first regular entry, `message.json`, contains `version`, `message_id`, `sender_id`, `sign_fp`, `identity` (base64 of `.pqidentity`), `recipient_id`, `kem_fp`, `created_at`, `text`, and `attachments`. Each attachment descriptor contains a display `name` and byte `size`. The remaining regular entries are `files/0`, `files/1`, etc., in descriptor order. Check count, names, sizes, bounds and end of archive. Read entries directly. Never extract external paths or links. Accept at most 64 attachments, 1 MiB of message text, and 1 GiB of attachment data in total. Bound headers, identity and manifest separately before allocating. Serialize large imports to bound peak memory.

Hash the exact authenticated package bytes with SHA-256. Use `(sender_id, message_id)` as the database uniqueness constraint. A repeated digest is a duplicate. Any other digest under the same key is a conflict. Retain the original signed timestamp, compare using UTC instants, and break ties by sender ID then message ID. Use an opaque UUID for the export filename.
