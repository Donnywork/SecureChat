---
title: "Back up or recover a vault"
description: "Choose what to keep, restore into a fresh profile, or start over after a lost password."
weight: 30
---

## Save a backup

Click your name in the sidebar and open **Backup**. All conversations and available attachments start selected.

1. Select the people whose conversations you want to keep. Each row shows its estimated contribution. The total at the top shows the estimated encrypted file size in bytes, including identity, contact records, settings and archive overhead.
2. In **Attachments**, sort by **Largest first** or **Smallest first** and select individual files. **Preview** opens a local thumbnail for supported JPEG and PNG images up to 4 MiB and four million pixels. Turning off drafts also removes draft-only files from the list.
3. Choose a save location outside the vault. Click **Review selection** and expand each conversation to check the included files. Enter your current master password and click **Save encrypted backup**. The panel displays the saved path.

The `.pqbackup` contains your private identity keys. A fresh random key protects the contents with streaming AES-256-GCM and HKDF-SHA-256. Argon2id derives the key that wraps it from the master password used at export (64 MiB, three passes, parallelism four). Store it somewhere you can access if the device is lost. A selected conversation includes the contact keys it needs. Attachments excluded from a backup appear as **Omitted from backup** after restore. Omitting any attachment from an outgoing message also omits its complete encrypted message envelope.

## Restore into a fresh profile

1. Choose **Restore a backup** from **Backup** or the lock screen. Enter an unused profile name, such as `bob-restore`, and click **Continue to restore**. A new window opens. On first launch, choose **Restore a backup** to restore directly into the empty profile.
2. Enter the master password used when the backup was saved, then choose **Select backup and review**. Pick the `.pqbackup` and check the summary.
3. Select **Restore into a new vault**. Unlock with the backup password and compare the fingerprints, history, and attachments with the original. Choose one copy for continued use. Restored copies have the same identity and evolve independently.

## Lost password or fresh start

> [!IMPORTANT]
> The master password cannot be recovered. A backup can restore your identity if you remember **that backup’s password**. Changing the vault password leaves older backups protected by the password used at export.

For a new identity, launch a previously unused profile name and create a vault. To reuse an existing profile name, **quit that profile**, rename its entire `vault` folder to an unused name such as `vault-old`, then reopen the same profile. Keep the old directory in case you remember the password. Contacts will need to accept and verify your new identity.

| System | Application data directory |
| --- | --- |
| macOS | `~/Library/Application Support/SecureChat/` |
| Linux | `$XDG_CONFIG_HOME/SecureChat/`, or `~/.config/SecureChat/` |
| Windows | `%APPDATA%\SecureChat\` |

Under that directory, the default vault is `vault/`. For `--profile bob` it is `profiles/profile-bob/vault/`. Inside the vault, `bootstrap` holds the password-wrapped vault key. Move the directory as a unit to keep it with the encrypted database and attachment files.
