---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-QUEUED-SESSION-OWNERSHIP-002
system_design:
  - ../../specs/tasks/system-design/queued-session-ownership.md
legacy_specs: []
---

# Implementation plan for queue promotion after ceiling cleanup

## Overview

[Issue #6213](https://github.com/kdlbs/kandev/issues/6213) reports that promotion
starts a control task but skips an otherwise identical task after a ceiling drop.
A read-only trace at `d6a48f3b1afa` confirms why. In the orchestrator,
`stripCeilingRecordKeys` returns an empty map for a ceiling-only record.
The repository persists it as `{}`. On promotion, `launchDeferredTask` sees
a present intent without an agent profile and returns handled, suppressing
the ordinary start.

## Scope

Tasks owns the shared launch record and subsequent promotion. Apply the
[queued ownership requirement](../../specs/tasks/requirements/queued-session-ownership.md)
to drop, successful replay and discard. Keep capacity policy, competing launch
admission (#5967), UI and public APIs unchanged. Publication is deferred to the assigned PR step.

## Technical approach

In `apps/backend/internal/task/repository/sqlite/deferred_launch_cas.go`,
handle the empty remainder at the existing locked write shared by
`ceiling_replay.go` and `ceiling_claim.go`. Use the same removal helper as
`TakeTaskDeferredLaunchWIPKeys`. This covers both ordinary and owner-releasing
clears without a second transaction, schema change or reader exception.

## Tests

- AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.7 uses
  `ceiling_replay_test.go` for `TestCeilingDropThenPromotionStartsOnce` and
  `TestDrainDeferredCeilingLaunches_StillDeferredThenSucceedsOnceSlotFrees`,
  plus `deferred_discard_test.go` for `TestDiscardDeferredCeilingLaunchPreservesCoexistingDeferredIntent`.
- AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.6 uses `deferred_launch_cas_test.go`
  for `TestSetTaskDeferredLaunchRejectsAStalePresentPrior` and
  `TestClearTaskDeferredLaunchAndReleaseOwnershipRollsBackBothWrites`.

## E2E tests

Exercise persisted task through promotion to the launch observer in Go.
No rendered surface changes or browser setup are involved.

## Work orders

- [x] [Task 01: Remove the last deferred launch key atomically](task-01-clear.md)

## Verification results

At `d6a48f3b1afa` with local changes, the regression first reproduced the empty
record and skipped launch while the control passed. The new promotion test
lives in `ceiling_promotion_test.go` to avoid growing the large replay file.
Both focused commands in [the work order](task-01-clear.md#verification)
passed after the fix (9 repository tests and 17 orchestrator tests).
The promotion and rollback regressions use SQLite. SQL guard and the
race-enabled storage conformance suite passed with an isolated PostgreSQL
cluster available. Specification checks, formatting and `git diff --check` passed.

## Risks

Existing empty objects have no reliable provenance. Leave them untouched,
including on startup, per [restart criterion 003.2](../../specs/tasks/requirements/restart-orphaned-session-terminalization.md).
Previously affected tasks can still be blocked. Bulk repair and changing the
meaning of malformed inputs are excluded.
