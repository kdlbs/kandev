---
created: 2026-10-20
status: done
requirements:
  - REQ-TASKS-CLARIFICATION-UNANSWERED-001
system_design:
  - ../../specs/tasks/system-design/clarification-active-lifecycle.md
legacy_specs: []
---

# Implementation plan: Unanswered clarification inbox

## Overview

Add a non-blocking view of questions an agent moved past without an answer, per the
[requirements](../../specs/tasks/requirements/clarification-unanswered-inbox.md) and the
[system design](../../specs/tasks/system-design/clarification-active-lifecycle.md#unanswered-clarifications).
The existing Inbox toggle enables this view for the installation.

## Scope

### In scope

- A fixed 14-day window for unanswered lists and actions.
- One repository read and conditional metadata writes for late-answer close, user close, and duplicate merge.
- Needs-you inbox endpoints and section, the late-answer hook's close, and the send-to-task choice.
- The `include_unanswered` option of `list_pending_questions_kandev`.

### Out of scope

- The unified control-room inbox and coordinator prompt changes.
- Any change to `answer_question_kandev`, `/respond`, or the active lifecycle.

## Work orders

- [x] [Task 01: Unanswered clarification inbox: backend](task-01-unanswered-inbox.md) (done)
- [x] Task 02: Needs-you unanswered rows and late-answer close (web), delivered by
  [Inbox triage order 05](../inbox-triage/task-05-inline-answers.md) (done)

## Verification results

The SQLite and PostgreSQL repository tests passed. The HTTP, MCP, and backend wiring tests passed.
Task 02's web behavior was delivered in Inbox triage order 05; its desktop and phone E2E and focused component and hook checks are recorded in [the work order](../inbox-triage/task-05-inline-answers.md).
