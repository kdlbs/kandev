---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-MESSAGE-QUEUE-MANAGEMENT-001
system_design:
  - ../../specs/ui/system-design/message-queue-row-controls.md
legacy_specs: []
---

# Implementation Plan: Read a queued message to its end

## Overview

The arrow on a long queued message opens it to a fixed height and cuts off the rest.
Only the editor shows the end. Show the complete preview and let the queue list
scroll through it, as the
[requirement](../../specs/ui/requirements/message-queue-management.md#req-ui-message-queue-management-001-manage-pending-message-queues)
now states, in one web-only change.

## Root cause

`DisplayView` in `queued-ghost-message.tsx` gives the expanded preview `max-h-[40rem]`
with `overflow-hidden`. The list around it scrolls, but the clipped part takes no
space, so nothing can scroll to it. Two more facts matter once the limit is gone:

- The label, the actions and the drag handle are centered in the row. In a tall row
  they leave the visible part of the list.
- On a phone up to five 44-pixel actions share one line with the text. A row with a
  merge action leaves the text 3 pixels, so the message would show one letter per line.

## Scope

### In scope

- The expanded layout of a queued row on desktop and phone.
- The fit measurement, which must judge an expanded row by its collapsed layout.
- One sentence in the public docs.

### Out of scope

- The collapsed row, the actions, dragging, merging and editing.
- The 200-line and 16,000-character limit of the preview and its download.
- The height of the queue panel.

## Technical approach

The list stays the only scroll area. A second one inside the message would trap the
wheel and the finger. The row gets a `data-expanded` attribute that selects the layout
in `queued-ghost-row.css`: no maximum height, and a sticky first line for the label and the actions. On a
coarse pointer the text moves below that line at full width. The measurement reads the
collapsed layout by switching the attribute for the time of the read. It pins the row
height meanwhile, so the list keeps its scroll position. After closing, the row scrolls
into view.

## ASCII UI preview

UI-01. An opened message while the list scrolls, desktop. Covers
AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.11 and AC-UI-MESSAGE-QUEUE-MANAGEMENT-001.12.

```text
Before                                      After
| #1  First                          |      | #2  Step 22: check this   > / ^ x  |  <- stays
| ---------------------------------- |      |     Step 23: check this            |
| #2  Step 1: check this             |      |     Step 24: check this            |
|     Step 2: check this             |      |     This is the last line          |
|     ... cut off after 40rem        |      | ---------------------------------- |
```

UI-02. The same message on a phone. Covers the same criteria.

```text
Before                                      After
|        S                           |      | #2      >    Y    /    ^    x      |  <- stays
| #2     t  >    Y    /    ^    x    |      | Step 24: check this part of the    |
|        e                           |      | plan.                              |
|        ... one letter per line     |      | This is the last line              |
```

Required: the last line can be reached, the first line of the row stays in view, and
the collapsed row looks as before.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.9, 001.11 | `queued-ghost-message-overflow.test.tsx`: a message that fits only in the wider expanded layout stays open, existing fit cases as controls |
| 001.12 | `queued-ghost-message-overflow.test.tsx`: the closed row returns into view |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.11, 001.12 | `queued-message-full-read.spec.ts` (`chromium`): wheel, reading keys, one scroll owner, collapse |
| 001.11, 001.12 | `mobile-queued-message-full-read.spec.ts` (`mobile-chrome`): touch, full width, 44-pixel actions, a 360-pixel screen, reading position after a resize, collapse, short message |

The existing queue tests on desktop and phone are the controls for the collapsed row,
dragging, merging and the actions.

## Work orders

- [x] [Task 01: Show the complete opened message](task-01-full-read.md)

## Verification results

- Without the change, the two new unit cases and both new browser tests failed for the
  expected reason. The 360-pixel case also failed without its own style rule.
- The whole web suite: 37,736 tests passed. 24 tests and 7 test files outside this change
  fail on this machine on the main version too.
- `typecheck`, `lint` and `i18n:check` passed.
- Both new browser tests passed. The existing queue and long-message tests passed as
  controls: 22 on desktop and 11 on the emulated phone.
- After the review, the phone test also checks the reading position after a resize. It fails
  by 525 pixels when the measurement does not hold the row height. 191 focused queue tests
  and both new browser tests passed again.

## Risks

- An opened message can be much taller than the list, so dragging a row past it takes
  a longer automatic scroll. Closing the message first avoids that.
