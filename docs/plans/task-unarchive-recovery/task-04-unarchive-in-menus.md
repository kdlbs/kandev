---
id: "04-unarchive-in-menus"
specification_version: 1
title: "Offer Unarchive in archived task menus"
status: done
wave: 3
depends_on: ["03-unarchive-feedback"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-UNARCHIVE-004
  - REQ-TASKS-TASK-ACTIONS-MENU-002
acceptance_criteria:
  - AC-TASKS-UNARCHIVE-004.1
  - AC-TASKS-UNARCHIVE-004.2
  - AC-TASKS-UNARCHIVE-004.3
  - AC-TASKS-UNARCHIVE-004.4
  - AC-TASKS-UNARCHIVE-004.5
  - AC-TASKS-TASK-ACTIONS-MENU-002.4
  - AC-TASKS-TASK-ACTIONS-MENU-002.4c
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
  - ../../specs/tasks/system-design/task-actions-menu.md
---

# Task 04: Offer Unarchive in archived task menus

## Summary

Archived tasks get Unarchive in the sidebar row menu, the detail actions menu, and the phone action sheets.

## In scope

- `onUnarchiveTask` through `TaskSwitcher` and both phone lists.
- The Unarchive entry in the archived actions menu.

## Out of scope

- Unarchive for a selection of tasks.
- Changes to active task menus.

## Acceptance

- Unarchive is immediately before Delete on every surface.
- Active rows never offer it.
- Unarchive from a list keeps the page, selection, and conversation.

## UI mocks

UI-02 shows the sidebar row menu and UI-03 the phone action sheet (004.1, 004.2). Required: Unarchive directly above Delete, in the same group, and phone rows of at least 44 CSS px. Other menu content is illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-unarchive-task.ts",
    "apps/web/lib/kanban/task-actions-menu-entries.ts",
    "apps/web/lib/kanban/task-actions-menu-entries.test.ts",
    "apps/web/hooks/use-task-actions-menu.ts",
    "apps/web/components/kanban-card-menu-items.tsx",
    "apps/web/components/task/task-switcher-row.tsx",
    "apps/web/components/task/task-switcher.tsx",
    "apps/web/components/task/task-switcher-context-menu.tsx",
    "apps/web/components/task/task-switcher-context-menu-items.tsx",
    "apps/web/components/task/task-switcher-action-items.tsx",
    "apps/web/components/task/task-switcher-action-items.test.tsx",
    "apps/web/components/task/task-session-sidebar.tsx",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/components/task/task-page-content.test.tsx",
    "apps/web/lib/tasks/task-unarchived-events.ts",
    "apps/web/hooks/domains/task/use-task-details-unarchive-refresh.ts",
    "apps/web/components/task/task-top-bar-actions-menu.tsx",
    "apps/web/components/task/task-top-bar.tsx",
    "apps/web/components/task/mobile/mobile-task-list.tsx",
    "apps/web/components/task/mobile/session-task-switcher-sheet-props.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-hooks.ts",
    "apps/web/components/task/mobile/mobile-task-switcher-surface-content.tsx",
    "apps/web/app/tasks/mobile-tasks-page-client.tsx",
    "apps/web/e2e/tests/task/unarchive-menus.spec.ts",
    "apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet.tsx",
    "apps/web/components/task/task-session-sidebar-switcher-props.ts",
    "apps/web/components/task/task-switcher-context-remove-group.tsx",
    "apps/web/components/task/task-switcher-types.ts",
    "docs/specs/tasks/README.md",
    "docs/specs/ui/requirements/sidebar-archived-filter.md"
  ],
  "scenarios": [
    {
      "id": "entries",
      "ac": [
        "AC-TASKS-UNARCHIVE-004.1",
        "AC-TASKS-UNARCHIVE-004.3",
        "AC-TASKS-TASK-ACTIONS-MENU-002.4",
        "AC-TASKS-TASK-ACTIONS-MENU-002.4c"
      ],
      "owner": "04-unarchive-in-menus",
      "setup": "archived and active subjects, with and without a plugin action",
      "action": "build the menu entries",
      "expected": "the specified order; no leading separator; no Unarchive for active tasks",
      "check": "extend task-actions-menu-entries.test.ts",
      "surfaces": []
    },
    {
      "id": "desktop-menus",
      "ac": [
        "AC-TASKS-UNARCHIVE-004.1",
        "AC-TASKS-UNARCHIVE-004.4",
        "AC-TASKS-UNARCHIVE-004.5"
      ],
      "owner": "04-unarchive-in-menus",
      "setup": "an open active task and an archived sidebar row, then an archived task open while its row is visible",
      "action": "unarchive from the row menu with a delayed response and retry while pending; then unarchive the currently open task from its sidebar row",
      "expected": "one request for the delayed action; the row leaves; the open task, URL, and conversation stay; the current archived task refreshes its detail state",
      "check": "unarchive-menus.spec.ts",
      "surfaces": ["desktop/sidebar", "desktop/detail"]
    },
    {
      "id": "phone-menus",
      "ac": ["AC-TASKS-UNARCHIVE-004.2", "AC-TASKS-UNARCHIVE-004.5"],
      "owner": "04-unarchive-in-menus",
      "setup": "an archived task on a phone, then an archived task open while its task switcher is visible",
      "action": "unarchive from the Tasks page and task switcher, including the currently open task",
      "expected": "the target is at least 44 CSS px, the row leaves, the list stays open, and current task details refresh after unarchive",
      "check": "mobile-unarchive-menus.spec.ts",
      "surfaces": ["phone/tasks", "phone/switcher"]
    }
  ]
}
```

## Verification

- entries (AC-TASKS-UNARCHIVE-004.1, AC-TASKS-UNARCHIVE-004.3, AC-TASKS-TASK-ACTIONS-MENU-002.4, AC-TASKS-TASK-ACTIONS-MENU-002.4c): archived and active subjects, with and without a plugin action; build the menu entries; expect the specified order; no leading separator; no Unarchive for active tasks. Check: extend task-actions-menu-entries.test.ts.
- desktop-menus (AC-TASKS-UNARCHIVE-004.1, AC-TASKS-UNARCHIVE-004.4, AC-TASKS-UNARCHIVE-004.5): an open active task and archived sidebar row, then an archived task open while its row is visible; unarchive from the row menu with a delayed response and try again while pending, then unarchive the current task from its sidebar row; expect one request for the delayed action, the row leaves, the open task, URL, and conversation stay, and current detail state refreshes. Check: unarchive-menus.spec.ts.
- phone-menus (AC-TASKS-UNARCHIVE-004.2, AC-TASKS-UNARCHIVE-004.5): an archived task on a phone, then an archived task open while its switcher is visible; unarchive from the Tasks page and switcher, including the current task; expect a target at least 44 CSS px, the row leaves, the list stays open, and current detail state refreshes. Check: mobile-unarchive-menus.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.ts)
(cd apps/web && pnpm run typecheck)
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
make build-backend build-web-e2e
(cd apps/web && pnpm e2e:run --project chromium tests/task/unarchive-menus.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts)
```

## Files likely touched

- `apps/web/hooks/use-unarchive-task.ts`
- `apps/web/lib/kanban/task-actions-menu-entries.ts`
- `apps/web/lib/kanban/task-actions-menu-entries.test.ts`
- `apps/web/hooks/use-task-actions-menu.ts`
- `apps/web/components/kanban-card-menu-items.tsx`
- `apps/web/components/task/task-switcher-row.tsx`
- `apps/web/components/task/task-switcher.tsx`
- `apps/web/components/task/task-switcher-context-menu.tsx`
- `apps/web/components/task/task-switcher-context-menu-items.tsx`
- `apps/web/components/task/task-switcher-action-items.tsx`
- `apps/web/components/task/task-session-sidebar.tsx`
- `apps/web/components/task/task-page-content.tsx`
- `apps/web/components/task/task-page-content.test.tsx`
- `apps/web/lib/tasks/task-unarchived-events.ts`
- `apps/web/hooks/domains/task/use-task-details-unarchive-refresh.ts`
- `apps/web/components/task/mobile/mobile-task-list.tsx`
- `apps/web/components/task/mobile/session-task-switcher-sheet-props.ts`
- `apps/web/components/task/mobile/session-task-switcher-sheet-hooks.ts`
- `apps/web/components/task/mobile/mobile-task-switcher-surface-content.tsx`
- `apps/web/app/tasks/mobile-tasks-page-client.tsx`
- `apps/web/e2e/tests/task/unarchive-menus.spec.ts`
- `apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts`

## Dependencies

`03-unarchive-feedback`.

## Risks

- The sidebar and phone share one row menu. Check both after any change to it.

## Parallelism

`sequential`

## Inputs

- Design: [task-unarchive.md](../../specs/tasks/system-design/task-unarchive.md).
- `task-switcher-row.tsx`: `archiveAware`, `getContextMenuProps`.
- `task-switcher-context-menu-items.tsx`: `hasSingleRemoveGroup`, `SingleRemoveGroup`.
- `task-actions-menu-entries.ts`: `buildArchivedTaskActionsMenuEntries`.
- `session-task-switcher-sheet-hooks.ts`: `useSheetActions`.

## Resume

```json
{
  "progress": "All menu-entry, desktop, phone, and open-task refresh scenarios pass on the final implementation commit.",
  "files": "Shared task menu entries and the desktop sidebar/phone switcher unarchive refresh paths are covered by current unit and browser runs.",
  "evidence": ".kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log, .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log, and .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log",
  "remaining": "Independent reviewer recheck and PR Delivery checks remain.",
  "next": "Keep this order done while Delivery completes reviewer recheck, CI, and thread resolution."
}
```

## Results

```json
[
  {
    "id": "entries",
    "attempt": 1,
    "revision": "87889d6ca8 (dirty working tree)",
    "digest": "23508b10dfecb2e1324b5d6a85072b578ca0cffd7df43321cc6933882918f5ba",
    "command": "(cd apps/web && pnpm test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx && pnpm run typecheck)",
    "observed": "Both unit files passed (18 tests), and the web typecheck passed. Archived task entries put Unarchive before Delete; active tasks do not expose Unarchive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-unit-resume.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-typecheck-resume.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-unit-resume.log": "340e34673c2e6fc8b66fa1f9935021ea4fdb38c66d7d5f2adbe84000d3c5b797",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-typecheck-resume.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-menus",
    "attempt": 1,
    "revision": "87889d6ca8 (dirty working tree)",
    "digest": "23508b10dfecb2e1324b5d6a85072b578ca0cffd7df43321cc6933882918f5ba",
    "command": "(cd apps/web && pnpm e2e:run --project chromium tests/task/unarchive-menus.spec.ts)",
    "observed": "Both desktop journeys passed: the archived sidebar row leaves after unarchive while the active conversation, URL, and selection stay in place; the detail menu also unarchives in place.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-e2e-full.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-e2e-full.log": "5fdb34ee81f05eeed1f8c829be8c09c72018d23e171a5680e583f226d3977ab9",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-sidebar.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-detail.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4"
    },
    "verdict": "pass",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-sidebar.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is directly before Delete and removes the archived row with one action while keeping the open task in place.",
        "visual_verdict": "pass",
        "visual": "The two menu entries and icons are readable and aligned with the UI-02 grouping."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-desktop-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu exposes Unarchive immediately before Delete without a navigation detour.",
        "visual_verdict": "pass",
        "visual": "The entries use the same readable order and alignment as the sidebar menu."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 1,
    "revision": "87889d6ca8 (dirty working tree)",
    "digest": "23508b10dfecb2e1324b5d6a85072b578ca0cffd7df43321cc6933882918f5ba",
    "command": "CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --filter @kandev/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Both phone journeys passed. Unarchive has a measured 44 CSS px target; each row leaves while the Tasks list or task switcher remains open, the active conversation and URL stay, and no document horizontal overflow appears.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-mobile-e2e-resume.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-mobile-e2e-resume.log": "765beedb2ec0a0ad0a2e3b7a6b49bc439e49b9bc24f28dbee148ee6e7c942b3f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-phone-tasks.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-phone-switcher.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac"
    },
    "verdict": "pass",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-phone-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user reaches Unarchive from the visible row action sheet, above Delete, and stays in the Tasks list after using it.",
        "visual_verdict": "pass",
        "visual": "The sheet matches UI-03's hierarchy, keeps both actions readable, and fits the phone viewport without horizontal overflow."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-04-phone-switcher.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row action sheet keeps the task switcher and active conversation open after unarchive.",
        "visual_verdict": "pass",
        "visual": "Unarchive remains directly above Delete in the same readable, viewport-contained phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "command": "focused web menu-entry and unarchive-hook tests plus web typecheck",
    "observed": "Archived task entries place Unarchive before Delete, active tasks do not expose Unarchive, and both unit suites and web typecheck passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "40c44e26ff1b4e7149b874fab6cdd506270e53ac700aac5f4cde506e2d033d89",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log": "6f64b5f94b3d16f0ce02bf7cef3cda0bad185c405b631d6148eeda6b02acca4f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f"
    }
  },
  {
    "id": "desktop-menus",
    "command": "managed Chromium E2E batch covering archived sidebar and detail menus",
    "observed": "Both desktop menu journeys passed: an archived sidebar row left after one unarchive while the open task and URL stayed; the detail menu unarchived in place.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log"
    ],
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is directly before Delete and removes the archived row with one action while keeping the open task in place.",
        "visual_verdict": "pass",
        "visual": "Both actions and icons are readable and aligned with the UI-02 menu grouping."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu exposes Unarchive immediately before Delete without a navigation detour.",
        "visual_verdict": "pass",
        "visual": "The entries use the same readable order and alignment as the sidebar menu."
      }
    },
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "40c44e26ff1b4e7149b874fab6cdd506270e53ac700aac5f4cde506e2d033d89",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log": "2f4aa8c3af59aa580f398dfde92ee805bfed8e8b6ed957b51111df3dcc29832f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3"
    }
  },
  {
    "id": "phone-menus",
    "command": "managed mobile-chrome E2E batch covering Tasks and task-switcher action sheets",
    "observed": "Both phone menu journeys passed with a measured 44 CSS px target; the row left while Tasks or the task switcher remained open, and the page had no horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log"
    ],
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row action sheet exposes Unarchive directly above Delete and leaves the Tasks list open after activation.",
        "visual_verdict": "pass",
        "visual": "The action labels are readable, well-spaced, and fit in the viewport, matching UI-03’s hierarchy."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The action sheet keeps the task switcher and active conversation open after unarchive.",
        "visual_verdict": "pass",
        "visual": "Unarchive remains above Delete in a readable, viewport-contained phone sheet."
      }
    },
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "40c44e26ff1b4e7149b874fab6cdd506270e53ac700aac5f4cde506e2d033d89",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log": "47eaf99eda36c02e0de8d86e485eb85ce40b9879ed0860c28847f782971c79ca",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa"
    }
  },
  {
    "id": "entries",
    "command": "focused web menu-entry and unarchive-hook tests plus web typecheck",
    "observed": "Archived task entries place Unarchive before Delete, active tasks do not expose Unarchive, and both unit suites and web typecheck passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "bf3fd56ddbf5be4d99086f176f36b3b08f4bd04fc9d9c666158ee18dbc6183ac",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log": "3cceb512f6fc4ffecd76ebd2545d6a3688b2426b9a46b23bc0de0fc7262014dd"
    }
  },
  {
    "id": "desktop-menus",
    "command": "managed Chromium E2E batch covering archived sidebar and detail menus",
    "observed": "Both desktop menu journeys passed: an archived sidebar row left after one unarchive while the open task and URL stayed; the detail menu unarchived in place.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log"
    ],
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is directly before Delete and removes the archived row with one action while keeping the open task in place.",
        "visual_verdict": "pass",
        "visual": "Both actions and icons are readable and aligned with the UI-02 menu grouping."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu exposes Unarchive immediately before Delete without a navigation detour.",
        "visual_verdict": "pass",
        "visual": "The entries use the same readable order and alignment as the sidebar menu."
      }
    },
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "bf3fd56ddbf5be4d99086f176f36b3b08f4bd04fc9d9c666158ee18dbc6183ac",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log": "2731aa052fe3959b12de61dd7a6f0b10004a20c8b5b03d840c1c3ebb448ac6a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3"
    }
  },
  {
    "id": "phone-menus",
    "command": "managed mobile-chrome E2E batch covering Tasks and task-switcher action sheets",
    "observed": "Both phone menu journeys passed with a measured 44 CSS px target; the row left while Tasks or the task switcher remained open, and the page had no horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log"
    ],
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row action sheet exposes Unarchive directly above Delete and leaves the Tasks list open after activation.",
        "visual_verdict": "pass",
        "visual": "The action labels are readable, well-spaced, and fit in the viewport, matching UI-03’s hierarchy."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The action sheet keeps the task switcher and active conversation open after unarchive.",
        "visual_verdict": "pass",
        "visual": "Unarchive remains above Delete in a readable, viewport-contained phone sheet."
      }
    },
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "bf3fd56ddbf5be4d99086f176f36b3b08f4bd04fc9d9c666158ee18dbc6183ac",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log": "a283c5325da1082e854c5647193c0653917964172bcd37330bf2b35264da527d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa"
    }
  },
  {
    "id": "entries",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "88c9dc7517d015c20c2fd4ad2fb553e7c21ff96f1cd7ffc3a6c839256d98a02a",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The shared action entry model places Unarchive on archived tasks and omits it from active tasks.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log": "e3593f605e54c9400e70ab49f64b51c5518168224465b0d9dacf24d356aace4c"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "desktop-menus",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "88c9dc7517d015c20c2fd4ad2fb553e7c21ff96f1cd7ffc3a6c839256d98a02a",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Sidebar and detail menus expose Unarchive before Delete and keep the open task in place.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-detail-unarchive-menu-final.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-sidebar-unarchive-menu-final.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-sidebar-unarchive-menu-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is directly before Delete and removes the archived row with one action while keeping the open task in place.",
        "visual_verdict": "pass",
        "visual": "Both actions and icons are readable and aligned with the UI-02 menu grouping."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-detail-unarchive-menu-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu exposes Unarchive immediately before Delete without a navigation detour.",
        "visual_verdict": "pass",
        "visual": "The entries use the same readable order and alignment as the sidebar menu."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "88c9dc7517d015c20c2fd4ad2fb553e7c21ff96f1cd7ffc3a6c839256d98a02a",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Phone task and switcher action sheets expose Unarchive before Delete and preserve their surrounding surfaces.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-switcher-unarchive-action-sheet-final.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-tasks-unarchive-action-sheet-final.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-tasks-unarchive-action-sheet-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row action sheet exposes Unarchive directly above Delete and leaves the Tasks list open after activation.",
        "visual_verdict": "pass",
        "visual": "The action labels are readable, well-spaced, and fit in the viewport, matching UI-03’s hierarchy."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-switcher-unarchive-action-sheet-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The action sheet keeps the task switcher and active conversation open after unarchive.",
        "visual_verdict": "pass",
        "visual": "Unarchive remains above Delete in a readable, viewport-contained phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "6e6940cf9267e89f0242a69433ff0ba79d356a60fb06bca22ba39d07ec13f6e8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Shared action entries expose Unarchive only on archived tasks and place it before Delete.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log": "e3593f605e54c9400e70ab49f64b51c5518168224465b0d9dacf24d356aace4c"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed."
  },
  {
    "id": "desktop-menus",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "6e6940cf9267e89f0242a69433ff0ba79d356a60fb06bca22ba39d07ec13f6e8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Sidebar and detail menus expose Unarchive before Delete and keep the open task in place.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-detail-unarchive-menu-final.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-sidebar-unarchive-menu-final.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-sidebar-unarchive-menu-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is directly before Delete and removes the archived row with one action while keeping the open task in place.",
        "visual_verdict": "pass",
        "visual": "Both actions and icons are readable and aligned with the UI-02 menu grouping."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-detail-unarchive-menu-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu exposes Unarchive immediately before Delete without a navigation detour.",
        "visual_verdict": "pass",
        "visual": "The entries use the same readable order and alignment as the sidebar menu."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "6e6940cf9267e89f0242a69433ff0ba79d356a60fb06bca22ba39d07ec13f6e8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Phone task and switcher action sheets expose Unarchive before Delete and preserve their surrounding surfaces.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-switcher-unarchive-action-sheet-final.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-tasks-unarchive-action-sheet-final.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-tasks-unarchive-action-sheet-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row action sheet exposes Unarchive directly above Delete and leaves the Tasks list open after activation.",
        "visual_verdict": "pass",
        "visual": "The action labels are readable, well-spaced, and fit in the viewport, matching UI-03’s hierarchy."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-switcher-unarchive-action-sheet-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The action sheet keeps the task switcher and active conversation open after unarchive.",
        "visual_verdict": "pass",
        "visual": "Unarchive remains above Delete in a readable, viewport-contained phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "966c3bdc7b6bd63109a81a6396ecef7583d1cd003bd7e395e3a42125b81d01e1",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Archived entries placed Unarchive immediately above Delete, omitted the leading separator without a plugin action, and excluded Unarchive for active tasks.",
    "evidence": ["apps/web/lib/kanban/task-actions-menu-entries.test.ts"],
    "sha256": {
      "apps/web/lib/kanban/task-actions-menu-entries.test.ts": "d4a5b95d328a3644c51adbdb29d27d7e6243beb307f84ed0c32bf2645f276607"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "desktop-menus",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "966c3bdc7b6bd63109a81a6396ecef7583d1cd003bd7e395e3a42125b81d01e1",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Desktop sidebar and detail menus unarchived in place; the active conversation and URL remained intact.",
    "evidence": ["apps/web/e2e/tests/task/unarchive-menus.spec.ts"],
    "sha256": {
      "apps/web/e2e/tests/task/unarchive-menus.spec.ts": "64b522a49f6d93b15d5806765c99e82c17bd1bac3d0acb98020b2f3259098d2e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is available from the archived row without leaving the active conversation.",
        "visual_verdict": "pass",
        "visual": "The action order matches UI-02 and the list remains visible."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu unarchives the task in place.",
        "visual_verdict": "pass",
        "visual": "Unarchive appears directly above Delete."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "966c3bdc7b6bd63109a81a6396ecef7583d1cd003bd7e395e3a42125b81d01e1",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Phone Tasks and switcher sheets unarchived without closing the list or conversation; action targets remained touch-sized.",
    "evidence": ["apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts"],
    "sha256": {
      "apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts": "aaa3e76c7edb4100fab9a9e83cb2b5e3c2979c510f61bb64366ab970a3b2f5d5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task action sheet exposes Unarchive without another navigation step.",
        "visual_verdict": "pass",
        "visual": "The row action target meets the touch-size requirement and the list stays open."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The switcher action sheet exposes Unarchive without closing the current conversation.",
        "visual_verdict": "pass",
        "visual": "The task name and actions fit the phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "3313cdf35b144ca10aa91daedeb6e7219dfac63ee4962bff2de99c63c000b134",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Archived entries placed Unarchive immediately above Delete, omitted the leading separator without a plugin action, and excluded Unarchive for active tasks.",
    "evidence": ["apps/web/lib/kanban/task-actions-menu-entries.test.ts"],
    "sha256": {
      "apps/web/lib/kanban/task-actions-menu-entries.test.ts": "d4a5b95d328a3644c51adbdb29d27d7e6243beb307f84ed0c32bf2645f276607"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "desktop-menus",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "3313cdf35b144ca10aa91daedeb6e7219dfac63ee4962bff2de99c63c000b134",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Desktop sidebar and detail menus unarchived in place; the active conversation and URL remained intact.",
    "evidence": ["apps/web/e2e/tests/task/unarchive-menus.spec.ts"],
    "sha256": {
      "apps/web/e2e/tests/task/unarchive-menus.spec.ts": "64b522a49f6d93b15d5806765c99e82c17bd1bac3d0acb98020b2f3259098d2e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is available from the archived row without leaving the active conversation.",
        "visual_verdict": "pass",
        "visual": "The action order matches UI-02 and the list remains visible."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu unarchives the task in place.",
        "visual_verdict": "pass",
        "visual": "Unarchive appears directly above Delete."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "3313cdf35b144ca10aa91daedeb6e7219dfac63ee4962bff2de99c63c000b134",
    "command": "pnpm --dir apps/web test -- lib/kanban/task-actions-menu-entries.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-menus.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-menus.spec.ts",
    "observed": "Phone Tasks and switcher sheets unarchived without closing the list or conversation; action targets remained touch-sized.",
    "evidence": ["apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts"],
    "sha256": {
      "apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts": "aaa3e76c7edb4100fab9a9e83cb2b5e3c2979c510f61bb64366ab970a3b2f5d5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task action sheet exposes Unarchive without another navigation step.",
        "visual_verdict": "pass",
        "visual": "The row action target meets the touch-size requirement and the list stays open."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The switcher action sheet exposes Unarchive without closing the current conversation.",
        "visual_verdict": "pass",
        "visual": "The task name and actions fit the phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "2487627f1d9f0a9a756075273b5eb12cea3dab650c3e2236da1668f335f3a601",
    "observed": "Menu entries kept Unarchive ahead of Delete, omitted the leading separator, and hid Unarchive for active tasks.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf"
    },
    "verdict": "pass",
    "resolution": "Reran the focused web checks and desktop/phone browser journeys after adding the open-task refresh path; prior menu screenshots remain representative because menu layout and copy did not change."
  },
  {
    "id": "desktop-menus",
    "attempt": 8,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "2487627f1d9f0a9a756075273b5eb12cea3dab650c3e2236da1668f335f3a601",
    "observed": "Desktop delayed unarchive made one request; the row left the archive list, and unarchiving the currently open task refreshed its detail state without navigation.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log": "d610b9bc896149b5461af862758dcefb39a8f934bff73f0ae0515c5dc5371eb7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4"
    },
    "verdict": "pass",
    "resolution": "Reran the focused web checks and desktop/phone browser journeys after adding the open-task refresh path; prior menu screenshots remain representative because menu layout and copy did not change.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is available from the archived row without leaving the active conversation.",
        "visual_verdict": "pass",
        "visual": "The action order matches UI-02 and the list remains visible."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu unarchives the task in place.",
        "visual_verdict": "pass",
        "visual": "Unarchive appears directly above Delete."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 8,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "2487627f1d9f0a9a756075273b5eb12cea3dab650c3e2236da1668f335f3a601",
    "observed": "Phone row actions remained touch-sized; the Tasks list and switcher stayed open, and unarchiving the current task refreshed its detail state.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log": "492a9c022c784d089d09c753c9074b927db54f58782117e8ae159bd36b6bc8da",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac"
    },
    "verdict": "pass",
    "resolution": "Reran the focused web checks and desktop/phone browser journeys after adding the open-task refresh path; prior menu screenshots remain representative because menu layout and copy did not change.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task action sheet exposes Unarchive without another navigation step.",
        "visual_verdict": "pass",
        "visual": "The row action target meets the touch-size requirement and the list stays open."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The switcher action sheet exposes Unarchive without closing the current conversation.",
        "visual_verdict": "pass",
        "visual": "The task name and actions fit the phone sheet."
      }
    }
  },
  {
    "id": "entries",
    "attempt": 9,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "77605f924c36e51a72adf598628006f2cd74978ed5558aa314a5947743af2ce6",
    "observed": "Menu entries kept Unarchive ahead of Delete, omitted the leading separator, and hid Unarchive for active tasks.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged."
  },
  {
    "id": "desktop-menus",
    "attempt": 9,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "77605f924c36e51a72adf598628006f2cd74978ed5558aa314a5947743af2ce6",
    "observed": "Desktop delayed unarchive made one request; the row left the archive list, and unarchiving the currently open task refreshed its detail state without navigation.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log": "d610b9bc896149b5461af862758dcefb39a8f934bff73f0ae0515c5dc5371eb7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png": "dadc725002f0e7cadde5193e7e223f611af607670e4abbcd7ae45f775a506fa3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png": "7ca58261be8eb56a19bb2b79659640d5e9759d9364f280a7a710a1dc3781dde4"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged.",
    "review": {
      "desktop/sidebar": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-unarchives-from-the-sidebar-without-moving-the-open-conversation--desktop-sidebar-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unarchive is available from the archived row without leaving the active conversation.",
        "visual_verdict": "pass",
        "visual": "The action order matches UI-02 and the list remains visible."
      },
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-menus-desktop-detail-menu-unarchives-in-place--desktop-detail-unarchive-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The detail menu unarchives the task in place.",
        "visual_verdict": "pass",
        "visual": "Unarchive appears directly above Delete."
      }
    }
  },
  {
    "id": "phone-menus",
    "attempt": 9,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "77605f924c36e51a72adf598628006f2cd74978ed5558aa314a5947743af2ce6",
    "observed": "Phone row actions remained touch-sized; the Tasks list and switcher stayed open, and unarchiving the current task refreshed its detail state.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log": "492a9c022c784d089d09c753c9074b927db54f58782117e8ae159bd36b6bc8da",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png": "8aa42184c79aa79a8b8f4e166fb2d7d9621e4ea4361d5487858be0bc59b71aaa",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png": "d7211ed162e84387d9487aa6227622eec60bdc81e7028d3a4b846d716f2db0ac"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged.",
    "review": {
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-tasks-page-unarchives-from-the-row-action-sheet-and-keeps-the-list-open--phone-tasks-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task action sheet exposes Unarchive without another navigation step.",
        "visual_verdict": "pass",
        "visual": "The row action target meets the touch-size requirement and the list stays open."
      },
      "phone/switcher": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-menus-phone-task-switcher-unarchives-without-closing-the-list-or-conversation--phone-switcher-unarchive-action-sheet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The switcher action sheet exposes Unarchive without closing the current conversation.",
        "visual_verdict": "pass",
        "visual": "The task name and actions fit the phone sheet."
      }
    }
  }
]
```
