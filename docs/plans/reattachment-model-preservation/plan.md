---
created: 2026-12-31
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
system_design:
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
legacy_specs: []
---

# Implementation Plan: Keep the session model during reattachment

## Overview

Fix [issue 6544](https://github.com/kdlbs/kandev/issues/6544). Reattaching a running session before a routed prompt can switch it to the provider's default model, or add a false `catalog_empty` warning. One work order makes the capture and the restore use the model state that agentctl already returns.

This is an implementation defect against AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4, which requires restart, resume and provider updates to preserve the session's model. No requirement changes. The system design gains the missing [model settings rule](../../specs/tasks/system-design/workflow-endpoint-reattachment.md#model-settings-during-reattachment).

## Root cause

Both defects come from `execution.GetModelState()`, a cache that follows queued `session_models` events.

- **Wrong model.** `captureSessionRuntimeConfigForReset` reads the cache before reattachment. Just after a model change it still holds the state from `session/new`. `Client.SetModelWithResult` receives the new state in the reply but does not remember it. The restore then sends the provider default to the agent. Later prompts keep that model.
- **False warning.** `restoreSessionRuntimeConfigWithClient` reads the cache after reattachment. A re-adopted execution has no cached state, so the start-model policy returns `catalog_empty` and does not set the model. The `session/load` and `session/resume` replies contain the catalog, and the client stores it, but the reattachment paths do not copy it to the execution.

## Evidence

Temporary lifecycle tests at `a26fdb844b`, based on the patch in the issue:

| Code | Model changed just before the bind | Re-adopted execution | Capture while a client replacement waits |
| --- | --- | --- | --- |
| Current | Fails: sends `opus`, then `default` | Fails: never sends `opus` | Passes |
| Patch from the issue | Passes | Passes | Fails: still blocked after 3 s |
| Patch, with the leased client passed in | Passes | Passes | Passes |

The issue's patch acquires the client lease inside the capture. The bind, MCP update, context reset and Cursor recovery callers already hold that lease. A Go `RWMutex` blocks a second read lock while a writer waits, so a concurrent stop or replacement would deadlock the session. This plan therefore changes that part of the patch.

With the third variant, the complete `lifecycle` and `runtime/agentctl` packages passed, without the race detector. The tests and prototypes were removed. The reporter's Remote Docker result (3 of 3 failed before, 3 of 3 passed after) was not repeated, because this host has no Docker access.

## Scope

### In scope

- Remembering the model state from a confirmed `set_model` reply.
- Capturing from the newest state, without a second client lease.
- Caching the reattachment reply before the restore: workflow bind in place and on a fresh process, MCP update, and Cursor MCP recovery.
- Lifecycle, client and restart regressions.

### Out of scope

- Repairing sessions that already saved the wrong model. Kandev cannot tell that value from a deliberate choice. Selecting the model in the task replaces it.
- Agents that change the model without returning a verified model state, such as those that only support the legacy `session/set_model`. They keep the current event timing.
- Start-model policy, warning text and UI.
- Publication is deferred to the assigned PR step.

## Technical approach

All paths are under `apps/backend/internal/agent/runtime/`.

- **`agentctl/agent.go`.** In `SetModelWithResult`, pass a confirmed, non-nil `ModelState` to `setLastSessionModelState`. That setter already rejects older generations.
- **`lifecycle/manager_interaction.go`.** Add `newestSessionModelState(execution, client)`. Return the client's last state only if it belongs to `execution.ACPSessionID()` and its settings generation is higher than the cached one. Otherwise return the cache. Add a `client` parameter to `captureSessionRuntimeConfigForReset` and use the helper there.
- **Capture callers.** Pass the client already held in `ResetAgentContext`, `reconfigureIdleSessionMCP`, `rebindWorkflowInvocation` and `reloadCursorMCPACPSession`. `prepareAgentRestart` captures only when it has no override. Its caller has released the lease by then, so acquire and release it around that one capture.
- **Restore callers.** Call the existing `cacheSessionModelStateFromClient(execution, client)` just before `restoreSessionRuntimeConfigWithClient` in `reconfigureIdleSessionMCP`, `rebindWorkflowInvocation`, `rebindWorkflowInvocationOnFreshTransport` and `reloadCursorMCPACPSession`. It keeps the cache when the reply has no usable state.

| Reply shape | Capture | Restore |
| --- | --- | --- |
| ACP v1 with config options, ACP v2 | Newest state by generation | Catalog from the reply |
| Legacy `session/set_model`, no state in the reply | Cache or newer received event, as today | Catalog from the load or resume reply |
| Codex app-server, no generation | Cache, unchanged | Catalog from the reply |
| Older agentctl without `model_state` | Cache, unchanged | Cache, unchanged |

This is the simplest sufficient approach. It reuses the existing client memory and cache helper, and adds no wait, event or stored field.

## Tests

AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.4 is covered by:

| Behavior | Evidence |
| --- | --- |
| Catalog after re-adoption, in place and on a fresh process | `TestSetWorkflowInvocationIDAfterReadoptionUsesReattachedModelCatalog` in `lifecycle/workflow_invocation_model_test.go` |
| Model changed just before the bind | `TestSetWorkflowInvocationIDKeepsModelSelectedBeforeItsEvent` in the same file |
| State selection | `TestNewestSessionModelState` in the same file |
| No second client lease | `TestSetWorkflowInvocationIDWithWaitingClientReplacement` in the same file |
| MCP update | `TestApplyPendingSessionMCPUsesReattachedModelCatalog` in `lifecycle/manager_mcp_reconfiguration_test.go` |
| Cursor MCP recovery | `TestRetryCursorMCPConnectionLoadsSameACPSessionWithoutPromptReplay` in `lifecycle/cursor_mcp_recovery_test.go` |
| Confirmed reply is remembered | `TestSetModelWithResultRemembersConfirmedState` in `agentctl/agent_session_model_test.go` |

## E2E tests

- `apps/web/e2e/tests/workflow/workflow-readopted-completion.spec.ts`, project `chromium`: after a restart with a surviving agent, the routed prompt adds no `model_selection_warning` message.
- `apps/web/e2e/helpers/remote-acp-v2.ts`, project `containers`: the same assertion after the restart, for Remote Docker and SSH. This is the reported journey. It needs a Docker daemon.

## Work orders

- [x] [Task 01: Keep the model during reattachment](task-01-keep-model.md)

## Verification results

- `go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/agentctl` passed.
- `go test -trimpath -tags fts5 -race -count=1 -run 'WorkflowInvocation|SessionMCP|NewestSessionModelState|RuntimeConfig|ResetAgentContext|CursorMCP' ./internal/agent/runtime/lifecycle` passed.
- `pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-readopted-completion.spec.ts` passed (1 test).
- Review follow-up: the regressions now also assert that no warning is published, and cover Cursor recovery and an old event that arrives after a newer state. Removing the reply caching, the remembered `set_model` reply or the single lease each makes a regression fail.
- Review follow-up: a temporary `chromium` probe ran the ACP v2 restart helper with a surviving local agent. It passed with the fix and failed with `catalog_empty` without the reply caching.
- Changed-file Go lint, web lint/format, and `git diff --check` passed.
- The Remote ACP v2 `containers` journey was not run locally because Docker is unavailable; its assertion remains unproven pending CI.
- After merging `main` at `dd4d6cef5894d677882e9264774ccd905536e843`,
  the agentctl package and selected lifecycle race tests passed.
- The mobile session-deletion E2E verifies that the surviving session has the
  latest activity and is selected after reload; it passed with retries
  disabled. The Chromium restart/readoption E2E also passed (1 test).

## Risks

- The capture is shared with context reset and process restart. They now also see a confirmed model change before its event. The existing reset tests cover their other behavior.
- The `containers` journey cannot run on this host. Its assertion must be confirmed in CI, or on a host with Docker, before merge.
- The `chromium` journey fails with the reported `catalog_empty` warning when the reply caching is removed, so it covers the false warning. Only the lifecycle tests cover the wrong model, because it depends on event timing.
