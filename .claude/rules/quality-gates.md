# Quality Gates

`.github/quality-gates.tsv` is the single source of truth for every gate across pre-production,
deploy, release, and post-release. `scripts/gates` runs what it marks as active.

- Run `make hooks` once per clone. Pre-commit runs `commit` gates; pre-push and CI run all active
  gates.
- Never bypass a gate with `--no-verify`, and never lower `COVERAGE_MIN` to make a change pass.
- When a change meets a pending gate's `activates_when`, activate that gate in the same slice:
  add a real Make target, then set its `status`, `scope`, and `target`.
- A gate is `active` only if it runs a real check. Never add placeholder or always-green targets.
