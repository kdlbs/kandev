---
id: "01-count-office-run-sessions"
title: "fix(capacity): count taskless Office run sessions in session capacity"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.14
  - AC-AGENTS-SESSION-CEILING-001.15
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# fix(capacity): count taskless Office run sessions in session capacity

## Outcome and scope

Live taskless Office run sessions occupy session-ceiling slots and grade
counts. Office launch admission, native review capacity and cross-source
queue ordering are out of scope.

## Implementation

- `orchestrator.AdmittedExecutionSource` and
  `Service.SetAdmittedExecutionSource` add an optional source that the
  controller reads under its capacity lock.
- The SQLite source reads only live attempt IDs and Office profile IDs from a
  state-leading index. It reads profile grades only under the all-execution
  policy.
- An unreadable Office source makes the aggregate unknown. The controller
  refuses new bounded work but preserves known task-session ownership for a
  same-session handoff or message turn.
- A failed Office launch settles its attempt only after runtime cleanup. If
  cleanup or settlement is unconfirmed, the attempt stays counted and the run
  claim stays in place for recovery.

## Implementation acceptance

1. A new task launch is refused when live Office run sessions fill the total
   or grade limit.
2. A finished Office run session frees its slot on the next decision.
3. If the Office population is unreadable, a known task-session handoff retains
   its slot and a new bounded launch is refused under both policies.
4. An unconfirmed run-session cleanup does not release its capacity row or
   allow a fallback attempt.
5. Existing task-session counting, reservations and replay remain intact.

## Files and dependencies

- [Plan](plan.md)
- [System design](../../specs/agents/system-design/session-concurrency-ceiling.md)
- [Office run-session design](../../specs/office/system-design/taskless-run-sessions.md)

## Verification and results

- Passed focused backend tests for the changed capacity, launcher, persistence,
  scheduler and retry paths:

  ```sh
  cd apps/backend
  CGO_ENABLED=1 go test -trimpath -tags fts5 \
    -run '^(TestFailedRunSessionBindSettlesAttemptBeforeLateStopEvent|TestRunSessionRemainsCountedWhenRuntimeStopIsUnconfirmed|TestAdmittedExecutionSourceCountsTowardCeiling|TestAdmittedExecutionSourceFailureIsUnknownPopulation|TestAdmittedExecutionFailurePreservesKnownTaskOwnership|TestAdmittedExecutionFailurePreservesKnownTaskMessageTurn|TestAllPolicyAdmissionUsesGradedPopulation|TestAllPolicyAdmissionDeduplicatesReservationAliases|TestAllPolicyMessageTurnsEnforceGradeLimits|TestAllPolicyConcurrentMessageTurnsShareGradeCapacity|TestAllPolicyMessageTurnRetainsGradeThroughColdResume|TestOfficeRunCapacitySourceListsLiveRunSessions|TestOfficeRunCapacitySourceSkipsGradeReadsWhenNotRequested|TestListAdmittedRunSessionsReturnsOnlyLiveCapacityIdentity|TestRunSessionReservationCAS|TestDispatch_DoesNotFallbackWhenRunSessionSettlementIsUnconfirmed|TestDispatch_FirstQuotaSecondSucceeds|TestHandleRunFailure_UnconfirmedRunSessionSettlementKeepsClaim)$' \
    ./internal/orchestrator ./internal/backendapp \
    ./internal/office/repository/sqlite ./internal/office/scheduler \
    ./internal/office/service
  ```
- Passed SQLite guard: `go run -trimpath ./cmd/sqlguard ./internal` from
  `apps/backend`.
- Passed persistence race conformance: `go test -trimpath -race
  ./internal/persistence/storeconformance -count=1` from `apps/backend`.
- Passed documentation checks: `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.test.py`, and
  `python3 scripts/lint-spec-files.py --all`.
- Passed `git diff --check`.
- `bash scripts/lint-go-changed <changed Go files>` timed out twice while
  other worktrees were compiling and running Go lint. Package loading exceeded
  the five-minute limit both times. The commit hook will run the repository
  linter again.
