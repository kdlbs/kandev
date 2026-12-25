---
created: 2026-12-25
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-006
system_design:
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
legacy_specs: []
---

# Implementation Plan: Reliable CI notifications in chat

## Overview

The task system owns the wait, the decision to resume the agent and the message that records that decision.
Follow the [subscription requirements](../../specs/tasks/requirements/workflow-completion.md#req-tasks-step-authority-006-resume-durable-subscriptions)
and [continuity design](../../specs/tasks/system-design/workflow-completion-continuity.md#ci-outcomes-and-message-origin).
One order covers the path from CI observation to conversation history.

## Evidence

On December 25, three separate waits on PR #6196 started with the same pending result on one commit.
Each produced a failure message within seconds. The stored GitHub aggregate said failure while the check summary said pending.
GitHub cancelled the [old title job](https://github.com/kdlbs/kandev/actions/runs/51828236525) and queued its [replacement](https://github.com/kdlbs/kandev/actions/runs/51828395972).
On PR #6197 the [replacement](https://github.com/kdlbs/kandev/actions/runs/51804050380) passed before further alerts arrived.
The GitHub aggregate still reported failure. Neither head had a failed job at inspection.

The cursor includes raw state and both check counts. Switching between aggregate and detailed observations can trigger delivery.
Even a passing count change alone changes the cursor. The exact triggering field for every past message is unavailable.
The queue sends a server prompt. Chat records it with the user role and no recognized badge.
The message insert treats that role as new input. All eleven matched deliveries through 18:33:43 UTC had a cancelled wait with the reason `superseded:new_input`.

## Scope

### In scope

- Report only new CI outcomes for explicit waits. Preserve the existing deadline, read limits and delivery guards.
- Preserve automated delivery outcomes. Identify all workflow wait messages in queued and delivered chat, including timeouts.

### Out of scope

- Provider policy, check counts on other surfaces, merge gates, automatic repairs and changes to workflow templates.
- Rewriting old messages or restoring overwritten outcomes. No changes to the affected live tasks.

## Technical approach

1. In GitHub's `workflow_wait.go`, normalize the observation before creating the cursor. Use the same result in the MCP adapter and orchestrator.
2. Test registration, events and recovery against alternating views of one commit. Check current runs and silently record pending reruns with version checks.
3. Preserve trusted queue origin through `recordQueuedUserMessageWithPromptContent` and `insertMessageRow`. Keep the transport role and replay identity.
4. Extend the existing workflow badge and metadata reader. Use localized labels for each known wait kind. No additional notification channel or database columns.

| Source | Identity and transport | Decision | Evidence |
| --- | --- | --- | --- |
| GitHub batch | Authorized task PR and exact head, GraphQL | Incomplete or conflicting aggregate needs confirmation | Alternating observations |
| GitHub detail | Same authorized target and current runs | Confirm new result or retain the wait | Rerun and stale read |
| Other wait kinds | Existing server queue and settlement | Preserve behavior and identify origin | Queue and history checks |

## ASCII UI preview

### UI-01: Task chat on desktop and phone

AC-TASKS-STEP-AUTHORITY-006.3. Open the conversation and read the queued row, then the delivered message.
The existing badge row precedes the body. The text below illustrates the hierarchy.

```text
Before                    After
                          [Workflow - CI]
CI for PR #42 failed.     CI for PR #42 failed.

Queued                    [Workflow - CI]
                          CI for PR #42 failed.

Older verified message    [Workflow]
                          The deadline for CI expired.
```

Use the shared phone chat in `session-mobile-layout.tsx`. Follow the existing workflow step badge placement.
Let the localized label wrap above the body within the chat scroller. No interaction, tooltip or new navigation is necessary.
A person who types the same words keeps an ordinary message.

## Tests

- AC-TASKS-STEP-AUTHORITY-006.1 and .2. Extend `TestTaskPRWorkflowWaitCursorIsOpaqueAndTracksChecks` in `github/workflow_wait_test.go` and `TestWorkflowWaitBudget` in `orchestrator/workflow_wait_budget_test.go`. Add `TestWorkflowWaitCIRegistration` in `mcp/handlers/workflow_wait_test.go`.
- AC-TASKS-STEP-AUTHORITY-006.4. Extend `TestWorkflowWaitStore` in `task/repository/sqlite/workflow_wait_test.go` and `TestWorkflowInterrupt` in `orchestrator/workflow_interrupt_test.go`.
- AC-TASKS-STEP-AUTHORITY-006.3. Extend the workflow badge cases in `chat-message.test.tsx` and `queued-ghost-message.test.tsx` with “identifies a workflow wait” and a human control.

## E2E tests

In `backendapp/workflow_completion_public_surface_test.go`, extend `TestWorkflowCompletionPublicTools` with a CI fixture that reaches a recorded prompt (.1, .2, .4).
For UI-01 (.3), extend `chat/agent-message-attribution.spec.ts` on chromium and `chat/mobile-agent-message-attribution.spec.ts` on mobile-chrome.
Compare the queued, delivered and reloaded states with a human message of identical text.

## Work orders

- [x] [Task 01: Confirm CI results and identify workflow messages](task-01-wait-delivery.md)

## Verification results

On December 25, the focused Go tests passed in all five packages. The simulated 75-minute wait stayed quiet through a restart and delivered one confirmed success. A replay kept one transcript entry. The original component tests reproduced missing origin labels. The corrected suite passed all 103 cases. The language and changed-file checks passed.

The 4 GiB memory limit stopped the Vite build before browser startup. The browser checks used the same application source and backend with an isolated production-mode esbuild bundle and Tailwind CSS. The managed runner used one worker with `--no-build` for both attribution specs. All 11 desktop and two mobile tests passed. The browser fixture checks the server queue shape and persisted chat history. Go tests cover actual server admission and delivery. The browser run does not verify Vite packaging or a physical phone.

The linked specifications also cover the broader workflow completion package. This result applies only to the subscription criteria in this order.

## Risks

A raw failure can outlive a cancelled job. Removing counts alone would still allow false alerts.
Treating every server message as a workflow wait would mislabel other automation.
A legacy cursor cannot prove an earlier outcome. A silent baseline reset can delay a notice until the next confirmed change or deadline.
