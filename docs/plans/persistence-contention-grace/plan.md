---
created: 2026-12-31
status: implemented
requirements:
  - REQ-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007
system_design:
  - ../../specs/platform/system-design/postgres-domain-store-parity.md
legacy_specs: []
---

# Implementation Plan: Persistence contention grace

## Overview

A short delay of the SQLite writer rejects every stateful request today. On
December 31, 2026 this blocked Kandev for about eight seconds while an operator
saved storage settings. Implement the changed
[health criterion 007.9](../../specs/platform/requirements/postgres-domain-store-parity.md) so that such a delay only slows requests.

## Scope

### In scope

- The grace window for deadline failures of a healthy SQLite store.

### Out of scope

- Storage page saving, delivered as a separate change.
- The cause of slow writes. The logs do not identify the holder of the writer.
- Publication is deferred to the assigned PR step.

## Technical approach

The [design](../../specs/platform/system-design/postgres-domain-store-parity.md#sqlite-contention-confirmation) replaces the
three second confirmation with a 60 second window in `Health`. Checks keep their
interval and deadline. Every other failure is recorded at once. The
[ADR](../../decisions/2026-12-31-persistence-contention-grace.md) records the tradeoff.

## UI mocks

None. There is no visual change.

## Tests

| Criterion | Evidence                                                                             |
| --------- | ------------------------------------------------------------------------------------ |
| 007.9     | `health_confirmation_test.go`, `health_test.go` and `persistence_middleware_test.go` |

## E2E tests

None. The behavior depends on a controlled clock and a held writer.

## Work orders

- [x] [Task 01: Add the contention grace window](task-01-grace-window.md)

## Verification results

- `go test -trimpath -race ./internal/persistence/requiredstores` passes in the isolated worktree.
- `go test -trimpath ./internal/backendapp -run Persistence` passes in the isolated worktree.
- `scripts/release/pr-changelog.mjs validate` passes for PR 6574.
## Risks

- A database that hangs without an error is reported up to about 60 seconds later.
