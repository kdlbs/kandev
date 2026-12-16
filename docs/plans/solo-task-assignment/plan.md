---
created: 2026-12-15
status: implemented
requirements:
  - REQ-TASKS-HUMAN-ASSIGNEE-001
system_design:
  - ../../specs/tasks/system-design/human-assignee.md
legacy_specs: []
---

# Implementation Plan: Solo task assignment

## Overview

Keep solo task headers clear while retaining ownership controls for shared work.
See [requirements](../../specs/tasks/requirements/human-assignee.md) and
[design](../../specs/tasks/system-design/human-assignee.md).

## Scope

### In scope

Workspace eligibility, desktop task bar, Office properties, accessible search,
recovery, public guidance and two screenshots.

### Out of scope

Preferences, new flags, auto-assignment, agent selection, card redesign and live membership subscriptions.

## Technical approach

First verify the workspace candidate read against assignment rules. Then use
it in both pickers. Reopening refreshes eligibility. Keep the completed
[authentication gate](../human-assignee-auth-gate/plan.md) as the outer guard.

## ASCII UI preview

UI-01. Desktop task, fixed top bar. AC-TASKS-HUMAN-ASSIGNEE-001.11 through .14.
The screenshot shows the first row. Keep neighboring controls adjacent.

```text
Before     [97%] [Unassigned v] [#5930]
Solo       [97%] [#5930]
Team       [97%] [person+] [#5930]
Assigned   [97%] [CF] [#5930]
Expanded         [Search people]
                  Unassigned
                  Assign to me
                  Bruno Costa
```

UI-02. Office properties on desktop and phone, same scrolling rows.
AC-TASKS-HUMAN-ASSIGNEE-001.11 through .14.

```text
Solo                  Shared
Assignee    [Agent]   Assignee    [Agent]
Priority    [High]    Assigned to [Unassigned v]
                      Priority    [High]
```

UI-03. Both pickers with a former owner during a failed lookup (.13 and .14).

```text
Desktop [CF]       Office [Carlos Florencio v]
        [Unassigned]      [Unassigned]
```

Unassigned loading and failed reads use the solo layout. Failed saves keep the
saved trigger and show the existing error toast. The solo row has no spacer.
The search list scrolls within the viewport. Keep Office touch targets and
one self action inside the menu. Names, localized labels, neighboring fields
and spacing are illustrative. No new phone top bar. Compare UI-01 to team,
UI-02 to solo and team, and UI-03 to recovery and clear checks below.

## Tests

- AC-TASKS-HUMAN-ASSIGNEE-001.10 uses task_assignees_test.go TestTaskAssignees/reach and /denied.
- AC-TASKS-HUMAN-ASSIGNEE-001.11 through .14 use task-assignee-control.test.tsx and task-properties.test.tsx cases solo, team, clear and recovery. Extend human-assignee-picker.test.tsx with team search and rollback.

## E2E tests

Run solo (.11), team (.12), clear (.13) and recovery (.14) in
tests/auth/task-assignees.spec.ts (auth) and tests/auth/mobile-task-assignees.spec.ts
(mobile-chrome, Office). Keep tests/task/human-assignee-auth-gate.spec.ts
(chromium) for disabled auth. Exact checks and evidence are in each order.

## Work orders

- [x] [Task 01: List eligible task owners](task-01-workspace-candidates.md)
- [x] [Task 02: Adapt assignment controls](task-02-task-pickers.md) after 01.

## Verification results

- Task 01: `go test -trimpath -v -run '^TestTaskAssignees$' ./internal/task/handlers` passed `reach` and `denied`, including one bulk status lookup for members absent from the directory; adapter, tenancy, and affected package suites passed. Full backend `make -C apps/backend test` with `TMPDIR=/dev/shm` failed only in the pre-existing `TestPublishPostedMessageSkipsTerminalAndDuplicateStarts` test in `internal/agentctl/server/process`; that test passed standalone and is unrelated to the assignment changes.
- Task 02: focused component tests passed (26 tests), adjacent combobox/card assignee tests passed (9 tests), TypeScript and Oxlint passed, auth E2E passed (7 desktop + 5 phone), disabled-auth Chromium regression passed, public docs validation passed, and `git diff --check` was clean.
- Assignment controls: viewer-owned tasks keep the viewer's name/avatar and clearable self option while the roster is pending or fails on desktop and Office instead of showing `Unassigned`; changing the active task refetches the roster, including client-side reopen after a failed read; assignment checks await the corresponding `task.updated` event; coarse-pointer desktop topbars keep the 44px assignment trigger fully inside the viewport and tapping opens the picker; pending compact saves replace the icon with a centered spinner contained inside the 28px trigger.
- Visual review of desktop and phone captures passed for all solo, team, clear and recovery surfaces; UI-01, UI-02 and UI-03 match the captured structure, including the compact desktop icon/avatar triggers and the truncated former-owner text row on phone.
- Known pre-existing limitation: the Office two-column page still squeezes its left detail column at 393px phone width; the properties column and assignment controls remain readable and touch-sized.

## Risks

A global directory can expose unrelated people or miss inherited access. Compare results with actual assignment writes in private and inherited workspaces.

A delayed shared-workspace response can populate a solo picker. Release it after navigation and inspect both triggers and the accessibility tree.
