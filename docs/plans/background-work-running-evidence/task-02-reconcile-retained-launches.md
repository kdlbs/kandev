---
id: "02-reconcile-retained-launches"
title: "Reconcile retained unverified launches"
status: done
wave: 2
depends_on:
  - "01-require-running-evidence"
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-007
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-002.3
  - AC-AGENTS-BACKGROUND-WORK-005.1
  - AC-AGENTS-BACKGROUND-WORK-007.4
  - AC-AGENTS-BACKGROUND-WORK-007.5
  - AC-AGENTS-BACKGROUND-WORK-007.8
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/background-work-opencode.md
---

# Task 02. Reconcile retained unverified launches

## Summary

Repair the running rows created by the old projection. Commit Unknown for
each eligible workload and its matched run. Keep both records inspectable.

## In scope

- Reuse startup open-work discovery and the Kandev launch lookup.
- Identify each eligible detached shell through typed unverified provenance.
  Match the existing session, call, workload, and run identity.
- Recheck and update the pair in one transaction on SQLite and PostgreSQL.
- Publish the committed revision through the existing background-work event.

Existing end-of-process reconciliation handles runtimes that were not retained.
Task 01 owns incoming and replayed launches.

## Acceptance

1. On startup with a retained agent, each open shell with matching unverified
   launch evidence leaves the running count. Repair a partially updated pair
   if only one of its rows still reports running. Keep command, origin, output,
   and outcome history.
2. A verified live sibling and an existing terminal sibling keep their
   states. A retained row with a missing marker or ambiguous source link
   follows normal reconciliation. A late, valid terminal callback settles
   the original run. Recheck candidates with a concurrent update before
   changing state.
3. A failed write rolls back both rows. A retry or second startup converges
   without extra revisions or duplicate history.

## Verification

Start with `TestStartupReconcilesUnverifiedBackgroundLaunches` and use the same
retained execution shape as the incident. Seed an unverified launch record
with matching workload and run IDs. Include an unrelated verified run,
a terminal sibling, and a legacy run with a missing marker. Verify the
existing non-retained process-end path separately. Before the fix, the
matched unverified row still reports Running after startup reconciliation.

Use the existing test-store setup for PostgreSQL and the environment
variable from the repository's persistence guidance.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -run '^(TestStartupReconcilesUnverifiedBackgroundLaunches|TestRepairUnverifiedBackgroundLaunches|TestStartupSettlementKeepsLiveRowOpen|TestBackgroundSettlementRollsBackRunWriteFailure|TestBackgroundSettlementRepairsLegacyPartialWrite)$' -count=1)
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath ./internal/task/repository/sqlite -run '^(TestPostgresRepairUnverifiedBackgroundLaunches|TestPostgresBackgroundSettlementSerializesDelayedRunObservation)$' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_background_work.go`
- `apps/backend/internal/orchestrator/background_work_settlement_paths_test.go`
- `apps/backend/internal/task/service/background_work.go`
- `apps/backend/internal/task/repository/sqlite/background_work_settlement.go`
- `apps/backend/internal/task/repository/sqlite/background_work_settlement_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/background_work_evidence_test.go` (new)

## Dependencies and risks

Task 01 prevents replay from writing the same stale state again. Startup
must use the existing lifecycle fence and transaction ordering. Recheck
state and revision before publishing. Legacy records can lack the marker or
the normalized launch metadata. Those rows can retain their old Running
state until the provider or process-end path supplies stronger evidence.
This repair uses exact matches to protect verified work with ambiguous
history. Record why a candidate was skipped. Reuse the session and tool-call
index to keep startup work bounded.

Parallelism is sequential.

## Inputs

- [Legacy running rows](../../specs/agents/system-design/background-work-opencode.md#legacy-running-rows)
- [Lifecycle and reconciliation](../../specs/agents/system-design/background-work.md#lifecycle-and-reconciliation)
- [Incident and reproduction](plan.md#incident-and-reproduction)

## Results

Implemented as a transactional repository repair invoked from startup open-work
discovery for retained runtimes. Matching requires the typed unverified marker
and exact session, call, workload, and run identity.

| Lifecycle case | Result |
| --- | --- |
| Pause and resume | `TestStartupReconcilesUnverifiedBackgroundLaunches` passed with a live probe: the retained session repaired only its matched shell. |
| Restart and recovery | The second startup left the repaired revision at 2 and published no duplicate update. `TestRepairUnverifiedBackgroundLaunches` converges on a second repository pass, and a keyset-cursor test repairs an eligible row beyond a full batch of skipped candidates. A pending remote owner repairs after its exact execution reattaches, and a transient repair failure keeps the pending entry for the next lifecycle event. |
| Duplicate and stale delivery | Marker-less, ambiguous, verified, and terminal rows kept their state; the repaired pair kept command, origin, outcome, and timestamps. |
| Ownership changes | `TestRepairUnverifiedBackgroundLaunchesKeepsConcurrentOutcome` kept a pre-existing terminal outcome at revision 5. Mismatched work IDs in launch evidence were ineligible. |
| Concurrent work | `TestRepairUnverifiedBackgroundLaunchesRollsBackRunFailure` passed: an injected run-write failure rolled back the workload update too. A partial pair with a terminal run kept that outcome and settled the workload instead of downgrading the run. The paired writer uses compare-and-set with retry, and a stale revision test keeps both rows under the winning write. The PostgreSQL variant exercises the same repair fixture when `KANDEV_TEST_POSTGRES_DSN` is set. |
| Entry paths | Startup publishes each changed workload through the existing `BackgroundWorkUpdated` subject; Task 01 proves reads and both viewers render the committed state. |

Commands:

```text
go test -trimpath -p 2 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -run '^(TestStartupReconcilesUnverifiedBackgroundLaunches|TestRepairUnverifiedBackgroundLaunches|TestRepairUnverifiedBackgroundLaunchesKeepsConcurrentOutcome|TestRepairUnverifiedBackgroundLaunchesRollsBackRunFailure|TestStartupSettlementKeepsLiveRowOpen|TestBackgroundSettlementRollsBackRunWriteFailure|TestBackgroundSettlementRepairsLegacyPartialWrite)$' -count=1
```

Passed. The PostgreSQL repair test is skipped locally because
`KANDEV_TEST_POSTGRES_DSN` is unset; it uses the isolated test store when the
variable is present.
