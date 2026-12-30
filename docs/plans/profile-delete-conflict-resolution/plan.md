---
created: 2026-12-30
status: implemented
requirements:
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-001
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-002
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-003
  - REQ-AGENTS-PROFILE-DELETE-WORKSPACES-004
system_design:
  - ../../specs/agents/system-design/profile-delete-conflict-workspaces.md
legacy_specs: []
---

# Implementation Plan: Resolve profile delete conflicts in place

## Overview

Deleting an in-use profile from an agents list shows an unexplained toast and
moves the user to the profile page, where they must delete again to learn why.
This package opens the conflict dialog in place (01), adds task status and
links (02), then adds optional archiving and proves the full journey (03).
The order keeps the product working after each step; 01 alone fixes the
confusing error.

## Scope

### In scope

- One deletion flow and conflict dialog for profile rows and the profile page.
- Status, last activity, and a link for each affected task.
- Optional archiving, with progress, partial failure, and retry.
- Desktop and phone behavior, all locales, and public documentation.

### Out of scope

- Deleting or reassigning tasks, choosing individual tasks, and archiving
  subtasks.
- Changes to which references block deletion, or to archive behavior.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Shared flow:** move `useProfileDelete` from
  `components/settings/agent-profile-page-state.ts` to
  `hooks/domains/settings/use-agent-profile-delete.ts` as
  `useAgentProfileDelete`, with an `onDeleted` callback. Use it in
  `agent-profile-page.tsx` and in `ProfileRow`, replacing the conflict toast
  and `router.push(href)`.
- **Task facts:** add `SessionState` and `LastActiveAt` to
  `agentdto.ActiveTaskInfo`; extend `GetActiveTaskInfoByAgentProfile` and fold
  its rows in Go. The 409 handler already passes the rows through.
- **Archive:** the hook calls the existing `archiveTask` client one task at a
  time, then the existing forced delete. No endpoint, schema, or dependency is
  added.
- **Dialog size:** `agent-profile-delete-dialog.tsx` already carries a
  complexity exemption. Move the conflict dialog's task section and archive
  option to `agent-profile-delete-tasks.tsx` instead of growing it.

This is the simplest sufficient approach: it reuses the dialog, both
endpoints, and the existing store updates. The
[system design](../../specs/agents/system-design/profile-delete-conflict-workspaces.md) records why there is no combined backend command.

## ASCII UI preview

Entry point: Settings, Agents, delete a profile, confirm the first prompt.

```text
UI-01: Conflict from a profile row, tasks only (desktop, archive off)
+------------------------------------------------------+
| Delete "3.7 Flash"?                                  | fixed
| 2 tasks still use this profile. If you delete it,    | scrolls
| they can't continue with it.                         |
| Tasks:                                               |
|   Backend                                            |
|   Update onboarding guide                        [^] |
|     Waiting for input - Last active Sep 25           |
|   Check dashboard data                           [^] |
|     Waiting for input - Last active Sep 21           |
| [ ] Also archive these tasks                         |
|     Deletes their Git worktrees and local changes    |
|     and stops their sessions. Subtasks stay active.  |
|                          [Cancel]  [Delete anyway]   | fixed
+------------------------------------------------------+
```

```text
UI-02: Archive on, one task running
|   Check dashboard data                           [^] |
|     Running                                          |
| [x] Also archive these tasks                         |
| ! 1 task is running. Archiving will stop it.         |
|     [Cancel]  [Archive 2 tasks and delete profile]   |
```

```text
UI-03: One archive failed (profile kept)
| ! 1 task could not be archived. The profile was not  |
|   deleted.                                           |
|   Check dashboard data                           [^] |
|     Could not archive                                |
| [x] Also archive these tasks                         |
|      [Cancel]  [Archive 1 task and delete profile]   |
```

```text
UI-04: Phone, archive off
+----------------------------+
| Delete "3.7 Flash"?        | fixed
| 2 tasks still use this ... | scrolls
| Backend                    |
| Update onboarding ...  [^] |
|   Waiting for input        |
|   Last active Sep 25       |
| [ ] Also archive these     |
|     tasks                  |
|     Deletes their Git ...  |
| [     Delete anyway      ] | fixed
| [         Cancel         ] |
+----------------------------+
```

Required structure: the title and actions stay fixed while the body scrolls;
workspace headings stay above their tasks; the archive option follows the
blockers; warnings sit beside the option they concern. `[^]` is an
open-in-new-tab icon, and the whole task row is the link. Spacing, date format,
and icons are illustrative. With other blockers present, their existing
sections and the generic introduction remain.

Phone contract: the entry point is the row's existing delete action. Keep the
contained `AlertDialog` already shipped for this conflict rather than a new
drawer, because this is a rare, blocking decision. The body is the only scroll
owner. Task links and the archive option have at least a 44px tap area, with no
horizontal overflow. Desktop controls keep their standard size.

Maps to AC 002.1 to 002.5, 003.1 to 003.3, and 004.1 to 004.7.

## Tests

Web paths are under `apps/web`.

| AC | Evidence |
| --- | --- |
| 001.1 to 001.6 | Existing cases in `agent_profile_blockers_workspace_test.go`, `agent-profile-delete-conflict.test.ts`, and `agent-profile-delete-dialog.test.tsx` stay green |
| 002.1, 002.3, 002.4 | `components/settings/agents/agent-profiles-section.test.tsx`: conflict opens in place; cancel restores focus. Existing `agent-profiles-section-delete-inventory.test.tsx` stays green |
| 002.2, 002.5 | `components/settings/agent-profile-delete-dialog.test.tsx`: named title; hard blocker offers no actions |
| 003.1 | `agent_profile_blockers_activity_test.go` `TestAgentProfileBlockersReportActivity`: several sessions, another profile's running session, one row per task |
| 003.2, 003.3 | `agent-profile-delete-dialog.test.tsx`: link target; missing facts |
| 004.1 to 004.6 | `hooks/domains/settings/use-agent-profile-delete.test.ts` and `agent-profile-delete-dialog.test.tsx` |
| 004.7 | `pnpm run i18n:check` and the browser journeys below |

## E2E tests

Task 03 owns one integrated run per project:

- `chromium`, `e2e/tests/settings/agent-profile-delete.spec.ts`: from the
  agents list, open the conflict, cancel, reopen, archive and delete; read back
  the archived task and the missing profile. Add one partial-failure case.
- `mobile-chrome`, `e2e/tests/settings/mobile-agent-profile-delete.spec.ts`:
  complete the same archive journey by touch and check containment and tap
  areas.

## Work orders

- [x] [Task 01: Open the conflict dialog from profile rows](task-01-conflict-dialog-in-place.md)
- [x] [Task 02: Show task activity and links](task-02-task-activity.md)
- [x] [Task 03: Archive affected tasks with the profile](task-03-archive-tasks.md)

## Verification results

- Vitest: 7 files, 74 tests pass. Go repository blocker tests pass.
- Playwright: 10 desktop and 4 phone tests pass on the managed instance.
- Typecheck, changed-file lint, and i18n checks pass.
- Rendered captures were inspected on desktop, phone, and landscape phone, with
  long titles, 14 tasks, progress, and partial failure.

## Risks

- **Data loss:** archiving deletes uncommitted work in task worktrees. The
  option is off by default and says so. This wording is stronger than the
  reviewed mock, which said worktrees "may" be removed.
- **Partial success:** archived tasks stay archived if a later one fails. The
  dialog reports it and keeps the profile.
- **Store regressions:** list deletion must keep its write-time inventory
  update; the existing inventory test guards it.
