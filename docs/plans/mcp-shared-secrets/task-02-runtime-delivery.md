---
id: "02-runtime-delivery"
title: "Deliver Shared MCP credentials and enforce task admission"
status: completed
wave: 2
depends_on:
  - "01-protect-catalog"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-004
  - REQ-WORKSPACES-SHARED-SECRETS-005
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-004
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-002.3
  - AC-WORKSPACES-SHARED-SECRETS-002.4
  - AC-WORKSPACES-SHARED-SECRETS-002.5
  - AC-WORKSPACES-SHARED-SECRETS-002.6
  - AC-WORKSPACES-SHARED-SECRETS-004.1
  - AC-WORKSPACES-SHARED-SECRETS-005.2
  - AC-WORKSPACES-SHARED-SECRETS-005.3
  - AC-WORKSPACES-SHARED-SECRETS-005.4
  - AC-WORKSPACES-SHARED-SECRETS-005.5
  - AC-WORKSPACES-SHARED-SECRETS-005.6
  - AC-WORKSPACES-SHARED-SECRETS-005.11
  - AC-WORKSPACES-SHARED-SECRETS-005.12
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-004.6
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-004.7
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
---

# Task 02: Deliver Shared MCP credentials and enforce task admission

## Summary

Use the existing role-aware secret service for effective MCP inputs, attribute real releases, and stop failed operations before runtime/provider effects. Demonstrate that the resulting durable use rows protect later prompts and shells.

## In scope

- Typed secret-resolution context and validation intent; trusted actor/task/session/run identity; namespaced input attribution. Complete the service wiring after Shared-aware service creation, with no raw fallback.
- Reuse snapshot composition; filter/exclude and validate transports/names before any secret resolution. Validate-only returns no values or use rows.
- Propagate all selected bound-secret errors through resolver and initial launch, while keeping sanitized failure evidence separate from executable servers. Preserve distinct missing-definition/disabled/transport decisions.
- Reuse prepared MCP operations for ACP, project-file/passthrough, reset, cold recovery, warm resume, and supported idle reconnect. Preserve existing provider deferral, deadlines, generation guards, and cancellation/lock ownership.
- Reuse task-wide Shared admission and retained usage. Close any prompt-action bypass when coordinator scope becomes `workspace.manage`; do not broaden transcript restrictions or invent actor authority for internal calls.

## Out of scope

Automation editor/save preflight (Task 03), new accepted-state machinery, process termination, new transports, schema changes, and a new audit system.

## Acceptance

1. A repo-free eligible task receives the correct synthetic MCP header/env input, after a real attributed use insert. Unselected/disabled/excluded/disallowed definitions cause no reveal or use. Missing actor, denial, deleted reference, or insert failure prevents runtime/provider calls.
2. Delivery followed by policy narrowing, selection removal, and service restart denies collaborator prompt/exec while preserving normal reads. Include coordinator prompt, ownership transfer, and subsequent eligibility restoration under the existing deleted-secret exception.
3. Initial/retry/resume/recovery/reset/reconfiguration paths recheck their actual actor. Failed/cancelled live changes preserve accepted state; restoring prerequisites and explicitly retrying can succeed without claiming unsupported live reload.

## Verification

Run from repository root. Existing suites below are available; new histories and assertions must be added to them or a focused adjacent file.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/mcpconfig ./internal/secrets ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/backendapp -run 'MCP|Mcp|SharedSecret|Shared|PreparedSessionAdmission' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run 'MCP|Mcp|Shared|Resume|Recovery' -count=1)
git diff --check
```

Use the [plan's reachable histories](plan.md#reachable-histories-and-evidence) as the scenario mapping in Results. The consequential prerequisite is production MCP delivery -> actual `shared_secret_uses` insert -> recreated task/secrets services over that fixture DB -> ordinary prompt/terminal denial. Do not seed the use row directly. Assert no `CreateInstance`/provider call after injected audit failure. Remove the fault and use explicit retry to prove recovery. Preserve evidence for supported next-process application rather than forcing an otherwise absent provider refresh in the test.

## Files likely touched

- `apps/backend/internal/agent/mcpconfig/resolve_effective.go`, `resolve_effective_test.go`
- `apps/backend/internal/backendapp/agents.go`, `main.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_profile.go`, `manager_launch.go`, `mcp_accepted_setup.go`, `manager_mcp_reconfiguration.go`
- Existing lifecycle launch, Shared resolution, reconfiguration, deadline, project delivery, and recovery tests
- `apps/backend/internal/secrets/shared_service.go`, `shared_resolve_test.go`
- `apps/backend/internal/task/service/service_access.go`, `shared_secret_access.go`, `shared_secret_admission_test.go`
- Existing orchestrator launch/recovery tests if operation attribution does not reach the shared lifecycle boundary

## Dependencies

Task 01. Read the Shared [MCP extension](../../specs/workspaces/system-design/shared-secrets.md#mcp-delivery-extension), existing lifecycle execution guidance, and [lifecycle evidence checklist](../../../.agents/skills/tdd/references/lifecycle-evidence.md).

## Main refresh prerequisite

Fresh main `abcb68da` contains PR #5754 service-owned runtime-secret recovery. Preserve `runtimeSecretContext` only for inventory-verified agentctl/bootstrap/control reads. MCP credentials use admitted actor/creator authority, including recovery and warm reconfiguration. Verify an adjacent opposite-outcome control where runtime auth can be recovered but owner-only Shared MCP delivery is denied. PR #5751 terminal routing makes the current task/environment admission path, rather than a legacy shell transport, the consumer to exercise.

## Risks

The two existing suppression points can independently allow partial launch. Historical rows must outlive reconfiguration, selection removal, and failed provider acceptance. Passing a resolver test does not establish caller identity on autonomous recovery or detached reconfiguration. If these paths lack authority, repair the existing owner rather than adding an impersonation fallback.

## Parallelism

`sequential`

## Results

CI fixup restored prompt delivery for taskless Office runs. The SQLite regression reproduced the invalid state lookup. Three Office browser cases passed after the fix, covering routine completion and both permission decisions. [CI fixup verification](plan.md#ci-fixup-verification)

PR remediation: retain ordinary admission before MCP preparation, but classify preparation rejection as known-unsent and settle any initial durable submission before invoking the correlated failure callback. Extend the existing initial-delivery regression for both caller and runtime admission. Extend the launch-side-effects case with name-collision and catalog-read errors. Preserve conservative Shared-secret use rows after a resolver has returned a value, even if a later input fails; do not introduce a second delivery ledger or erase exposure history. Focused race verification passed; see the [PR remediation results](plan.md#pr-remediation-results) for the exact command and package outcomes. After simplifying the four-case test table, the exact `TestUndeliveredInitialPromptSettlesBeforeFailureCallback` selection passed again with the same race flags (3.516s).

Implemented typed contextual resolution through the existing secret service, filter-before-resolution, fatal credential errors, launch/reset/restart effect ordering, deferred background changes applied at the next admitted prompt, real-actor enforcement, and coordinator prompt admission.

Focused evidence:

- Resolver RED/GREEN: filtered transport does not resolve a binding; selected credential failure aborts with safe MCP/input context. Validation returns no executable values/use records.
- `TestSharedMCPDeliveryPersistsHistoricalTaskAdmission`: actual catalog/selection/resolver -> real SQLite use insert -> recreated secrets service -> collaborator prompt/exec denial after narrowing policy and removing selection; read access and owner prompt remain, restored policy reallows collaborator. This recreates the secrets service, not the whole task service/backend. A loopback receiver is manually called with resolved headers; downstream unchanged serialization/materialization is covered separately.
- `TestSharedMCPUsageInsertFailureBlocksDelivery`: actual SQLite trigger rejects use insert, no values/use escape; dropping the trigger and explicitly repeating resolution succeeds with attributed use. Separate launch regression verifies fatal resolution prevents `CreateInstance` and includes the healthy control. These are complementary boundaries, not one injected full-launch history.
- `TestSharedMCPAuthorityIsSeparateFromRuntimeSecretRecovery`: current main runtime service credential recovery succeeds across users while owner-only user MCP use is denied for collaborator and allowed for owner.
- `TestSharedMCPResetAndRestartRejectBeforeProcessEffects`: credential failure leaves provider calls and model catalog unchanged; healthy controls reach provider effects.
- `TestSharedMCPPendingUpdateWaitsForNextAdmittedPrompt`: background notification defers; collaborator prompt fails before dispatch, owner prompt applies setup before dispatch and records owner use.
- `TestSharedMCPPublicRecoveryRestoresExecutorActor`: both public reset/restart invoke existing admission before effects, deny owner-only input, then succeed for the same persisted collaborator after policy restoration and preserve explicit owner caller. Its admission seam reads a real SQLite session; existing production task-service admission tests remain the wiring evidence.
- `TestCoordinatorPromptRetainsSharedSecretAdmission` RED/GREEN plus existing read/owner/coordinator controls; authenticated missing/synthetic actors rejected with auth-disabled opposite control.
- `TestFailedSessionMCPCredentialStoresOnlySafeInputContext`: safe code-gated JSON context and prior applied revision retained.

Commands passed: `(cd apps/backend && mise exec -- go test -trimpath -tags fts5 ./internal/backendapp -run '^TestSharedMCP' -count=1)` (1.991s); `(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestSharedMCPPublicRecoveryRestoresExecutorActor$|^TestSharedMCPResetAndRestartRejectBeforeProcessEffects$|^TestManager_(ResetAgentContext|RestartAgentProcess)' -count=1)` (31.838s). Earlier focused lifecycle Shared MCP group passed (4.417s). Final affected-package/race results belong in the plan.

Unchanged ACP/passthrough materializers carry headers/env; no actual provider connection/tool invocation or Kubernetes-specific result is claimed. Plan evidence-boundary refinement explains this substitution.
