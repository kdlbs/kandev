---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-006
system_design:
  - ../../specs/tasks/system-design/resume-prompt-queue.md
legacy_specs: []
---

# Implementation Plan: Protect queued messages during a deferred move

## Overview

Keep the outgoing session from taking work while its replacement starts.
Prove the overlap first, then coordinate reservation and transfer in one change.

## Scope

Include automatic drains, switch failure and existing dispatch claims.
Exclude repair of live records, new UI, new retry policies and unrelated moves.

## Technical approach

The incident showed source admission after transition commit, then a stop,
queue transfer and failed claim restoration. Main at 661c9e0d3f25 preserves
merged launch identity across restart but still schedules deferred entry
asynchronously. Guard the interval described in the
[design](../../specs/tasks/system-design/resume-prompt-queue.md#deferred-switch-and-queue-ownership-0061-0062-0063).
Use the existing session admission boundary and identity checks. Keep
provider calls outside locks.

## Tests

Task 01 owns criteria 006.1 through 006.3. Run the focused Go scenarios
locally at implementation. Check CI coverage before relying on broad suites.

## E2E tests

Exercise the service from READY through recorded provider calls and
persisted recovery state after reopen. This is a nonvisual scheduling
change with no new layout, copy or interaction on desktop or phone.

## Work orders

- [x] [Task 01: Coordinate deferred moves and queue admission](task-01-coordinate-admission.md)

## Verification results

The focused orchestrator run passed 28 top-level tests, including the
blocked launch, confirmed and unconfirmed submissions, same-session
dispatch, disabled Auto-run and rollback. The four new cases passed three
additional repetitions. Specification validation, lint and diff checks
passed. The tests used local SQLite and simulated agent calls. No changes
were made to the running backend.

## Risks

The highest risk is duplicate provider execution after transferring a live
claim. The opposite failure is a queue left paused after a failed switch.
