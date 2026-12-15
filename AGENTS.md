# Worktrees

Make all changes in a separate Git worktree on a task branch. Never edit files, resolve conflicts, or commit directly on `main`.

- Run `git fetch origin main` and `git worktree list` before starting work.
- Reuse the task's worktree if it exists. Otherwise, create a sibling worktree from the latest `origin/main` with `git worktree add --no-track -b <branch> ../<worktree> origin/main`.
- Edit files, build, test, and commit in the task worktree.
- Fetch `origin/main` again before opening a pull request. If it has advanced, integrate the changes on the task branch and rerun the affected checks.

# Commit messages

Use `type(scope): description` for every commit subject. Choose a Conventional Commits type such as `feat`, `fix`, `docs`, `test`, or `ci`. Name the affected area in the scope and write a short imperative description.

Leave a blank line after the subject. Write the body as one or more Markdown bullets beginning with `- `. Each bullet should explain a concrete change or its reason. Use the same format when composing a squash commit.

```text
fix(backup): preserve the selected destination on retry

- Keep the selected path available after a cancelled save.
- Clear the path when the vault locks.
```
