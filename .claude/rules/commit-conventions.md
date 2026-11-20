# Commit Conventions

Follow [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).

## Format

```
<type>(<optional scope>): <description>

<optional body>

<optional footer>
```

- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`
- Description: imperative mood, lowercase, no trailing period, max ~72 chars
- Body: explain what and why, not how; wrap at ~100 chars
- Breaking change: `!` after the type/scope (`feat(api)!: ...`) and a `BREAKING CHANGE:` footer
- Reference issues in the footer: `Closes #12`
- One logical change per commit
- Always in English, regardless of the language used in the conversation

## Examples

```
feat(calendar): add recurring meeting support

Closes #14
```

```
fix: prevent duplicate invites on retry
```
