---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002
  - REQ-TASKS-STEP-AUTHORITY-001
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-001
system_design:
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
  - ../../specs/agents/system-design/harness-session-continuity.md
legacy_specs: []
---

# Implementation Plan: Start step prompts after a context reset

## Overview

Fix [issue 6499](https://github.com/kdlbs/kandev/issues/6499). When a reused Codex session enters a step with `reset_agent_context` and `auto_start_agent`, the reset succeeds but the step prompt never starts. One work order replaces the empty conversation during the endpoint bind and commits its new identity before the prompt is sent.

This is an implementation defect against active criteria: AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3, AC-TASKS-STEP-AUTHORITY-001.2 and AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3. No requirement changes. The system design gains the missing [rule for unprompted conversations](../../specs/tasks/system-design/workflow-endpoint-reattachment.md#conversations-that-never-received-a-prompt).

## Root cause

1. `Manager.ResetAgentContext` creates a new native conversation in the running process.
2. The step prompt opens a turn. `SetWorkflowInvocationID` then binds the completion endpoint for it.
3. Codex declares `FreshTransportResume`, so `rebindWorkflowInvocationOnFreshTransport` stops the process, starts another and always loads the current native ID.
4. Codex saves a conversation only when it receives a turn. The new process cannot find it, the load fails, and `restoreExistingSession` correctly refuses to replace it. The prompt is not sent.

The log line `restarting agent process for context reset` comes from `prepareAgentRestart`, which both paths share. There is no second reset.

## Evidence

| Check at `4c2295370c` | Result |
| --- | --- |
| `codex app-server` 0.179.0 with an empty `CODEX_HOME`: `thread/start`, exit, then a second process | `thread/read`: `thread not loaded`. `thread/resume`: `no rollout found for thread id`. A new `thread/start` succeeded. |
| Temporary lifecycle test: reset a `codex-acp` execution, then bind a turn, with the mock load failing as reported | `reattach workflow completion endpoint on fresh transport: session restore blocked: unknown_failure`. Sequence: reset, stop, configure, start, initialize, load of the reset ID. |
| Same test with a prototype that sends `session/new` after the restart | The bind succeeded, the turn attached and the execution was ready with the new ID. |

The test and prototype were removed. The prototype did not cover the durable identity commit. The full workflow was not run with a real Codex account.

## Scope

### In scope

- Tracking of unprompted native conversations in lifecycle.
- Replacement during a fresh-process bind, with the identity committed before the prompt.
- Lifecycle, orchestrator and browser regressions.

### Out of scope

- Recovery after a backend restart between a reset and the first prompt. It needs a durable record, and the existing recovery actions remain available.
- Classification of the Codex `-32002` load error, and any automatic replacement after a failed load.
- In-place reattachment, hold policy, UI and repair of sessions that are already stuck.
- Publication is deferred to the assigned PR step.

## Technical approach

Paths are relative to `apps/backend/internal/`.

- **Record.** In `agent/runtime/lifecycle/types.go`, add a boolean beside `acpSessionID`, under `acpSessionIDMu`. `setACPSessionID` clears it. A new setter stores an ID created by this execution and sets it. Use that setter in `ResetAgentContext`, `initializeACPSessionForRestart` and, only when the session was created and not loaded, `initializeAndPromptWithLayers`. Report the difference with a `Created` field that `createNewSession` sets and `InitializeResult` carries.
- **Clearing.** `SessionManager.callAgentctlPrompt` is the only caller of the client's prompt and steer requests. Clear the record there, just before the request.
- **Permission.** Add a context option in lifecycle that permits replacement of an unprompted conversation. In `rebindWorkflowInvocation`, if the path needs a fresh process, the conversation is unprompted and the option is absent, return an error before the stop.
- **Replacement.** In `rebindWorkflowInvocationOnFreshTransport`, for an unprompted conversation clear the cached model state before the start, and pass an empty existing ID so that `createOrLoadSession` sends `session/new`. `NewSessionWithResultAndAdditionalDirectories` already carries the turn from the context. Store the returned ID with the new setter, wait for the fresh model state as `restartAgentProcess` does, then restore the runtime configuration. Reject an empty ID. Keep the check for a changed ID on the load path. Do not publish `AgentACPSessionCreated`: its handler takes the session guard that prompt dispatch can hold.
- **Commit.** In `orchestrator/task_operations.go`, `bindPromptTurnID` handles turns for which `models.WorkflowTurnRequiresInvocationBinding` is true. Read the live ID and call `captureResetNativeIdentity`. If that succeeds, add the permission. If it fails, log it and bind without the permission, so prompted conversations are unaffected. After the bind, also when it returned an error, compare the live ID. If it changed, call `replaceResetResumeToken` with the captured identity. If that fails, set the session reset marker and return an error. Put this in a new helper file.

| Agent and transport | Conversation | Behavior |
| --- | --- | --- |
| Codex, fresh process (path 1) | Unprompted | New conversation, committed before the prompt |
| Load-only ACP agents, including operator-registered ones (path 3) | Unprompted | Same, after the existing workload probe |
| Paths 1 and 3 | Prompted, or unknown after re-adoption | Load the same conversation, unchanged |
| In-place resume or live load (path 2) | Any | Unchanged |
| Passthrough or unsupported | Any | Unchanged |

This is the simplest sufficient approach. Binding the endpoint during the reset would avoid the second process, but the turn does not exist yet, and opening it earlier would change prompt admission for every reset. Retrying with `session/new` after a failed load would break the rule that a failed restore never replaces a conversation.

## Tests

| Criterion | Evidence |
| --- | --- |
| OWNERSHIP-002.3, STEP-AUTHORITY-001.2 | `TestSetWorkflowInvocationIDReplacesUnpromptedConversation` in `agent/runtime/lifecycle/workflow_invocation_unprompted_test.go` |
| STEP-AUTHORITY-001.2, prompted conversations | `TestSetWorkflowInvocationIDKeepsPromptedConversation` in the same file |
| CONTINUITY-001.3 | `TestWorkflowBindCommitsReplacedConversation` in `orchestrator/workflow_bind_identity_test.go` |

## E2E tests

AC-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002.3: `apps/web/e2e/tests/workflow/workflow-reset-reused-review.spec.ts`, project `chromium`. It repeats the reported journey: Review, back to Work, then Review again in the same session with a context reset. The mock agent gains an option that refuses to load a conversation without a saved prompt, as Codex does.

## Work orders

- [x] [Task 01: Replace an unprompted conversation during the bind](task-01-replace-unprompted.md)

## Verification results

On `4c2295370ce2` with the uncommitted change:

- The work order's lifecycle and orchestrator commands passed with the race detector.
- Full `lifecycle`, `orchestrator` and `cmd/mock-agent` packages passed.
- `scripts/lint-go-changed`: 0 issues. `git diff --check`: passed.
- Chromium: the new spec and the load-only and re-adoption completion specs, 4 passed.
- After code review: `session/new` carries the connection proof for load-only replacements. The focused commands, the full `agentctl` client and API, `lifecycle`, `orchestrator` and `cmd/mock-agent` packages, lint and the 4 Chromium specs passed. The Windows marker test was vetted for Windows but not run there.
- A real Codex account was not exercised.

## Risks

- A record that is set wrongly would discard a real conversation. Only the three creation sites set it, and every prompt clears it first. The prompted-conversation test guards this.
- The live ID changes before the commit. A failed commit blocks prompts until the next explicit reset, as a failed context reset does today.
- The mock agent simulates how Codex saves conversations. A run with a real Codex account remains environment evidence.
