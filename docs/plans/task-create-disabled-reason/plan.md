---
created: 2026-12-21
status: implemented
requirements:
  - REQ-TASKS-CREATE-DISABLED-REASON-001
system_design:
  - ../../specs/tasks/system-design/task-create-disabled-reason.md
legacy_specs: []
---

# Explain why a new task cannot start

## Overview

Give the user one next step at the point where they try to start a task.
The current dialog puts the reason in a tooltip on a wrapper. A phone user
needs the same information before touching the button.

## Scope

Cover the create dialog, including its initial Start Plan Mode state,
automatic titles and creation from Improve Kandev. Preserve other submit
modes, validation, storage, field recovery, menu actions and shortcuts.
Publication is deferred to the assigned PR step.

## Technical approach

One order covers the shared reason and its presentation. Start with tests for
the existing disabled states. Preserve the provider cause in
`task-create-dialog-prop-builders.ts`. In `task-create-dialog-footer.tsx`,
use `computeFooterState` and `resolveDisabledReason` to feed one visible
status and the primary button description. Use the existing localized
failure summary in `improve-kandev-dialog-create.tsx`. Compare the rendered
result against the [requirements](../../specs/tasks/requirements/task-create-disabled-reason.md)
and [design](../../specs/tasks/system-design/task-create-disabled-reason.md).
Reuse current validation without backend changes.

## ASCII UI preview

UI-01. Desktop sidebar > New Task. A prompt is present. The title is empty.
Today the user sees the action row and must hover to discover the reason.
The proposed footer keeps the right edge of the actions fixed.

```text
Add a task title                    [Cancel] [Start task | v]  disabled
```

UI-02. Phone board > Add. The same draft uses the existing full-height
dialog. The layout below shows the fixed footer, in reading order.

```text
[ (!) Add a task title   ^ ]
[Cancel] [   Start task    ]  disabled
[ Plan mode ] [Create only ]
```

UI-03. Short phone or open keyboard. The form body scrolls above the footer.
The menu retains the other actions.

```text
[ (!) Add a task title  ^ ]
[Cancel] [ Start task ] [v]   disabled start
```

UI-04. Changes in the primary action area, in separate example drafts.
On phones each reason goes above the primary action as in UI-02 or UI-03.

```text
Automatic title, empty prompt
Add a task prompt                  [Start Plan Mode]  disabled

Provider disconnected, branch already selected
The repository provider is unavailable.
Check the connection and try again. [Start task | v]  disabled

Preparation pending
Preparing kandev repository...      [Start task | v]  disabled

Ready                               [Start task | v]  enabled
Submitting                          [Starting...| v]  busy
```

State labels and spacing are illustrative. Keep the guidance separate from the button
opacity, preserve action order and allow text to wrap. Clear the reason
when ready. Keep the enabled desktop shortcut tooltip. Users can activate the
title or prompt instruction to return to the missing field.

## Decisions

2026-12-21. The user reported that the portrait instruction was hard to find
and requested a new design after seeing it between the buttons. For
AC-TASKS-CREATE-DISABLED-REASON-001.1 and .5, replace the plain line with a
distinct instruction above a shared Cancel and start row. Let users jump
to the title or prompt. Preserve the existing submit rules. Repeat all six
scenarios, especially phone, desktop and long-reason. Retain the previous
captures and attempts in the work order.

2026-12-26. The user asked to fix both remote branch cases found in
PR #6193. For AC-TASKS-CREATE-DISABLED-REASON-001.2 and .3, distinguish
a pending request, an empty list and a failed request. Keep selection active
when the phone sheet closes. Recheck keyboard and touch recovery with a
valid local repository and a second remote repository.

## Tests

For AC-TASKS-CREATE-DISABLED-REASON-001.2 and .3, extend
`task-create-dialog-prop-builders.test.ts` (provider readiness) and
`task-create-dialog-footer.test.ts` (first reason and native disabled state).
Use the existing submit and composition cases to check keyboard guards.
The browser tests below check the actual button description and layout.

## E2E tests

Under `apps/web/e2e/tests/`, extend these journeys in the
[work order](task-01-explain-start.md#verification). Numbers refer to
AC-TASKS-CREATE-DISABLED-REASON-001.

| View | Project and existing test | Scenario | Criteria |
| --- | --- | --- | --- |
| UI-01, UI-04 | chromium, task/create-task-disabled-tooltip.spec.ts and task/agent-generated-task-titles.spec.ts, manual and automatic titles, remote failure and empty list | desktop | .1-.4 |
| UI-04 | chromium, task/plugin-repository-task-create.spec.ts, inactive provider | provider | .2, .3 |
| UI-04 | chromium, improve-kandev.spec.ts, preparation and retry | preparation | .2-.4 |
| UI-02, UI-04 | mobile-chrome, mobile-improve-kandev.spec.ts, blocked fork and issue recovery | preparation | .2-.4 |
| UI-02, UI-03 | mobile-chrome, task/mobile-task-create-composition.spec.ts and task/mobile-create-task-repository-selection.spec.ts, touch submission, scratch workspace, delayed and empty branches and short viewport | phone | .1-.5 |
| UI-02, UI-04 | mobile-chrome, task/mobile-create-task-agent-compatibility.spec.ts, locked workflow | long-reason | .2, .5 |

## Work orders

- [x] [Task 01. Explain the current blocker in the New Task footer](task-01-explain-start.md)

## Verification results

All six revised scenarios passed. The portrait check confirmed that a tap
returns to an offscreen title and keeps the prompt intact. The [work order](task-01-explain-start.md#results)
records the unit and browser checks, virtual screen reader observations and
visual review. The standard Vite build exceeded the 4 GB limit. The browser
runs used a separate local test build with the same application sources.

## Risks

A generic branch message can send users to a field that is already complete.
A long explanation can hide the phone editor. Check both cases before delivery.
