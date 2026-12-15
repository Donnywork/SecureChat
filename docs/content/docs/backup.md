---
title: "Back up or recover a vault"
description: "Choose what to keep, restore into a fresh profile, or start over after a lost password."
weight: 30
---

## Save a backup

Click your name in the sidebar and open **Backup**. Select the conversations, contacts, attachments, drafts, and settings to include. Under **Save location**, click **Choose location…** and choose a filename and folder outside the vault. Choose **Review selection**, check the counts, enter your current master password, and click **Save encrypted backup**. The panel displays the saved path.

For an existing file, check the full path, size, and modification time in the confirmation dialog. Choose **Replace** to overwrite that file or **Cancel** to keep it and pick a different name.

If the vault changes after review, choose **Review selection** again. The app keeps your chosen location. If a file appears or changes at that location before you save, use **Change location…** to pick a new name or confirm which file to replace.

The `.pqbackup` contains your private identity keys. Store it somewhere you can access if the device is lost. A selected conversation includes the contact keys it needs. Attachments excluded from a backup appear as **Omitted from backup** after restore.

## Restore into a fresh profile

1. Launch an unused [named profile](getting-started.md), such as `bob-restore`.
2. On **Create your vault**, choose **Restore a backup**, enter the password the backup used when saved, then choose **Select backup and review**. Pick the `.pqbackup` and check the summary.
3. Select **Restore into a new vault**. Unlock with the backup password and compare the fingerprints, history, and attachments with the original. Choose one copy for continued use. Restored copies have the same identity and evolve independently.

If a restore is interrupted, reopening the profile removes temporary restore folders marked by the app. Older, unmarked `.restore-` folders may contain a vault that still opens with the backup password. If the app flags one, quit and check the profile folder. Keep the old folder until you have verified a working copy.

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
