---
id: "01-protect-resume"
title: "Protect resume from a retired launch"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002
acceptance_criteria:
  - AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.1
  - AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.2
  - AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.3
system_design:
  - ../../specs/platform/system-design/shutdown-turn-failure-suppression.md
---

# Task 01 — Protect resume from a retired launch

## Summary

Reproduce the two terminal writes described in the [plan](plan.md) by
controlling when a cancelled initial launch returns. Prevent both writes while
preserving real failure handling and execution cleanup.

## In scope

1. **Regression first.** Reuse `backgroundSlotServices` and
   `restartBackgroundSlotRuntime` with the same repository and bus. Allow the
   test to supply an `executor.AgentManagerClient` embedding the real adapter.
   Use bounded channels to hold the first cancelled `StartAgentProcess` result
   and observe completion of its `StopAgentWithReason`. Gate initial readiness
   on the fixture server so shutdown interrupts startup deterministically.
   After service replacement, release the old result **before** calling
   `RecoverSession`. Pause the resulting bootstrap stop before delegation.
   Capture the session and error history at this point. Start recovery and
   block the replacement at `LaunchAgent` before delegation. Let the old
   stop finish, then continue registration. Free all barriers on
   test cleanup. Run the first verification command before editing production
   code. Expect a terminal session or a stale error, never a barrier timeout.
2. **Capture provenance.** In the shared `agent-start:` operation only, pair
   a wrapped cancellation with the manager's closed stop channel before
   returning the result. Preserve `errors.Is(err, context.Canceled)` and the
   original cause. Use the existing adapter's unmodified error forwarding.
3. **Handle the late result.** In the ordinary initial-start path of
   `runAgentProcessAsyncWithObservation`, handle this evidence before calling
   `handleAgentProcessStartFailure`. Keep the deferred result send and close.
   Skip error projection, escalation and failure callbacks. Reuse
   `bootstrapFailureOwnsSession` with the captured start attempt, retaining
   existing teardown claims. Do not route an initial start UUID through the
   resume cancellation registry.
4. **Clean up locally.** Pass a lifecycle-owned context marker only to the
   authorized `stopFailedStartExecution` call. Keep the existing reason and
   force semantics. At the final publication in `StopAgentWithReason`, require
   all three conditions to omit the event — marked cleanup, bootstrap failure
   reason and closed manager. Preserve inventory updates and stop errors.
   Cover unmarked cleanup, live managers and other stop reasons as controls.

## Out of scope

No new service drain, schema or event field. Keep the current credential test's
`RUNNING` wait, active-turn shutdown policy, resume cancellation, provider
reattachment, native restore, workflow switches and terminal checks unchanged.

## Acceptance

- The replacement registers once for the same session. The old result cannot
  complete its turn, set a terminal state, change task status or add a failure
  record. Wait for the successor to settle in `WAITING_FOR_INPUT` (the observed
  active state for this automation resume) before inspecting it.
- Cleanup stops only the captured, eligible execution and preserves recovery
  inventory. No stale stop reaches subscribers. A same-ID retry with a new
  start attempt receives no cleanup.
- Genuine faults, deadlines, cancellation with a live manager, independent
  terminal transitions and ordinary stop events retain their prior behavior.

## Verification

Run from the repository root. Repeat the first command after the correction.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestResumeAfterInterruptedBackgroundStartup$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/orchestrator -run '^Test(InterruptedStartup|BootstrapFailure|HandleAgentProcessStartFailure|AgentStoppedFrom|CoalescedExecutionStopsWithManager|GetOrEnsureExecutionLeaderCancellation|AgentStartupContext|StopTaskExecutionPersists|Launch_DoesNotPromoteWorkspaceExecutionAfterSessionTerminalizes|CancelledResumeStartupDelegatesExactCleanup|ResumeSessionWorkspaceBindingSupersededAttemptDoesNotRollBackSuccessor)' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/backendapp -run '^Test(ResumeAfterInterruptedBackgroundStartup|WorkspaceProfileSlotsBackgroundNativeDispatch)$' -count=30)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/{manager_startup,manager_interaction,manager_stop_persistence_test}.go apps/backend/internal/orchestrator/executor/{executor_execute,executor_shutdown_start_test}.go apps/backend/internal/backendapp/workspace_profile_slots_background_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/backendapp/workspace_profile_slots_background_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_startup.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_stop_persistence_test.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_shutdown_start_test.go` (new)

## Dependencies

None.

## Risks

The two readiness probes can overlap. Use a fixture-local gate and observe
entry into process start explicitly. Close the gate safely on failure. Keep
the cancellation marker local to cleanup so ordinary stops still reach all
subscribers. Retain the old execution on a failed stop for later reconciliation.

## Parallelism

Sequential.

## Inputs

- [Requirements](../../specs/platform/requirements/shutdown-turn-failure-suppression.md)
  and [system design](../../specs/platform/system-design/shutdown-turn-failure-suppression.md)
- `TestBootstrapFailureProjection`, `TestBootstrapFailureCASMissDoesNotStopSameExecutionRetry`,
  `TestSuspendIdlePreservesRuntimeOwnershipWithoutAgentStopped`
- `apps/backend/internal/orchestrator/executor/launch_failure.go` and
  `apps/backend/internal/backendapp/adapters.go`

## Results

Completed on 2026-12-12.

- Red: with the executor-correction branch reverted, `TestResumeAfterInterruptedBackgroundStartup` failed at the post-cancellation checkpoint with the session projected `FAILED`, matching the reported stale failure. With only the source-side stop-event suppression reverted, the replacement resume failed with the session `CANCELLED` and `session is terminal`, confirming the event race is exercised end to end.
- Green: the shared `agent-start:` operation marks manager-cancelled `context.Canceled` results with `ErrAgentStartupInterruptedByShutdown`. The executor skips bootstrap failure projection and callbacks for that evidence; it verifies the captured execution and start attempt on every path, requires the exact-execution cleanup claim, and only then cleans that execution with the marker that suppresses the stale `AgentStopped` publication. Terminal states with a different attempt, a held claim, or an ambiguous ownership read grant no claim or cleanup. The recovered automation session settles in `WAITING_FOR_INPUT` (an active state) on the same session.
- The first and third verification commands passed, including 30 repeated runs of both the new regression and the credential-continuity control through `-race`.
- The second verification command passed for lifecycle, executor and orchestrator controls, including `TestCancelledResumeStartupDelegatesExactCleanup` and `TestResumeSessionWorkspaceBindingSupersededAttemptDoesNotRollBackSuccessor`. `bash scripts/lint-go-changed` reported 0 issues, both doc validators passed, and `git diff --check` was clean.

| Scenario | Criterion | Evidence |
| --- | --- | --- |
| Restart and recovery through automation and resume | 002.1, 002.2 | First and third commands, `TestResumeAfterInterruptedBackgroundStartup` and existing credential control |
| Stale cleanup, duplicate notification and successor ownership | 002.2 | Second command, `TestInterruptedStartupStopPublication` checks event count and inventory, `TestInterruptedStartupProjection` checks same-ID retry |
| Shared work and real faults | 002.1, 002.3 | Second command, `TestInterruptedStartupProjection`, coalescing and terminal admission controls |
| Explicit cancellation and resume | 002.3 | Second command, existing cancelled-start and stale-resume controls |

Active-turn pause, prompt replay and browser entry points are unchanged. Only
the backend fixture can retain the original goroutine across service restart.
