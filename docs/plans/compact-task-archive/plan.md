---
created: 2026-12-27
status: implemented
requirements:
  - REQ-UI-TASK-CLEANUP-CONFIRMATION-001
system_design:
  - ../../specs/ui/system-design/confirmation-warning-hierarchy.md
legacy_specs: []
---

# Implementation Plan: Compact task archive

## Overview

Keep loss of work visible while making branch details optional. One order
covers the shared single-task presentation and its tests because every host
uses the same cleanup rules and selection.

## Scope

### In scope

- [Cleanup requirements](../../specs/ui/requirements/confirmation-warning-hierarchy.md), criteria .16 and .17 across desktop, tablet and phone.
- Localized heading, disclosure, checkbox hint and action labels.

### Out of scope

Bulk archive, delete, new counts, API changes, archive policy and surface routing.

## Technical approach

Share single-task content between TaskArchiveConfirmation and
TaskArchiveConfirmDialog in apps/web/components/task. Reuse
hasWorktreeExecutor, existing cleanup notes and the responsive hosts.
Keep scope in the existing dialog. No new dependency or storage.

## ASCII UI preview

UI-01 Desktop sidebar, single worktree (criterion .16). The current
"Archive task?" and repeated subject become one heading. Tablet inline
keeps this order and its touch actions. No subtask row for a leaf.

```text
Archive "Install agents"?
Archiving deletes Git worktrees and local
changes and stops running agent sessions.
> What happens to branches?
             [Cancel] [Archive task]
```

UI-02 Desktop parent dialog, expanded (.16 and .17). Keep the heading
and footer reachable while the body scrolls. A checked box switches
the hint and action to those in UI-03.

```text
Archive "Install agents"?
Archiving deletes Git worktrees and local changes
and stops running agent sessions.
v What happens to branches?
  Unpublished local branches remain available.
  Integrated managed branches may be removed.
-----------------------------------------------
[ ] Also archive all subtasks
    Subtasks will stay active.
                       [Cancel] [Archive task]
```

UI-03 Phone drawer step, selected (.17). One scrolling body with
persistent full-width actions. Cancel returns to the origin.

```text
Archive "Install agents"?
Archiving deletes Git worktrees
and local changes and stops
running agent sessions.
> What happens to branches?
-------------------------------
[x] Also archive all subtasks
    Includes nested subtasks.
[         Archive all         ]
[           Cancel            ]
```

Order, emphasis on local changes, scope and disclosure are required.
Line breaks are illustrative. Retain the existing in-flight alert above
the checkbox when applicable. Pending and failed reads retain current
surface routing. Compare UI-01 through UI-03 in the browser scenarios.

## Tests

Check disclosure isolation and scope reset first. Verify .16 in leaf and
expanded views and .17 against persisted parent, child and grandchild
states. Run the work order's focused checks locally.

## Work orders

- [x] [01 Compact single-task confirmation](task-01-compact-confirmation.md)

## Risks

A disclosure keystroke could submit the archive. A stale selection could
archive descendants after the user cancels. See the early regression checks.

## Decisions

Use the approved compact design. Omit totals because the count endpoint
reports only direct children. Retain existing action styles and mobile host.
