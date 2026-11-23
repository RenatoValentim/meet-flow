# Quality Gates

`.github/quality-gates.tsv` is the single source of truth for every gate across pre-production,
deploy, release, and post-release. `scripts/gates` runs what it marks as active.

- Run `make hooks` once per clone.
- Pre-commit runs formatting, lint, and short tests only for the Go packages in the commit. A commit
  with no Go package skips them.
- Pre-push runs `commit` and `push` gates. The test suite runs once, with race detection and
  coverage, and each test gate reads its result. Slow-client tests (`TestFunctionalSlow*`) and fuzz
  tests stay out of local hooks.
- CI runs every active gate in parallel jobs and is the final authority. `scripts/gates validate`
  fails when an active gate is missing from `.github/workflows/ci.yml`.
- Routine mutation testing runs in CI on pull requests, for changed packages, with the critical
  catalog. Full mutation testing runs only on ready pull requests to main, pushes to main, and
  before a deploy (call `.github/workflows/mutation-full.yml` from the deploy workflow). Neither
  has a local hook or a schedule.
- `.github/critical-mutations.tsv` holds the critical mutations the automatic tool cannot make.
  Adding Organization-scoped SQL or a Row-Level Security policy requires adding its mutations there;
  the `config` gate fails otherwise.
- Never bypass a gate with `--no-verify`, and never lower `COVERAGE_MIN` to make a change pass.
- When a change meets a pending gate's `activates_when`, activate that gate in the same slice:
  add a real Make target, then set its `status`, `scope`, and `target`.
- A gate is `active` only if it runs a real check. Never add placeholder or always-green targets.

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
