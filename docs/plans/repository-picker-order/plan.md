---
created: 2026-12-17
updated: 2026-12-19
status: implemented
requirements:
  - REQ-TASKS-REPO-ORDER-001
  - REQ-TASKS-REPO-ORDER-002
system_design:
  - ../../specs/tasks/system-design/repository-picker-order.md
legacy_specs: []
---

# Implementation plan for repository order in task pickers

## Overview

Start with a private history read and a portable preference. Prove user isolation before the picker consumes either result.
Then add the preference to Task Behavior and apply it to Add and both replacement pickers on desktop and phone.
See the [requirements](../../specs/tasks/requirements/repository-picker-order.md)
and [system design](../../specs/tasks/system-design/repository-picker-order.md).

## Scope

### In scope

- New Task, editable New Subtask and Add repositories or folders on existing tasks.
- Saved local, discovered and eligible remote choices, including filtered and asynchronous results.
- Personal history, saved order, localization, recovery and a short update to the task guide.

### Out of scope

Other selectors, Quick Chat, changes to provider queries, branch ordering, task defaults and selection payloads.

## Technical approach

1. Add the usage read in `internal/task/handlers/repository_handlers.go` through the task service and repository.
   Reuse task creation attribution and association timestamps. The board contains only a subset of tasks.
   Follow `kanban_sort` through user settings for `repository_picker_sort`. Regenerate the settings contracts.
2. Add a searchable Repository order row in `components/settings/task-behavior-settings.tsx` with the existing save and reset behavior.
   Register its target in `lib/settings-discovery/catalog/preferences.ts` and map it to Tasks.
3. Share a domain hook and comparator. Skip history reads for Alphabetical. In `task-create-dialog-repository-picker.tsx`, merge the filtered choices before ranking.
   Keep the selection callbacks and existing row markup. Apply the same rank in `RepoChipRepositoryPill` and `RemoteRepoPickerContent`.
   Gate the behavior at task callers. Preserve source, selected state and query while reordering.

| Source | Match and transport | Check | Fallback |
| --- | --- | --- | --- |
| Local | Saved ID or unique checkout path via workspace catalog | Saved and discovered path overlap | Keep unmatched paths in place among unused rows |
| GitHub and GitLab | Existing provider results plus a host-qualified saved identity | Same name on different hosts, nested project | Never borrow an unrelated count |
| Plugin providers | Existing provider results plus opaque scoped ID | Same ID in two scopes | Keep ambiguous rows unranked |

The private HTTP read supplies counts and dates to each source. It never expands provider coverage.

## ASCII UI preview

### UI-01. New Task, Add, Repositories

A search for api matches a recent remote, a frequent local and an unused local.
Each column shows the result after saving the corresponding preference in Settings.

```text
Most recently used       Most used             Alphabetical
[api] [All sources v] [Sort]    [api] [All sources v] [Sort] [api] [All sources v] [Sort]
  team/api-web             api-core              api-admin
  api-core                 team/api-web          api-core
  api-admin                api-admin             team/api-web
```

### UI-02. Files, Add repositories or folders, Add repository

```text
[Search repositories      ] [All sources] [Sort] [Refresh]
  api-core
  api-tools
```

### UI-03. Change a repository in a task draft

```text
Local chip                         Remote chip
[Search repositories ] [Sort] [Refresh]   [api                  ] [Sort] [Refresh]
  api-tools   (current)              team/api-web
  api-core                           team/api-docs
```

### UI-04. Preferences, Task Behavior, Tasks

```text
Desktop
Creating and opening tasks
Repository order                      [Most recently used v]
Sort repository lists and search
results when adding repositories
to tasks.
                                    [Reset] [Save changes]

Phone
Creating and opening tasks
Repository order
Sort repository lists and search
results when adding repositories
to tasks.
[Most recently used           v]
  Most recently used
  Most used
  Alphabetical

[Reset]          [Save changes]
```

UI-04 shows the existing save bar for a changed draft and the three choices in the expanded phone control.
On failure, retain the draft, show the existing save error and mark Tasks for attention. Reset returns to the saved value.
Use the existing SettingsRow layout. Keep the label beside the control on desktop and above it on phones.
The page owns scrolling. Keep the control and save bar clear of the safe area.

UI-01 through UI-03 share the existing desktop popover and phone picker sheet behavior.
The column headings explain the saved modes. Settings saves the default. The sort icon before Refresh opens a radio menu for this picker only.
On phones the shared menu opens at the bottom. Keep the default label visible and highlight the icon for a temporary order.
Retain the choice through search, filters and refresh. Reopening restores the saved order.
Keep source and search controls outside the scrolling options. Preserve refresh, creation actions, paths and source badges.
Keep 28px desktop controls and at least 44px phone and coarse-pointer targets.
The examples abbreviate labels and omit unrelated controls. The grouping, order and interaction apply to AC-TASKS-REPO-ORDER-002.1 through 002.5.

## Tests

Paths below are relative to the owning application. The named checks extend existing suites where possible.

| Acceptance criteria | Test file and case |
| --- | --- |
| AC-TASKS-REPO-ORDER-001.1, 001.2 | `internal/task/repository/sqlite/repository_usage_test.go`, `TestRepositoryUsageSavedTasks` |
| AC-TASKS-REPO-ORDER-001.3 | `internal/task/handlers/repository_usage_test.go`, `TestRepositoryUsageIdentity` |
| AC-TASKS-REPO-ORDER-002.1 | `internal/user/handlers/handlers_test.go`, `TestRepositoryPickerSortRoundTrip` and `lib/ssr/user-settings.test.ts`, "defaults repository order to recent and preserves it across sparse updates" |
| AC-TASKS-REPO-ORDER-002.2, 002.3 | `components/task-create-dialog-repository-order.test.ts`, "ranks mixed matches with stable ties" |
| AC-TASKS-REPO-ORDER-002.4 | `components/task-create-dialog-repository-picker.test.tsx`, "keeps keyboard focus on the same match when history moves a remote above it" and chip suites in task 02 |
| AC-TASKS-REPO-ORDER-002.5 | `hooks/domains/repositories/use-repository-order.test.ts`, "drops obsolete history, skips alphabetical reads and retries on reopen" |

Settings coverage exercises the real Save changes coordinator in `e2e/helpers/repository-order.ts`
for AC-TASKS-REPO-ORDER-002.1, 002.4 and 002.5.

## E2E tests

Under `apps/web/e2e/tests/`, extend these files for chromium and their `mobile-` counterparts for mobile-chrome.

- `settings/task-behavior-concise-help.spec.ts` covers UI-04. Find the row by search, reset, fail a save, retry and reload.
  Verify the next task picker honors the saved choice. Covers AC-TASKS-REPO-ORDER-002.1, 002.4 and 002.5.

- `task/create-task-mixed-repositories.spec.ts` covers UI-01 and UI-03.
  Seed different leaders for all three saved modes. Search, replace a row, save and reopen. Check history failure and retry.
  Covers AC-TASKS-REPO-ORDER-001.1, 001.2 and 002.1 through 002.5.
- `task/add-workspace-sources.spec.ts` covers UI-02. Verify a saved preference after reload, search and attach.
  Verify the next picker reflects the saved attachment. Covers AC-TASKS-REPO-ORDER-001.2 and 002.1 through 002.4.
- The authenticated handler test proves actor isolation for AC-TASKS-REPO-ORDER-001.3.
  The client hook test also switches scope during a pending read.

## Work orders

- [x] [Task 01. Read personal usage and store the sort preference](task-01-history.md)
- [x] [Task 02. Rank task repository choices](task-02-pickers.md)

## Decisions

On 2026-12-17 the user chose task pickers, saved tasks and personal history in each workspace.
This gives existing tasks weight and excludes canceled drafts.
The proposed default is recency. The preference follows the user across workspaces.
A task belongs to its recorded creation actor. Unattributed records cannot establish personal use in shared installations.

### 2026-12-18. Settings placement and alphabetical order

The user requested Alphabetical and configuration in Settings to keep repository selection simple.
This supersedes the two-option inline control and immediate save in AC-TASKS-REPO-ORDER-002.1 through 002.5.
Use the existing Creating and opening tasks group because it owns personal task defaults.
Keep the proposed recent default. Add alphabetical comparison by visible label and use the page's Save changes and Reset actions.
Repeat preference, rank, scope, browse, attach, replace and recover. Add settings-save for search, drafts and recovery.
Run both orders' verification commands. No implementation evidence exists for the earlier design.

### 2026-12-19. Temporary order in task pickers

After trying the seeded picker the user approved an icon before Refresh for one opening.
This replaces the prohibition on picker controls in AC-TASKS-REPO-ORDER-002.4 and clarifies the initial order in 002.3.
Keep Settings as the only persistent control. Repeat browse, attach, replace and recover with search,
keyboard selection, touch, refresh, dismissal and preference readback. Repeat rank, scope and settings-save
and verify the unchanged history contracts against the revised design.

## Verification results

### 2026-12-19. Review fixes

The fourth attempts cover search relevance in editable chips, stable clone inspections, timestamp precision,
provider origins and case-insensitive GitHub names. The keyboard check reads back the task after the focused row moves.
Settings keeps an unconfirmed draft available for retry. The tests restore the user's original order.

An older server that rewrites the settings JSON can drop fields it does not recognize.
After such a downgrade and upgrade, the missing order defaults to Most recently used.
The user can select the previous order again in Settings.

### 2026-12-19. Integration with the unified picker

The source filter is shared by creation and attachment. The chosen order applies within each relevance group in the unified picker.
Existing activity ranking breaks ties and keeps rows usable when history is unavailable.
The isolated PostgreSQL and SQLite tests both passed. The third attempts record verification after this integration.

### 2026-12-19. Temporary order

The second attempts cover the revised behavior. See the [decision](#2026-12-19-temporary-order-in-task-pickers)
and [picker verification](task-02-pickers.md#2026-12-19-temporary-order).
All 278 focused web tests, 18 desktop checks and 10 phone checks passed. Type checking, lint, localization, SQLite, race, catalog and documentation checks passed. The PostgreSQL fixture had no configured database.
Private proof is in the original run directory under `override/`.
The browser runner used the managed build with loopback servers.
The local test instance used the same frontend build with its existing temporary database.

### 2026-12-18. Saved order

Both work orders passed on the working tree based on `a6c2b6791a`.
The private run directory is `~/.cache/kdev-control/runs/repository-order-595ede29`.
See [history results](task-01-history.md#results) and [picker results](task-02-pickers.md#results)
for the scenarios, input digests, screenshots and review notes.

- The SQLite history tests, user isolation, preference round trips, concurrent updates, store race checks, SQL guard and catalog checks passed. The PostgreSQL fixture skipped because no test DSN was configured.
- All 278 focused web tests passed. Type checking, lint, localization, public documentation and specification checks passed.
- All 18 desktop and 10 mobile Chromium checks passed. They covered New Task, editable subtasks, existing tasks, preferences and save recovery.
- The browser runner used loopback with isolated configuration and the host's Chromium libraries. The final suites reused the managed build. The phone and short viewport checks used browser emulation.
- Review should focus on changes in repository identity during a late read, notably duplicate paths, provider scopes and host mismatches. Shared project and sidebar pickers remain outside the task provider.

## Risks

- The local chip can override rank during cmdk filtering. Test visible order for each saved mode with an active query.
- Shared picker consumers can inherit new behavior accidentally. Check a caller outside the task flow.
- Full association replacement resets dates. Current saved rows provide no earlier attachment time.
