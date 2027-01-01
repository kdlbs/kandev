---
created: 2026-12-30
status: implemented
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002
  - REQ-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
  - ../../specs/ui/system-design/message-queue-auto-sort-merge.md
legacy_specs: []
---

# Fix Plan: Release ownership of refused prompts

## Overview

A session stayed RUNNING for hours after its agent became idle, and its queue filled.
Fix prompt ownership in lifecycle first, then close the matching queue-drain race in the
orchestrator. The second order proves the full recovery through both layers. The third
order is independent: it lets messages from interleaved sessions of one child task merge.

## Root cause

- `sendPrompt` in `apps/backend/internal/agent/runtime/lifecycle/session.go` opens a prompt
  generation before the transport write. When agentctl refuses the prompt with
  `prompt_admission_deferred`, no code closes that generation.
- `unnumberedGenerationAllowsCompletion` in `manager_events.go` then rejects every
  completion of agent-started work. The rejection is not logged.
- The orchestrator turn stays open, the session stays RUNNING, and no queue drain runs.

Evidence: a queued prompt was refused while Claude was resuming after a background command.
All 16 later idle completions reached `handleAgentEvent` and none settled. A temporary
lifecycle test accepted an idle completion normally and rejected the same completion after
one deferred prompt.

Queue finding: sorted Auto-merge finds the latest entry of the sender task, but compatibility
requires the same sender session. When one child task has several active sessions, the search
stops at another session's entry and the message stays separate. In the observed queue, eight
of ten entries came from three sessions of one child. Grouping by session leaves six entries.

## Scope

### In scope

- Release of every proven-unsent prompt generation, for all structured providers.
- Idle reports that race with a refusal.
- Automatic delivery of the restored queued message.
- Backend diagnostics for idle reports that are not applied.
- Sender-session grouping in sorted Auto-merge and session compaction.

### Out of scope

- Queue capacity, manual merge, compatibility rules, and compaction of existing queues.
- Uncertain delivery, recovery blocks, and Resume.
- Adapter admission rules, protocol fields, schema, and frontend.

## Tests

| Criteria | Evidence |
| --- | --- |
| `002.1`, `002.2`, `002.4`, `002.5` | `apps/backend/internal/agent/runtime/lifecycle/refused_prompt_ownership_test.go` |
| `002.3`, `002.5` | `apps/backend/internal/orchestrator/refused_prompt_queue_drain_test.go` |
| `AUTO-SORT-MERGE-001.6`, `.7`, `.11` | `apps/backend/internal/orchestrator/messagequeue/auto_sort_merge_session_test.go` |

The change has no rendered UI. Backend tests assert that no session message is created.

## Work orders

- [x] [Task 01: Release refused prompt generations](task-01-release-refused-generation.md)
- [x] [Task 02: Deliver refused queued messages](task-02-deliver-refused-message.md)
- [x] [Task 03: Merge queued messages by sender session](task-03-merge-by-sender-session.md)

## Verification results

Final check, after rebasing onto `origin/main` at e2d84f654a0d: the implementation handoff
against that base returns `action=complete`. Each scenario's attempt 2 passes with the
focused race-enabled tests for the lifecycle, orchestrator, and messagequeue packages, and
the `sqlguard` check. Changed Go files pass `scripts/lint-go-changed` with 0 issues. Attempt 1
went stale on rebase. PostgreSQL queue cases were not run: no test database is configured.
Not exercised against a live provider.

## Risks

- Retiring an uncertain prompt could hide its real completion. Only typed unsent errors
  retire a generation.
- Replaying a saved idle report could complete a newer prompt. Execution, generation, and
  delivery sequence must all match.
- An immediate retry could loop while the provider is busy. Only a ready event starts one.
