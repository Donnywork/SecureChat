---
title: "Desktop acceptance checklist"
description: "Verify isolation, trust, message exchange, attachment integrity, and recovery on an installed build."
weight: 20
---

Use this run to decide whether a desktop build can exchange files offline, reopen both vaults, and recover Bob's identity from a backup. Record the OS and architecture, binary or installer revision, installer SHA-256, and a pass/fail result for each numbered check. Mark a check **not run** if the required platform or hardware is unavailable.

## Prepare the test

Launch Alice and Bob with fresh profile names, set separate passwords, and export both public identities to an exchange folder. Perform the first import during check 2 so you can observe the initial trust state. Keep the original exported envelopes. For the restore checks you will also need unused profile names `bob-full` and `bob-selective`. [Window launch commands and identity export steps](../getting-started.md)

Create three small files of your choice, such as an empty file, a text document, and a PNG. Record their SHA-256 hashes with `shasum -a 256` on macOS, `sha256sum` on Linux, or `Get-FileHash` in PowerShell. Once installation and runtime setup finish, the following checks can all run offline.

## Two-window conversation

| Check | Action | Pass condition |
| --- | --- | --- |
| 1. Isolated vaults | Open Alice and Bob simultaneously. Inspect **My identity** in both. Lock Bob with **Lock vault**, try Alice's password, then Bob's. | The two sets of fingerprints differ. Alice stays usable while Bob is locked. Only Bob's password opens his vault. |
| 2. Trust | Exchange public identities. Try **Copy as text** in one window and **Import → Paste text** in the other. Compare both contact fingerprints in each window and choose **Mark verified**. | Each accepted contact initially reads **Unverified**. Its badge becomes **Verified** after the explicit comparison and click. |
| 3. Export | Alice adds `A`, `B`, then `C` to the chat, each with a different attachment. Reopen the vault. In **Export messages…**, use **Clear selection**, then select `B` and `C`. Cancel the save, retry, and save their `.pqbatch`. Reopen the export dialog. Try **Select all**, then **Select unexported** and save `A` as a `.pqmsg`. | All three messages survive reopening. Cancelling keeps the selection. **Select all** includes previously exported messages and **Select unexported** selects just `A`. |
| 4. Reverse import | Leave an unfinished draft in Bob's Alice conversation. Drop the bundle into Bob’s window, then the single `A` file. Drop the bundle again. | The timeline reads `A, B, C`, each with **Signature valid**. Reimport adds no bubbles and the draft is still there. Displayed times are local. |
| 5. Bytes and reply | In Bob's window use **Save → Choose destination** on each attachment. Hash the saved files. Replace Bob's draft with `Reply`, add it to chat, and export it as a single `.pqmsg`. Drop the file in Alice's window. Quit and reopen both named profiles. | All three hashes match their originals, including the empty file. Both timelines show the three messages followed by the reply after unlocking. |
| 6. Wrong recipient and damaged file | Drop Alice's `A` envelope back into Alice's window. Then give Bob a file named `damaged.pqmsg` containing ordinary text. | Both imports report an error. Neither adds a message or silently attaches the invalid `.pqmsg` to a draft. |
| 7. Latest draft | In Alice's Bob conversation write a short draft, then replace it with more than 1 MiB of ASCII text. Press **Enter**. Shorten it to `Corrected`, add it to the chat, export it and import it at Bob. | The oversized edit stays visible and a limit error appears. Only `Corrected` arrives at Bob. |

To check routing with the wrong chat open, use a third named profile `carol`. Exchange identities with Bob, leave a draft in Bob's Carol conversation, then import a **new** Alice-to-Bob envelope there. Open Alice's conversation to find the imported message. Carol's draft and timeline should be unchanged.

## Backup and recovery

For each restore, repeat the launch command you used for Bob, changing only the profile name. For example, a tester using the installed macOS app runs `open -n -a '/Applications/Secure Chat.app' --args --profile bob-full`. Check the window title and confirm that the new profile shows **Create your vault** before selecting the backup.

1. **Prepare Bob.** Save an unsent draft, choose **Settings → Appearance → Dark**, and record Bob's two public fingerprints. In **Backup**, keep all selections enabled. Under **Save location**, choose a location outside your vault. Choose **Review selection**, record the counts, and click **Save encrypted backup** after entering Bob's current password. Confirm the saved path. Have Alice export one further message to Bob and hold it outside the vault until step 3.
2. **Check a failed restore.** Launch the `bob-full` profile. Select **Restore a backup**, enter a wrong backup password, and choose **Select backup and review**. Expect an error and no restorable summary. Retry in the same profile with the correct password and original file. The contact, message, draft, and file counts should match the export review.
3. **Prove recovery.** Choose **Restore into a new vault** and unlock. Compare Bob's fingerprints, Alice's verified badge, message order, draft, theme, and attachment hashes to the originals. Import the held-back envelope. Its readable text and **Signature valid** establish that restored Bob can still decrypt a new import addressed to his original keys.
4. **Check exclusions.** From original Bob export another backup. Clear **All conversations** and select Alice. Clear **All contacts and trust records**, **All attachments**, **Drafts in selected conversations**, and **Settings**. Review and save under a different filename. Restore into `--profile bob-selective`. Expect Bob's original identity, Alice and her trust record, and the selected history. Carol, if added, should be absent. The draft should be empty and **Appearance** should show **Follow system**, and attachment cards should read **Omitted from backup**. Reimport an original Alice envelope with an attachment. The existing message should gain its attachment without a duplicate bubble. Save it and compare its hash again.
5. **Check password changes.** In original Bob's **Settings**, change his master password, lock, and try both passwords. Expect only the new password to unlock. For a backup exported before the change, use a fresh restore profile to confirm that the new password fails and the original backup password still works.

## Developer checks and evidence

Run these on a configured build host from the repository root. `make smoke` needs a graphical session and creates a temporary vault. The large binary check needs enough free RAM and disk for several 1 GiB buffers and files. [Build prerequisites, measured memory, and platform evidence](build.md)

| Command | What to look for |
| --- | --- |
| `make test` | Go race suite passes, including profile isolation, routing, tie-breaking, duplicate/conflicting messages, mixed-file drops, and backup selection/restore limits. |
| `make smoke` | The native WebView imports a pasted identity, posts three messages, reopens the vault, and exercises the bulk export controls and a cancelled save. The peer recovers both exported messages and their attachment bytes. The smoke test chooses a backup path, saves it, and restores the three messages and the unsent draft. |
| `make cms-test openssl-test sanitize` | CLI round trip, upstream library tests, and native sanitizer checks finish successfully. |
| `go test ./internal/crypto -run '^$' -fuzz FuzzProfile -fuzztime=10s` | Parser fuzzing finishes without a crash or failing input. |
| `go test -v -tags large ./internal/chat -run '^TestGiBAttachment$' -count=1` | The receiver reads back the 1 GiB attachment and its digest matches. |

For sign-off, keep the package hash, failing step number, expected and actual results, and relevant command output. Native Windows installation, WebView2 launch, and file drops need a run on a Windows host. Dispose of the named test profiles and exchange files when the run is complete.
