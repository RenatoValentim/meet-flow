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
- Process: XP, strict TDD, YAGNI. Client spec defines what, never how. See `.claude/rules/development-practices.md`.
- User experience: first-class requirement in every decision. See `.claude/rules/user-experience.md`.
- Comments: none, except documentation of declarations used by other code. See `.claude/rules/code-comments.md`.
- Stack: Go (proposed, see `docs/adr/0001-use-go-for-backend.md`) modular monolith on Postgres 18. Concrete collaborators are wired only in `cmd/meet-flow`.
- Tests: levels are selected by name prefix (`TestAcceptance`, `TestFunctional`, `TestComponent`, `TestIntegration`, `Fuzz`) and run with `make <level>`. Tests needing Postgres use `pgtest.Database(t)` and require Docker; Testcontainers starts one container per test run and removes it even if the run is killed.
- Deployment order: `meet-flow migrate`, then once `meet-flow create-first-platform-admin <email>` with the password on stdin, then `meet-flow serve`. Settings are the `MEET_FLOW_*` variables in `cmd/meet-flow/*settings.go`; back up the data keys as `docs/operations/data-keys.md` says.
- Go: no `any`, no magic strings, no God files, explicit types, SOLID, depend on consumer-owned interfaces. See `.claude/rules/go-practices.md`.
- Web client: `web/` (React, Vite, Ionic React iOS mode, pnpm). Dev needs https, a seeded API, and Mailpit. See `web/README.md`.
- Quality gates: `make hooks` once per clone, `scripts/gates run push` for the local gates. CI runs every active gate. See `.claude/rules/quality-gates.md`.

## Agent skills

### Issue tracker

Issues live in GitHub Issues (`RenatoValentim/meet-flow`) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at repo root. See `docs/agents/domain.md`.
