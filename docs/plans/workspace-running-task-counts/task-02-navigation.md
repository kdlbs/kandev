---
id: "02-navigation"
title: "Show live counts in desktop and phone navigation"
status: "done"
wave: 2
depends_on:
  - "01-count-read"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.2
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.3
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Show live counts in desktop and phone navigation

Status: done. Depends on [the count read](task-01-count-read.md). [Requirements](../../specs/tasks/requirements/workspace-overview-counts.md) and [system design](../../specs/tasks/system-design/workspace-overview-counts.md). Covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1 through .4.

Wire one shared snapshot into apps/web/components/app-sidebar/sections/tasks-section.tsx, components/workspaces/workspace-picker-content.tsx and the phone navigation entries in components/navigation/app-nav-sheet.tsx and components/kanban/mobile-menu-sheet.tsx (paths relative to apps/web after the first). Include the Office shell's picker. Add localized count descriptions to all sidebar catalogs. Use the existing picker interactions. Fetch once for the shell. Extend lib/ws/handlers/task-status-summary.ts before it replaces the previous accepted summary. Compare has_running_session, use workspace_id, and handle count-affecting task lifecycle and access changes. Reconcile unknown prior state. Defer refreshes for background-only changes while the picker is closed. Reconcile on open or selection and coalesce updates during display. Allow one trailing read for a racing change. Verify zero extra count reads for metadata-only events, unchanged running flags, idle time and background-only churn with the picker closed. Verify that opening after deferred changes and reconnecting after missed events restore accurate counts. Both views share the same result.

Extend e2e/tests/layout/workspace-picker-shortcut.spec.ts and add e2e/tests/layout/mobile-workspace-running-counts.spec.ts. Before implementation, a two-workspace fixture with a running task in the unopened workspace must fail at the missing count. With Default selected, start a task in second. Verify that only the second row increments. Switch to second and verify that the Tasks badge immediately matches its row and the tooltip names second. Stop its last running session, verify both counts, then reconnect. With the menu closed, assert that the trigger shows the full available name slot and contains no counter. Verify that opening and closing it leaves the selected workspace’s count in place. Cover unknown, zero and stale account responses in reader tests. Verify touch selection and absence of horizontal overflow on the phone.

```sh
cd apps/web
pnpm exec playwright test -c e2e/playwright.config.ts --project=chromium workspace-picker-shortcut.spec.ts
pnpm exec playwright test -c e2e/playwright.config.ts --project=mobile-chrome mobile-workspace-running-counts.spec.ts
```

Accept when each transition updates only counts for its workspace, reconnect restores the snapshot, and unauthorized or unavailable counts cannot appear as confirmed counts. Results: the shell bridge reads one authorized snapshot, updates only on accepted summaries whose running flag changed, defers background invalidations while every picker is closed, coalesces one trailing read, and resets on account or workspace-scope changes. Desktop and phone navigation show the selected workspace badge, each picker row shows its count including zero and unknown placeholders, and localized descriptions cover singular, plural and unavailable states. Vitest reader/store/component tests, typecheck, scoped lint, i18n checks, both managed Playwright specs (desktop Chromium and mobile Chrome), backend focused tests and Go lint pass.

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
