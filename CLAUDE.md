# meet-flow

Keep this file short (target < 200 lines). Put topic-specific guidance in the places below instead of growing this file.

## Where things live

| What | Where | Loaded |
|---|---|---|
| Always-on conventions (commits, language, style) | `.claude/rules/*.md` | every session |
| File-scoped conventions | `.claude/rules/*.md` with `paths:` frontmatter | when matching files are touched |
| Multi-step workflows, reference material | `.claude/skills/<name>/SKILL.md` | on demand |
| Reusable prompts / slash commands | `.claude/commands/<name>.md` | when invoked |
| Domain vocabulary and decisions | `GLOSSARY.md`, `docs/adr/` | read when relevant |
| Hard enforcement (block an action) | hooks in `.claude/settings.json` | always, deterministic |

Rule of thumb: if it applies to every task, make it a rule; if only to some tasks, make it a skill; if it must never be violated, make it a hook.

## Project essentials

- Language: English everywhere. See `.claude/rules/language.md`.
- Commits: Conventional Commits. See `.claude/rules/commit-conventions.md`.
- Stack, build, and test commands: add here once defined (or in a scoped rule).

## Agent skills

### Issue tracker

Issues live in GitHub Issues (`RenatoValentim/meet-flow`) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at repo root. See `docs/agents/domain.md`.
