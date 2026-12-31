---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-003
  - REQ-UI-MOBILE-TASK-CHROME-002
  - REQ-TASKS-CREATION-AUTO-FOCUS-002
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
  - ../../specs/ui/system-design/mobile-task-chrome.md
  - ../../specs/tasks/system-design/creation-auto-focus.md
legacy_specs: []
---

# Implementation Plan: Phone New task writing space

## Overview

Keep the prompt and its actions visible above the phone keyboard, make the two framed choices match, stop clipping the executor label, drop the running text from phone task rows, and open a task started from List or Board. The three work orders are independent.

## Scope

### In scope

- `AC-TASKS-CREATION-AUTO-FOCUS-002.1` to `.3`, phone and desktop.
- `AC-UI-MOBILE-TASK-LAYOUT-003.1` to `.5` and the amended `AC-UI-MOBILE-TASK-CHROME-002.6`.

### Out of scope

- Desktop, session and edit dialog layout, task creation rules, footer wording and the disabled-reason line.
- Request, background, wait and terminal labels on task rows.

## Technical approach

See the [layout design](../../specs/ui/system-design/mobile-task-layout.md#phone-writing-space-req-ui-mobile-task-layout-003) and [chrome design](../../specs/ui/system-design/mobile-task-chrome.md#phone-row-running-state-6).

The cause of the reported scroll is `min-h-[50dvh]` on the phone prompt: an overlay keyboard does not shrink `dvh`. Flex allocation inside the already keyboard-sized form body fixes it without new measurement code.

Opening a started task changes navigation only, so it has no mock. See the [auto-focus design](../../specs/tasks/system-design/creation-auto-focus.md#opening-a-started-task-req-tasks-creation-auto-focus-002).

## UI mocks

Reviewed the approved local mock source and rendered UI-01, UI-02 and UI-03 panels. Mock artifacts remain in the workspace and are excluded from this PR. Before views come from the reported screenshots and current source.

- `ui-01.png`: phone, keyboard open (.1, .2, .5). Required: header and footer fixed, prompt box fills the body, toolbar at its bottom edge, choices below in the scroll region.
- `ui-02.png`: phone, keyboard closed (.2 to .4). Required: prompt takes the leftover height, repository and workflow share one frame, no clipped label.
- `ui-03.png`: task rows (`CHROME-002.6`). Required: green leading spinner, workflow step only while running.

Glyphs, sample text and exact pixel values are illustrative.

## Tests

- `.4`: `apps/web/components/task-create-dialog-options.test.tsx`.
- `CHROME-002.6`: `apps/web/components/task/task-item-mobile-context.test.tsx`.

## E2E tests

- `.1`, `.2`, `.3`, `.5`: `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts`, project `mobile-chrome`, at 669px with a reduced visual viewport.
- `CHROME-002.6`: `apps/web/e2e/tests/task/mobile-task-status-summary.spec.ts` uses a seeded running session on the phone List and preserves a pending Question.

- `AUTO-FOCUS-002`: `apps/web/e2e/tests/task/mobile-create-task-opens-task.spec.ts` (`mobile-chrome`) and `create-task-opens-task.spec.ts` (`chromium`), both new.

## Work orders

- [x] [Task 01: Phone New task writing space](task-01-writing-space.md)
- [x] [Task 02: Quiet running rows](task-02-running-rows.md)
- [x] [Task 03: Open a started task](task-03-open-started-task.md)

## Verification results

Focused unit tests passed (117 tests across four files). Phone composer, phone
List, phone task status and desktop Board browser checks passed. The E2E runner
built the backend and web assets. Web lint, typecheck and changed-file formatter
checks passed. Screenshots reviewed against UI-01, UI-02 and UI-03 are retained
as local ignored evidence; work-order receipts record their hashes. The Board
E2E uses the Board command-palette entry point.

Known gap: the simulated visual viewport does not reproduce the iOS Safari
keyboard and accessory bar. Real iOS remains untested.

Review and QA rechecked every scenario after its fixes; see
`evidence/qa-results.json` and the second attempt in each work order.

## Decisions

- 2026-12-31, Review and QA, under the approved `AC-UI-MOBILE-TASK-LAYOUT-003.2`
  and UI-02 (scenario `keyboard-toolbar`). The assertion in
  `mobile-task-create-escape.spec.ts` that the phone prompt is at least half the
  screen height came from the earlier fixed `50dvh` sizing. The criterion gives
  the prompt the height left by the rest of the form (320px of 812px at 390px
  wide). The spec now asserts at least a third of the screen and no form scroll.
  Recheck that spec.
- 2026-12-31, Review and QA, under `AC-TASKS-CREATION-AUTO-FOCUS-002.1`
  (scenario `start-opens`). The phone specs for mixed repositories, fork pull
  request launch and creation under contention expected to stay on the List after
  starting a task. They now expect the opened task. Recheck those specs.

## Risks

- The simulated visual viewport cannot reproduce the iOS Safari keyboard and accessory bar. Check once on the reporter's device after deployment. Untested: real iOS.
- The flex chain crosses shared composer components; session and desktop sizing must stay unchanged.
- Rows with no workflow step lose their second line while running.
