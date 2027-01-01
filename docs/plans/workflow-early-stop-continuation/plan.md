---
created: 2026-12-31
status: draft
requirements:
  - REQ-TASKS-WORKFLOW-EARLY-STOP-001
  - REQ-TASKS-WORKFLOW-EARLY-STOP-002
  - REQ-TASKS-WORKFLOW-EARLY-STOP-003
system_design:
  - ../../specs/tasks/system-design/workflow-early-stop.md
legacy_specs: []
---

# Implementation Plan: Workflow early stop continuation

## Overview

Let a workflow step prompt its agent again when a turn ends without the completion
signal. Task 01 stores the policy. Task 02 makes it work, and can be tested through the
API. Task 03 adds the settings, the documentation and the browser journey.

Evidence: one implementer session ended two turns after 27 and 51 seconds of work, with
work outstanding and no blocker. A limit of two would have ended that run within minutes,
so the default is 5 and the maximum is 20.

## Scope

### In scope

- A per-step policy, off by default.
- Continuation of the step agent, holds, the limit, and the request for help.
- Settings on desktop and phone, portable formats, and documentation.

### Out of scope

- Progress detection and notification changes.
- Office workflows and steps without a completion signal.
- Built-in template changes.

Publication is deferred to the assigned PR step.

## Technical approach

Record the stop where completion is already refused, because only that point knows that
the turn ended normally. Evaluate it from the existing subscription signal, which already
handles questions, permissions, queues, background work and waits. This avoids a timer
and a second settled rule. A JSON field follows the `completion_conditions` path, so the
policy adds one field instead of two to every contract.

## UI mocks

The approved task-local mock source and rendered images were reviewed during
implementation. They are intentionally excluded from this repository change.
Before is based on `workflow-step-options-section.tsx` and
`workflow-step-option-controls.tsx`, not on a screenshot.

- **UI-01: Step options, desktop.** Before and after. `AC-TASKS-WORKFLOW-EARLY-STOP-001.1`,
  `001.2`, `001.5`. Reviewed against the task-local mock.
- **UI-02: Step options, phone.** After. `001.5`. Reviewed against the task-local mock.
- **UI-03: Conversation.** A continuation and the limit message. `003.2`, `003.3`.
  Reviewed against the task-local mock.

Requirements: the option is one row in the existing list, in the Agent group of the add
menu. The number comes before the recipient. On a phone, both controls wrap below the
description and are at least 44 pixels high. Continuations use the existing workflow step
message, not a new card.

## Tests

- `001.1` to `001.4`: model, repository, export, sync, clone, transfer and MCP parity tests.
- `002.*`, `003.*`: `early_stop_test.go` in the orchestrator, with a real repository.
- `001.5`, `003.2`, `003.3`: component tests and the browser journey.

## E2E tests

- `workflow-early-stop.spec.ts` in `chromium`, and `mobile-workflow-early-stop.spec.ts` in
  `mobile-chrome`: set a limit of 1, stop early twice, then see one continuation and the
  limit message after a reload.

## Work orders

- [x] [Task 01: Store the step policy](task-01-step-policy.md)
- [x] [Task 02: Continue and ask for help](task-02-continue-and-ask.md)
- [x] [Task 03: Settings and journey](task-03-settings-and-journey.md)

## Verification results

Task 03 passed in Chromium and mobile Chromium. The step settings persisted through reload,
and the conversation showed one numbered continuation followed by the limit message while
remaining on the working step. Four fresh desktop and phone screenshots were captured for
the settings and conversation surfaces. See
`task-03-settings-and-journey.md` and `evidence/03-early-stop-journey-pass.txt`.

## Risks

- **Duplicate or unwanted prompts** are the main risk. Task 02 proves the holds and the
  single-prompt rule first.
- **Answers to the user mid-step** also count as early stops. The prompt tells the agent to
  ask the user when it was told to pause, but one extra turn is possible.
- **Cost:** a stuck session can use up to the limit in extra turns for each user message.
- **Notifications:** each stopped turn still sends one.
