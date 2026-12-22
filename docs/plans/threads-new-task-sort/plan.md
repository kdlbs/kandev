---
created: 2026-12-21
status: implemented
requirements:
  - REQ-UI-THREADS-SAVED-VIEWS-003
system_design:
  - ../../specs/ui/system-design/threads-saved-views.md
legacy_specs: []
---

# Implementation plan for sorting new tasks in Threads

## Overview

Automatically reapply the active sort when a new task first matches an open
Threads view. The [saved view requirement](../../specs/ui/requirements/threads-saved-views.md)
owns this change because it defines task order and the chat limit across layouts.
One work order covers the shared logic and both browser layouts.

## Evidence

At `443305d47a`, a read-only Node reproduction ran `queryThreadView` and
`applyStableThreadOrder` with running primary sessions. With creation time
descending, B and A were visible when newer C arrived. The query correctly
ranked C first. The unchanged query fingerprint left the previous slots in
place. The live result was B, A, C without a limit and B, A with a limit of
two. Reapply sort would give C, B, A and C, B respectively.

## Scope

Include saved and draft sorts, delayed eligibility, chat limits and reader
recovery. Retain the existing rules for replies, returning tasks, selection
order, deep links and archive recovery. Exclude new controls, persistence,
task delivery changes and changes to other listings.

## Technical approach

1. Reproduce the stale order in `apps/web/app/threads/threads-page-client.test.tsx`.
2. Connect `useThreadDeck` in `apps/web/app/threads/threads-page-client.tsx` to
   the existing reset path in `apps/web/lib/threads/stable-order.ts`.
   Follow the [live arrival design](../../specs/ui/system-design/threads-saved-views.md#live-task-arrivals).
   Compare IDs across commits, including matches beyond the limit. Reuse
   `admittedCandidates` so automatic and manual sorts agree.
3. Keep the existing board, reader recovery, phone picker and pagination.
   Update `apps/web/components/threads/THREADS-GUIDANCE.md` to describe the
   exception to stable order. Verify both layouts with live task creation.

## ASCII UI preview

UI-01 and UI-02 show `/threads` with Title ascending and Maximum chats set
to two. Bravo is current. Alpha arrives. These are illustrative task names.
The required outcomes are order, current task and position.

```text
UI-01  Desktop Columns
Before creation     [Bravo] [Charlie]
Current behavior    [Bravo] [Charlie]
Proposed            [Alpha] [Bravo]

UI-02  Phone
Before creation     Threads 1/2   [Bravo v]
Proposed            Threads 2/2   [Bravo v]
Tap title           Choose thread
                    [  Alpha  ]
                    [x Bravo  ]
Tap Alpha           Threads 1/2   [Alpha v]
```

The board owns horizontal scrolling. The fixed phone header shows position.
The existing MobileThreadPicker uses MobilePickerSheet for a temporary choice.
Keep one snapped chat, one scrolling sheet body, safe-area clearance and
44-pixel row targets. No change to layout, gestures, motion or copy.

## Tests

- AC-UI-THREADS-SAVED-VIEWS-003.19 and 003.8. Add
  `reapplies the active sort when a new task first matches` in
  `threads-page-client.test.tsx`. Cover unlimited and full views, delayed
  eligibility and a draft. Extend `stable-order.test.ts` with
  `ignores known tasks after a new match` to guard against repeated resets.
- AC-UI-THREADS-SAVED-VIEWS-003.20. Reuse `thread-selection-fallback.test.ts`
  and its `selects $expected from $next after $current` cases. Verify the
  actual reader position in the phone flow below.

## E2E tests

Under `apps/web/e2e/tests/task/`, add `sorts a newly created task` to
`threads-view.spec.ts` (chromium, UI-01) and `mobile-threads-view.spec.ts`
(mobile-chrome, UI-02). Both cover 003.19 and 003.20. Retain the desktop
reply test for 003.8. Use the existing presentation helper for real primary
sessions. Keep the original page open throughout.

## Work orders

- [x] [Task 01. Reapply the active sort on first match](task-01-sort-new-tasks.md)

## Decisions

On 2026-12-21 the user requested PR verification and merge after CI passes,
with local work limited to 4 GB. Keep the three browser checks and six
visual reviews local. Use the low-memory bundle for these checks and require
the standard build in the PR's E2E Tests workflow before merge. Verify both
Threads specs on that build. The acceptance criteria are unchanged.

## Verification results

All 78 focused tests and three browser tests passed. Desktop and emulated
Pixel 5 showed Alpha before Bravo without a reload. The phone kept Bravo
open at 2/2 and recovered to Alpha after the next arrival. Replies kept
their positions. Lint, type checks and documentation checks passed.

The first local run used a temporary low-memory bundle. The standard
build exceeded 4 GB locally, then passed in PR CI. All three tests also
passed against the downloaded CI bundle. A delayed subscription exposed a
race in the test helper. The helper now waits for the server acknowledgment.
The delayed subscription check passed after this change. See [Task 01](task-01-sort-new-tasks.md#results).

## Risks

- The design treats an ID absent at initial readiness as new on its first
  match. A previously unknown task from a late snapshot can also trigger a
  sort. This avoids dependence on clock agreement or a new event subscription.
- A full view can evict the current chat. Verify the fallback and the phone
  position after two successive arrivals. A correct count alone can hide a
  stale task list.
