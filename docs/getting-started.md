# Getting started with Secure Chat

You can try a complete conversation on one Mac. Open Alice and Bob in two windows, exchange their public identities, then pass a message file between them using a folder in Finder. Each window has its own encrypted vault. No server, Docker container, or network connection is needed to use the app.

## Open Alice and Bob on this Mac

From the repository root, run `make build` once, then run each launch command in its own Terminal tab so you can see startup messages.

```sh
make launch PROFILE=alice
make launch PROFILE=bob
```

If you installed the current DMG in Applications, you can use these commands instead. `-n` tells macOS to start another instance of the app.

```sh
open -n -a '/Applications/Secure Chat.app' --args --profile alice
open -n -a '/Applications/Secure Chat.app' --args --profile bob
```

Look for **Secure Chat — alice** and **Secure Chat — bob** in the window titles. In each window enter the matching display name, choose and confirm a different master password of at least 10 characters, and click **Create encrypted vault**. Save the passwords. There is no password recovery. On later launches with the same profile name you will see **Welcome back** and can choose **Unlock vault**.

| Launch | Vault on macOS, relative to `~/Library/Application Support/SecureChat/` |
| --- | --- |
| `--profile alice` | `profiles/profile-alice/vault/` |
| `--profile bob` | `profiles/profile-bob/vault/` |
| New process started without `--profile` | `vault/` |

On macOS, launching an already-open profile brings its window forward. Quit a profile with **⌘Q** before moving or renaming its vault folder. Opening the app from Finder can focus a running named profile. To open the default vault alongside Alice and Bob, start a new process with `open -n -a '/Applications/Secure Chat.app'`.

A profile name starts with a lowercase letter and can contain lowercase letters, digits, and hyphens, up to 32 characters. It selects a directory and a window title. The display name and keys live inside the vault. Two profiles under one OS login share the desktop and clipboard. To start a fresh test, pick two unused profile names.

## Install from a package

The installers and matching `.sha256` files are in `build/packages/` on the build machine. In a fresh checkout, build for your host with `make package` and the prerequisites in the [build instructions](../README.md#build-and-run).

| Platform | Verify the installer from its directory | Install and launch |
| --- | --- | --- |
| macOS on Apple Silicon | `shasum -a 256 -c SecureChat-macos-arm64.dmg.sha256` | Open the DMG, copy **Secure Chat** to Applications, then use the two `open -n` commands above to launch the test profiles. This local build has an ad-hoc signature. |
| Ubuntu ARM64 | `sha256sum -c secure-chat_0.1.0_arm64.deb.sha256` | Run `sudo apt install ./secure-chat_0.1.0_arm64.deb`, then open **Secure Chat** or run `secure-chat`. Stage GTK3 and WebKitGTK 4.1 runtime dependencies before going offline. |
| Windows x64 | In PowerShell, `(Get-FileHash .\SecureChat-windows-x64.exe -Algorithm SHA256).Hash` | Compare the printed hash with the [package table](../README.md#verification), then run the installer and open **Secure Chat** from Start. Install the Evergreen WebView2 runtime first if needed. For offline setup, stage its standalone installer. |

The refreshed macOS DMG includes `--profile`. The current `.deb` and Windows installer are from `442f1d2` and use a single vault per user. For the two-window test on those platforms, build the current source first. On Linux, use the two `make launch` commands above. On Windows, after installing a newly built package, run the following from PowerShell (adjust the path if you changed the installation directory). [Inspect package revisions and verify hashes](../README.md#verification)

```powershell
$app = "$env:LOCALAPPDATA\Programs\Secure Chat\secure-chat.exe"
Start-Process -FilePath $app -ArgumentList '--profile','alice'
Start-Process -FilePath $app -ArgumentList '--profile','bob'
```

Linux stores the `SecureChat` directory under `$XDG_CONFIG_HOME`, or `~/.config` by default. Windows stores it under `%APPDATA%`. Named profiles use the same relative layout shown above.

## Exchange and verify identities

Click your name at the bottom of the sidebar for **My identity**, **Contacts**, **Settings**, **Backup**, and **Lock vault**. Use the magnifying glass beside **Secure Chat** to search conversations. The round panel button hides the sidebar, then appears beside the conversation title so you can reopen it. **New chat** also opens your contacts.

1. Create an exchange folder in Documents, outside the vault directories. Inside it, create `from-alice` and `from-bob` so files with the same suggested name stay separate.
2. In Alice's **My identity** panel click **Browse…**, select `from-alice`, then click **Save identity file**. The panel shows the full saved path. You can also pick **Downloads** or **Secure Chat Exports** from **Save location**. Repeat in Bob's window with `from-bob`. On the older Linux and Windows installers, **Export identity** opens the save dialog directly.
3. Drop Alice's identity into Bob's window. In **Review incoming identity**, check the name and fingerprints and choose **Accept identity**. Repeat in the other direction. Each contact starts as **Unverified**. You can also use **Import → Files → Choose files**, or **Copy as text** followed by **Import → Paste text → Import text**.
4. In Bob's **Contacts**, click Alice's trust badge. In Alice's **My identity**, expand **Compare public key fingerprints**. Compare both SHA-256 fingerprints. The signing fingerprint identifies the public key Bob uses to verify Alice's messages. The encryption fingerprint identifies the public key Bob uses to send messages to Alice. Click **Mark verified** only if both match. In Alice's window, verify Bob the same way. In a real exchange, compare the values over an independent channel such as a call with the person.

## Send a message and get a reply

1. In Alice's sidebar select Bob. Type `Hello Bob` and choose **Attach files…**. You can select several files in the same dialog (Command-click on Mac, Ctrl-click on Windows or Linux). The composer lists their names, count and total size. All selected files, including existing `.pqmsg` files, travel inside one new encrypted message. To read incoming `.pqmsg` files instead, drop them into the window or use **Import → Choose files**.
2. Click the **↑** button to add the message or press **Enter**. Use **Shift+Enter** for a new line. Write a second message and add it too. Both messages stay in Alice’s vault as **Ready to export**, even if she closes the app.
3. Choose **Export messages…** in the conversation header. New messages are preselected. Use **Select unexported**, **Select all**, or **Clear selection** to change the selection, then click **Save 2 messages…**. Save the `.pqbatch` in `from-alice`, then drop that one file into Bob’s window. Bob sees two separate messages, each with its own attachments. To save an attachment outside the vault, choose **Save → Choose destination**.
4. In Bob’s window, add a reply to the chat and open **Export messages…**. Select just the reply and choose **Save 1 message…** to save a `.pqmsg`. Drop it into Alice’s window. Older app builds can read single `.pqmsg` files. Both participants need a build with bundle support to exchange `.pqbatch` files.

If a message file is rejected, check that you opened the recipient's window and transferred the complete file. If the app rejects a draft over 1 MiB of text, shorten the edit and try again. Cancelling an export keeps your selection and queued messages available for retry.

## Back up, restore, and finish the test

In Bob's **Backup** panel, choose **Save location → Choose location…** and select a filename and folder outside the profile directories. Leave the default selections on, choose **Review selection**, check the counts, enter Bob's current master password, and click **Save encrypted backup**. The panel shows the full path after saving. The `.pqbackup` contains Bob's private keys and keeps the password used at export.

To try restoring, launch the same binary with `--profile bob-restore` (choose a new name if it already exists). From **Create your vault**, choose **Restore a backup**, enter the backup password, and click **Select backup and review**. Pick the backup, check the summary, choose **Restore into a new vault**, then unlock with the backup password. Compare the restored fingerprints and history with Bob's original window. For continued use, choose one copy of Bob's identity. Independent copies do not synchronize.

Quit the test windows when finished. To keep the test for later, leave the directories in place. To discard it, remove only the named test profile folders you created and the test files in your exchange folder. The default vault has its own directory as shown above. For a repeatable sign-off with expected results, follow the [acceptance guide](acceptance.md).
