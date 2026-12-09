# Commit messages

Use `type(scope): description` for every commit subject. Choose a Conventional Commits type such as `feat`, `fix`, `docs`, `test`, or `ci`. Name the affected area in the scope and write a short imperative description.

Leave a blank line after the subject. Write the body as one or more Markdown bullets beginning with `- `. Each bullet should explain a concrete change or its reason. Use the same format when composing a squash commit.

```text
fix(backup): preserve the selected destination on retry

- Keep the selected path available after a cancelled save.
- Clear the path when the vault locks.
```
