---
created: 2027-01-01
status: implemented
requirements:
  - REQ-TASKS-UNARCHIVE-001
  - REQ-TASKS-UNARCHIVE-002
  - REQ-TASKS-UNARCHIVE-003
  - REQ-TASKS-UNARCHIVE-004
  - REQ-TASKS-ARCHIVE-CONFIRMATION-002
  - REQ-TASKS-TASK-ACTIONS-MENU-002
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
  - ../../specs/tasks/system-design/archive-confirmation.md
  - ../../specs/tasks/system-design/task-actions-menu.md
legacy_specs: []
---

# Implementation Plan: Reliable task unarchive and clearer archive feedback

## Overview

Unarchive will work during archive cleanup, report the real result, cover every
repository and branch, and be available wherever archived tasks are listed. The
archive confirmation will name the work that is about to be lost.

Orders 01, 02, 03, and 05 can start at once. Order 03 builds against the
documented response contract, and finishes after orders 01 and 02. All six orders
ship in one PR.

## Scope

### In scope

- A bounded wait for running cleanup, and accurate results after partial failures.
- Recovery status for each repository and branch, with repository names.
- One shared unarchive action, with feedback for files, branches, and subtasks.
- Unarchive in the sidebar, the archived task menu, and the phone lists.
- Uncommitted files and blocked subtasks in the archive confirmation.
- Multi-repository browser tests and public documentation.

### Out of scope

- An Undo toast after archive, by user choice. Archives stay quiet.
- Unarchive for several selected tasks, by user choice.
- Contacting the remote during unarchive.
- Impact details for bulk archive, or for the subtasks of a cascade.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Backend outcome:** reuse the agent project wait loop with one 20-second
  deadline, add two typed errors, and read the task again before responding.
- **Branches:** classify inside `RecoverBranchStatus`, and key records the way
  session launch already does.
- **Web:** one hook and the existing toast builder replace two handlers. The
  sidebar and phone already share the row menu, so one prop reaches both.
- **Archive details:** a separate read, because the subtask count enables the
  Archive button. It reuses the delete inspection and the cleanup filter.

No schema, migration, new dependency, or feature flag is needed.

## UI mocks

The user prefers mock files to stay out of PRs. The source and images are in the
ignored folder `apps/web/.pr-assets/mocks/task-unarchive-recovery/`. Before
states are based on the current components and English copy, not screenshots.

- UI-01: unarchive result toasts (UNARCHIVE-001.2, 002.1 to 002.7).
- UI-02: archived row menu in the sidebar (UNARCHIVE-004.1).
- UI-03: archived row action sheet on a phone (UNARCHIVE-004.2).
- UI-04: archive dialog on desktop (ARCHIVE-CONFIRMATION-002.1, 002.3, 002.5).
- UI-05: archive sheet on a phone (ARCHIVE-CONFIRMATION-002.7).

Each UI order states which structural choices are required.

## Tests

| Criteria                               | Evidence                                              |
| -------------------------------------- | ----------------------------------------------------- |
| UNARCHIVE-001.1 to 001.5, 001.7        | Service and handler tests in order 01                 |
| UNARCHIVE-003                          | Worktree, service, and orchestrator tests in order 02 |
| UNARCHIVE-001.6, 002                   | Hook and toast tests in order 03                      |
| UNARCHIVE-004, TASK-ACTIONS-MENU-002.4 | Menu entry tests in order 04                          |
| ARCHIVE-CONFIRMATION-002               | Service, route, hook, and component tests in order 05 |

## E2E tests

| Flow                                      | File                                                                  | Project         |
| ----------------------------------------- | --------------------------------------------------------------------- | --------------- |
| File warning and detail refresh           | `unarchive-storage-recovery.spec.ts`                                  | `chromium`      |
| Row and detail menus                      | `unarchive-menus.spec.ts`                                             | `chromium`      |
| Phone lists                               | `mobile-unarchive-menus.spec.ts`                                      | `mobile-chrome` |
| Archive details                           | `archive-impact.spec.ts`, `mobile-archive-impact.spec.ts`             | both            |
| Multi-repository archive, restore, resume | `unarchive-multi-repo.spec.ts`, `mobile-unarchive-multi-repo.spec.ts` | both            |

## Work orders

- [x] [Task 01: Make unarchive wait for cleanup and report the real result](task-01-reliable-unarchive.md)
- [x] [Task 02: Report every task branch with an accurate status](task-02-branch-recovery.md)
- [x] [Task 03: Share one unarchive action and show the full result](task-03-unarchive-feedback.md)
- [x] [Task 04: Offer Unarchive in archived task menus](task-04-unarchive-in-menus.md)
- [x] [Task 05: Show what an archive will lose or block](task-05-archive-impact.md)
- [x] [Task 06: Prove archive and restore across repositories, and update the docs](task-06-multi-repo-journey.md)

## Verification results

All six work orders have current passing receipts against their linked inputs. Focused Go service, handler, worktree and orchestrator checks passed; the changed web tests, typecheck, i18n pseudo generation and catalog check passed; external OpenAPI validation passed. Desktop and phone integrated E2E batches passed (12 and 8 tests). Documentation validation and spec lint passed. The optional `i18n:zh-hant` generator still reports pre-existing Simplified Chinese residue; it is outside the required checks.

## Risks

- The findings come from reading the code. The cleanup conflict has an existing
  test, `TestUnarchiveRefusesClaimedArchiveCleanup`. The false failure after a
  committed restore was not reproduced; order 01 starts with a failing test.
- Holding the cascade lock during the wait delays other lifecycle actions on the
  same task for up to 20 seconds.
- `internal/task/service` tests need about 7 GB to build. Orders 01, 02, and 05
  can share one build when their code is ready.
