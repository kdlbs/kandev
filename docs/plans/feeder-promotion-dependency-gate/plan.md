---
created: 2026-12-15
status: implemented
requirements:
  - REQ-TASKS-TASK-DEPENDENCIES-001
system_design:
  - ../../specs/tasks/system-design/task-dependencies.md
legacy_specs: []
---

# Check dependencies before a feeder promotion starts an agent

## Overview

[Issue #5903](https://github.com/kdlbs/kandev/issues/5903) reports an early
agent start. A feeder task may take an available WIP slot while a predecessor
is unfinished. Its saved start must wait until every predecessor succeeds.
The [task dependency requirement](../../specs/tasks/requirements/task-dependencies.md)
already covers this under `AC-TASKS-TASK-DEPENDENCIES-001.1` and the
[design's gating scenarios](../../specs/tasks/system-design/task-dependencies.md#scenarios).

## Diagnosis

At `cb3cb8119eaf`, a temporary Go test called `handleTaskMoved` with an
admitted, sessionless task, an auto-start destination and a saved
`start_when_unblocked` request. An ordinary move preserved the request and
created no session. A cross-step promotion with a current entry ID created
one running session and consumed both the request and the promotion marker.
A dependency read error produced the same premature start.

In `apps/backend/internal/orchestrator/event_handlers_workflow.go`,
`loadTaskMovedLifecyclePrerequisites` returns no preloaded step for an
ordinary direct move. That move goes through `handleTaskMovedNoSession` and
the gated `autoStartTaskForStep`. A feeder promotion carries
`QueuePromotion=true`. The handler claims the promotion and passes its
preloaded destination directly to `autoStartTaskForLoadedStep`. Calling
that helper alone, as in the issue, skips the routing distinction.

The deferred branch calls `launchDeferredTask` before an ordinary step start.
Its request sets neither `AutoStart` nor the session-open activation source,
so `launchStart` in `session_launch.go` never checks dependencies again.
Same-step `task.queue_promoted` already checks before claiming the marker.

## Scope

- Cover sessionless feeder promotion into an auto-start step, including failed
  dependency reads and later resolution. Keep the committed admission.
- Leave ordinary moves, existing sessions, agentless entry, manual start,
  queue ordering, step completion, storage and public interfaces unchanged.

## Technical approach

In one work order, reproduce the failure at the event boundary, then call
`dependencyBlocksAutoStart` before `claimMovedPromotion` for the affected
branch. Follow the same-step handler's ordering. A blocked or unreadable
gate leaves the original promotion descriptor and deferred request intact.
A clear gate continues through the existing entry-specific claim. The
existing resolution handler can resume pending promotion and claim the
request once. No new retry mechanism is needed.

This preserves the separation between
[feeder admission](../../decisions/2026-07-28-visible-wip-overflow-queues.md)
and [explicit moves](../../decisions/2026-08-12-queue-task-moves-at-wip-capacity.md).

## Tests

For `AC-TASKS-TASK-DEPENDENCIES-001.1`, add
`TestHandleTaskMovedFeederPromotionWaitsForDependencies` in
`apps/backend/internal/orchestrator/workflow_cross_step_promotion_identity_test.go`.
Exercise promotion through the handler, SQLite metadata, session creation
and the mock agent manager. The [work order](task-01-gate-feeder-promotion.md#verification)
lists the exact commands and adjacent coverage.

## Work orders

- [x] [Task 01. Gate sessionless feeder promotion](task-01-gate-feeder-promotion.md)

## Verification results

Implemented the pre-claim dependency gate for sessionless feeder promotion.
The regression failed before the fix because the promotion descriptor was
removed before the blocked dependency gate was evaluated. After the fix,
blocked and unreadable gates preserve admission, the promotion descriptor and
the deferred launch request; resolution and clear-gate retry each launch one
session and clear both records; a replayed move starts nothing further.

Review remediation also confirmed that a workspace-only prepared primary on a
blocked pending deferred start stays gated, preserves both records, and later
reuses the prepared primary with the saved deferred request. A real block with
no saved launch request settles the entry without launching and clears its
one-shot move options, while read errors retain it for retry. Feeder replay
claims use the pinned transition identity so a newer promotion marker survives
a stale recovery. Feeder promotion events that carry a workspace-only prepared
primary still pass the dependency gate and resume clear entries through the
saved deferred request and prepared-primary reuse.

Focused race coverage in `./internal/orchestrator` passed for the extended
feeder promotion cases, prepared-primary dependency reuse, adjacent move,
promotion, deferred-launch, dependency-resolution and concurrent lifecycle
tests. Changed-file Go lint reported 0 issues, specification validation and
lint passed, and `git diff --check` passed.

## Risks

Checking only inside the loaded-step helper loses the durable promotion
claim before a block is detected. Setting `AutoStart` on all deferred
requests could prepare a session while blocked and change manual launch
semantics. Checking every move would duplicate reads and could delay
unrelated lifecycle work.
