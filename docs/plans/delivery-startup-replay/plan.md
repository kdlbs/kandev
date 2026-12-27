---
created: 2026-12-27
status: implemented
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-003
system_design:
  - ../../specs/platform/system-design/delivery-settlement-replay.md
legacy_specs: []
---

# Reduce startup settlement replay

## Overview

[Issue #6318](https://github.com/kdlbs/kandev/issues/6318) reports 816 seconds
in queue reconciliation on SQLite 0.109.0. At 479299fbc7, running the SELECT
from ListPendingAgentDeliverySettlements twice with an empty session filter
on an in-memory effects table containing 13,248 block_resolved terminals and
no workflow receipts returned all 13,248 each time. This reproduces selection
only. The reporter's timings and distribution of causes remain unverified.

## Scope

First suppress redundant recovery publications across all callers. Then
exclude idle history from global settlement while preserving crash recovery.
Both changes follow the [platform retention requirement](../../specs/platform/requirements/backend-agent-delivery-retention.md#req-platform-delivery-retention-003-crash-safe-settlement-and-concurrency)
and [settlement design](../../specs/platform/system-design/delivery-settlement-replay.md).
There are no UI, schema, retention policy or workflow policy changes.

## Technical approach

The current global list includes every unfinished effect. Settlement rewrites
block_resolved, attempts claim and notice cleanup and reloads session state
even after an unchanged clear. Completion still requires an exact receipt.
Use the existing clear result and a separate startup candidate read. Preserve
the transaction guards and the order before queue dispatch recovery.

A missing signal or pending move is deferred under the existing contract.
The engine already handles disabled cancellation through a guarded
not_required branch in event_handlers_workflow.go. No evidence establishes
that every reported cancellation reached that branch. Keep ambiguous history
protected. This fix does not reclaim all historical storage or backfill outcomes.

## Tests

- AC 003.5 uses TestDeliveryRecoveryClearPublication in agent_delivery_recovery_state_test.go
  and TestTerminalSettlementPublishesWithoutRuntimeRecoveryRecord in agent_delivery_terminal_projection_test.go.
- AC 003.1 through 003.4 use TestDeliveryStartupCandidates in agent_delivery_startup_test.go
  in the task repository and TestDeliveryStartupReplay in the orchestrator.
  The latter runs the startup queue boundary against persisted data three times.
  Compare work counts and elapsed time with identical fixtures. No browser surface changes.

## Work orders

- [x] [Task 01: Publish committed recovery changes](task-01-recovery-events.md)
- [x] [Task 02: Select actionable startup settlements](task-02-startup-selection.md)

The second order owns the integrated event counts after the first correction.

## Verification results

Both orders passed. The focused runs covered 26 top-level tests, including
SQLite and PostgreSQL. SQL guard, race-enabled store conformance, the backend
build and diff checks passed. On synthetic SQLite data, the first queue
reconciliation with 13,248 idle terminals fell from 6,415 ms to 64 ms after
filtering. Both runs included the recovery publication guard. Idle writes
fell from 13,248 to zero. A traced repeat with no actionable work executed
three statements at both history sizes. These timings exclude service startup
outside queue reconciliation.

## Risks

A crash after block resolution can leave live claims. Skipping those terminals
can strand work or permit duplicate dispatch. Exercise both claim types and
read back persisted state after restart. A compact scan still costs database
time. Measure separately from the eliminated per-terminal work.
