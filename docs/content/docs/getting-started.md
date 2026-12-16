---
title: "Send your first message"
description: "Try a complete exchange on one computer using Alice and Bob, or follow the same steps with a contact."
weight: 20
---

## Open two profiles

After [installing the app](install.md), start Alice and Bob in separate windows. On Linux, use two terminals. If you built from source, use `make launch PROFILE=alice` and `make launch PROFILE=bob` in separate terminals.

```sh {tab="macOS" group="platform" value="macos"}
open -n -a '/Applications/Secure Chat.app' --args --profile alice
open -n -a '/Applications/Secure Chat.app' --args --profile bob
```

```sh {tab="Linux" value="linux"}
secure-chat --profile alice
secure-chat --profile bob
```

```powershell {tab="Windows" value="windows"}
$app = "$env:LOCALAPPDATA\Programs\Secure Chat\secure-chat.exe"
Start-Process -FilePath $app -ArgumentList '--profile','alice'
Start-Process -FilePath $app -ArgumentList '--profile','bob'
```

Check the profile name in each window title. Enter Alice or Bob as the display name, choose a different master password of at least 10 characters for each, then click **Create encrypted vault**. Save both passwords. On two devices, each person can simply launch the app and create their own vault.

To open an existing vault, choose **Open another vault…** on the lock or setup screen. Select the file named `bootstrap` inside its vault folder, then enter that vault’s master password in the new window. Keep `bootstrap`, `history`, and `files/` together when moving a vault.

If a portable drive disconnects while the window is locked, reconnect it at the original location. If you moved the vault, quit its original window first to release the lock. Launch Secure Chat again and choose **Open another vault…** to select `bootstrap` at the new location.

New vaults follow your system appearance. Choose **Settings → Appearance** to select **Light**, **Dark**, or **Follow system**.

## Exchange identities

1. Click your name at the bottom of the sidebar and open **My identity**. Choose **Browse…** and **Save identity file**. Give the public `.pqidentity` file to the other person.
2. Drop the other person’s file into your window and click **Accept identity**. For a text-only channel, use **Copy as text**, then **Import → Paste text → Import text** on the receiving side.
3. Open **Contacts** and click the contact’s trust badge. Compare **both** fingerprints with the values in their **My identity → Compare public key fingerprints**, using an independent channel such as a phone call. If both match, click **Mark verified**. Repeat in the other direction.

## Send and reply

1. Select Bob in Alice’s sidebar. Type a message and optionally choose **Attach files…**. Press **Enter** or click **Add to chat**. **Shift+Enter** adds a line break. Add a second message the same way.
2. Open **Export messages…**. New messages are preselected. Save the selection and transfer the resulting file to Bob. A single message produces a `.pqmsg`; several produce one `.pqbatch`.
3. Drop the file into Bob’s window. Each message appears separately in Alice’s conversation with **Signature valid**. Use **Save → Choose destination** on an attachment to save a plaintext copy.
4. Have Bob add and export a reply, then drop it into Alice’s window. Reimporting the same file leaves one copy of each message in the timeline.

After dropping several files, wait for the import to finish and check the attachments before choosing **Add to chat**. To repair missing or damaged incoming attachments, import the original message again. When you save an attachment or export messages to an existing file, the app asks you to confirm replacement.

| Export control | What it selects |
| --- | --- |
| **Select unexported** | Outgoing messages you have yet to export. |
| **Select all** | Outgoing messages, including previously exported ones. |
| **Clear selection** | Clears every checkbox so you can pick messages individually. |

One export holds up to 128 messages. Larger lists show **Select first 128** or **Select first 128 unexported**. Cancelling the save dialog keeps the current selection. Both apps need bundle support to exchange a `.pqbatch`.

> [!TIP]
> Drop an incoming message into the window to **read** it. Choosing the same file with **Attach files…** sends it as an attachment inside a new message.

Next, [back up Bob’s vault and try restoring it](backup.md).
