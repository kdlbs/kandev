---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-endpoint-reattachment.md
legacy_specs: []
---

# Implementation Plan: Let load-only ACP agents complete workflow steps

## Overview

Fix [issue 6372](https://github.com/kdlbs/kandev/issues/6372). An agent that can restore a conversation only through `session/load` cannot call `step_complete_kandev` after its first routed prompt. Task 01 attaches the endpoint safely. Task 02 then handles the cases that still have no endpoint: it holds automated prompts that could not finish and explains what to do.

## Root cause

Every routed prompt needs an MCP endpoint bound to its turn. `workflowInvocationBindingMode` in `manager_mcp_reconfiguration.go` attaches one to a running conversation only if the client advertises `session/resume`, or the agent sets `LiveSessionLoad` or `FreshTransportResume`. An agent with `session/load` alone gets `errWorkflowReattachmentUnsupported`.

`SetWorkflowInvocationID` then clears the binding, logs at debug level and sends the prompt anyway. The agent keeps its old endpoint, which carries no turn or an earlier one. The owner guard refuses both with "no verified completion owner yet", which wrongly suggests a routing fault.

The cause is the negotiated capability, not the custom agent type. Built-in agents that advertise only `session/load` are affected too.

## Evidence

A temporary lifecycle test registered a custom ACP agent whose client advertised only `session/load`, then bound two consecutive turns:

| Code | Result |
| --- | --- |
| `0e3c13eb25` | The attached endpoint stayed on the previous turn. No reattachment was attempted. |
| Prototype of the binding change | Both turns attached. Each used stop, configure, start and `session/load`, with no `session/new`. |

The prototype covered only the binding choice, against a mock agentctl server. It did not cover the probe, the handshake, held prompts or the refusals. The test and prototype were removed.

These facts come from reading the code:

- `agent.background.probe` measures from the latest prompt. A job from turn A looks settled once turn B has started, so it cannot authorize a restart.
- `Manager.ProviderBackgroundWorkloads` fails closed and has Linux, macOS and Windows implementations. The ACP v1 adapter has no baseline that covers earlier turns.
- `executeQueuedMessage` passes `launchOriginAutomatic` for messages from people too.
- `isBuiltinIntentError` already keeps a queue entry without a retry loop.
- The mock agent connects to MCP on its first tool call, not during `session/load`.
- A refused dispatch cannot delete the turn of a step start or a queued prompt, because the prompt's message already refers to it. `rollbackPromptClaim` does not even close a step start's turn, because `recordAutoStartMessage` opened it before the claim.
- `queueAutoStartPrompt` resumes the session when its execution is gone. `persistAutoStartPrompt` does not.

## Scope

### In scope

- Fresh transport reattachment for load-only agents, with restart safety and attachment proof.
- Holding automated prompts on steps that require the signal when no endpoint can be attached.
- A conversation notice and specific refusal messages.

### Out of scope

- Completion based on session identity or the latest turn. The system design prohibits it.
- Reattachment for Codex, OpenCode and agents with `session/resume`, including proof of their handshake.
- The baseline that MCP package replacement uses for ACP v1 agents. It also measures from the latest prompt and needs its own review.
- Schema and settings changes.
- Publication is deferred to the assigned PR step.

## Technical approach

### Task 01: attach

| Client advertises | Agent declares | Reattachment | Evidence |
| --- | --- | --- | --- |
| `session/resume` | Fresh transport (Codex) | Fresh process, unchanged | Existing Codex test |
| `session/load` | Live load (OpenCode) | In place, unchanged | Existing tests |
| `session/resume` | Native restore | In place, unchanged | Existing tests |
| `session/load` only | Native restore | Fresh process, new | New lifecycle and E2E tests |
| `session/load` only | No native restore | None, `unsupported` | New lifecycle case |
| Neither | Any | None, `unsupported` | Lifecycle, handler and E2E tests |

- **Baseline.** The ACP v1 adapter records the first prompt time per process and falls back to the attachment time. Expose it through its own method, so MCP package replacement does not change.
- **Probe.** Add the agentctl action `agent.replacement.probe`, which calls `ProviderBackgroundWorkloads` with that baseline. Call it with a two-second timeout, before any restart state changes. Restart only on `settled`.
- **Proof.** `RegisterWorkflowInvocation` tracks whether its route received an MCP `initialize`. `handleWSLoadSession` waits for it when the request carries a workflow invocation and asks for proof, then returns `workflow_endpoint_connected`. Only the new path asks.
- **Result.** `SetWorkflowInvocationID` returns a typed `WorkflowEndpointUnattachedError` with the reason and logs a warning. Until task 02, `BindWorkflowInvocationForTurn` treats it as today: the prompt is sent.

### Task 02: hold and explain

- **Hold.** Add an option to `promptTaskOptions` for prompts that Kandev created. Set it from the queue entry's owner, not the launch origin. When it is set and `WorkflowStepRequiresCompletionSignal` is true, an unattached endpoint stops the dispatch before provider admission. Keep an existing queue entry through the same path as `isBuiltinIntentError`. Save a step start that has no entry with `persistAutoStartPromptAtWorkflowEntry` after its admission check. Do not use `queueOrRestoreAutoStartPrompt`, because both of its branches can resume the session.
- **Held turn.** Add one repository write that sets `lifecycle_only` and closes the turn, and clear the in-memory active turn. `LatestAgentTurn` and `currentTurnAuthority` already skip the mark. In `stepCompletionInvocationLaunch` and the wait registration, refuse a bound turn that carries it. Do not rely on `reserveTurnUntilDispatch`: `recordAutoStartMessage` opens the turn first, and `afterClaim` records queued messages before binding, so `DeleteTurnIfUnreferenced` keeps the turn. Carry whether this dispatch opened the turn from `recordAutoStartMessage` or the prompt claim.
- **Stale entries.** `validateWorkflowStartPromptEntry` already discards a superseded entry on a queue drain. Apply it to Send Now for held prompts too.
- **Send.** Otherwise store the reason on the turn with `PatchTurnMetadata` and send the prompt.
- **Notice.** Write an idempotent lifecycle message with the kind `workflow_endpoint_unattached` and the reason. Translate it in `status-message.tsx` for every locale.
- **Refusal.** Check the latest turn's recorded reason before the "workflow step changed" error, because a reused recipient may still hold an endpoint from an earlier step. Change `workflowOwnerInvocationIsCurrent` to separate "not current" from "unknown". Unknown keeps the existing message.

This is the smallest approach that meets AC-TASKS-STEP-AUTHORITY-001.2, which requires access on client reuse and a recovery route before automatic dispatch. No requirement changes.

## ASCII UI preview

**UI-01: Held prompt notice.** Entry point: the conversation of a session with a held step prompt. Shown for `unsupported`. Desktop:

```text
| ... earlier messages ...                                        |
| (!) Step prompt on hold. This agent can't signal completion in  |
|     a reused conversation. Send it anyway, move the task, or    |
|     continue in a new conversation.                             |
|-----------------------------------------------------------------|
| Queued: "Review the changes..."                      [Send now] |
| [ Message the agent...                                        ] |
```

Phone:

```text
| (!) Step prompt on hold.     |
|     This agent can't signal  |
|     completion in a reused   |
|     conversation. Send it    |
|     anyway, move the task,   |
|     or continue in a new     |
|     conversation.            |
|------------------------------|
| Queued: "Review the..."      |
|                   [Send now] |
| [ Message the agent...     ] |
```

Required: one warning row in the conversation that wraps without horizontal scrolling, with the prompt still in the existing queue list. The other reasons change only the text. The queue list, Send Now and the composer are unchanged. Exact wording and spacing are illustrative.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.2 reuse | `TestSetWorkflowInvocationIDRestoresLoadOnlyAgent` |
| 001.2 restart safety | `TestReplacementProbeCoversEarlierTurns`, `TestReplacementProbeIncludesAdapterPendingWork`, `TestSetWorkflowInvocationIDKeepsBackgroundWork` |
| 001.2 proof and failed restore | `TestSetWorkflowInvocationIDRequiresHandshake`, `TestSetWorkflowInvocationIDFailedRestore` |
| 001.2 automatic dispatch | `TestUnattachedEndpointDispatch`, `TestHeldPromptPersistence`, `TestDurableEntryBehindHeldPromptIsReservedAndRetained`, `TestHeldPromptKeepsOneCopyOfMergedHandoff`, `TestSendAllSkipsHeldPromptFromEarlierEntry`, `TestReleaseWorkflowEndpointHolds`, `TestQueuedHoldRetriesOnceAndLetsPersonMessageRun` |
| 001.2 held turn | `TestStepCompleteHeldTurn`, `TestHeldPromptKeepsAdoptedTurnOpen` |
| 001.2 recovery message | `TestStepCompleteUnattachedOwner`, `TestStepCompleteUnattachedOwnerCallsThroughEarlierRoute` |
| 001.3 unchanged | Existing `TestSelfStarted*` tests |

## E2E tests

All cover AC-TASKS-STEP-AUTHORITY-001.2 in `apps/web/e2e/tests/workflow`:

- `workflow-load-only-completion.spec.ts`, project `chromium`: reused owner, referenced recipient and background work.
- `workflow-endpoint-hold.spec.ts`, project `chromium`, and `mobile-workflow-endpoint-hold.spec.ts`, project `mobile-chrome`: UI-01. The desktop file also covers a client that connects late.

## Work orders

- [x] [Task 01: Attach the endpoint to load-only agents](task-01-load-transport.md)
- [x] [Task 02: Hold and explain prompts without an endpoint](task-02-unattached-dispatch.md)

## Verification results

All current Task 01 and Task 02 implementation scenarios pass. Focused backend lifecycle, MCP, orchestration, turn repository, and agent transport checks passed, as did the status-message Vitest and localization check. The load-only, desktop hold, and Pixel 5 hold E2E journeys passed; Task 02 records inspected captures and separate simplicity and visual verdicts for desktop and phone.

Proof and hashes are recorded in the Results sections of both work orders. The exact focused commands are listed under each work order's Verification section.

The implementation handoff passed with `action=complete` using `python3 scripts/plan.py handoff docs/plans/load-only-completion-endpoint --phase implement --base origin/main --check-format --summary`. Base: `0e3c13eb2518fa490d981ca6df9f2521a14beea8`. Candidate identity: `c43ebcab58cf1b18b6b8001425415c3895fed19922a6f0fc888979aa2ea7da11`.

### PR review fixup

The receipts in both work orders predate the review fixup. The fixup changed the replacement probe, live-load selection, runtime settings after an unverified load, held-prompt queue order and retry, adopted-turn ownership, Send Now selection, refusal guidance and the notice text. The complete `internal/orchestrator` and `internal/orchestrator/messagequeue` suites passed after it, as did the focused lifecycle, agentctl, handler and web checks. The PR description lists the commands.

## Risks

- The issue does not say what the reporter's agent advertises. If it advertises neither method, it gets a hold and an explanation, not completion. If it advertises `session/resume` but caches its first MCP connection, this change does not help.
- Holding changes behavior for every agent on path 4. On a step that requires the signal, Kandev now holds a prompt it used to send into a turn that could never complete.
- A client that connects to MCP only on its first tool call never proves its route. Its automated prompts are held on those steps, although the call might have worked. The design requires the handshake, so this is a deliberate cost.
- A helper that the agent keeps running, such as a language server, reads as live work. That agent stays unattached until the helper exits.
- The process could start work between the probe and the stop. Holding the prompt lock keeps this window short but does not remove it.
- Affected agents restart before each routed prompt after the first, which adds startup time.
- If the write that marks a held turn fails, that turn stays the latest one and its route could still complete the step. Log the failure as an error and still save the prompt.
- The mock agent takes the new path, so existing routed E2E tests will restart it. The full E2E run in CI checks that.
