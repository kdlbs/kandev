---
created: 2026-12-23
status: implemented
requirements:
  - REQ-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001
system_design:
  - ../../specs/platform/system-design/session-config-cross-agent-reconcile.md
legacy_specs: []
---

# Restore legacy boolean settings on context reset

## Overview

[Issue #6147](https://github.com/kdlbs/kandev/issues/6147) reports a Claude session
that resumed after the ACP v2 upgrade but failed on a workflow reset.
Platform owns the [match between saved settings and current provider types](../../specs/platform/requirements/session-config-cross-agent-reconcile.md).
Criterion .12 extends the earlier [startup repair](../boolean-option-replay/plan.md)
to reset while retaining the [reset failure policy](../../decisions/2026-08-18-context-reset-preserves-runtime-configuration.md).

## Scope

One order covers native reset and its restart fallback. Preserve the effective
settings snapshot, baseline, startup and live edits. Exclude storage migration,
session identity rollback and recovery of previously failed sessions. The new
session ID is installed before replay, but the later load error in the report
has no confirmed cause. No rendered changes.

## Technical approach

Read-only trace in apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go:
capture overlays persisted ultracode=off on live state. The catalog filter
checks ID and category and trims the value. After model and mode restoration,
`restoreSessionRuntimeConfigWithClient` passes off unchanged to SetConfigOption.
In apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go,
`configValue` rejects off and on for a boolean before the provider RPC.
Canonical false and true succeed. Startup already handles both aliases.

Share the unique option lookup and boolean mapping from session_model_options.go
at the outgoing restore call. Keep the validator strict and retain sorted writes.
The shared restore helper also serves MCP reconfiguration and Cursor recovery.
Apply the same type guard there without changing caller policies.

| Provider and transport | Replacement evidence | Write | Proof |
| --- | --- | --- | --- |
| Claude ACP v2 | Boolean ultracode | off becomes false, on becomes true | Reset request capture |
| Shared restore callers | Any unique boolean ID | Same conversion, canonical values unchanged | Restart capture |
| ACP select | Literal on/off | Original token | Mixed catalog |
| Any | Unknown, duplicate or stale type | No inferred conversion, existing filtering and errors | Negative controls |

Keep reset catalog filtering separate from type conversion. An incomplete or
display-only catalog can remove captured model/mode categories but cannot
remove an omitted ID or authorize boolean conversion. A complete non-display
catalog, including a settled empty snapshot, can establish that an omitted
saved ID is no longer available. Scope this omission policy to reset
capture/replay; startup and resume keep strict verified-ID filtering.

## Tests

For .12 extend TestManager_ResetAgentContext_ReappliesSessionRuntimeConfig
and TestManager_ResetAgentContext_FallbackReusesCapturedRuntimeConfig in
manager_interaction_runtime_config_reset_test.go. Cover partial and
display-only omissions, complete-catalog removal, and type-evidence separation
in manager_interaction_runtime_config_catalog_reset_test.go. Retain failure
controls and cover partial startup filtering and persisted capture in their
existing test files.

## E2E tests

Run the lifecycle entry points through the mock agentctl WebSocket. Inspect
actual ordered requests and final execution status. This nonvisual test
covers the failing boundary without a live Claude account or browser.

## Work orders

- [x] [Task 01: Restore typed booleans](task-01-restore-booleans.md)

## Verification results

The focused lifecycle checks passed for reset, restart fallback, typed option
conversion, model-less current-session catalogs, reset-only partial and
display-only catalog omissions, settled empty and partial snapshots, stale and
ambiguous evidence, startup boolean replay, strict startup filtering of
unverified partial-catalog IDs, cached display-only type-evidence guards, and
fail-closed restoration. `gofmt -l` and `git diff --check` passed.

## Risks

A stale model catalog can misclassify a literal select. A permissive mock
can accept incorrect strings. Assert exact outgoing values even on success.
