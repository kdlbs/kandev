---
created: 2026-12-04
status: done
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
legacy_specs: []
---

# Preserve sessions during restart recovery

## Overview

Replace [draft PR #5401](https://github.com/kdlbs/kandev/pull/5401) with a fix
for two gaps in launch admission. Platform owns the recovery guard and its
effect on retained session state.

Explicit Resume sends a retryable guard refusal through terminal failure
bookkeeping. Peer-message startup removes its provisional transcript entry and
returns the refusal before it reaches the queue. Temporary tests on
`fe21b80663e3` reproduced both outcomes at the service and handler boundaries.

## Scope

- Preserve the session on a retryable Resume refusal.
- Accept eligible peer follow-ups into the same session's queue.
- Link the replacement PR to #5401 and close #5401 after the replacement opens.

## Exclusions

- Changes to guard release, runtime liveness checks, or live-agent attachment.
- Changes to detached-turn settlement, provider-specific recovery, or UI layout.
- Queue admission for nonretryable refusals.

## Approach

Share the existing typed refusal across the launch and peer-message layers.
Skip terminal failure writes on the retryable path. Reuse the queue's existing
session identity, readiness notification, FIFO order, and Auto-run rules.

The [restart recovery requirements](../../specs/platform/requirements/durable-restart-reconciliation.md)
define acceptance criteria 001.7 and 001.8. The
[restart recovery design](../../specs/platform/system-design/durable-restart-reconciliation.md#admission-during-remote-recovery)
defines the admission and persistence boundaries.

## Work order

- [x] [Task 01 – Preserve the session and queue peer follow-ups](task-01-preserve-on-retryable-refusal.md)

The work order runs the service, handler, and repository checks as one change.
The [desktop and phone Remote Docker tests](../../../apps/web/e2e/tests/remote-docker/remote-docker-recovery.spec.ts)
exercise the Resume entry point after confirmed absence. The focused service
test supplies a refusal while the guard is still held.

## Risks

The peer start path can record input before the guard refuses launch. A
successful queue fallback must account for that input once. Session identity
checks protect a recipient that changes before the insert.

## Results

The design checks passed. The two regression checks reproduced the expected
failures on `fe21b80663e3`.

Implementation is complete. The focused service, handler, executor, and
repository checks pass, along with the full affected backend packages, the Go
build, changed-code lint, and the specification and public documentation
checks. Replacement PR #5740 is open against `main`, and draft #5401 is closed
with a link to the replacement.
