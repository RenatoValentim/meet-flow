# Code Comments

Code compiles, runs, and is verified by tests. Comments are not, so they drift from the code
and mislead both people and agents. Do not write comments.

## The only exception

Documentation comments on functions, methods, types, and similar declarations meant to be used
by other code.

- Describe the contract: what it does, its inputs, outputs, and errors. Not how it works inside.
- When behavior changes, update the documentation comment in the same change.
- Compiler and tool directives are code, not comments, and are allowed.

## What to do instead

- Warning or constraint: enforce it in code with types, validation, returned errors, or a test.
- Unclear logic: rename, or extract a well-named function or constant.
- Reason behind a decision: record it in an ADR (`docs/adr/`) or the commit body.
- Pending work: open an issue. No `TODO` or `FIXME` in code.
- Disabled code: delete it. Git keeps the history.
