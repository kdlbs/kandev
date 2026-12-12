---
created: 2026-12-11
status: done
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Running tasks in workspace navigation

Status: done. [Issue 5825](https://github.com/kdlbs/kandev/issues/5825). [Requirements](../../specs/tasks/requirements/workspace-overview-counts.md) and [system design](../../specs/tasks/system-design/workspace-overview-counts.md).

## Evidence and scope

Read-only trace: AppSidebarHeader renders a literal brand and the shared WorkspaceList maps workspace identity, type and selection into rows. Neither receives a count. The nearest server aggregate selects only the latest primary session and returns waiting-input and WIP counts behind Integrated Control. Neither that result nor the active board's paged cache can answer the issue. This adds a new capability.

Use the existing workspace-tagged task status summary and its task-wide running flag. Raw session notifications also carry metadata-only updates and can lack workspace IDs. Defer refreshes for background-only changes while their rows are hidden. Reconcile on picker open, workspace switch and reconnect.

## Delivery order

1. [Implement the scoped running-task read](task-01-count-read.md).
2. [Connect and verify both navigation surfaces](task-02-navigation.md).

Use REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001 and its four criteria. The main risks are cross-account leakage and a quiet inactive workspace. Exercise membership loss, delayed reads and background session changes. No stored counters or changes to workflow transitions are required.

## ASCII UI preview

Desktop sidebar (UI-01) and phone navigation (UI-02) share the same count placement. The selected workspace’s badge belongs beside the Tasks heading, before its view controls. The open menu lists counts for all readable workspaces.

```text
Closed                    Open
[ Default          v ]    [ Default                       v ]
                            second            Kanban  ~ 2
                            Default   Active  Kanban  ~ 1
                            -----------------------------------
                            New kanban workspace
                            New office workspace

TASKS  ~ 1
```

[Closed sidebar preview](previews/tasks.png) · [Open switcher preview](previews/picker.png). Images use illustrative counts.

Retain each row's type icon, workspace name, Active marker where applicable and Kanban or Office type label. Append the count at the trailing edge. Test both creation actions when Office is enabled and the existing Add workspace action when disabled.

The tilde represents the activity icon. Hover the badge or focus its owner to see “1 running task in Default” on both the Tasks badge and the Default row. Verify singular, plural and unavailable wording and keyboard selection.
