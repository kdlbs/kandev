---
id: "01-settle-parked-plugin-owners"
title: "Settle parked plugin owners"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
acceptance_criteria:
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.3
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.6
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.9
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Settle parked plugin owners

## Scope

Lifecycle owns startup filtering, provider inspection, and guarded settlement.
The owner-locked write uses the checkpointed row revision. Resource destruction
belongs to explicit cleanup. Active work and retained delivery use authenticated
agentctl recovery.

Implementation and tests are in
[`internal/agent/runtime/lifecycle`](../../../apps/backend/internal/agent/runtime/lifecycle).

## Acceptance

1. Startup skips guards for terminal plugin runtime rows. A confirmed parked
   owner can settle as stopped without attachment. The resource and resume
   token remain available.
2. Explicit Stop can settle a parked owner without waking the environment.
   Cleanup can destroy the exact recorded resource.
3. Repeated recovery failures retain the guard and Stop ownership. The first
   verified recovery after the provider responds releases the guard.

## Verification

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^Test(HousekeepingStoppedPluginHandleIsNotPendingAgentRecovery|PluginExecutor.*Parked|PluginExecutorInspectionProvesAgentStopped|RemoteRecoveryAgentStoppedOutcomeProvesPluginAbsence|StartSettlesParkedPluginExecutorAndKeepsEnvironment|DeferredRecoverySettlesParkedPluginExecutorAndKeepsEnvironment|PendingStopSettlesParkedPluginExecutorWithoutWaking|RemoteRecoveryGuardLiftsOnFirstPollAfterProviderAnswers|RemoteRecoveryPreservesGuardAndStopOwnershipPastRepeatedFailures|RemoteRecoveryNonAttachStagesDoNotCountAsFailure)$' -count=1
```

## Results

The focused lifecycle regressions passed, including SQLite settlement, pending
Stop, and provider recovery after a failed poll.
