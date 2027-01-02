---
created: 2027-01-02
status: implemented
requirements:
  - REQ-TASKS-USER-QUESTION-TURN-BOUNDARY-001
  - REQ-UI-EMPTY-TURN-NOTICE-001
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-007
system_design:
  - ../../specs/tasks/system-design/user-question-turn-boundary.md
  - ../../specs/ui/system-design/empty-turn-notice.md
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Sessions That Look Stalled or Busy When They Are Not

## Overview

An agent asked a question, its wait detached, and later prompts superseded the
question. The user then sent an unrelated instruction. The agent reasoned that
it still waited for input and ended the turn with an empty reply. The chat
showed only “The agent finished without a reply.”

Root cause: the guidance makes an unanswered question a hard barrier and never
says what ends it. The notice also does not mention the question, although its
answer action still exists further up the transcript.

Evidence: in the affected Codex session, the prompt ended with `end_turn`, no
tool call and an empty final message. Its reasoning summaries were “Waiting for
required input” and “Awaiting exception decision”. Two earlier peer prompts
ended the same way.

Task 01 corrects the guidance. Task 02 makes the remaining failure visible. They
are independent and can ship in either order.

### Stale running subagent

A workflow context reset restarted the Codex process while a subagent ran. Codex
aborted the subagent, but Kandev still showed “1 agent, Running command”.

Root cause: a restart keeps the execution identity and ends with a live process,
so the process-gone probe never fires and the job row stays `running`. This
violates AC-AGENTS-BACKGROUND-WORK-010.1. Replayed child frames are history and
do not correct it. Separately, the adapter ignores the stop reason, so a live
cancelled child would show as completed.

Task 03 settles work on process replacement. Task 04 maps cancellation.

## Scope

### In scope

- State when the question barrier ends, in first-turn and per-prompt guidance.
- Link the newest empty-turn notice to the newest unanswered question.

### Out of scope

- Shell or subagent rows after an in-place session reset that keeps the process.
- The `task_session_subagents` ledger status. It does not drive the indicator
  after the launching turn ends.
- Emitting events for replayed child frames.

- Automatic retry of an empty turn.
- Changes to clarification state, delivery, late answers or the Inbox.
- Stopping Codex from ending a turn while its question call is still running.
- A backend lookup for questions outside the loaded history.

## Technical approach

- `apps/backend/internal/sysprompt/completion_policy.go`: `CompletionContext`
  gains fixed sentences. Every eligible outgoing prompt already passes through it.
- `apps/backend/internal/sysprompt/sysprompt.go`: `userQuestionSection` and
  `postMessageQuestionSection` gain “A new user message ends the wait.”
- `apps/web/hooks/processed-turn-reply-outcomes.ts`: one pure projection marks
  the eligible notice. `StatusMessage` renders the line and button through the
  existing `onScrollToMessage` callback.

For the stale subagent:

- `lifecycle/manager_interaction.go`: `RestartAgentProcess` publishes
  `agent.process_replaced` after the old process stops.
- `orchestrator`: the watcher subscribes and settles that session's workloads
  created before the event, through the existing settlement transaction.
- `acpv2/tools.go` and `acpv2/background_work.go`: cancelled idle children map to
  `cancelled` and `interrupted`.

A row that is already stuck clears at the next startup settlement, when its
session has no live agent.

This is the simplest sufficient approach: no schema, API, event or setting
changes. Conditional guidance was rejected because it needs a question lookup
and authorship data at dispatch and says nothing more to the agent.

## UI mocks

Source: the mock HTML is kept out of the repository by request. Before is based on the checked source of
`StatusMessage` and the reported screenshot.

- `UI-01: Empty reply with an unanswered question, desktop`
  (AC-UI-EMPTY-TURN-NOTICE-001.18, .19)
- `UI-02: Empty reply with an unanswered question, phone`
  (AC-UI-EMPTY-TURN-NOTICE-001.18, .19)

Required structure: the ordinary notice text stays first and unchanged. The
question line follows, then the button. On phones the button sits on its own
line with a 44 px touch target. Spacing and color are illustrative.

## Tests

| Criteria | Evidence |
| --- | --- |
| AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.2 | `sysprompt_test.go`, `post_message_test.go` |
| AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.3, .4 | `completion_policy_test.go`: `TestCompletionPolicyContext` |
| AC-UI-EMPTY-TURN-NOTICE-001.18, .20 | `use-processed-messages-reply-outcome.test.ts` |
| AC-UI-EMPTY-TURN-NOTICE-001.19 | `status-message.test.tsx` and the E2E tests |
| AC-AGENTS-BACKGROUND-WORK-010.1 | lifecycle, orchestrator and repository settlement tests |
| AC-AGENTS-SUBAGENT-LIFECYCLE-007.1, .2 | `acpv2` adapter tests |

## E2E tests

`empty-turn.spec.ts` (chromium) and `mobile-empty-turn.spec.ts` (mobile-chrome)
cover AC-UI-EMPTY-TURN-NOTICE-001.18 through .20: an empty reply after a
superseded question, the jump, reload, and removal after a normal reply.

## Validation limits

Physical-phone validation is unavailable in this environment. `mobile-chrome`
emulation covers the phone layout but not touch behavior on a device. Before the
issue is closed, a manual check on a physical phone remains an open gate.

## Work orders

- [x] [Task 01: End the question wait on a new user message](task-01-end-question-wait.md)
- [x] [Task 02: Link the empty notice to the unanswered question](task-02-link-unanswered-question.md)
- [x] [Task 03: End background work when the agent process is replaced](task-03-settle-on-process-replacement.md)
- [x] [Task 04: Show cancelled native children as stopped](task-04-cancelled-child-outcome.md)

## Verification results

All four work orders passed their checks on 2027-01-02. Public docs validation
passed. Model compliance with the new guidance is not covered by tests.

## Risks

- Tests prove that the guidance is delivered, not that a model obeys it. Check
  this with a real Codex session after release. Task 02 covers a failure.
- First-turn guidance is close to its tested size limit. Use the trimmed wording
  in Task 01 instead of raising the limit.
