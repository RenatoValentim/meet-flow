# Quality Gates

`.github/quality-gates.tsv` is the single source of truth for every gate across pre-production,
deploy, release, and post-release. `scripts/gates` runs what it marks as active.

- Run `make hooks` once per clone.
- Pre-commit runs formatting, lint, and short tests only for the Go packages in the commit. A commit
  with no Go package skips them.
- When `web/` changed, pre-commit and pre-push also run `make web-check` (lint, types, Vitest). Playwright (`ui-ux-tests`) runs only in
  `web.yml`, which runs only when `web/` changes; Go CI and mutation testing ignore `web/`.
- Pre-push runs `commit` and `push` gates. The test suite runs once, with race detection and
  coverage. `suite-tests` and `coverage-tests` read its result. Slow-client tests
  (`TestFunctionalSlow*`) and fuzz tests stay out of local hooks.
- CI runs every active gate in parallel jobs and is the final authority. `scripts/gates validate`
  fails when an active gate is missing from `.github/workflows/ci.yml` or `.github/workflows/web.yml`.
- Mutation testing is not in the catalog. On every push to main it mutates, in parallel shards, only
  the production lines added or changed since the last commit that passed it, so a failed or cancelled
  run is covered by the next one. The critical mutants of a package run in full whenever any of its
  production files changes, and all of them run when `go.mod` or `go.sum` changes. A change only to
  tests or lint configuration runs none, so a weakened test is not detected until production code
  changes. With no passing commit yet it mutates every product package.
  `internal/postgres` gets only its critical catalog mutants: each automatic mutant there runs the
  database suite, and the whole package took over two hours. A deploy
  calls `.github/workflows/mutation-full.yml` with `deploy: true` and `issues: read` only to check
  that no incident is open; it runs no mutants. Never make it a required check: it must not hold up
  integration. A failure opens a `priority-full-mutation-failure` issue and blocks deploys until a
  later push to main passes.
- A surviving mutant fails the run and opens that incident. Add a test that detects it. Only a
  mutant no test can ever detect goes in `.github/accepted-mutants.tsv`, with the reason. Each entry
  must match exactly one source line; the `config` gate fails otherwise.
- Mutation testing never runs on pull requests, local hooks, or a schedule.
- `.github/critical-mutations.tsv` holds the critical mutations the automatic tool cannot make.
  Adding Organization-scoped SQL or a Row-Level Security policy requires adding its mutations there;
  the `config` gate fails otherwise.
- Threat models are approved in review. Read the threats mapped to a ticket before building it.
- Do not add or extend verification tooling (gates, mutation runner, test harness) until a product
  ticket needs it. Adding required critical mutations is not an extension.
- Never bypass a gate with `--no-verify`, and never lower `COVERAGE_MIN` to make a change pass.
- When a change meets a pending gate's `activates_when`, activate that gate in the same slice:
  add a real Make target, then set its `status`, `scope`, and `target`.
- A gate is `active` only if it runs a real check. Never add placeholder or always-green targets.

## Time budgets

The project integrates many times a day, so no check may hold up integration.

| Stage | Budget |
|---|---|
| Pre-commit | 15 seconds |
| Pre-push | 2 minutes |
| Required CI | 5 minutes |

- Exceeding a budget is a defect. `scripts/gates` reports it; fix it in the next change.
- Meet a budget through scoping, caching, parallelism, shared Postgres, or moving a slow test to the
  right stage. Never by removing or weakening a check. If that is impossible, raise the tradeoff
  with the project owner.

## Black-box verification of user interfaces

Applies once a web portal or mobile app exists.

- Automated end-to-end tests are required, but passing them does not finish a UI change.
- Before reporting a UI change as done, open the running app with Playwright or Chrome DevTools
  and use it as a user: click every affected control and walk every affected flow, including
  empty, error, and permission-denied states.
- Report what was exercised and what was not.
- The project owner also runs manual black-box tests periodically. Agent verification never
  replaces them.
- Every defect found in black-box testing gets a failing automated test before the fix.
