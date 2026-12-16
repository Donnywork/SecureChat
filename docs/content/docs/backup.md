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

If a draft edit failed to save, correct it or choose **Discard edit** before including that draft. You can also clear **Drafts in selected conversations** or exclude the affected conversation.

If an outgoing message’s encrypted export file is missing or damaged, review the contact and timestamp. Select **Keep the messages without their export files** to preserve the text and selected attachments. Those messages show **Export unavailable**. Other complete messages can still be exported.

Some damage only becomes apparent when the app reads a file during a save. If the save stops, choose **Review selection** again. If you recover the original file before saving, review the selection again to include it.

For an existing file, check the full path, size, and modification time in the confirmation dialog. Choose **Replace** to overwrite that file or **Cancel** to keep it and pick a different name.

If the vault changes after review, choose **Review selection** again. The app keeps your chosen location. If a file appears or changes at that location before you save, use **Change location…** to pick a new name or confirm which file to replace.

The `.pqbackup` contains your private identity keys. A fresh random key protects the contents with streaming AES-256-GCM and HKDF-SHA-256. Argon2id derives the key that wraps it from the master password used at export (64 MiB, three passes, parallelism four). Store it somewhere you can access if the device is lost. A selected conversation includes the contact keys it needs. Attachments excluded from a backup appear as **Omitted from backup** after restore. Omitting any attachment from an outgoing message also omits its complete encrypted message envelope.

If the backup metadata would exceed 64 MiB, Secure Chat stores message text separately inside the same encrypted archive. **Review selection** identifies these format 2 backups. Use this release or a newer one to restore them. Smaller backups keep format 1. The 64 MiB limit still applies to the remaining metadata, including drafts.

## Recover history without the attachment folder

If `files/` is missing but `bootstrap` and `history` are intact, unlock with your usual password. Secure Chat opens the vault in **read-only recovery**. Choose **Back up history** to save a separate encrypted copy. It can include your identity, contacts, messages, drafts and settings. File names and sizes remain visible, but the copy lacks attachment contents and outgoing export files. Keep any complete backup.

Lock the vault before reconnecting the original folder, then unlock again. Use a separate physical `files/` directory for each vault. A link to another folder or an attachment directory already in use prevents unlock.

## Restore into a fresh profile

1. Choose **Restore a backup** from **Backup** or the lock screen. Enter an unused profile name, such as `bob-restore`, and click **Continue to restore**. A new window opens. On first launch, choose **Restore a backup** to restore directly into the empty profile.
2. Enter the master password used when the backup was saved, then choose **Select backup and review**. Pick the original `.pqbackup` file directly and check the summary. Restore accepts regular files only.
3. Select **Restore into a new vault**. Unlock with the backup password and compare the fingerprints, history, and attachments with the original. Choose one copy for continued use. Restored copies have the same identity and evolve independently.

If a restore is interrupted, reopening the profile removes temporary restore folders marked by the app. Older, unmarked `.restore-` folders may contain a vault that still opens with the backup password. If the app flags one, quit and check the profile folder. Keep the old folder until you have verified a working copy.

## Lost password or fresh start

> [!IMPORTANT]
> The master password cannot be recovered. A backup can restore your identity if you remember **that backup’s password**. Changing the vault password leaves older backups protected by the password used at export.

If Settings warns that your new password is active but the disk could not confirm the change, use the new password. Keep the old one too until you have restarted and confirmed that you can unlock the vault.

For a new identity, launch a previously unused profile name and create a vault. To reuse an existing profile name, **quit that profile**, rename its entire `vault` folder to an unused name such as `vault-old`, then reopen the same profile. Keep the old directory in case you remember the password. Contacts will need to accept and verify your new identity.

| System | Application data directory |
| --- | --- |
| macOS | `~/Library/Application Support/SecureChat/` |
| Linux | `$XDG_CONFIG_HOME/SecureChat/`, or `~/.config/SecureChat/` |
| Windows | `%APPDATA%\SecureChat\` |

Under that directory, the default vault is `vault/`. For `--profile bob` it is `profiles/profile-bob/vault/`. Inside the vault, `bootstrap` holds the password-wrapped vault key. Move the directory as a unit to keep it with the encrypted database and attachment files.
