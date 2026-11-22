# Development Practices

This project follows Extreme Programming (XP) with strict TDD and YAGNI.

## TDD

- Red, green, refactor. No production code without a failing test that demands it.
- Take the smallest step that makes the current test pass; refactor only on green.
- Design emerges from tests and refactoring, not from upfront diagrams.

## YAGNI

- Build only what the current requirement needs. No speculative abstractions, layers,
  interfaces, config options, or extension points "for later".
- Introduce an abstraction when a second real use or a test forces it, not before.
- Do not pick algorithms, libraries, or patterns until a concrete need shows up.

## Requirements source

- The client spec (nicfilms "Plataforma Inteligente de Reuniões" v2.0) defines **what** the
  product must do: functional requirements (RF-xxx), non-functional (RNF-xx), LGPD-xx, and
  acceptance criteria (CA-xx). Reference these IDs in issues, tests, and commits when relevant.
- Anything in the spec about **how** to build it is illustrative and must NOT be adopted by
  default: entity/table names, data model, endpoint paths, interface or provider names,
  architecture layers, pipelines. Names come from our own domain discussion and `GLOSSARY.md`.
- Acceptance criteria (CA-xx) are good candidates for acceptance tests once the feature is
  being built.

## Workflow

- Brainstorm the next slice with the user, agree on the smallest valuable behavior, then
  drive it test-first.
- Prefer vertical slices that deliver observable behavior over building horizontal layers.
