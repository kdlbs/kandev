---
created: 2026-12-29
status: done
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
system_design:
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
legacy_specs: []
---

# Implementation Plan: Keep step prompts running after session re-adoption

## Overview

Fix [issue 6412](https://github.com/kdlbs/kandev/issues/6412). After a backend restart with a surviving agent, automatic step prompts are held as `unsupported`, even when the agent can reattach. One work order makes the backend read the negotiated capabilities from the surviving agentctl before it chooses a reattachment path.

This is an implementation defect against AC-TASKS-STEP-AUTHORITY-001.2, which already covers restart. No requirement changes. The system design gains the missing [re-adoption rule](../../specs/tasks/system-design/workflow-endpoint-reattachment.md#capabilities-after-re-adoption).

## Root cause

The agentctl `Client` learns `supportsSessionResume` and `supportsSessionLoad` only in `Client.Initialize`. Every re-adoption path builds a new client and correctly skips `Initialize`, so both stay `false`. `workflowInvocationBindingMode` cannot tell "never asked" from "declined" and returns `errWorkflowReattachmentUnsupported`. The orchestrator then holds the prompt until a person acts.

## Evidence

A temporary lifecycle test at `774ada2d93` used a ready execution whose client had not sent `initialize`, then called `SetWorkflowInvocationID`:

| Code | Load-only agent | Agent with `session/resume` |
| --- | --- | --- |
| Current | `unsupported`, with no request to the agent | `unsupported`, with no request to the agent |
| Prototype | Probe, stop, start and `session/load` of the same conversation. The turn attached. | Sent `session/resume` in place. The mock server does not implement that action, so attachment was not proved. |

The existing `WorkflowInvocation` and `SessionMCP` lifecycle tests passed with the prototype. The test and prototype were removed. No restart of a real backend was tested.

## Scope

### In scope

- Capabilities in the agentctl session association response.
- One bounded read before path selection when the capabilities are unknown.
- Lifecycle, API and restart E2E regressions.

### Out of scope

- Applying a changed MCP selection to a re-adopted idle session. `applyPendingSessionMCPLeased` reads the same flags and defers the change. The Agents system owns that contract.
- Releasing prompts that are already held. A person can use Send Now.
- Hold policy, notice text and UI.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Agentctl.** In `server/api/agent_session.go`, add optional `supports_session_resume` and `supports_session_load` booleans to `AgentSessionAssociation`. Capture the adapter, process generation and status once. Read the native session ID and `adapter.SessionCapabilityProvider` from that adapter, not from `procMgr.GetSessionID()`. Then compare the current adapter, generation and status with the captured ones, and omit both capabilities on any change. Do not use `GetAdapterForGeneration`, because it waits for a start in progress. An adapter without that interface reports `false` for both, as `initialize` does. Omit the pair when no running native conversation exists.
- **Client.** In `runtime/agentctl/client_session.go`, mirror the fields as pointers, so an absent value differs from `false`. Record in `Client` whether the capabilities are known, and set that in `setSessionCapabilities`. Add a method that reports it, and one that stores association values only while they are still unknown, so a concurrent `Initialize` wins.
- **Lifecycle.** Add a helper that `rebindWorkflowInvocation` calls just before `workflowInvocationBindingMode`. It returns at once when the capabilities are known. Otherwise it reads the association with a two-second timeout and requires a running agent and both values. It checks the owner with `validateExistingAgentIdentity`, and with `validateExistingAgentGeneration` when the execution has a recorded incarnation or generation. A legacy session without them stays eligible. A failure stores nothing. On error, return `WorkflowEndpointUnattachedError` with `unverified` and log the cause.

| Surviving agentctl and agent | Result |
| --- | --- |
| Reports `session/resume` | In place, or on a fresh process for Codex |
| Reports `session/load` only | Existing live-load or fresh-process path, with its workload probe |
| Reports `session/load` only, and the agent requires a fresh-transport resume (Codex) | `unsupported`, unchanged |
| Reports neither | `unsupported`, unchanged |
| Omits either value, as an older agentctl does | `unverified`, read again on the next attempt |
| Read fails, or the owner or conversation differs | `unverified`, read again on the next attempt |
| Client that sent `initialize` | No extra request |

Reading at the point of use is the simplest sufficient approach. It covers the standalone, Docker, SSH, Sprites, Kubernetes and plugin recovery paths with one call. A read inside `adoptExistingAgentSession` would miss standalone recovery in `manager_lifecycle.go`, which is the reported case. Storing the values in the database would add a second source that can become stale.

The issue also suggests sending `agent.initialize` again. That is unsafe: `handleWSInitialize` calls `Adapter.Initialize`, which opens a second ACP connection on the live process.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.2 restart, path choice | `TestSetWorkflowInvocationIDAfterReadoptionLoadOnly` and `TestSetWorkflowInvocationIDAfterReadoptionResume` in `lifecycle/workflow_invocation_readoption_test.go` |
| 001.2 unknown capabilities | `TestSetWorkflowInvocationIDUnknownCapabilities` in the same file |
| 001.2 known capabilities that allow no path | `TestSetWorkflowInvocationIDUnknownCapabilities` in the same file |
| 001.2 read count | `TestSetWorkflowInvocationIDUnknownCapabilities` and `TestSetWorkflowInvocationIDRestoresLoadOnlyAgent` in the same file |
| 001.2 agentctl report | `TestAgentSessionAssociationRoundTripsThroughAuthenticatedClient` in `server/api/agent_session_test.go` |

## E2E tests

AC-TASKS-STEP-AUTHORITY-001.2: `apps/web/e2e/tests/workflow/workflow-readopted-completion.spec.ts`, project `chromium`. It restarts the backend with agent survival on, confirms that the original process is alive, then moves the task into a step that targets the surviving conversation and needs the completion signal. The mock ACP trace proves the replacement process used the original native session ID.

## Work orders

- [x] [Task 01: Read capabilities from the surviving agent](task-01-read-capabilities.md)

## Verification results

- The load-only regression originally failed with `unsupported`. The focused lifecycle suite passed with the race detector after the association read was added.
- Agentctl API and client checks passed.
- A Chromium setup attempt timed out because the fixture had not saved the step prompt. After the fixture saved it through the step update endpoint, the restart journey passed with one automatic completion transition.

- Review follow-up verified the first turn completed before restarting, exercised the workflow move from the browser, and confirmed Done again after reload. The authenticated API test also checked explicit declines and both positive capability flags.

## Risks

- An agentctl process that survives an upgrade to this fix does not report the values. Its automatic prompts can be held as `unverified`. Relaunching updates the agentctl for later attachment attempts. Use Send Now or move the task manually to recover from an existing hold.
- Load-only agents now restart their process on the first routed prompt after re-adoption. The existing workload probe still prevents a restart while work is live.
- The E2E case depends on agent survival, which is off by default and unavailable on Windows.
