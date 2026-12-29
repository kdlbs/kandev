---
created: 2026-12-29
status: done
requirements:
  - REQ-UI-SESSION-MODEL-LABELS-001
  - REQ-UI-TASK-AGENT-TAB-RECONCILIATION-003
system_design:
  - ../../specs/ui/system-design/session-model-labels.md
  - ../../specs/ui/system-design/task-agent-tab-reconciliation.md
legacy_specs: []
---

# Implementation Plan: Stable session tabs

## Overview

Make a session's label independent of whether it was opened, and return each task
to its last focused Agent tab in the previous tab order. Labels and tab order are
independent repairs. Last focus follows tab order because its browser journey
checks both.

## Confirmed root cause

Four temporary tests reproduced these defects on 1373a115a3, the layout ones with
real Dockview. The tests were removed.

1. **Label changes on focus.** `selectSessionTabTitle` reads the persisted model
   only for named sessions. An unnamed session shows its profile label until
   opening it hydrates `sessionModels`. In the reported task, session 1 uses the
   profile "6.2 Sol Max" but was switched to `gpt-6-luna`.
2. **Tab order is lost.** `replaceStaleSessionPanels` treats every session panel
   except the active one as stale once the list is loaded. It closes valid
   siblings and appends them in API order. The fast switch path also never reads
   the saved order. The wrong order is then saved.
3. **Last focus is lost after reload.** `lastSessionByTaskId` is only in memory.
   After a reload the primary session is chosen, and active-view restoration maps
   the saved Agent selection to it.
4. **Last focus is ignored by route navigation.** `useTaskEntrySession` and
   `useTaskRouteProjection` never read `lastSessionByTaskId`. This was found by
   reading the code, not by a test.
5. **The board preview replaces the last focus.** `usePreviewSessionDiscovery`
   defaults to the primary session and records it through `setActiveSession`.
   This was found by reading the code during implementation.
6. **A sidebar return raises chat over Plan.** The restored session travels in the
   URL, and route admission treats it as an explicit link. The browser journey
   exposed this.
7. **Entering Plan mode selects another session.** `mergePanelsIntoPreset` selects
   the first session tab instead of the current one. The same journey exposed it.

## Scope

### In scope

- Persisted-model labels for unnamed sessions on desktop, preview, reopen and phone.
- Saved Agent tab order and split placement on task return.
- Last focused session across all task entry points and reload.

### Out of scope

- Label composition for named sessions, and reasoning effort in labels.
- Initial tab order without a saved layout.
- Sharing focus or order between browser tabs or devices.
- Backend, API and database changes.

Publication is deferred to the assigned PR step.

## Technical approach

- **Labels:** drop the named-only guard in `session-tab-title.ts`, use one title
  for tab and panel, and let `useSessionTitles` (formerly named-only) return unnamed sessions with
  a known model. The list payload already has the model.
- **Order:** exclude visible `currentSessionIds` from the stale filter, and send
  saved layouts with several session panels through the existing `fromJSON` path.
  This avoids new reordering code. Pass list readiness from `buildSwitchToSession`.
- **Focus:** add a per-task `sessionStorage` value written only by deliberate
  selection, plus one shared reader for the switcher, route and board preview paths.
  Mark a sidebar return as restored in history state so it does not request focus,
  and keep the selected session tab in `mergePanelsIntoPreset`.

## ASCII UI preview

UI-01 and UI-02 cover AC-UI-SESSION-MODEL-LABELS-001.1 and AC-UI-SESSION-MODEL-LABELS-001.4. UI-03 covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1 and
AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2.

```text
UI-01: Task tabs just after page load, no Agent tab opened yet
Before        [* 2 Sonnet 5.6] [3 6.3 Astra Medium] [1 6.2 Sol Max]
After focus   [* 2 Sonnet 5.6] [3 6.3 Astra Medium] [1 6 Luna]      <- name changed
Fixed, both   [* 2 Sonnet 5.6] [3 6.2 Sol]          [1 6 Luna]

UI-02: Phone Sessions drawer, same task
+----------------------------------+
| Sessions                         |
| 1 6 Luna                   Idle  |
| 2 Sonnet 5.6               Idle  |
| 3 6.2 Sol                  Idle  |
+----------------------------------+
```

```text
UI-03: Leave a task with tab 1 focused, open another task, return
On leaving    [* 2 Sonnet 5.6] [3 6.2 Sol] [1 6 Luna (active)]
Before        [1 6 Luna (active)] [3 6.2 Sol] [* 2 Sonnet 5.6]      <- reordered
Before, after a reload elsewhere
              [* 2 Sonnet 5.6 (active)] [3 6.2 Sol] [1 6 Luna]      <- wrong tab
Fixed, both   [* 2 Sonnet 5.6] [3 6.2 Sol] [1 6 Luna (active)]
```

Label text, order and active tab are required. Spacing is illustrative. There are
no new controls or copy. The phone drawer keeps its composition, scrolling and
touch targets, and switching tasks on a phone opens the last focused session.

## Tests

- AC-UI-SESSION-MODEL-LABELS-001.1, .4: `session-tab-title.test.ts`, `preview-session-tabs.test.tsx`,
  `mobile-sessions-section.test.tsx`, `session-reopen-menu.test.tsx`.
- AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.2, .4: new `lib/state/dockview-env-switch.session-order.test.ts`
  with real Dockview.
- AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1, .3, .5: `task-select-helpers.test.ts`,
  `task-detail-route-session-selection.test.tsx`, `kanban-slice.test.ts`,
  `local-storage.test.ts`.

## E2E tests

- Chromium `session-tab-rename.spec.ts`: label before and after first focus.
- Chromium `multi-session-ux.spec.ts`: leave, reload elsewhere and return.
- mobile-chrome `mobile-session-unicode-name.spec.ts` and new
  `mobile-task-last-focused-session.spec.ts`.

## Work orders

- [x] [Task 01: Show the running model before a session is opened](task-01-stable-labels.md)
- [x] [Task 02: Keep Agent tab order across task switches](task-02-tab-order.md)
- [x] [Task 03: Return to the last focused session](task-03-last-focus.md)

## Verification results

- New and changed unit cases failed first (30), then passed. Final focused runs: 115, 161 and 236
  passed. After the lint-driven split below, the affected suites (37 files) passed with 517 tests.
- Return journey and unnamed label: E2E passed 5 of 5 desktop repeats each before the
  lint-driven refactor. After it, the desktop specs passed 25 of 25 and the phone specs 3 of 3.
- Typecheck, formatting, specification checks and `git diff --check` passed.
- Web lint of the changed files failed at commit time (complexity, file length) and was fixed
  by extracting helpers, moving the restored-slot helpers to `dockview-session-slots.ts`, and
  splitting two describe blocks and the reload tests into `task-select-helpers-session-selection.test.ts`.
  The phone unit assertion for an unopened row was removed; the phone E2E covers that row.
- Oxlint reports one `no-useless-spread` in `lib/ssr/session-page-state.ts`, which
  1373a115a3 also reports.
- `session-primary-removal.spec.ts:685` timed out once in an earlier related desktop run,
  then passed 5 of 5 repeats. Its cause is not established.
- `session-primary-removal.spec.ts:353` is intermittent on 1373a115a3 (2 of 6 failed) and
  here. It maximizes before the first delayed layout save.
- Review captures come from the earlier run; the later refactors are behavior-preserving
  and the desktop and phone journeys passed again.

## Risks

- Labels of never-opened sessions change once on upgrade, from profile to model.
- Tasks with several Agent tabs leave the fast switch path. Check for lost scroll
  position or visible flicker.
- A stored session must never override an explicit link or pending action.
