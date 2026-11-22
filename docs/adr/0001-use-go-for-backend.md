# 1. Use Go for the backend

- **Status:** Proposed
- **Date:** 2026-11-22

## Context

The first increment covers organizations, users, invitations, departments, and permissions. It
runs on a small VPS with Docker Compose. Later increments add resumable audio upload. The project
follows strict TDD and YAGNI, so fast tests and little framework machinery matter.

## Decision

Build the backend in Go.

## Consequences

- Low memory use and small images fit an inexpensive VPS.
- `go test` keeps the red-green-refactor loop fast and needs no framework.
- Authentication and permissions are built from small, tested pieces instead of a framework.
- PDF generation has a weaker native ecosystem and will need a separate approach when it arrives.
- Reopen this decision if nicfilms requires Java or will maintain the system with a Java team.
