---
paths:
  - "**/*.go"
---

# Go Practices

## Types

- Never write `any` or `interface{}`, including in generic constraints, struct fields, and tests.
  Define a concrete type, a named constraint, or a small interface.
- Passing typed values to standard library parameters declared as `any` is fine, such as
  `json.Unmarshal(data, &request)`.
- Use structs for known shapes and named types for domain values that must not be mixed, such as
  identifiers of different entities.
- Never use unchecked type assertions.

## No magic strings

- Never put a string with business or protocol meaning directly in logic: roles, statuses, event
  names, header names, route segments, configuration keys, or error codes.
- Model closed sets as a named type with typed constants: `type Status string`.
- Convert external input at the boundary with a parsing function that returns the typed value or
  an error: `func ParseStatus(raw string) (Status, error)`.
- Put helpers in the package that owns the concept. No `utils`, `helpers`, or `common` packages.
- Human-readable messages, format strings, and test fixtures are not magic strings.

## Small files, no God files

- Each file owns one testable behavior, is named after it, and has its test beside it:
  `parse_status.go` and `parse_status_test.go`.
- Split by responsibility as soon as a file has a second reason to change, even under the limits.
- Linter limits: 200 code lines per file, 40 lines and 25 statements per function, cyclomatic
  complexity 10, and 3 exported structs per file.
- Never silence a linter with `//nolint`. Fix the design instead.

## Interfaces and dependencies

- Program to interfaces at every boundary: persistence, external services, clock, randomness,
  and other modules. A consumer never depends on a concrete collaborator.
- Declare the interface in the package that consumes it, named after the behavior it needs.
- Keep interfaces small, with at most 5 methods. Split them by what each consumer uses.
- Constructors accept interfaces and return concrete types: `func NewX(dep Dep) *X`.
- Inject dependencies through constructors. No mutable globals, `init`, or service locators.
  Concrete implementations are wired only in `main`.
- Test doubles implement the consumer's interface.
- Pure logic and value types need no interface. Add methods only when a consumer calls them (YAGNI).

## SOLID

- **Single responsibility:** each type and package has one reason to change.
- **Open/closed:** add behavior through a new implementation of an interface once a second variant
  really exists.
- **Liskov substitution:** every implementation honors the full contract, including its errors.
  When a second implementation exists, run the same contract tests against both.
- **Interface segregation:** consumers never depend on methods they do not call.
- **Dependency inversion:** domain code never imports infrastructure. Infrastructure implements
  interfaces owned by the domain.

## Errors and context

- Return errors for expected failures. Do not `panic`.
- Wrap with `%w` and inspect with `errors.Is` or `errors.As`.
- Pass `context.Context` as the first parameter of I/O operations. Never store it in a struct.
