---
id: "01-phone-actions"
specification_version: 1
title: "Compact phone actions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CONTROL-SIZING-001
acceptance_criteria:
  - AC-UI-CONTROL-SIZING-001.4
  - AC-UI-CONTROL-SIZING-001.7
  - AC-UI-CONTROL-SIZING-001.8
  - AC-UI-CONTROL-SIZING-001.11
  - AC-UI-CONTROL-SIZING-001.12
  - AC-UI-CONTROL-SIZING-001.13
  - AC-UI-CONTROL-SIZING-001.14
system_design:
  - ../../specs/ui/system-design/control-sizing.md
---

# Task 01: Compact phone actions

## Summary

Apply the shared phone button treatment to routine actions. Recover vertical
space in workspace Automations and verify the adjacent mobile journeys.

## In scope

Use the shared Button, slim the list header and expose secondary actions
through the responsive menu. Extend existing browser tests.

## Out of scope

Keep the existing field and specialized navigation geometry, desktop commands,
business logic, permissions and data contracts.

## Acceptance

- Render the specified visible and active dimensions without target overlap.
- Recover space above the first rule and preserve create, export and import.
- Keep desktop keyboard access and phone confirmations intact.

## ASCII UI preview

See the [combined preview](plan.md#ascii-ui-preview).


Workspace settings, Automations list. The header scrolls with the list.
The overflow menu owns its own scrolling and clears the safe area.

```text
Desktop unchanged
Automations        [Export] [Import YAML] [+ New Automation]

Phone before at 320px
Automations
      [Export] [Import YAML]
          [+ New Automation]

Phone proposed
Automations
[+ New Automation] [...]
------------------------
Daily issue triage

Phone overflow open
[ Export      ]
[ Import YAML ]

Office Tasks below search, 320px before
[List] [Board] | [Nest] [Filter] [Sort]
[Group]

Office Tasks proposed, icons shown by name
[List][Board][Nest][Filter][Sort][Group]

Phone routine actions, existing positions
Kanban       [Select tasks]
Office       [+ New Task]  Show system tasks
Task         [Done]              [Share]
Tasks sheet              [Chat] [+ New]
Automation row     Rule name    [On] [...]
                   Trigger and last run
Save bar           Required field message
                           [Reset] [Save]
```

For AC-UI-CONTROL-SIZING-001.14, hide the phone separator and remove
extra column gaps. Keep all six icons within the row at 320, 360 and 390px.
Verify active filter badges and the reduced board control set.

For AC-UI-CONTROL-SIZING-001.13, the fixed Tasks sheet header keeps Chat
and New aligned at 36px inside separate 44px targets. Check the visible
edges with and without Chat activity.

For AC-UI-CONTROL-SIZING-001.11 and .12 the visible primary action, adjacent
menu and single line at 320px, 360px and 390px are required.
Keep both commands content-sized and aligned within the page insets. Apply the same face to MobileSelectionToggle, Office New Task and the
task workflow step action. Remove the extra py-1 around MobileSelectionToggle.
Also keep settings validation above the actions when invalid, with no
duplicate dirty status. Place the bar in flow on phones. Show compact
automation rows with a separate switch and action menu. Collapse ancestors
before losing the current breadcrumb. Reclaim the Kanban selection row
by putting its entry in the existing header. Preserve direct cancellation. The sample data and alignment
are illustrative. Measure the 36px face, 44px target and space to first row.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/ui/src/button.tsx",
    "apps/packages/ui/src/control-sizing.tsx",
    "apps/web/components/automations/automations-list-page.tsx",
    "apps/web/components/automations/automations-export-button.tsx",
    "apps/web/components/automations/managed-automation-import-dialog.tsx",
    "apps/web/e2e/tests/layout/mobile-navigation-hierarchy.spec.ts",
    "apps/web/e2e/tests/settings/mobile-automations-settings.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-settings-tabs.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-kanban.spec.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/tests/kanban/cross-workflow-task-move.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-kanban-topbar.spec.ts",
    "apps/web/e2e/tests/office/mobile-office-navigation.spec.ts",
    "apps/web/e2e/tests/office/mobile-tasks.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-navigation-responsiveness.spec.ts",
    "apps/web/e2e/tests/plugins/managed-automation.spec.ts",
    "apps/web/e2e/tests/layout/navigation-hierarchy.spec.ts",
    "apps/web/components/kanban-board.tsx",
    "apps/web/app/office/tasks/tasks-toolbar.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/e2e/tests/kanban/mobile-task-multi-select-workflow.spec.ts",
    "apps/web/e2e/tests/office/mobile-new-task-dialog.spec.ts",
    "apps/web/components/task/mobile/quick-chat-sheet-button.tsx",
    "apps/web/components/task/mobile/session-task-switcher-sheet.tsx",
    "apps/web/e2e/tests/chat/mobile-quick-chat-entry.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-idle-dot.spec.ts",
    "apps/web/e2e/tests/office/mobile-office-task-filters.spec.ts",
    "apps/web/app/office/tasks/task-filters.tsx",
    "apps/web/app/office/tasks/task-sort.tsx",
    "apps/web/app/office/tasks/task-group.tsx",
    "apps/web/app/globals.css",
    "apps/web/components/page-topbar.tsx",
    "apps/web/components/automations/automations-table.tsx",
    "apps/web/components/settings/settings-floating-save.tsx",
    "apps/web/components/task/workflow-move-proceed-button.tsx",
    ".agents/skills/mobile-parity/SKILL.md",
    ".agents/skills/mobile-parity/references/control-sizing.md",
    ".agents/skills/mobile-parity/references/kandev-mobile-ui-language.md",
    "DESIGN.md",
    "apps/web/UI-COMPONENTS.md",
    "apps/web/components/settings/settings-layout-client.tsx",
    "docs/specs/ui/requirements/control-sizing.md",
    "docs/specs/ui/system-design/control-sizing.md",
    "apps/web/e2e/helpers/control-sizing.ts",
    "apps/web/e2e/helpers/ssh-navigation.ts",
    "apps/web/e2e/tests/auth/automation-credentials-helpers.ts",
    "apps/web/e2e/tests/mobile-automations-export.spec.ts",
    "apps/web/e2e/tests/settings/mobile-general-settings.spec.ts"
  ],
  "scenarios": [
    {
      "id": "geometry",
      "ac": [
        "AC-UI-CONTROL-SIZING-001.4",
        "AC-UI-CONTROL-SIZING-001.7",
        "AC-UI-CONTROL-SIZING-001.11",
        "AC-UI-CONTROL-SIZING-001.12"
      ],
      "owner": "01-phone-actions",
      "setup": "Seed Daily issue triage at 320, 360 and 390px",
      "action": "Open workspace Automations and measure both actions and first row",
      "expected": "36px faces with centers aligned within 1px in one 44px row inside the header, 12px separator gaps, no horizontal overflow. Enlarged and translated labels wrap safely. A blank editor shows one readable warning clear of the last field. Row menu and switch remain visible.",
      "check": "mobile-navigation-hierarchy screenshots and bounding boxes",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "transfer",
      "ac": [
        "AC-UI-CONTROL-SIZING-001.8",
        "AC-UI-CONTROL-SIZING-001.12"
      ],
      "owner": "01-phone-actions",
      "setup": "Open phone Automations with a saved rule",
      "action": "Tap opposite edges of adjacent buttons, return from creation, open Import YAML, cancel and export",
      "expected": "One action per tap, importer remains open until dismissed, focus returns, one ZIP downloads. Failed export permits retry.",
      "check": "mobile-navigation-hierarchy taps, focus, download and failed request assertions",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "compatibility",
      "ac": [
        "AC-UI-CONTROL-SIZING-001.4",
        "AC-UI-CONTROL-SIZING-001.8",
        "AC-UI-CONTROL-SIZING-001.11"
      ],
      "owner": "01-phone-actions",
      "setup": "Use seeded settings, Kanban, Office and task pages",
      "action": "Navigate menus and task picker, cancel deletion. Compare 767 and 768px fine pointers and 900px touch.",
      "expected": "No clipped targets, dialog actions remain at least 44px on touch. Desktop exposes all three 28px commands. Select tasks, New Task and the step action each show 36px faces inside 44px targets at 390px. Selection, creation and step movement still work.",
      "check": "Run both projects below and capture before and after at the boundary",
      "surfaces": [
        "desktop",
        "phone",
        "tablet"
      ]
    },
    {
      "id": "sheet-buttons",
      "ac": [
        "AC-UI-CONTROL-SIZING-001.13"
      ],
      "owner": "01-phone-actions",
      "setup": "Open the Tasks sheet at 320px and 390px with a workspace selected",
      "action": "Compare both button faces with and without Chat activity and tap each separately",
      "expected": "Both outlines align within 1px at 36px high. Separate targets at least 44px square open the correct destinations.",
      "check": "Extend mobile-quick-chat-entry and mobile-quick-chat-idle-dot with bounds and screenshots",
      "surfaces": [
        "phone"
      ]
    },
    {
      "id": "office-icons",
      "ac": [
        "AC-UI-CONTROL-SIZING-001.14"
      ],
      "owner": "01-phone-actions",
      "setup": "Open Office Tasks list at 320, 360 and 390px",
      "action": "Measure all six controls, filter, sort, group and switch to board and back",
      "expected": "Six independent 44px targets fit on one line inside the toolbar in list mode, including with active filters. Board hides list-only actions.",
      "check": "Extend mobile-office-task-filters with row bounds, activation checks and screenshots",
      "surfaces": [
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the scenario checks in order. Extend the existing three-button assertion
in mobile-navigation-hierarchy to follow the menu. The highest risk is a
dialog disappearing with its menu. Capture the open dialog after the menu
closes and verify focus after cancellation. Save screenshots and bounds for
geometry and compatibility, and the download and retry assertions for transfer.

```bash
cd apps/web
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-navigation-hierarchy.spec.ts tests/settings/mobile-automations-settings.spec.ts tests/settings/mobile-workspace-settings-tabs.spec.ts tests/kanban/mobile-kanban.spec.ts tests/kanban/mobile-kanban-topbar.spec.ts tests/office/mobile-office-navigation.spec.ts tests/office/mobile-tasks.spec.ts tests/office/mobile-office-task-filters.spec.ts tests/task/mobile-task-navigation-responsiveness.spec.ts tests/kanban/mobile-task-multi-select-workflow.spec.ts tests/office/mobile-new-task-dialog.spec.ts tests/chat/mobile-quick-chat-entry.spec.ts tests/chat/mobile-quick-chat-idle-dot.spec.ts
pnpm e2e:run --host --shards 1 --project chromium tests/plugins/managed-automation.spec.ts tests/layout/navigation-hierarchy.spec.ts
```

## Files likely touched

- `apps/packages/ui/src/button.tsx`
- `apps/packages/ui/src/control-sizing.tsx`
- `apps/web/components/automations/automations-list-page.tsx`
- `apps/web/components/automations/automations-export-button.tsx`
- `apps/web/components/automations/managed-automation-import-dialog.tsx`
- `apps/web/e2e/tests/layout/mobile-navigation-hierarchy.spec.ts`

## Dependencies

None.

## Risks

A 44px minimum can override a smaller height. Inspect the painted surface
and the native button independently, including disabled states.

## Parallelism

Sequential.

## Inputs

Use the scenario files above and the Phone action rows design section.

## Results

```json
[
  {
    "id": "geometry",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "observed": "The phone validation status occupied a narrow column.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-red.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "geometry",
    "attempt": 2,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "resolution": "The editor presents one validation message above the actions.",
    "observed": "The first rule moved from y=434 to y=358 at 320px. The button occupies 44px with a 36px face at all three phone widths.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/desk1.log",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-table320.json",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-settings320.png"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-editor320.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor presents one validation message above the actions.",
        "visual_verdict": "pass",
        "visual": "The final field scrolls in the space above the bar."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/desk1.log": "8624bdaca664ef238f7d1797be23060856dca2709b5f940554a5fc24d22752f6",
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log": "0a83753a72702917f1d4fbaf2f388fc1ce86c1cbefba21b98d7acdfb09876fed",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-table320.json": "a3709842b21f34d22b892bde09dff936afacf26c77826a3c6f0ed3e5e0477a00",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-settings320.png": "2f2768c197774f569ede5359d3d25b26a16dcd7bcb4a930e3334357f4122fc70",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-editor320.png": "0bb88343ee615b73cc8eeea70f4bdcb10a1f633e874eae6cb5b2dc5ccdf56708"
    }
  },
  {
    "id": "transfer",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "observed": "Import opened, dismissed and returned focus. ZIP download succeeded.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-transfer.png",
        "simplicity_verdict": "pass",
        "simplicity": "New Automation stays visible while transfer commands use one menu.",
        "visual_verdict": "pass",
        "visual": "The menu fits the screen and labels both operations."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run3.log": "a336e6dac2f0b89a2758fd3e5cf5f150985e12c016539ec73da25c1765515db9",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log": "1159e82de1b19e9db81b13704230c5092da62f8837ddb416279c50289725bf6c",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-transfer.png": "b012dc02100eed08fe04303d7c5fb6d5974c917f835814d07ffeb6e34dd9a4a8"
    }
  },
  {
    "id": "compatibility",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "observed": "Verified the 767px and 768px transition, 900px touch, bulk move, Office creation and deletion cancellation.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log",
      "~/.cache/kdev-control/runs/mobile-action-density/desk1.log",
      "~/.cache/kdev-control/runs/mobile-action-density/desk3.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-list1240.png",
        "simplicity_verdict": "pass",
        "simplicity": "Transfer actions stay visible.",
        "visual_verdict": "pass",
        "visual": "Three compact commands share a baseline."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-kanban.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selection is available directly in the header.",
        "visual_verdict": "pass",
        "visual": "Workflow navigation and cards fit below the header."
      },
      "tablet": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The tablet retains direct commands.",
        "visual_verdict": "pass",
        "visual": "The header leaves space for touch targets."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log": "0a83753a72702917f1d4fbaf2f388fc1ce86c1cbefba21b98d7acdfb09876fed",
      "~/.cache/kdev-control/runs/mobile-action-density/desk1.log": "8624bdaca664ef238f7d1797be23060856dca2709b5f940554a5fc24d22752f6",
      "~/.cache/kdev-control/runs/mobile-action-density/desk3.log": "73f2afd3c56edf071bfc2aa75f65b684ba27600aa5bb8e07385e513ae719e885",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-list1240.png": "252ec3258c61a2bef2dbadf57f3553a0f62e68d92571e33e5082a24d4327fb30",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-kanban.png": "341bf8878bc496adc0dfa00cc18f0d82b9d87b6079d9f0224dfe536f3f75fd44",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-tablet.png": "dbe5bd0d356437c077d9f151d50106971d148143e2de799060fccc505650fcc0"
    }
  },
  {
    "id": "sheet-buttons",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "observed": "Chat was shorter than New.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-red.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "sheet-buttons",
    "attempt": 2,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "resolution": "Either action takes one tap.",
    "observed": "Chat and New both measure 44px. Quick Chat opens from the picker and its activity updates.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "Either action takes one tap.",
        "visual_verdict": "pass",
        "visual": "Matching outlines align with the title."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log": "0a83753a72702917f1d4fbaf2f388fc1ce86c1cbefba21b98d7acdfb09876fed",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-picker.png": "0000563ba5b8cb477287347f7a06196dd77f2ec9674463294cbb80f7661ad38b"
    }
  },
  {
    "id": "office-icons",
    "attempt": 1,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "observed": "Group by wrapped below Board.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-red.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "office-icons",
    "attempt": 2,
    "revision": "5d5d9dd752ca8ab07897aee44d6ac50215288cc9",
    "digest": "76789773fb18d372f7022a9df3340dc0282d52d478b518567b4b5bea6df585b8",
    "resolution": "Each view or filter action is directly accessible.",
    "observed": "At 320px the sixth control shares the board control baseline. Grouping and persisted filters passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-office320.json",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log"
    ],
    "verdict": "pass",
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-office320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each view or filter action is directly accessible.",
        "visual_verdict": "pass",
        "visual": "Six distinct icons stay on one row below search."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/mob-run1.log": "0a83753a72702917f1d4fbaf2f388fc1ce86c1cbefba21b98d7acdfb09876fed",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-office320.json": "7ef6cf1374273810b45c6ae5077bc0a61eb3a22be9f636332241f70b0d85d090",
      "~/.cache/kdev-control/runs/mobile-action-density/cap4.log": "1159e82de1b19e9db81b13704230c5092da62f8837ddb416279c50289725bf6c",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-office320.png": "3adce3cc214bf541f7a93c921429e55b3e1d6158d5d0ce983114bbf898cc5fd9"
    }
  },
  {
    "id": "geometry",
    "attempt": 3,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "d0543c1da4b049788481c0511f8a635570b7b8398cfc4d0f845a601d0f6f5e66",
    "verdict": "pass",
    "resolution": "Give wrapping labels automatic height and reserve footer space inside Settings.",
    "observed": "Checked wrapping, save placement and edge taps next to the switch.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfmob.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-table320.json"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-editor320.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor presents one validation message above the actions.",
        "visual_verdict": "pass",
        "visual": "The final field scrolls in the space above the bar."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfmob.log": "24cb82da64944d09a56db823803f1373ce40959843a3cdee1d52f1a370f2f7af",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log": "71b670b2d3b6626864755aead38299ae856b073f11fc2585b625ac4ad96ada18",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log": "7aefea59fb55f1679f360793fc941708852993d80d26035ea2ee85a1be6c9a73",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-table320.json": "45e80c88cd9f84a9b3f546f8590150891bba101fbf59c9fc08087621dbd7b548",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-editor320.png": "d39ee9bd0dcd10e644c1ceaca13bba24e29be4ed4eb3e8fe05fd9c4ac3b9ed11"
    }
  },
  {
    "id": "transfer",
    "attempt": 2,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "d0543c1da4b049788481c0511f8a635570b7b8398cfc4d0f845a601d0f6f5e66",
    "verdict": "pass",
    "resolution": "Use the mobile transfer menu in the export journey.",
    "observed": "The download completed from the phone menu.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-transfer.png",
        "simplicity_verdict": "pass",
        "simplicity": "New Automation stays visible while transfer commands use one menu.",
        "visual_verdict": "pass",
        "visual": "The menu fits the screen and labels both operations."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfrerun.log": "7aefea59fb55f1679f360793fc941708852993d80d26035ea2ee85a1be6c9a73",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-transfer.png": "b012dc02100eed08fe04303d7c5fb6d5974c917f835814d07ffeb6e34dd9a4a8"
    }
  },
  {
    "id": "compatibility",
    "attempt": 2,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "d0543c1da4b049788481c0511f8a635570b7b8398cfc4d0f845a601d0f6f5e66",
    "verdict": "pass",
    "resolution": "Keep Office save placement independent from Settings.",
    "observed": "Office routing saved and the board and task controls remained accessible.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfmob.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfkan.log"
    ],
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/after-density-list1240.png",
        "simplicity_verdict": "pass",
        "simplicity": "Transfer actions stay visible.",
        "visual_verdict": "pass",
        "visual": "Three compact commands share a baseline."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-kanban.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selection is available directly in the header.",
        "visual_verdict": "pass",
        "visual": "Workflow navigation and cards fit below the header."
      },
      "tablet": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-tablet.png",
        "simplicity_verdict": "pass",
        "simplicity": "The tablet retains direct commands.",
        "visual_verdict": "pass",
        "visual": "The header leaves space for touch targets."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfmob.log": "24cb82da64944d09a56db823803f1373ce40959843a3cdee1d52f1a370f2f7af",
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfkan.log": "6e90f3e0c542fc45ee9385460a36378cc2a67dc6255e1ded537a53f38fed0a9e",
      "~/.cache/kdev-control/runs/mobile-action-density/after-density-list1240.png": "252ec3258c61a2bef2dbadf57f3553a0f62e68d92571e33e5082a24d4327fb30",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-kanban.png": "341bf8878bc496adc0dfa00cc18f0d82b9d87b6079d9f0224dfe536f3f75fd44",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-tablet.png": "dbe5bd0d356437c077d9f151d50106971d148143e2de799060fccc505650fcc0"
    }
  },
  {
    "id": "sheet-buttons",
    "attempt": 3,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "d0543c1da4b049788481c0511f8a635570b7b8398cfc4d0f845a601d0f6f5e66",
    "verdict": "pass",
    "resolution": "Measure both painted outlines independently of the touch boxes.",
    "observed": "The two 36px faces align within 44px targets.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "Either action takes one tap.",
        "visual_verdict": "pass",
        "visual": "Matching outlines align with the title."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfextra.log": "71b670b2d3b6626864755aead38299ae856b073f11fc2585b625ac4ad96ada18",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-picker.png": "ddb5d48bb21ba0fe3035a8a577715d889b2566e48aa5371ea0ada0bbbb1160ed"
    }
  },
  {
    "id": "office-icons",
    "attempt": 3,
    "revision": "a5cafd11b7a826c6df6bbc563fffd791bafa129a",
    "digest": "d0543c1da4b049788481c0511f8a635570b7b8398cfc4d0f845a601d0f6f5e66",
    "verdict": "pass",
    "resolution": "Recheck the shared control sizing on the task toolbar.",
    "observed": "All six controls fit at 320px and switching views restored grouping.",
    "evidence": [
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfcap.log",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-office320.json"
    ],
    "review": {
      "phone": {
        "capture": "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-office320.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each view or filter action is directly accessible.",
        "visual_verdict": "pass",
        "visual": "Six distinct icons stay on one row below search."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/mobile-action-density/review-mfcap.log": "49e428d54b3f6bfe3c97704985cb83dd5578a4da1805cec45938a9e7d0e4aab8",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-office320.json": "7ef6cf1374273810b45c6ae5077bc0a61eb3a22be9f636332241f70b0d85d090",
      "~/.cache/kdev-control/runs/mobile-action-density/review-after-density-office320.png": "3adce3cc214bf541f7a93c921429e55b3e1d6158d5d0ce983114bbf898cc5fd9"
    }
  }
]
```
