---
created: 2026-12-04
status: implemented
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
legacy_specs: []
---

# Implementation plan for Workspace overview counts

## Overview

Update #4628 to supply the batched count read for the Workspace overview agreed
in #5683. Land the core read before changing consumers. Keep the #4018 Office
aggregate and return the existing Integrated Control screens to their base scope.

## Technical approach

1. Register the count route with ordinary workspace reads. Use the existing Integrated Control toggle and workspace access policy.
2. Read counts in bounded groups from the task repository. Report partial failures per workspace.
3. Remove the provisional Native Office dashboard payload and the extra Integrated Control UI changes from #4628. Retain the Office aggregate as the #4018 API slice.

## Delivery order

Complete the work orders in order on #4628. Reconcile #5636 with the task read
boundary before #5682 adopts both reads. Keep the current #5682 layout. Verify
its desktop and phone flow with Office disabled and its picker threshold intact.

The dependent PRs still use the provisional Office API. Check their current
heads before implementation and verify the combined stack before landing #5682.
Provider usage belongs to #5638. Additional Office history and coordinator UI
changes have their own review scope.

## ASCII UI preview

**UI-01 Existing Integrated Control after scope cleanup**

The existing feature opens this screen at `/control/overview`. These frames show
the affected region only. The body scrolls and the header stays visible.

```text
Desktop
Integrated control / Overview                        [Refresh]
[Workspaces]          [Coordinators]          [Current conversations]
Engineering
Support

Phone
[Menu] Integrated control / Overview  [Refresh]
[Workspaces]
[Coordinators]
[Current conversations]
Engineering
Support
```

**UI-02 Workspace overview in the dependent picker PR**

The picker shows the entry when the account can access at least two workspaces.
The result uses the same content order on phone, with a single scrolling column.
Task links use the existing mobile touch targets. Names and values are examples.

```text
Desktop
[Workspace picker > Workspace overview]              [Refresh]
Tasks waiting for input  2  [Partial]
Engineering                                           2 tasks waiting for input
  Review the release checklist                        Waiting for input
Support                                               Unknown

Phone
[Menu] Workspace overview   [Refresh]
Tasks waiting for input  2  [Partial]
Engineering                        2 tasks waiting for input
  Review the release checklist
  Waiting for input
Support                      Unknown
```

The existing desktop and mobile Integrated Control tests cover UI-01. The
Office-off browser check covers the data needed by UI-02. The dependent picker
PR verifies UI-02 with counts and reasons applied to the same visible rows.

## Work orders

- [x] [Task 01: Expose batched counts in the task service](task-01-task-owned-counts.md)
- [x] [Task 02: Narrow #4628 to read APIs](task-02-split-control-ui.md)
- [x] [Task 03: Show Workspace overview from the workspace picker](task-03-picker-overview.md)
- [x] [Task 04: Default Kanban overview](task-04-default-kanban-overview.md)
- [x] [Task 05: Actionable Kanban overview](task-05-actionable-kanban-overview.md)

## Tests

- `TestWorkspaceOverviewRoutes` verifies route registration with Office disabled and with Integrated Control in either state, covering `.1` and `.6`.
- `TestWorkspaceOverviewCounts` covers access filtering, zero versus unavailable, deterministic session selection, batching, and route cancellation, covering `.2` through `.4`.
- Desktop and phone coordinator E2E cases exercise the Office-off count read. The dependent overview consumer exercises a failed row and a direct task link, covering `.1`, `.4`, and `.5`.

## Verification results

The focused task repository, task service, HTTP route, and Office aggregate
tests passed. The count query passed on SQLite and PostgreSQL 18.6. The focused
Go tests also passed when merged locally with `main` at `35031c4ba0b1`.

Desktop and phone each passed six Integrated Control E2E tests, including the
Office-off browser count read. Changed-file Go lint, web typecheck, i18n checks,
and the documentation coverage check passed.

## Risks

The Office dashboard payload is a dependency of two open PRs. Verify the base and
head of all three branches before moving the payload. Keep the Office read and
Integrated Control presentation tests that already exist on `main`.


## Kanban overview delivery

[Task 04: Default Kanban overview](task-04-default-kanban-overview.md) supersedes
the original flag and picker eligibility rules for this page. The earlier work
orders record the implementation shipped under the flag. Task 04 removes the
Integrated Control gate from the overview route and scope while the broader
Integrated Control dashboard keeps its flag, and extends the picker threshold to
two readable Kanban workspaces without including Office workspaces.

After Task 04, [Task 05: Actionable Kanban overview](task-05-actionable-kanban-overview.md)
organizes the page around tasks that need a response and tasks still running.
People with one board continue to land on that board.

Task 05 also records the review corrections for long board names at phone
width and for keyboard focus when retrying the expanded Running list.

The PR fixup passed 16 desktop and 11 phone tests with freshly built app binaries, web assets, and the fixture plugin. The local browser runner used `KANDEV_E2E_SKIP_FRESHNESS=1` for the older Send Now fixture, which these specs do not exercise. The versioned work orders record the exact inputs, verification logs, and applicable desktop and phone captures.
