---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-CARD-LATEST-MESSAGE-001
system_design:
  - ../../specs/tasks/system-design/card-latest-message.md
legacy_specs: []
---

# Implementation Plan: Latest message on task cards

## Overview

Add [#6511](https://github.com/kdlbs/kandev/issues/6511). The board shows which agents
run or wait, but not what they said. Add a colored
[message strip](../../specs/tasks/requirements/card-latest-message.md#req-tasks-card-latest-message-001-a-card-shows-what-its-agent-said-last)
to the task card, behind an experimental toggle that is off by default, in one vertical
change.

The toggle is a starting place. If people adopt the strip, it can move to a normal
display option or become the default. If not, it can be removed without a trace in the
database schema.

## Scope

### In scope

- The toggle `features.cardLatestMessage`.
- A bounded preview of the latest agent message in the task status summary.
- The strip on the card: desktop board, phone board, drag copy and multi-select mode.
- Its texts in every supported locale, and paragraphs in the public docs.

### Out of scope

- A personal or workspace setting.
- The list view, pipeline view, sidebar and task switcher.
- Schema and migration changes. The preview is part of the stored summary JSON.

## Technical approach

**Server.** The status summary projector keeps the newest agent message and the newest
question of each session and picks one for the task. A session that waits for an answer
goes first, and its open question wins over the text around it. The same function
builds the preview from a live event and from a stored message. Loading a board repairs
the previews of tasks that existed before the toggle was turned on.

**Toggle.** While it is off, the projector gets no loader, the repository reads no messages
for this field and hides a preview from an earlier run, and the web app draws no strip.

**Web.** `KanbanCardLatestMessage` is a sibling of the card content, so it spans the card.
Its status text comes from the options behind the card's status icon, so the two share
one precedence.

## ASCII UI preview

UI-01. A board column, desktop and phone. Covers AC-TASKS-CARD-LATEST-MESSAGE-001.1,
AC-TASKS-CARD-LATEST-MESSAGE-001.2, AC-TASKS-CARD-LATEST-MESSAGE-001.7 and
AC-TASKS-CARD-LATEST-MESSAGE-001.8.

```text
Off (default)                  On
+----------------------------+ +----------------------------+
| Repo                 o ... | | Repo                 o ... |
| Speed up the search        | | Speed up the search        |
| Look at the slow query     | |----------------------------|  blue
+----------------------------+ | Working                 1m |
                               | The slow part is the sort. |
                               | I am moving it into the... |
                               +----------------------------+
+----------------------------+ +----------------------------+
| Repo                 ? ... | | Repo                 ? ... |
| Fix the payment outage     | | Fix the payment outage     |
| Payments fail since noon   | |----------------------------|  amber
+----------------------------+ | Question for you        5m |
                               | The fix needs a restart.   |
                               | Should I do it now or...   |
                               +----------------------------+
+----------------------------+ +----------------------------+
| Repo                   ... | | Repo                   ... |  no agent message:
| Rename a label             | | Rename a label             |  same card
| Nobody has started this    | | Nobody has started this    |
+----------------------------+ +----------------------------+
```

Required: the status is always written out, the message takes two lines at most, the strip
ends with the card, and it has no control of its own.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1 | `registry_test.go`, `latest_message_loader_test.go`, `status_summary_latest_message_test.go`, `kanban-card-latest-message.test.tsx` |
| 001.2, 001.8 | `kanban-card-latest-message.test.tsx` |
| 001.3, 001.6 | `latest_message_test.go`, `status_summary_latest_message_test.go` |
| 001.4, 001.9 | `projector_latest_message_test.go` |
| 001.5 | `projector_latest_message_test.go`, `service_status_summary_latest_message_test.go` |
| 001.7 | `kanban-card-latest-message-status.test.ts` |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.1 to 001.7 | `card-latest-message.spec.ts` (`chromium`) |
| 001.8 | `mobile-card-latest-message.spec.ts` (`mobile-chrome`) |

The existing board, phone board, multi-select, reorder and large column tests run with the
default setting and stay as controls.

## Work orders

- [x] [Task 01: Show the latest message on task cards](task-01-latest-message-strip.md)

## Verification results

- 37,764 web tests passed, with typecheck, lint and locale checks. 24 more failed on this
  machine the same way as on the base commit.
- The Go tests for the task, gateway, events, config, profile, runtime flag and boot
  packages passed, except two usage history tests in the boot package that fail the same
  way on the base commit. The PostgreSQL variants did not run.
- Three new browser tests passed, two on desktop and one on the emulated phone. The
  existing board, reorder, multi-select, priority and large column tests passed as
  controls: 23 on desktop and 25 on the emulated phone.
- A hand test found that a sentence before a question could hide the question. After the
  correction, the Go tests, the board tests of the web app and the three browser tests ran
  again and passed, with the same two known failures.

## Risks

- The status summary carries agent text for the first time. The preview is bounded, masked
  and goes only to people who can already open the task.
- Cards get taller while the toggle is on, so fewer fit on the screen.
