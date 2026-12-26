---
status: active
system: tasks
created: 2026-10-02
owners:
  - kandev
---

# Session turn settlement

## Overview

The task system owns session execution lifecycle and follow-up prompt admission.
A completed turn must release its session for subsequent work, including turns
that an agent starts without a Kandev prompt.

This contract makes the synthetic-turn behavior from
[ADR 0035](../../../decisions/0035-version-agent-ready-events-by-prompt-generation.md)
explicit. It does not change prompt ownership or completion eligibility.

## Requirements

### REQ-TASKS-SESSION-TURN-SETTLEMENT-001: Completion progress during resume

**Intent:** A valid turn completion and a concurrent session resume must both
finish without a backend restart.

#### Acceptance criteria

- **AC-TASKS-SESSION-TURN-SETTLEMENT-001.1:** When an eligible synthetic turn
  completes successfully during a concurrent resume request, the session shall
  become ready and the resume request shall proceed. Neither operation shall
  wait indefinitely for the other.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-001.2:** Completion notifications shall
  retain their originating execution and attempt identity. A concurrent resume
  shall not attribute the completed turn to its successor attempt.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-001.3:** An eligible synthetic completion
  shall settle both a turn with content and a turn without content. Existing
  completion notification order and follow-up admission shall remain intact.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-001.4:** A superseded startup callback or
  prompt completion shall not settle its successor. An unnumbered completion
  shall remain ineligible while a dispatched prompt is pending.

### REQ-TASKS-SESSION-TURN-SETTLEMENT-002: Agent-started turns reach completion

**Intent:** A turn the agent starts on its own, such as the follow-up to a
finished background job, must not hold the session busy after the agent stops.

#### Acceptance criteria

- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.1:** When an agent-started turn has
  gone quiet for the idle window and has no tool with a reported active status,
  the session shall complete the turn and become ready.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.2:** An update that carries no status
  shall not make a tool active. This includes an update for a tool that has
  already finished, and it shall not delay or prevent turn completion.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.3:** When the provider explicitly
  reports the end of an agent-started turn, the session shall complete that turn
  even if a tool never reported a terminal status.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.4:** A foreground tool with a reported
  active status shall keep the turn open during silence when the provider has
  not reported the end of the turn.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.5:** When an agent-started turn
  completes, auto-run queued messages for that session shall be delivered without
  another user action.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.6:** A tool update that carries no
  status shall not mark a ready session busy. Only turn content or a tool update
  with a reported active status shall start an agent-started turn.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.7:** When a Codex ACP session resumes
  successfully and reports an MCP startup failure, the conversation shall show
  a warning on desktop and phone. The report shall leave session readiness and
  prompt ownership with the existing resume and dispatch operations. Eligible
  prompts shall follow the [resume queue policy](resume-prompt-queue.md).

- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.8:** If normal completion is missed after a Claude background notification, a bounded recheck shall release the same eligible turn once, including after denied tools and a cancelled wakeup. A shell exit alone, elapsed time alone, or stale evidence after a replacement shall never release a foreground turn. Reopening the session shall preserve settled history and queued input without duplicating a prompt. An explicit idle error boundary from a live agent-started notification shall settle failure once, with the provider's reported error, even when the provider refused the first request before any output. Later stale idle evidence shall not synthesize success or repeat the failure.

- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.9:** After cancellation, late
  progress and completion for a command known to belong to that turn shall
  update its original history only. Even after replay or reopening the chat,
  the session and task shall stay idle unless new work starts. There shall be
  no extra turn or cancellation notice. A genuine new agent turn shall still
  start, and late progress shall neither extend nor settle a successor.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.10:** With the same healthy agent
  still available after those updates, the next user message shall reach it
  once without a recovery delay or restart. If delivery is uncertain, existing
  recovery safeguards shall still prevent duplicate sends.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.11:** When an agent compacts its context
  without a prompt and then reports that it is idle, the session shall complete
  that turn once and become ready, whether the compaction completed, failed or was
  cancelled. Queued auto-run messages shall be delivered. A turn that contained
  only compaction shall not advance the workflow. Stop shall release a session
  whose compaction turn was left open by an earlier version.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.12:** When Stop interrupts a
  turn that any managed agent started without a user prompt, success means the interrupted
  work cannot keep polling or reopen the conversation under fresh tool IDs.
  A later user prompt can continue the same conversation. If termination cannot
  be confirmed, report the failure rather than showing a successful stop.
- **AC-TASKS-SESSION-TURN-SETTLEMENT-002.13:** For the same turn, one
  [Send Now](../../ui/requirements/message-queue-send-now.md) action shall
  deliver the selected instruction once after confirmed interruption, without
  another click. If the old work cannot be stopped, retain the instruction
  without starting a competing turn.

## Exclusions

- Changing dispatch-only prompt completion eligibility.
- Changing queue policy, workflow movement, or idle-session reclamation policy.
- Recovering a mutex deadlock that already exists in a running backend.
- Changing desktop or phone controls, copy, or presentation.

## Implementation plans

- [Wakeup hold after Stop](../../../plans/wakeup-hold/plan.md).
- [Copilot agent-started turn cancellation](../../../plans/copilot-async-cancel/plan.md).
- [Completion callback lease repair](../../../plans/completion-callback-lease/plan.md).
- [Stuck turn and queue delivery repair](../../../plans/stuck-turn-queue-delivery/plan.md).
- [Send Now claim loss repair](../../../plans/send-now-claim-loss/plan.md).
- [Codex ACP MCP startup warning repair](../../../plans/codex-acp-mcp-startup-warning/plan.md).
- [Claude notification recovery](../../../plans/acp-policy-warning/plan.md).
- [Late command updates after cancellation](../../../plans/cancelled-command-updates/plan.md).
- [Refused agent-started turn](../../../plans/acp-recovery-and-watch-links/plan.md).
- [Compaction-only turn settlement](../../../plans/claude-background-job-identity/plan.md).
