---
status: active
system: platform
created: 2026-10-02
owners:
  - kandev
---

# Prompt completion ownership requirements

## Overview

A completed foreground prompt must not prevent later autonomous work from completing.
Platform owns this shared runtime contract for all structured agent providers.
Task workflows consume completion events but retain their own admission and transition rules.

## Terminology

- **Dispatch-only prompt:** A prompt whose caller returns after dispatch acknowledgement, before the agent completes.
- **Numbered completion:** A terminal event that identifies a lifecycle prompt generation.
- **Unnumbered completion:** A terminal event for autonomous work outside a lifecycle prompt.

## Requirements

### REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001: Completion releases its prompt

**Intent:** Preserve prompt ownership without leaving completed work as an obstacle to later input.

#### Acceptance criteria

- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.1:** After a dispatch-only prompt completes, the system shall accept a later autonomous completion when no newer foreground prompt owns the execution.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.2:** After that autonomous work completes, the next eligible prompt shall reach the same execution without a completion-readiness timeout or forced restart.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.3:** If completion precedes dispatch acknowledgement, that acknowledgement shall not make the completed prompt pending again.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.4:** An unnumbered, stale, or duplicate completion shall not release a pending newer foreground prompt or change its transcript.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.5:** The system shall preserve completion delivery and finish predecessor transcript processing before a successor prompt resets shared transcript state.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.6:** When a matching numbered completion reports an error, the execution shall reach FAILED or, during shutdown, STOPPED before its dispatch barrier is released.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.7:** A terminal event for a numbered error shall retain the prompt generation, turn ID, attempt ID, and failure evidence captured for that completion.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.8:** When a synchronous terminal-event subscriber waits for dispatch acknowledgement, delivery shall not prevent the acknowledgement callback from running.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.9:** When a numbered completion moves an execution to FAILED or STOPPED, a later prompt request shall be rejected without creating a new prompt generation.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.10:** When a dispatch-only prompt receives no completion, a waiting successor shall return the existing bounded timeout without clearing the prompt's pending barrier.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.11:** When cancellation of a dispatch-only prompt exhausts its completion wait, recovery shall preserve the original transport or completion error when reporting escalation.

- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.12:** Native activity without dispatch ownership shall not inherit a completed prompt's turn. Completion shall settle only the turn captured before readiness releases successor work. Idle synthesis shall not complete a turn while an observed foreground tool remains active; recognized background workloads retain independent lifecycles.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13:** When the main agent is idle, output, tool activity, or permission requests from its subagents and background commands shall not make the execution busy or extend a main-agent turn. The next eligible prompt shall reach the same execution without a readiness timeout or restart, and the background work shall continue. This shall hold for every structured agent provider that identifies the activity as background work.

### REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002: Refused prompts release ownership

**Intent:** The provider session is the source of truth for whether the agent is working. A prompt it never received must not hold the session busy or block queued input.

#### Acceptance criteria

- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.1:** When a prompt is proven never to have reached the provider, the system shall release that prompt's ownership of the execution. Autonomous work that was already running, or that starts later, shall still be able to complete. This shall hold for every structured agent provider.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.2:** When the provider reports idle while a prompt handoff is unresolved and that prompt is then refused, the system shall apply the idle report exactly once after the refusal. If the prompt is accepted instead, the earlier idle report shall not complete it.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.3:** A queued message whose prompt was refused shall keep its place in the queue. It shall be delivered once, without user action, after the provider becomes idle, subject to existing queue pause and recovery restrictions.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.4:** When the provider reports idle and the only prompt holding the execution was never acknowledged and has no handoff in progress, the provider report shall settle the session. A prompt whose delivery is uncertain shall retain its [recovery protection](undelivered-prompt-recovery.md) and any later completion of its own.
- **AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002.5:** Refusal, retry, and reconciliation shall add no error, warning, or notice to the conversation. When an idle report is not applied, the backend log shall record the reason.

## Out of scope

- Provider-specific notification classification or suppression.
- Changes to workflow transitions, task-state projections, or prompt queue policy.
- Changes to cancellation budgets, provider restart policy, or persisted data.
- Changes to frontend markup, copy, or interaction patterns.

## Related contracts

- [ADR 0035: Prompt generation identity](../../../decisions/0035-version-agent-ready-events-by-prompt-generation.md)
- [Workflow reset quiescence](../../tasks/requirements/workflow-step-agent-start-ownership.md)
- [Background work liveness](background-work-liveness.md)

## Implementation plans

- [Dispatch completion and wakeup](../../../plans/dispatch-completion-wakeup/plan.md)

- [Native async turn ownership](../../../plans/session-recovery-convergence/task-08-native-async-turn-ownership.md)
- [Refused prompt ownership](../../../plans/refused-prompt-ownership/plan.md)
- [Background activity prompt readiness](../../../plans/background-activity-prompt-readiness/plan.md)
