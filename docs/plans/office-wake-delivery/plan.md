---
created: 2026-12-22
status: done
requirements:
  - REQ-OFFICE-TASKS-001
system_design:
  - ../../specs/office/system-design/tasks-01.md
legacy_specs: []
---

# Office wake delivery on a retained execution

## Overview

[Issue #6091](https://github.com/kdlbs/kandev/issues/6091) reports an initial
submission conflict followed by an apparently claimed run. Office owns the
relationship between a wake and a participant's continuing conversation.
Keep both sides of that relationship in one work order.

## Scope

Cover scheduler launches on existing task workspaces, durable admission and
exact failure ownership. Preserve cold launches, taskless runs, explicit
submissions, passthrough, retry limits and generic resume restrictions.
Exclude UI changes, historical row repair, schema changes and publication.

## Technical approach

On v0.109.0 and this checkout, lifecycle's
`initialPromptDeliverySubmissionID` falls back to session, generation and
execution. `LaunchPreparedSession` can start another agent on that execution.
Even after clearing initial metadata, those three values can repeat.
An isolated Go reproduction extracted the ID and persistence functions,
used a map implementing the repository's hash comparison and sent "first"
then "second" on session/1/exec. Both used `prompt:initial:session:1:exec`.
The second returned the reported conflict before dispatch. The SQL check in
`internal/task/repository/sqlite/agent_delivery.go` is correct.

The existing workspace path binds a turn but omits the new request's
`CausingRunID` on process start. Before prompt admission, the previous
terminal cause can still be present. Office resolves an explicit stale ID
without falling back to another claim. This is a plausible explanation for
the observed claim, unconfirmed on the reporting installation.

Bind the winning wake before startup and use its run and turn for generated
initial IDs as described in [Wake delivery](../../specs/office/system-design/tasks-01.md#wake-delivery).
Keep the existing conflict guard and failure subscriber. The work order
lists the exact code paths. No provider-specific behavior changes.

## Tests

- AC-OFFICE-TASKS-001.16 in lifecycle/durable_adoption_test.go and
  lifecycle/session_attachments_test.go covers repeated admission, retention
  and replay. Extend executor/executor_start_ownership_test.go for the handoff.
- AC-OFFICE-TASKS-001.17 in office/service/agent_error_session_verdict_test.go
  covers exact settlement and a fresh scheduler retry.

## E2E tests

Task 01 checks scheduler retry through the task starter and checks delivery
separately through mock agentctl with SQLite readback. The change has no
rendered layout or browser interaction.

## Work orders

- [x] [Task 01: Bind Office wakes to durable initial delivery](task-01-bind-wake.md)

## Verification results

The focused Go command in Task 01 passed for lifecycle, executor, Office
service and backend composition. The original SQLite regression failed
before the fix. The final tests use mock agentctl and a separate SQLite
Office service fixture. The retry fixture verifies one scheduler call with the original task's
instruction and preserved history. The delivery fixture verifies that a
superseded wake never sends and reattachment never replays the prompt.
These tests use local fixtures for the scheduler and agent boundaries.

Specification catalog validation, specification lint, the specification
linter tests and `git diff --check` passed.

## Risks

Changing identity on retransmission could deliver a prompt twice. Reusing an
old cause could leave a claim open or fail the wrong run. Neither the reporter's
database nor their specific execution history was available.
