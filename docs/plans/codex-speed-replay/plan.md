---
created: 2026-12-22
status: implemented
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
legacy_specs: []
---

# Restore Codex speed across option changes

## Overview

Codex ACP 2.16.1 resumed a session with Standard speed selected as `off`.
The saved boolean `false` failed local choice validation and triggered a
startup warning. The earlier boolean replay change handles `off` on a
boolean catalog. It leaves saved booleans unchanged on a select.

## Scope

Cover profile and runtime replay for the two observed Codex formats under
[platform reconciliation](../../specs/platform/requirements/session-config-cross-agent-reconcile.md).
Keep storage, interactive edits, recovery policy and warning presentation unchanged.

## Technical approach

Extend the shared startup comparison with the active agent identity and verified
speed choices. Reuse its write ordering and failure reporting. A single order
covers both formats because the same saved preference must survive either change.

## Tests

Extend the lifecycle mock in `session_runtime_layers_test.go` to capture
ordered calls and the final provider value. Check isolation and ambiguous
catalogs in `session_model_options_test.go`.

## E2E tests

Exercise native resume through the mock agent WebSocket to the failure event
consumed by the orchestrator and the next prompt. This is a nonvisual change.
Desktop and phone share that event and have no rendering changes.

## Work orders

- [x] [Task 01. Restore Codex speed](task-01-restore-speed.md)

## Verification results

The [focused tests](task-01-restore-speed.md#verification) reproduced the incompatible writes before the fix. All four scenarios passed after the change. Formatting and diff checks passed. The PR fixup added coverage for legacy `on` with both speed choices active and reran the focused tests.

## Risks

A broad translation could change unrelated settings. A stale match after
profile replay could leave Fast enabled against the saved runtime preference.
