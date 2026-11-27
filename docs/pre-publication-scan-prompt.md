# Pre-publication privacy scan

Audit this repository before it goes public on GitHub. Run a read-only scan locally and report any credentials or personal information that publication could expose. Keep repository contents and credential checks offline. Redact sensitive values in tool output and in your report, including values embedded in filenames.

## Where to look

- Inspect the exact contents staged for commit as well as the working files. Include dotfiles, untracked files, and ignored files that could be bundled in a release. Check what the build and packaging scripts actually include.
- Scan the history reachable from every locally available branch and tag, including deleted files and earlier versions. Check commit messages, author and committer identities, and annotated tag metadata. A clean checkout can still have a secret in its history.
- Review source, documentation, workflows, configuration, fixtures, logs, and release artifacts. For this chat app, pay particular attention to sample profiles, message exports, attachments, and screenshots. Inspect archives, images, and their metadata where available.

## What to look for

- Look for passwords, API tokens, private keys, signing credentials, recovery phrases, session cookies, and credentials embedded in URLs. Use a local secret scanner with redaction enabled if available. Supplement it with targeted local searches that return locations without printing matching values.
- Look for personal email addresses, phone numbers, home addresses, government or account identifiers, usernames in absolute paths, and real identities or conversations in sample data. Review matches in context. If a contributor identity or contact address might be intentionally public, flag it for the owner's review. Treat a fixture as synthetic only when there is evidence for that conclusion.

## What to report

Lead with any issue that should block publication. For each finding, give the type of data, a redacted repo-relative location and line number or short commit ID where possible, how it could reach GitHub, and a specific fix. Identify whether the item is committed, staged, present only on disk, or included in a release artifact. For an exposed credential, recommend revocation or rotation and identify any history or artifacts that also need cleanup.

List the branches, tags, artifacts, and file types you checked, along with any gaps such as shallow history or unreadable archives. If you find nothing, say “No findings in the scanned scope” and describe what that scope covered.
