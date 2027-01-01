---
id: "01-synchronize-live-id"
title: "Synchronize the live conversation ID"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.1
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.2
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.11
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---

# Task 01. Synchronize the live conversation ID

## Summary

Reproduce the restart race through the manager's session lookup. Encapsulate
the native ID on each execution and migrate its callers in one change.

## In scope

1. Extend `TestManager_RestartAgentProcess_Success` using its real store,
   manager and mock provider. Assert the original ID before restart.
   In `mock.onSessionNew`, spawn one goroutine that closes a start channel
   **before** calling `mgr.GetACPSessionIDForSession(exec.SessionID)` and
   sends the pair to a buffered result channel. The callback waits only
   for the start signal. Waiting for the result here would order the read
   before the write and hide the race. Collect the result after restart,
   bounded by the test context. Accept either `("", false)` during the gap
   or `("new-session-123", true)` after publication. A fresh lookup after
   success must return the new ID. Run the first verification command
   before changing production code and confirm the detector names the
   restart write and lookup read.
2. Replace the exported execution string with private `acpSessionID` and
   `acpSessionIDMu sync.RWMutex`. Implement pointer methods
   `ACPSessionID()`, `setACPSessionID(id)` and
   `setACPSessionIDIfEmpty(id)`. The zero value is empty. Keep the
   conditional check and assignment under one write lock for launch
   promotion and both durable adoption paths. Normal replacement and
   explicit clear remain unconditional where they are today.
3. Keep the store lookup and grouped reset transitions intact. Use the
   accessors for all live reads and writes. Initialize recovery executions
   before publication. For one operation use the same local ID for the
   nonempty check and RPC after acquiring any required client lease, and
   for the load argument and both fields of
   `RestoreIdentity`. Preserve later ownership rechecks. Keep the ID lock out
   of I/O, callbacks and event publication. Keep the existing store and
   client locks in place where a transition already requires them.
4. Update runtime snapshots and fixtures. Seed external fixtures through a
   thin `SetACPSessionIDForTesting` wrapper over the setter alongside
   `SetMetadataForTesting`. Use the getter for assertions. Extend
   `TestDurableAdoptionRestoresProjectedCursor` to assert generation
   fallback on empty and preservation of an existing ID. Retain the
   current validation of peer identity.

## Out of scope

No changes to launch request fields, event payloads, `runtime.Execution`,
the orchestrator's optional lookup interface, stored tokens, generation
policy, provider fallback, UI or unrelated execution fields.

## Acceptance

- The restart lookup exposes only the valid states and passes repeated
  race detection. A missing or unbound execution still returns `("", false)`.
- All execution access uses the same synchronization. Recovery fills an
  empty ID without overwriting an existing one. Restore requests use one
  consistent identity.
- Runtime snapshots and adapter lookups expose the current ID. Failed
  resume preserves the saved token and stale events cannot replace a fresh one.

## Verification

Run from the repository root. Repeat the first command after the correction,
then run the remaining checks.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^TestManager_RestartAgentProcess_Success$' -count=5)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime ./internal/backendapp ./internal/task/handlers -run '^(TestRuntime_GetExecution_ReturnsSnapshot|TestLifecycleAdapter_GetACPSessionIDForSession_ForwardsLiveIdentity|TestResumeWorkspaceHelperMCP.*|TestFailedRunSessionBindSettlesAttemptBeforeLateStopEvent|Test(Live)?SessionConfiguration.*|TestSetModeDoesNotPersistAfterRouteSwitch)$' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestTransientLaunchRetry_RealRecoverSessionPreservesResumeToken|TestResetAgentContext_FailedProviderResetRetainsResumeToken|TestResetAgentContext_InterleavingC_StaleOldEventDoesNotOverwriteFresh)$' -count=1)
bash scripts/lint-go-changed apps/backend/internal/{agent/runtime/lifecycle/types.go,agent/runtime/facade.go,backendapp/adapters_acp_session_test.go,task/handlers/process_handlers_configuration_feedback_test.go}
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under `apps/backend/internal/agent/runtime/lifecycle/`

- State and fixture support in `types.go` and `testing_support.go`.
- Publication and lookup in `manager_execution.go`, `manager_interaction.go`,
  `manager_launch.go`, `manager_lifecycle.go`, `session.go`, `remote_recovery.go`,
  `live_adoption.go`, `durable_adoption.go` and `manager_kubernetes_refresh.go`.
- Consumers in `manager_debug.go`, `manager_events.go`, `manager_startup.go`,
  `manager_passthrough.go`, `manager_workspace_rebind.go`,
  `manager_mcp_reconfiguration.go`, `cursor_mcp_recovery.go`,
  `already_resumed_recovery.go`, `delivery_stream_preflight.go`,
  `history_continuation_delivery.go`, `resumed_delivery_checkpoint.go`,
  `silent_restore_stream_retry.go`, `native_resume_delivery.go`,
  `native_resume_history.go`, `native_resume_orphan_stream.go`,
  `native_resume_projection_wait.go` and `native_resume_proof.go`.
- `manager_interaction_test.go`, `durable_adoption_test.go` and remaining
  lifecycle fixtures that seed or read this field. Find candidates with
  `rg -n 'ACPSessionID' apps/backend/internal/agent/runtime/lifecycle -g '*_test.go'`
  from the repository root. Check the receiver of each match.

Elsewhere under `apps/backend/internal/`

- `agent/runtime/facade.go` and `agent/runtime/runtime_contract_test.go`.
- `backendapp/adapters_acp_session_test.go`, `backendapp/restart_mcp_catalog_test.go`
  and `backendapp/office_run_session_launcher_reconcile_test.go`.
- `task/handlers/process_handlers_configuration_feedback_test.go` and
  `task/handlers/process_handlers_stale_runtime_config_test.go`.

## Dependencies

None.

## Risks

A cached ID that survives an asynchronous ownership check can accept stale
work. A new lock acquired in reverse order can deadlock reset. Keep the ID
lock innermost and verify private field references after migration.

## Parallelism

Sequential.

## Inputs

- [Resume requirements](../../specs/agents/requirements/agent-resume-runtime-recovery.md)
  and [live identity design](../../specs/agents/system-design/agent-resume-runtime-recovery.md#live-conversation-identity).
- [Diagnosis and scope](plan.md), `execution_metadata.go` and
  `execution_store.go` in lifecycle.

## Results

Implemented the guarded native conversation ID and migrated all execution
callers and fixtures. The concurrent restart lookup reproduced the race before
the fix and passed with the race detector for five runs afterward. The full
lifecycle suite, targeted runtime, adapter, handler and orchestrator tests,
Go lint, specification validation, and diff checks passed. Review remediation
also restored reset admission for background MCP reconfiguration through the
execution context-reset operation lease; the blocked-resolver concurrent-reset
regression passed under the race detector for five runs and the affected
suites were rerun. The command numbers below follow Verification.

| Criterion | Scenario and evidence | Command | Result |
| --- | --- | --- | --- |
| 001.11 | Concurrent restart and live lookup in `TestManager_RestartAgentProcess_Success` | 1 | Pass |
| 001.11 | Recovery fallback and peer ownership in `TestDurableAdoptionRestoresProjectedCursor` and `TestReuseExistingIdentityMismatchPreservesPeer` | 2 | Pass |
| 001.11 | Runtime and adapter entry points in `TestRuntime_GetExecution_ReturnsSnapshot` and `TestLifecycleAdapter_GetACPSessionIDForSession_ForwardsLiveIdentity` | 3 | Pass |
| 001.11 | Reset exclusion and stale-identity rejection in `TestApplyPendingSessionMCPDoesNotPublishStaleIdentityAcrossReset` | 2 | Pass |
| 001.1 | Retry preserves identity in `TestTransientLaunchRetry_RealRecoverSessionPreservesResumeToken` | 4 | Pass |
| 001.2 | Failed reset and stale delivery in `TestResetAgentContext_FailedProviderResetRetainsResumeToken` and `TestResetAgentContext_InterleavingC_StaleOldEventDoesNotOverwriteFresh` | 4 | Pass |

Pause, queue replay and cancellation do not gain new transitions. This
change has no durable work writes or browser entry points. Existing token
checks cover the downstream effects of session events.
