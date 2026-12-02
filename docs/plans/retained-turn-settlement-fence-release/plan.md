---
status: completed
created: 2026-11-30
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-001
  - REQ-PLATFORM-TURN-CONTINUITY-004
  - REQ-PLATFORM-UNDELIVERED-PROMPT-001
system_design:
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
  - ../../specs/platform/system-design/undelivered-prompt-recovery.md
---

# Fix Plan: Release the retained-turn settlement fence on delegated failures

## Overview

When a prompt fails but the ACP process is kept, lifecycle closes a per-execution
"settlement fence" so no new prompt starts until the orchestrator has saved the failure.
The orchestrator reopens it with `acknowledgeRetainedTurnFailure`. One orchestrator path
forgets to reopen it, so the kept process rejects every later prompt, and each rejection
is recorded as an uncertain delivery that blocks the session again.

## Root cause

- `handleAgentTurnFailed` (`apps/backend/internal/orchestrator/event_handlers_turn_failure.go`)
  delegates to `handleAgentFailed` for saved-history continuations, dynamic-route attempts,
  and Office tasks. Those branches return without `acknowledgeRetainedTurnFailure`, so
  `promptSettlementGeneration` stays set and `BeginPrompt` returns
  `ErrPromptSettlementPending` forever for that execution.
- `admitPrompt` (`apps/backend/internal/agent/runtime/lifecycle/session.go`) returns that error
  before any transport write, untyped. `settlePromptDispatchError`
  (`apps/backend/internal/orchestrator/undelivered_prompt.go`) therefore marks it
  `interrupted_unknown` and opens an `unknown_prompt_outcome` block.

## Requirements (implementation violates active criteria)

`AC-PLATFORM-TURN-CONTINUITY-001.3`, `001.5`, `004.3`; `AC-PLATFORM-UNDELIVERED-PROMPT-001.1`.
System designs: `docs/specs/platform/system-design/acp-prompt-error-continuity.md`,
`docs/specs/platform/system-design/undelivered-prompt-recovery.md`.

## Work orders

| # | Work order | Depends on |
|---|------------|------------|
| 01 | [Release delegated fence and fail unsent admissions](task-01-release-fence-and-fail-unsent.md) | none |

## Risks

- The acknowledgement runs after `handleAgentFailed` returns, so the failure is already saved.
  It matches the exact execution and generation; stale or torn-down executions are no-ops.
- Only `admitPrompt` errors become "not sent". Errors after a write attempt stay uncertain.

## Exclusions

Readiness probes, Resume, prompt-evidence clearing, frontend, schema. With the fence released,
Resume's existing readiness check is accurate again.
