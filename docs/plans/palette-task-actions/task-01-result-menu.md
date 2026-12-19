---
id: "01-result-menu"
specification_version: 1
title: "Open and execute result actions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PALETTE-ACTIONS-001
acceptance_criteria:
  - AC-TASKS-PALETTE-ACTIONS-001.1
  - AC-TASKS-PALETTE-ACTIONS-001.2
  - AC-TASKS-PALETTE-ACTIONS-001.3
  - AC-TASKS-PALETTE-ACTIONS-001.4
  - AC-TASKS-PALETTE-ACTIONS-001.5
  - AC-TASKS-PALETTE-ACTIONS-001.6
  - AC-TASKS-PALETTE-ACTIONS-001.7
  - AC-TASKS-PALETTE-ACTIONS-001.8
system_design:
  - ../../specs/tasks/system-design/palette-task-actions.md
---

# Task 01. Open and execute result actions

## Summary

Add a searchable panel to both desktop result lists. Reuse the full single-task sidebar inventory and keep the original search available on dismissal.

## In scope

1. Connect the row and footer to one subject. Keep the parent list mounted and preserve session navigation.
2. Compose current choices from the sidebar and command helpers. Cover each group in the design, including flags, native unlink, graph, plugins and removal.
3. Guard child navigation and hand off to existing forms. Restore search on dismissal. Cover missing data, permission loss and late results.
4. Localize the panel in the task namespace. Verify desktop geometry, the phone drawer and the unchanged open-task commands.

## Out of scope

Shortcut registration, bulk actions, a new phone menu, new transports and changes to existing confirmation policy.

## Acceptance

- Right-click and the footer open the same result. Plain selection still navigates.
- Every eligible action receives the selected subject. Disabled, stale and cancelled choices cause no mutation.
- Filtering, nested choices, focus recovery, scrolling and phone navigation pass the listed checks.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview). Order 02 adds the shortcut hint.

### UI-01: Desktop result and Actions

From Commands or Tasks, right-click the second result or choose Actions. The empty search field has focus. Type immediately to filter the actions. The example shows part of the list.

```text
+----------------------------------------------------------+
| parser                      Commands  [Tasks]  Files     |
|   Parser test suite                                      |
| > Fix parser timeout                        In progress  |
|                         +------------------------------+ |
|   Parser docs           | Fix parser timeout  /  Core  | |
|                         | Search actions...            | |
|                         |------------------------------| |
|                         | > Open task            Enter | |
|                         |------------------------------| |
|                         |   Pin                        | |
|                         |   Color                    > | |
|                         |   Priority                 > | |
|                         |------------------------------| |
|                         |   Edit                       | |
|                         |   Rename                     | |
|                         |   Duplicate       (disabled) | |
|                         |   ...                        | |
|                         +------------------------------+ |
| Up/Down   Tab Scope   Enter Open   Esc Close   [Actions] |
+----------------------------------------------------------+
```

Keep the footer anchor and selected result visible. Fix search directly below the task title. Only the list below search scrolls.
Use the sidebar icons and dividers. Show only working key hints. Titles, spacing and choice samples are illustrative.
Check AC-TASKS-PALETTE-ACTIONS-001.1 through 001.4 and 001.8 in `entry`, `inventory` and `layout`.

### UI-02: Nested actions, recovery and confirmation

```text
[Back] Fix parser timeout / Priority      Fix parser timeout
       [ Search choices... ]              [ xyz                 ]
       > High                             No matching actions

Fix parser timeout                        Fix parser timeout
[ Search actions... ]                     [ Search actions... ]
Loading actions...                        Cannot load actions. [Retry]

Fix parser timeout                        Delete "Fix parser timeout"?
[ Search actions... ]                     Existing cleanup choices
  ...                                     [Cancel] [Delete]
  Archive
  Delete
```

These are separate states. Back and Escape return one level. A form or confirmation takes focus after the palette closes.
Check AC-TASKS-PALETTE-ACTIONS-001.4 through 001.7 in `navigate`, `execute`, `removal` and `stale`.

### UI-03: Existing phone paths

```text
Search tasks drawer          Task picker > Task actions
+------------------------+   +------------------------+
|                [Close] |   | Task actions   [Close] |
| parser                 |   | Fix parser timeout     |
| Commands  [Tasks]      |   | Pin                    |
| > Fix parser timeout   |   | Priority             > |
|   Parser docs          |   | ...                    |
+------------------------+   +------------------------+
```

These are separate inset drawers. Tapping the result opens it. The picker offers actions through its row overflow.
Each drawer keeps one contained scroller and bottom safe-area clearance. Check AC-TASKS-PALETTE-ACTIONS-001.8 in `phone`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6021.json",
    "apps/packages/ui/src/command.tsx",
    "apps/packages/ui/src/popover.tsx",
    "apps/web/components/command-panel-confirmation.tsx",
    "apps/web/components/command-panel-content-search.test.tsx",
    "apps/web/components/command-panel-dialog.tsx",
    "apps/web/components/command-panel-footer.tsx",
    "apps/web/components/command-panel-results.tsx",
    "apps/web/components/command-panel-task-actions.test.tsx",
    "apps/web/components/command-panel.tsx",
    "apps/web/components/palette-task-actions.tsx",
    "apps/web/components/palette-task-host.tsx",
    "apps/web/components/settings/keyboard-shortcuts-card.test.tsx",
    "apps/web/components/settings/keyboard-shortcuts-card.tsx",
    "apps/web/components/task-command-choices.test.tsx",
    "apps/web/components/task-command-choices.tsx",
    "apps/web/components/task-command-items.tsx",
    "apps/web/components/task-commands.test.tsx",
    "apps/web/components/task-commands.tsx",
    "apps/web/components/task/change-workflow-dialog.tsx",
    "apps/web/components/task/task-archive-confirmation.tsx",
    "apps/web/components/task/task-delete-confirm-dialog.tsx",
    "apps/web/components/task/task-flag-editor-provider.tsx",
    "apps/web/components/task/task-flag-menu-item.tsx",
    "apps/web/components/task/task-move-context-menu.tsx",
    "apps/web/components/task/task-row-action-availability.ts",
    "apps/web/components/task/task-session-sidebar-archive-actions.ts",
    "apps/web/components/task/task-session-sidebar-dialogs.tsx",
    "apps/web/components/task/task-session-sidebar-item.ts",
    "apps/web/components/task/task-session-sidebar-link-actions.ts",
    "apps/web/components/task/task-session-sidebar-task-linking.ts",
    "apps/web/components/task/task-session-sidebar.tsx",
    "apps/web/components/task/task-switcher-action-items.tsx",
    "apps/web/components/task/task-switcher-context-menu-items.tsx",
    "apps/web/components/task/task-switcher-context-menu.test.tsx",
    "apps/web/components/task/task-switcher-context-menu.tsx",
    "apps/web/components/task/task-switcher-plugin-menu-items.tsx",
    "apps/web/components/task/task-switcher-row.tsx",
    "apps/web/components/task/workflow-move-options.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/command-panel.spec.ts",
    "apps/web/e2e/tests/settings/keyboard-shortcuts.spec.ts",
    "apps/web/e2e/tests/settings/mobile-keyboard-shortcuts-filter.spec.ts",
    "apps/web/e2e/tests/task/command-palette-archive.spec.ts",
    "apps/web/e2e/tests/task/command-palette-result-actions.spec.ts",
    "apps/web/e2e/tests/task/command-palette-task-actions.spec.ts",
    "apps/web/e2e/tests/task/conversation-search.spec.ts",
    "apps/web/e2e/tests/task/mobile-command-panel-task-navigation.spec.ts",
    "apps/web/e2e/tests/task/mobile-sidebar-task-actions.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-move-overrides-helpers.ts",
    "apps/web/hooks/domains/github/use-task-pr-unlink-menu.ts",
    "apps/web/hooks/domains/kanban/use-workflow-step-metadata.ts",
    "apps/web/hooks/use-command-children.ts",
    "apps/web/hooks/use-command-panel-shortcuts.test.ts",
    "apps/web/hooks/use-command-panel-shortcuts.ts",
    "apps/web/hooks/use-command-panel-task-navigation.ts",
    "apps/web/hooks/use-command-panel-task-results.ts",
    "apps/web/hooks/use-integration-shortcuts.test.ts",
    "apps/web/hooks/use-integration-shortcuts.ts",
    "apps/web/hooks/use-palette-nest-tasks.ts",
    "apps/web/hooks/use-palette-task-actions.test.ts",
    "apps/web/hooks/use-palette-task-actions.ts",
    "apps/web/hooks/use-plugin-shortcuts.test.ts",
    "apps/web/hooks/use-plugin-shortcuts.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/hooks/use-task-menu-actions.ts",
    "apps/web/hooks/use-task-removal.ts",
    "apps/web/lib/api/domains/kanban-api.ts",
    "apps/web/lib/commands/search.ts",
    "apps/web/lib/commands/types.ts",
    "apps/web/lib/keyboard/plugin-shortcuts.ts",
    "apps/web/lib/keyboard/shortcut-conflicts.test.ts",
    "apps/web/lib/keyboard/shortcut-conflicts.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "entry",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.1",
        "AC-TASKS-PALETTE-ACTIONS-001.2",
        "AC-TASKS-PALETTE-ACTIONS-001.4"
      ],
      "owner": "01-result-menu",
      "setup": "Board with two tasks and no active session. Repeat on task A with B in Tasks and a conversation match.",
      "action": "Right-click B in idle and filtered Commands and Tasks. Reopen through the footer. Type immediately after each opening. Compare direct click, Enter and Open task.",
      "expected": "B is named and highlighted. Typing filters actions without changing the task query or route. Only explicit open routes to B and its matched session. No Actions for commands, files or content.",
      "check": "Chromium command-panel.spec.ts. Assert action search focus before typing, contextmenu cancellation, URL, selection, sidebar state and session activation.",
      "surfaces": [
        "desktop/preview",
        "desktop/tasks",
        "desktop/conversation",
        "desktop/footer"
      ]
    },
    {
      "id": "inventory",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.3"
      ],
      "owner": "01-result-menu",
      "setup": "Visible and off-page rows, archived, Office, pending, flagged, linked and child variants. Register primary and Link plugin entries.",
      "action": "Compare each result list and branches with its single sidebar row. Remove a plugin during navigation. Attempt Duplicate by pointer and keyboard.",
      "expected": "Same available groups, flags, links, disabled choices, step exclusions and effects. No bulk or card-only callbacks. Removed plugins cannot run.",
      "check": "Vitest task-command-choices.test.tsx and task-switcher-context-menu.test.tsx. Assert ordered enabled IDs and callback arguments for every inventory group. Chromium command-palette-result-actions.spec.ts checks archived and disabled rows.",
      "surfaces": [
        "desktop/archived",
        "desktop/disabled"
      ]
    },
    {
      "id": "navigate",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.4",
        "AC-TASKS-PALETTE-ACTIONS-001.5"
      ],
      "owner": "01-result-menu",
      "setup": "Scroll filtered Tasks to B and open Actions. Record parent query, selection and scrollTop.",
      "action": "Search Priority, enter its branch and type an unmatched filter. Clear it. Use Back, Escape and an outside click in separate passes.",
      "expected": "Filter affects only the active level. No match cannot execute. Restore the parent level, then the original search and scroll. No click-through. Next Escape closes.",
      "check": "Chromium command-palette-result-actions.spec.ts. Check search above nested options and the empty state. Assert accessible names, selection, focus, scroll offset and unchanged route and task.",
      "surfaces": [
        "desktop/nested",
        "desktop/empty",
        "desktop/restored"
      ]
    },
    {
      "id": "execute",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.3",
        "AC-TASKS-PALETTE-ACTIONS-001.6"
      ],
      "owner": "01-result-menu",
      "setup": "Open A. Select multiple sidebar tasks. Find B outside that page with a different workflow.",
      "action": "Set priority on B. Rename B. Open Create subtask and cancel. Exercise step options with a rejected move and retry. Repeat a move via Mod+Enter.",
      "expected": "Only B changes once per accepted action. Forms show B, focus and retain failed instructions. No child on cancel. Root commands still target A.",
      "check": "Chromium command-palette-result-actions.spec.ts. Count mutation requests, read A and B through apiClient and assert route, focus, retry and child count.",
      "surfaces": [
        "desktop/rename",
        "desktop/move-error",
        "desktop/updated"
      ]
    },
    {
      "id": "removal",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.6"
      ],
      "owner": "01-result-menu",
      "setup": "Use disposable A, B and C. Open A and highlight C. Try B from Tasks after a late result reorders rows.",
      "action": "Cancel Delete on B. Reopen and confirm it. Repeat with fresh targets for Archive, preference on and off, and a rejected removal.",
      "expected": "Only the explicitly targeted ID changes. Cancel sends no mutation. Existing confirmation, cascade options, cleanup and rejection feedback apply. Unrelated A stays active.",
      "check": "Chromium command-palette-result-actions.spec.ts and command-palette-archive.spec.ts. Check dialog title, request ID and count. Reload and read all three records and route. Check affected active-task fallback separately.",
      "surfaces": [
        "desktop/delete",
        "desktop/archive",
        "desktop/removal-error"
      ]
    },
    {
      "id": "stale",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.7"
      ],
      "owner": "01-result-menu",
      "setup": "Defer B detail and search responses. Open C after dismissing B. Include a same-ID reopen.",
      "action": "Release old responses. Retry a transient error. Repeat with title change, eviction, workspace change, access denial and result removal.",
      "expected": "No stale action or focus transfer. Renamed rows retain identity. Absent or denied targets cannot execute. Retry resolves only its original subject. Return to valid results or empty search.",
      "check": "Vitest use-palette-task-actions.test.ts with deferred promises. Chromium command-palette-result-actions.spec.ts with held network responses. Inspect status, recovery focus and zero unintended mutations.",
      "surfaces": [
        "desktop/loading",
        "desktop/retry",
        "desktop/invalidated"
      ]
    },
    {
      "id": "layout",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.8"
      ],
      "owner": "01-result-menu",
      "setup": "Long title and enough actions to scroll. Use light and dark themes, pseudo locale, reduced motion and a short desktop window.",
      "action": "Scroll to Delete without activating it. Resize 1280x800 to 768x520, then 767x520 and back. Check coarse desktop at 1024px.",
      "expected": "Search stays fixed between the title and scrolling list. No clipping, page scroll or hidden last row. Desktop popover closes at phone width without changing data.",
      "check": "Chromium command-palette-result-actions.spec.ts. Compare title, search and list bounds before and after scrolling. Check focus and scroll owner. Inspect captures at normal and enlarged text sizes.",
      "surfaces": [
        "desktop/long",
        "desktop/compact",
        "desktop/coarse",
        "phone/resized"
      ]
    },
    {
      "id": "phone",
      "ac": [
        "AC-TASKS-PALETTE-ACTIONS-001.8"
      ],
      "owner": "01-result-menu",
      "setup": "Pixel 5 with A and B. Use existing palette drawer and task picker.",
      "action": "Tap B in the palette. Open the picker and its task overflow. Navigate a branch and dismiss.",
      "expected": "Direct navigation and existing sheet remain usable. No desktop popover. Safe-area clearance, at least 44px targets and no page overflow.",
      "check": "Mobile Chrome mobile-command-panel-task-navigation.spec.ts and mobile-sidebar-task-actions.spec.ts. Inspect route, bounds and internal scrolling.",
      "surfaces": [
        "phone/results",
        "phone/actions"
      ]
    }
  ]
}
```

## Verification

Run the scenarios above from the repository root. Each entry defines its setup, action, observable outcome and check.
Highest risk is deleting A or C after choosing B. In `removal`, compare the request path, confirmed title and independent readback for all IDs. In `stale`, release an earlier response last.

Use the [UI review](../../../.agents/skills/qa/references/ui-review.md) on each named surface. Retain the report, action trace and captures privately.
Record focus, hit areas, clipping, simplicity and visual quality separately. Record the test revision and input and evidence hashes.
Use causal waits and independent readback for writes. Reconcile the inputs with the actual diff before recording results.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run components/command-panel-content-search.test.tsx components/command-panel-task-actions.test.tsx hooks/use-palette-task-actions.test.ts components/task-command-choices.test.tsx components/task-commands.test.tsx components/task/task-switcher-context-menu.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/command-panel.spec.ts tests/task/command-palette-result-actions.spec.ts tests/task/command-palette-task-actions.spec.ts tests/task/command-palette-archive.spec.ts tests/task/conversation-search.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-command-panel-task-navigation.spec.ts tests/task/mobile-sidebar-task-actions.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use `task/command-palette-result-actions.spec.ts` for Chromium result actions and `task/conversation-search.spec.ts` for session navigation. Use the existing test fixture and isolated disposable tasks.

## Files likely touched

Under `apps/web`, edit `components/command-panel*.tsx`, `components/task-command*.tsx` and the relevant single-row helpers in `components/task/`. Add `components/palette-task-actions.tsx` and `hooks/use-palette-task-actions.ts`. Extend the listed tests and add the hook and result-specific browser cases. Update `src/locales/*/task.json`.

## Dependencies

None.

## Risks

A partial task record can omit cleanup details. A closing palette can unmount its own confirmation or deliver Enter twice. Test an off-page target and a deferred form.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/palette-task-actions.md) and [design](../../specs/tasks/system-design/palette-task-actions.md), REQ-TASKS-PALETTE-ACTIONS-001.
Compare `TaskItemWithContextMenu` with `TaskCommandsForTask`. Use `useCommandChildren` for the navigation pattern and `TaskActionSheet` for the existing phone behavior.

## Results

```json
[
  {
    "id": "entry",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "Right-click and footer entry preserved the current route. Filtering started in Actions. Opening a conversation result selected its matched session.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/preview": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "A context click opens the actions from Commands.",
        "visual_verdict": "pass",
        "visual": "The panel identifies the result above the focused filter."
      },
      "desktop/tasks": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer and row lead to one menu.",
        "visual_verdict": "pass",
        "visual": "The result remains selected behind the panel. Dividers separate groups."
      },
      "desktop/conversation": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png",
        "simplicity_verdict": "pass",
        "simplicity": "Open task keeps the session from the search hit.",
        "visual_verdict": "pass",
        "visual": "The task title distinguishes the result from the conversation excerpt."
      },
      "desktop/footer": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer offers a visible alternative to right-click.",
        "visual_verdict": "pass",
        "visual": "The Actions label and key hint fit alongside the navigation hints."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/preview.png": "52856d2a3f09d38cf1577a38b93f6ef7a1b4e6a1d05de30cf4582da9379decac",
      "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e",
      "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png": "96cf0fc3db67d5563ca34efa41151206df9d6d6a64b1ec0a524307a08eaa3c35",
      "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"
    }
  },
  {
    "id": "inventory",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "The result builder covered grouped actions, archived and Office restrictions, disabled Duplicate and plugin changes. Browser checks covered active and archived results. Plugin removal used component tests.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/archived": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/archived.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only applicable choices appear for this archived task.",
        "visual_verdict": "pass",
        "visual": "Open task appears above the red Delete action."
      },
      "desktop/disabled": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "Duplicate has no active command.",
        "visual_verdict": "pass",
        "visual": "Muted text distinguishes Duplicate from Rename."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/archived.png": "681fbd33c93cdf9a1c18c83b289769c03b3bb371643a7c3cf863250b9b975e90",
      "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e"
    }
  },
  {
    "id": "navigate",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "Filtered Priority, entered an empty child search, returned to the parent filter and restored the selected task. Outside dismissal restored input focus.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/nested": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/nested.png",
        "simplicity_verdict": "pass",
        "simplicity": "Priority replaces the choices in place. Back returns to the filter.",
        "visual_verdict": "pass",
        "visual": "The parent label and back arrow fit above the options."
      },
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unmatched filter offers no action.",
        "visual_verdict": "pass",
        "visual": "The empty message fits below the unchanged field."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Escape restores the task query and selection.",
        "visual_verdict": "pass",
        "visual": "The selected task and the footer remain visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/nested.png": "bc91f3cac9ae83266bb03a95bbded7164b5d3e83ec5cff038c7ca322247dfacc",
      "~/.cache/kdev-control/runs/palette-1797551758071/empty.png": "37cfc5180240255fec61245070af8e56c668076fa4e3f3a41376e00c47065db2",
      "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"
    }
  },
  {
    "id": "execute",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "A priority change and rename affected the result only. A rejected move kept its instructions. Retrying advanced the result in a separate workflow while the source kept its original step.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/rename": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/rename.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rename hands focus to the selected title.",
        "visual_verdict": "pass",
        "visual": "The selection highlights the existing name inside the input."
      },
      "desktop/move-error": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "The rejected move keeps the draft for retry.",
        "visual_verdict": "pass",
        "visual": "The destination, instructions and enabled Move button fit in one dialog."
      },
      "desktop/updated": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/updated.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry closes the form and keeps the original task open.",
        "visual_verdict": "pass",
        "visual": "The sidebar still highlights the source. The earlier failure toast remains briefly visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/rename.png": "f200d08cc3813c43ceb186349507d625469572e3b73bf4f0f55850de2c56edf9",
      "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png": "86262602b254c24437ce921a687856ae65f48a24e19322a8e804a87306964cf0",
      "~/.cache/kdev-control/runs/palette-1797551758071/updated.png": "d8e608bd7bc537ff181bfff60ae30b1ad06d326dc1e93080d10f3fed491fd518"
    }
  },
  {
    "id": "removal",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "Delete named the target. Cancel preserved it. Confirmation sent the target ID and left the source unchanged. Archive rejection and retry preserved the current route.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/delete": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/delete.png",
        "simplicity_verdict": "pass",
        "simplicity": "The dialog names the intended task before deletion.",
        "visual_verdict": "pass",
        "visual": "Cleanup controls and Cancel remain separate from the destructive button."
      },
      "desktop/archive": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmation uses the updated task title.",
        "visual_verdict": "pass",
        "visual": "The session warning fits above the controls."
      },
      "desktop/removal-error": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected archive leaves the target available.",
        "visual_verdict": "pass",
        "visual": "Error feedback appears without obscuring the source selection."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/delete.png": "7d90796da90d13b31c6eff445a8355a4ef50692a6caef73c42bb329ac89dcaf1",
      "~/.cache/kdev-control/runs/palette-1797551758071/archive.png": "62adcf684832c3c5cbf8d5ac88206b00dd2cae58d3afb9d64b111c2533fa398a",
      "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png": "3aea3771066a2680f163933980fe0dd77476519fae9e009e5041552933dbee79"
    }
  },
  {
    "id": "stale",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "A late detail response was ignored after reopening. Loading and retry preserved the filter. Denial closed Actions. Renaming kept the session and result removal cleared the target.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "Typing works before the detail read finishes.",
        "visual_verdict": "pass",
        "visual": "The query stays above the status. No mutation appears."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry stays available even with an unrelated filter.",
        "visual_verdict": "pass",
        "visual": "The same input and status remain legible."
      },
      "desktop/invalidated": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png",
        "simplicity_verdict": "pass",
        "simplicity": "Access loss returns focus to the palette.",
        "visual_verdict": "pass",
        "visual": "The action panel is gone and the original query is visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/loading.png": "b065820f8ba7b4e4e7465fb1077b2be630f1e6f18f1a5cee33bd247cd1b65da6",
      "~/.cache/kdev-control/runs/palette-1797551758071/retry.png": "f26d67b2f922377c97addcf3a726666332a53ad14bbf10e1636d6d4cd17207dc",
      "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png": "5d952752b784e73aa2c2da0a208772f8ef3eacb56bde5f37a3d410c6f30f7d91"
    }
  },
  {
    "id": "layout",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "The list scrolled independently of search. The final row stayed reachable at the compact desktop size. Phone width dismissed Actions without clearing the task query.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/mobile.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/finaltouch.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/verified"
    ],
    "verdict": "pass",
    "review": {
      "desktop/long": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/long.png",
        "simplicity_verdict": "pass",
        "simplicity": "The title does not push search out of view.",
        "visual_verdict": "pass",
        "visual": "The title truncates beside the workflow name."
      },
      "desktop/compact": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/compact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The last action is reachable by scrolling only the list.",
        "visual_verdict": "pass",
        "visual": "At 768 by 520 the search field and Delete remain visible together."
      },
      "desktop/coarse": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop actions remain reachable by touch.",
        "visual_verdict": "pass",
        "visual": "Dark mode separates the panel from the list. The measured controls meet the touch target."
      },
      "phone/resized": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/resized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task query survives the switch to phone layout.",
        "visual_verdict": "pass",
        "visual": "At 767 pixels the drawer replaces the desktop panel and footer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/mobile.txt": "fa4c48cd44106b8943e41ac29a0371983362671672b748681efbaa646f765d2a",
      "~/.cache/kdev-control/runs/palette-1797551758071/finaltouch.txt": "d916c2e27def7e1613d75b9a4b134a40b718ef5aed44f5a3112a1b9dac28dd60",
      "~/.cache/kdev-control/runs/palette-1797551758071/verified": "371658910da500358f5e6832affaf024d3f045b283228df41e80fba21822adec",
      "~/.cache/kdev-control/runs/palette-1797551758071/long.png": "677bf7b824f45a815d66a807db86797f00f765acc141b636b6714ece861c9122",
      "~/.cache/kdev-control/runs/palette-1797551758071/compact.png": "1e079e6c607d4c85e5a38548082f22e4fbb44a1f3567b5b2ed6c9caae1d6509c",
      "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png": "77a59a1fa50609cae7c2090310d51c8a6da0c45ae2633b07e78f3ada31babdb0",
      "~/.cache/kdev-control/runs/palette-1797551758071/resized.png": "e0089509b8d257072fffcde60722e6a705871a5317c0fff69aeba2a2553f03e2"
    }
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9",
    "digest": "488987c5b1e3d15d64142279a30c7232c30bca6d785830b1a28e8a3c88cc7fa8",
    "observed": "Mobile Chrome retained direct navigation and the existing action sheet, including the nested picker and touch controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/mobile.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/finaltouch.txt",
      "~/.cache/kdev-control/runs/palette-1797551758071/verified"
    ],
    "verdict": "pass",
    "review": {
      "phone/results": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png",
        "simplicity_verdict": "pass",
        "simplicity": "A tap still opens the task directly.",
        "visual_verdict": "pass",
        "visual": "The long query scrolls within the input and the results fit the drawer."
      },
      "phone/actions": {
        "capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone picker still offers nested actions.",
        "visual_verdict": "pass",
        "visual": "The sheet contains the choices and close control within the viewport."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-1797551758071/lastunit": "f84a45aeb4d97330d22abcda43a18ce5b452e181075d17d3f443ea37760c87e3",
      "~/.cache/kdev-control/runs/palette-1797551758071/finished.txt": "ea7a4379a0745991460bca8fc150340b139f36b76d3d9b646ad85d67a2e668d7",
      "~/.cache/kdev-control/runs/palette-1797551758071/mobile.txt": "fa4c48cd44106b8943e41ac29a0371983362671672b748681efbaa646f765d2a",
      "~/.cache/kdev-control/runs/palette-1797551758071/finaltouch.txt": "d916c2e27def7e1613d75b9a4b134a40b718ef5aed44f5a3112a1b9dac28dd60",
      "~/.cache/kdev-control/runs/palette-1797551758071/verified": "371658910da500358f5e6832affaf024d3f045b283228df41e80fba21822adec",
      "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png": "7b0e06708cf34d769f43636f0a1fe633dbd0624ab8bfc1ba0dbd73c50673266e",
      "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png": "71934bd93c675ca6517340b73c97faab60eb73786f97c379356f488393f70ec6"
    }
  },
  {"id": "entry", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "Right-click and footer entry preserved the current route. Filtering started in Actions. Opening a conversation result selected its matched session.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt"], "verdict": "pass", "review": {"desktop/preview": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/preview.png", "simplicity_verdict": "pass", "simplicity": "A context click opens the actions from Commands.", "visual_verdict": "pass", "visual": "The panel identifies the result above the focused filter."}, "desktop/tasks": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png", "simplicity_verdict": "pass", "simplicity": "The footer and row lead to one menu.", "visual_verdict": "pass", "visual": "The result remains selected behind the panel. Dividers separate groups."}, "desktop/conversation": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png", "simplicity_verdict": "pass", "simplicity": "Open task keeps the session from the search hit.", "visual_verdict": "pass", "visual": "The task title distinguishes the result from the conversation excerpt."}, "desktop/footer": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png", "simplicity_verdict": "pass", "simplicity": "The footer offers a visible alternative to right-click.", "visual_verdict": "pass", "visual": "The Actions label and key hint fit alongside the navigation hints."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/preview.png": "52856d2a3f09d38cf1577a38b93f6ef7a1b4e6a1d05de30cf4582da9379decac", "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e", "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png": "96cf0fc3db67d5563ca34efa41151206df9d6d6a64b1ec0a524307a08eaa3c35", "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "inventory", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "The result now offers a valid parent in an unopened workflow. Selecting it saved the expected parent ID and preserved the original route. The submenu excluded the source workflow.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/nestred.md"], "verdict": "pass", "review": {"desktop/archived": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/archived.png", "simplicity_verdict": "pass", "simplicity": "Only applicable choices appear for this archived task.", "visual_verdict": "pass", "visual": "Open task appears above the red Delete action."}, "desktop/disabled": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png", "simplicity_verdict": "pass", "simplicity": "Duplicate has no active command.", "visual_verdict": "pass", "visual": "Muted text distinguishes Duplicate from Rename."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/nestred.md": "8f86bb190f28136ce2e1f2bf484cd74449e4b638c723a2e19553af7d0c37fae6", "~/.cache/kdev-control/runs/palette-1797551758071/archived.png": "681fbd33c93cdf9a1c18c83b289769c03b3bb371643a7c3cf863250b9b975e90", "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "navigate", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "Filtered Priority, entered an empty child search, returned to the parent filter and restored the selected task. Outside dismissal restored input focus. Back restored the exact scroll offset in a filtered list.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red"], "verdict": "pass", "review": {"desktop/nested": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/nested.png", "simplicity_verdict": "pass", "simplicity": "Priority replaces the choices in place. Back returns to the filter.", "visual_verdict": "pass", "visual": "The parent label and back arrow fit above the options."}, "desktop/empty": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/empty.png", "simplicity_verdict": "pass", "simplicity": "An unmatched filter offers no action.", "visual_verdict": "pass", "visual": "The empty message fits below the unchanged field."}, "desktop/restored": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png", "simplicity_verdict": "pass", "simplicity": "Escape restores the task query and selection.", "visual_verdict": "pass", "visual": "The selected task and the footer remain visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red": "1674bfef277fd684f4a598e05be6faa5b6dadb6689db15485d634f1c078b2163", "~/.cache/kdev-control/runs/palette-1797551758071/nested.png": "bc91f3cac9ae83266bb03a95bbded7164b5d3e83ec5cff038c7ca322247dfacc", "~/.cache/kdev-control/runs/palette-1797551758071/empty.png": "37cfc5180240255fec61245070af8e56c668076fa4e3f3a41376e00c47065db2", "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "execute", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "A priority change and rename affected the result only. A rejected move kept its instructions. Retrying advanced the result in a separate workflow while the source kept its original step.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt"], "verdict": "pass", "review": {"desktop/rename": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/rename.png", "simplicity_verdict": "pass", "simplicity": "Rename hands focus to the selected title.", "visual_verdict": "pass", "visual": "The selection highlights the existing name inside the input."}, "desktop/move-error": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png", "simplicity_verdict": "pass", "simplicity": "The rejected move keeps the draft for retry.", "visual_verdict": "pass", "visual": "The destination, instructions and enabled Move button fit in one dialog."}, "desktop/updated": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/updated.png", "simplicity_verdict": "pass", "simplicity": "Retry closes the form and keeps the original task open.", "visual_verdict": "pass", "visual": "The sidebar still highlights the source. The earlier failure toast remains briefly visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/rename.png": "f200d08cc3813c43ceb186349507d625469572e3b73bf4f0f55850de2c56edf9", "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png": "86262602b254c24437ce921a687856ae65f48a24e19322a8e804a87306964cf0", "~/.cache/kdev-control/runs/palette-1797551758071/updated.png": "d8e608bd7bc537ff181bfff60ae30b1ad06d326dc1e93080d10f3fed491fd518"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "removal", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "Delete named the target. Cancel preserved it. Confirmation sent the target ID and left the source unchanged. Archive rejection and retry preserved the current route. Cancelling Archive returned focus to the palette opener.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red"], "verdict": "pass", "review": {"desktop/delete": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/delete.png", "simplicity_verdict": "pass", "simplicity": "The dialog names the intended task before deletion.", "visual_verdict": "pass", "visual": "Cleanup controls and Cancel remain separate from the destructive button."}, "desktop/archive": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/archive.png", "simplicity_verdict": "pass", "simplicity": "The confirmation uses the updated task title.", "visual_verdict": "pass", "visual": "The session warning fits above the controls."}, "desktop/removal-error": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png", "simplicity_verdict": "pass", "simplicity": "A rejected archive leaves the target available.", "visual_verdict": "pass", "visual": "Error feedback appears without obscuring the source selection."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red": "1674bfef277fd684f4a598e05be6faa5b6dadb6689db15485d634f1c078b2163", "~/.cache/kdev-control/runs/palette-1797551758071/delete.png": "7d90796da90d13b31c6eff445a8355a4ef50692a6caef73c42bb329ac89dcaf1", "~/.cache/kdev-control/runs/palette-1797551758071/archive.png": "62adcf684832c3c5cbf8d5ac88206b00dd2cae58d3afb9d64b111c2533fa398a", "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png": "3aea3771066a2680f163933980fe0dd77476519fae9e009e5041552933dbee79"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "stale", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "Reopening Nest under cleared the earlier candidates. Failed reads supported retry. Stale task detail and access loss checks passed.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/reopen-red"], "verdict": "pass", "review": {"desktop/loading": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/loading.png", "simplicity_verdict": "pass", "simplicity": "Typing works before the detail read finishes.", "visual_verdict": "pass", "visual": "The query stays above the status. No mutation appears."}, "desktop/retry": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/retry.png", "simplicity_verdict": "pass", "simplicity": "Retry stays available even with an unrelated filter.", "visual_verdict": "pass", "visual": "The same input and status remain legible."}, "desktop/invalidated": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png", "simplicity_verdict": "pass", "simplicity": "Access loss returns focus to the palette.", "visual_verdict": "pass", "visual": "The action panel is gone and the original query is visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/reopen-red": "c3baf927db0a12e56d71218bd5a3f89b9baa017432621c02a17f3ffd4089fab7", "~/.cache/kdev-control/runs/palette-1797551758071/loading.png": "b065820f8ba7b4e4e7465fb1077b2be630f1e6f18f1a5cee33bd247cd1b65da6", "~/.cache/kdev-control/runs/palette-1797551758071/retry.png": "f26d67b2f922377c97addcf3a726666332a53ad14bbf10e1636d6d4cd17207dc", "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png": "5d952752b784e73aa2c2da0a208772f8ef3eacb56bde5f37a3d410c6f30f7d91"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "layout", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "The list scrolled independently of search. The final row stayed reachable at the compact desktop size. Phone width dismissed Actions without clearing the task query.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/finalmobile.txt", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red"], "verdict": "pass", "review": {"desktop/long": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/long.png", "simplicity_verdict": "pass", "simplicity": "The title does not push search out of view.", "visual_verdict": "pass", "visual": "The title truncates beside the workflow name."}, "desktop/compact": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/compact.png", "simplicity_verdict": "pass", "simplicity": "The last action is reachable by scrolling only the list.", "visual_verdict": "pass", "visual": "At 768 by 520 the search field and Delete remain visible together."}, "desktop/coarse": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png", "simplicity_verdict": "pass", "simplicity": "The desktop actions remain reachable by touch.", "visual_verdict": "pass", "visual": "Dark mode separates the panel from the list. The measured controls meet the touch target."}, "phone/resized": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/resized.png", "simplicity_verdict": "pass", "simplicity": "The task query survives the switch to phone layout.", "visual_verdict": "pass", "visual": "At 767 pixels the drawer replaces the desktop panel and footer."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/finalmobile.txt": "c1847f93d5fe7667deeb05bd82f4315028a64ba1fd8001c08da80046a70b5587", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red": "623aaa413f7fedb9680b3b77661ab4f0d9e2aae63264ad22d2a39dba213213c9", "~/.cache/kdev-control/runs/palette-1797551758071/long.png": "677bf7b824f45a815d66a807db86797f00f765acc141b636b6714ece861c9122", "~/.cache/kdev-control/runs/palette-1797551758071/compact.png": "1e079e6c607d4c85e5a38548082f22e4fbb44a1f3567b5b2ed6c9caae1d6509c", "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png": "77a59a1fa50609cae7c2090310d51c8a6da0c45ae2633b07e78f3ada31babdb0", "~/.cache/kdev-control/runs/palette-1797551758071/resized.png": "e0089509b8d257072fffcde60722e6a705871a5317c0fff69aeba2a2553f03e2"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "phone", "attempt": 2, "revision": "2f6aaf1c634038c5c865fef09664e8531a15b655", "digest": "86932bf73552d130c8ed76bd1cb3c1c67f3002fb3e6253aafa371953f4b65c9e", "observed": "Mobile Chrome retained direct navigation and the existing action sheet, including the nested picker and touch controls.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/finalcheck", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/finalmobile.txt", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red"], "verdict": "pass", "review": {"phone/results": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png", "simplicity_verdict": "pass", "simplicity": "A tap still opens the task directly.", "visual_verdict": "pass", "visual": "The long query scrolls within the input and the results fit the drawer."}, "phone/actions": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png", "simplicity_verdict": "pass", "simplicity": "The phone picker still offers nested actions.", "visual_verdict": "pass", "visual": "The sheet contains the choices and close control within the viewport."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/finalcheck": "0a6f1575b444d01435b09d297b0af2cccad205926fa22150e6d6a62afe688a4f", "~/.cache/kdev-control/runs/palette-1797551758071/finale2e.txt": "ad13db0339be62254d1c2dd5831e6c341e68467a2084bad1d4c83bed0f0e1191", "~/.cache/kdev-control/runs/palette-1797551758071/finalmobile.txt": "c1847f93d5fe7667deeb05bd82f4315028a64ba1fd8001c08da80046a70b5587", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red": "623aaa413f7fedb9680b3b77661ab4f0d9e2aae63264ad22d2a39dba213213c9", "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png": "7b0e06708cf34d769f43636f0a1fe633dbd0624ab8bfc1ba0dbd73c50673266e", "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png": "71934bd93c675ca6517340b73c97faab60eb73786f97c379356f488393f70ec6"}, "resolution": "Reran desktop tests and focused unit checks after fixing nesting, focus and scroll restoration. Rechecked phone navigation and touch targets."},
  {"id": "entry", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "Right-click and footer entry preserved the current route. Filtering started in Actions. Opening a conversation result selected its matched session.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint"], "verdict": "pass", "review": {"desktop/preview": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/preview.png", "simplicity_verdict": "pass", "simplicity": "A context click opens the actions from Commands.", "visual_verdict": "pass", "visual": "The panel identifies the result above the focused filter."}, "desktop/tasks": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png", "simplicity_verdict": "pass", "simplicity": "The footer and row lead to one menu.", "visual_verdict": "pass", "visual": "The result remains selected behind the panel. Dividers separate groups."}, "desktop/conversation": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png", "simplicity_verdict": "pass", "simplicity": "Open task keeps the session from the search hit.", "visual_verdict": "pass", "visual": "The task title distinguishes the result from the conversation excerpt."}, "desktop/footer": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png", "simplicity_verdict": "pass", "simplicity": "The footer offers a visible alternative to right-click.", "visual_verdict": "pass", "visual": "The Actions label and key hint fit alongside the navigation hints."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/preview.png": "52856d2a3f09d38cf1577a38b93f6ef7a1b4e6a1d05de30cf4582da9379decac", "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e", "~/.cache/kdev-control/runs/palette-1797551758071/conversation.png": "96cf0fc3db67d5563ca34efa41151206df9d6d6a64b1ec0a524307a08eaa3c35", "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "inventory", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "The result now offers a valid parent in an unopened workflow. Selecting it saved the expected parent ID and preserved the original route. The submenu excluded the source workflow.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/nestred.md"], "verdict": "pass", "review": {"desktop/archived": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/archived.png", "simplicity_verdict": "pass", "simplicity": "Only applicable choices appear for this archived task.", "visual_verdict": "pass", "visual": "Open task appears above the red Delete action."}, "desktop/disabled": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/menu.png", "simplicity_verdict": "pass", "simplicity": "Duplicate has no active command.", "visual_verdict": "pass", "visual": "Muted text distinguishes Duplicate from Rename."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/nestred.md": "8f86bb190f28136ce2e1f2bf484cd74449e4b638c723a2e19553af7d0c37fae6", "~/.cache/kdev-control/runs/palette-1797551758071/archived.png": "681fbd33c93cdf9a1c18c83b289769c03b3bb371643a7c3cf863250b9b975e90", "~/.cache/kdev-control/runs/palette-1797551758071/menu.png": "dcc44fdec55d81075826e83e9fb01269bd17819d48544a64a83228426c20dd7e"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "navigate", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "Filtered Priority, entered an empty child search, returned to the parent filter and restored the selected task. Outside dismissal restored input focus. Back restored the exact scroll offset in a filtered list.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red"], "verdict": "pass", "review": {"desktop/nested": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/nested.png", "simplicity_verdict": "pass", "simplicity": "Priority replaces the choices in place. Back returns to the filter.", "visual_verdict": "pass", "visual": "The parent label and back arrow fit above the options."}, "desktop/empty": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/empty.png", "simplicity_verdict": "pass", "simplicity": "An unmatched filter offers no action.", "visual_verdict": "pass", "visual": "The empty message fits below the unchanged field."}, "desktop/restored": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/restored.png", "simplicity_verdict": "pass", "simplicity": "Escape restores the task query and selection.", "visual_verdict": "pass", "visual": "The selected task and the footer remain visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red": "1674bfef277fd684f4a598e05be6faa5b6dadb6689db15485d634f1c078b2163", "~/.cache/kdev-control/runs/palette-1797551758071/nested.png": "bc91f3cac9ae83266bb03a95bbded7164b5d3e83ec5cff038c7ca322247dfacc", "~/.cache/kdev-control/runs/palette-1797551758071/empty.png": "37cfc5180240255fec61245070af8e56c668076fa4e3f3a41376e00c47065db2", "~/.cache/kdev-control/runs/palette-1797551758071/restored.png": "0a64a0e016c7107c9fbfe95fbe984b4d16a9665e4e57c04b4a493d957e9d7ffb"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "execute", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "A priority change and rename affected the result only. A rejected move kept its instructions. Retrying advanced the result in a separate workflow while the source kept its original step.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint"], "verdict": "pass", "review": {"desktop/rename": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/rename.png", "simplicity_verdict": "pass", "simplicity": "Rename hands focus to the selected title.", "visual_verdict": "pass", "visual": "The selection highlights the existing name inside the input."}, "desktop/move-error": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png", "simplicity_verdict": "pass", "simplicity": "The rejected move keeps the draft for retry.", "visual_verdict": "pass", "visual": "The destination, instructions and enabled Move button fit in one dialog."}, "desktop/updated": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/updated.png", "simplicity_verdict": "pass", "simplicity": "Retry closes the form and keeps the original task open.", "visual_verdict": "pass", "visual": "The sidebar still highlights the source. The earlier failure toast remains briefly visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/rename.png": "f200d08cc3813c43ceb186349507d625469572e3b73bf4f0f55850de2c56edf9", "~/.cache/kdev-control/runs/palette-1797551758071/move-error.png": "86262602b254c24437ce921a687856ae65f48a24e19322a8e804a87306964cf0", "~/.cache/kdev-control/runs/palette-1797551758071/updated.png": "d8e608bd7bc537ff181bfff60ae30b1ad06d326dc1e93080d10f3fed491fd518"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "removal", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "Delete named the target. Cancel preserved it. Confirmation sent the target ID and left the source unchanged. Archive rejection and retry preserved the current route. Cancelling Archive returned focus to the palette opener.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red"], "verdict": "pass", "review": {"desktop/delete": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/delete.png", "simplicity_verdict": "pass", "simplicity": "The dialog names the intended task before deletion.", "visual_verdict": "pass", "visual": "Cleanup controls and Cancel remain separate from the destructive button."}, "desktop/archive": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/archive.png", "simplicity_verdict": "pass", "simplicity": "The confirmation uses the updated task title.", "visual_verdict": "pass", "visual": "The session warning fits above the controls."}, "desktop/removal-error": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png", "simplicity_verdict": "pass", "simplicity": "A rejected archive leaves the target available.", "visual_verdict": "pass", "visual": "Error feedback appears without obscuring the source selection."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/focus-red": "1674bfef277fd684f4a598e05be6faa5b6dadb6689db15485d634f1c078b2163", "~/.cache/kdev-control/runs/palette-1797551758071/delete.png": "7d90796da90d13b31c6eff445a8355a4ef50692a6caef73c42bb329ac89dcaf1", "~/.cache/kdev-control/runs/palette-1797551758071/archive.png": "62adcf684832c3c5cbf8d5ac88206b00dd2cae58d3afb9d64b111c2533fa398a", "~/.cache/kdev-control/runs/palette-1797551758071/removal-error.png": "3aea3771066a2680f163933980fe0dd77476519fae9e009e5041552933dbee79"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "stale", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "Reopening Nest under cleared the earlier candidates. Failed reads supported retry. Stale task detail and access loss checks passed.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/reopen-red"], "verdict": "pass", "review": {"desktop/loading": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/loading.png", "simplicity_verdict": "pass", "simplicity": "Typing works before the detail read finishes.", "visual_verdict": "pass", "visual": "The query stays above the status. No mutation appears."}, "desktop/retry": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/retry.png", "simplicity_verdict": "pass", "simplicity": "Retry stays available even with an unrelated filter.", "visual_verdict": "pass", "visual": "The same input and status remain legible."}, "desktop/invalidated": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png", "simplicity_verdict": "pass", "simplicity": "Access loss returns focus to the palette.", "visual_verdict": "pass", "visual": "The action panel is gone and the original query is visible."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/reopen-red": "c3baf927db0a12e56d71218bd5a3f89b9baa017432621c02a17f3ffd4089fab7", "~/.cache/kdev-control/runs/palette-1797551758071/loading.png": "b065820f8ba7b4e4e7465fb1077b2be630f1e6f18f1a5cee33bd247cd1b65da6", "~/.cache/kdev-control/runs/palette-1797551758071/retry.png": "f26d67b2f922377c97addcf3a726666332a53ad14bbf10e1636d6d4cd17207dc", "~/.cache/kdev-control/runs/palette-1797551758071/invalidated.png": "5d952752b784e73aa2c2da0a208772f8ef3eacb56bde5f37a3d410c6f30f7d91"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "layout", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "The list scrolled independently of search. The final row stayed reachable at the compact desktop size. Phone width dismissed Actions without clearing the task query.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/mergedmobile.txt", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red"], "verdict": "pass", "review": {"desktop/long": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/long.png", "simplicity_verdict": "pass", "simplicity": "The title does not push search out of view.", "visual_verdict": "pass", "visual": "The title truncates beside the workflow name."}, "desktop/compact": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/compact.png", "simplicity_verdict": "pass", "simplicity": "The last action is reachable by scrolling only the list.", "visual_verdict": "pass", "visual": "At 768 by 520 the search field and Delete remain visible together."}, "desktop/coarse": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png", "simplicity_verdict": "pass", "simplicity": "The desktop actions remain reachable by touch.", "visual_verdict": "pass", "visual": "Dark mode separates the panel from the list. The measured controls meet the touch target."}, "phone/resized": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/resized.png", "simplicity_verdict": "pass", "simplicity": "The task query survives the switch to phone layout.", "visual_verdict": "pass", "visual": "At 767 pixels the drawer replaces the desktop panel and footer."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/mergedmobile.txt": "44777723c0a519569a62f7fb2704e4b9df99d0f138be66ae019556aefc1fc73f", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red": "623aaa413f7fedb9680b3b77661ab4f0d9e2aae63264ad22d2a39dba213213c9", "~/.cache/kdev-control/runs/palette-1797551758071/long.png": "677bf7b824f45a815d66a807db86797f00f765acc141b636b6714ece861c9122", "~/.cache/kdev-control/runs/palette-1797551758071/compact.png": "1e079e6c607d4c85e5a38548082f22e4fbb44a1f3567b5b2ed6c9caae1d6509c", "~/.cache/kdev-control/runs/palette-1797551758071/coarse.png": "77a59a1fa50609cae7c2090310d51c8a6da0c45ae2633b07e78f3ada31babdb0", "~/.cache/kdev-control/runs/palette-1797551758071/resized.png": "e0089509b8d257072fffcde60722e6a705871a5317c0fff69aeba2a2553f03e2"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."},
  {"id": "phone", "attempt": 3, "revision": "91b8ea8915302f5fef3bf5132ee5afaf59eddae9", "digest": "4ff1c10257b5bdca35152ff1e976cccb65034b7e9e1e9711461ae85b9d5b7480", "observed": "Mobile Chrome retained direct navigation and the existing action sheet, including the nested picker and touch controls.", "evidence": ["~/.cache/kdev-control/runs/palette-1797551758071/webmerged", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt", "~/.cache/kdev-control/runs/palette-1797551758071/weblint", "~/.cache/kdev-control/runs/palette-1797551758071/mergedmobile.txt", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red"], "verdict": "pass", "review": {"phone/results": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png", "simplicity_verdict": "pass", "simplicity": "A tap still opens the task directly.", "visual_verdict": "pass", "visual": "The long query scrolls within the input and the results fit the drawer."}, "phone/actions": {"capture": "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png", "simplicity_verdict": "pass", "simplicity": "The phone picker still offers nested actions.", "visual_verdict": "pass", "visual": "The sheet contains the choices and close control within the viewport."}}, "sha256": {"~/.cache/kdev-control/runs/palette-1797551758071/webmerged": "e06121f691d7715aa9a6f996f51919e711ac6ae248301a2e36784e6ad3007db6", "~/.cache/kdev-control/runs/palette-1797551758071/mergede2e.txt": "083d154aa9caef21f6ce2156bd63e22cde57773b3c45b2ddac18d388d6f110dc", "~/.cache/kdev-control/runs/palette-1797551758071/weblint": "4cbf1d612dbbc773a536a45360db12e5f56136269c783547f3a857ce51e281c7", "~/.cache/kdev-control/runs/palette-1797551758071/mergedmobile.txt": "44777723c0a519569a62f7fb2704e4b9df99d0f138be66ae019556aefc1fc73f", "~/.cache/kdev-control/runs/palette-1797551758071/mobile-red": "623aaa413f7fedb9680b3b77661ab4f0d9e2aae63264ad22d2a39dba213213c9", "~/.cache/kdev-control/runs/palette-1797551758071/phone-results.png": "7b0e06708cf34d769f43636f0a1fe633dbd0624ab8bfc1ba0dbd73c50673266e", "~/.cache/kdev-control/runs/palette-1797551758071/phone-actions.png": "71934bd93c675ca6517340b73c97faab60eb73786f97c379356f488393f70ec6"}, "resolution": "Rechecked the palette and its shortcut after integration with the latest command panel and locale changes. The workflow fixture affects only startup tests."}
]
```
