---
id: "01-compact-confirmation"
specification_version: 1
title: "Compact single-task confirmation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-CLEANUP-CONFIRMATION-001
system_design:
  - ../../specs/ui/system-design/confirmation-warning-hierarchy.md
acceptance_criteria:
  - AC-UI-TASK-CLEANUP-CONFIRMATION-001.16
  - AC-UI-TASK-CLEANUP-CONFIRMATION-001.17
---

# Task 01: Compact single-task confirmation

## Summary

Share the named heading and cleanup explanation across single-task hosts.
Bind the helper, confirmation label and submitted scope to one selection.

## In scope

Reuse the worktree predicate, localize the compact warning with Trans,
add accessible disclosure and reset per opening and target. Update affected
assertions and all catalogs. Keep other executor consequences visible.

## Out of scope

Changing bulk, delete, preference, cleanup or backend behavior.

## Acceptance

- Keyboard and touch toggles reveal both branch rules without submitting.
- Only a fresh eligible selection includes descendants. Verify both outcomes after reload.
- Existing alert, focus return and responsive hosts remain usable with long translations.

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

[Combined preview](plan.md#ascii-ui-preview) covers both listed acceptance criteria.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/task-archive-confirmation.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.tsx",
    "apps/web/components/task/task-cleanup-summary.ts",
    "apps/web/components/task/task-cleanup-consequences.tsx",
    "apps/web/components/task/task-archive-confirmation.test.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.test.tsx",
    "apps/web/components/task/task-cleanup-summary.test.ts",
    "apps/web/hooks/use-subtask-count.ts",
    "apps/web/components/confirmation/action-confirm-popover.tsx",
    "apps/web/components/confirmation/inline-confirm-actions.tsx",
    "apps/web/components/confirmation/mobile-action-confirmation.tsx",
    "apps/web/components/confirmation/mobile-confirmation-content.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/kanban/cascade-subtasks-toggle.spec.ts",
    "apps/web/e2e/tests/task/archive-confirmation-preference.spec.ts",
    "apps/web/e2e/tests/task/command-palette-archive.spec.ts",
    "apps/web/e2e/tests/kanban/mobile-card-archive-confirmation.spec.ts",
    "apps/web/e2e/tests/task/mobile-action-confirmations.spec.ts",
    "apps/web/e2e/tests/task/mobile-archive-task-redirect.spec.ts",
    "apps/web/e2e/tests/task/mobile-archive-confirmation-preference.spec.ts",
    "apps/web/e2e/tests/task/mobile-sidebar-task-actions.spec.ts",
    "apps/web/e2e/tests/task/mobile-command-palette-task-actions.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task/task-archive-content.tsx",
    "apps/web/components/task/chat/pr-archive-banners.test.tsx",
    "apps/web/e2e/tests/task/command-palette-result-actions.spec.ts",
    "apps/web/e2e/tests/task/sidebar-inline-archive-keyboard.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-sync-blockers.spec.ts",
    "docs/public/tasks-and-workflows.md",
    "apps/web/src/locales/en/tasks.json",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/tests/task/sidebar-action-keyboard-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "scope-reset",
      "ac": [
        "AC-UI-TASK-CLEANUP-CONFIRMATION-001.16",
        "AC-UI-TASK-CLEANUP-CONFIRMATION-001.17"
      ],
      "owner": "01-compact-confirmation",
      "setup": "Mock positive, delayed and failed classification and a confirm spy",
      "action": "Toggle details by Enter and Space, check cascade, dismiss, retarget and reopen, retry a failed lookup",
      "expected": "No accidental dispatch. Pending blocks confirmation, error and reset submit false, fresh explicit selection submits true once.",
      "check": "Vitest archive component suites including bypass and bulk controls",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "compact-copy",
      "ac": [
        "AC-UI-TASK-CLEANUP-CONFIRMATION-001.16"
      ],
      "owner": "01-compact-confirmation",
      "setup": "Long worktree title, active session and non-worktree control",
      "action": "Open from sidebar or card, expand and collapse, cancel, reopen",
      "expected": "One wrapped heading, visible loss and session warning, both branch rules on expansion only for worktrees, stable anchor and focus return",
      "check": "Managed Playwright and visual inspection of UI-01 and UI-02, tablet touch emulation and phone drawer",
      "surfaces": [
        "desktop/leaf",
        "desktop/expanded",
        "tablet/inline",
        "phone/expanded"
      ]
    },
    {
      "id": "recursive-choice",
      "ac": [
        "AC-UI-TASK-CLEANUP-CONFIRMATION-001.17"
      ],
      "owner": "01-compact-confirmation",
      "setup": "Two independent parent-child-grandchild trees with confirmation enabled",
      "action": "Cancel checked selection, reopen and submit unchecked for one tree. Check and confirm the other. Reload.",
      "expected": "Correct hint and button in each state. First tree retains both descendants, second has all three archived.",
      "check": "Managed Playwright, inspect UI-02 and UI-03 and verify archived status by independent task readback",
      "surfaces": [
        "desktop/unchecked",
        "desktop/checked",
        "phone/unchecked",
        "phone/checked"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run scope-reset first to catch accidental recursive archive after Cancel.
Then run compact-copy and recursive-choice on stable inputs. Compare captures
with the previews using the shared UI review at 1280x800, touch 900x1024
and 390x844. Inspect wrapping, focus, scroll, no horizontal overflow and
44px phone actions. Keep screenshots, task readbacks and test output privately
under ~/.cache/kdev-control/runs/ and record paths and results per scenario.
Extend existing cases and audit stale exact-name selectors before running.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=1 pnpm exec vitest run components/task/chat/pr-archive-banners.test.tsx components/task/task-archive-confirmation.test.tsx components/task/task-archive-confirm-dialog.test.tsx components/task/task-cleanup-summary.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/task-archive-content.tsx components/task/chat/pr-archive-banners.test.tsx components/task/task-archive-confirm-dialog.test.tsx components/task/task-archive-confirm-dialog.tsx components/task/task-archive-confirmation.test.tsx components/task/task-archive-confirmation.tsx e2e/tests/kanban/cascade-subtasks-toggle.spec.ts e2e/tests/kanban/mobile-card-archive-confirmation.spec.ts e2e/tests/task/archive-confirmation-preference.spec.ts e2e/tests/task/command-palette-result-actions.spec.ts e2e/tests/task/mobile-action-confirmations.spec.ts e2e/tests/task/mobile-archive-confirmation-preference.spec.ts e2e/tests/task/mobile-archive-task-redirect.spec.ts e2e/tests/task/mobile-command-palette-task-actions.spec.ts e2e/tests/task/mobile-sidebar-task-actions.spec.ts e2e/tests/task/sidebar-inline-archive-keyboard.spec.ts e2e/tests/workflow/workflow-sync-blockers.spec.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium tests/kanban/cascade-subtasks-toggle.spec.ts tests/task/archive-confirmation-preference.spec.ts tests/task/command-palette-archive.spec.ts tests/task/sidebar-inline-archive-keyboard.spec.ts tests/task/command-palette-result-actions.spec.ts tests/workflow/workflow-sync-blockers.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome tests/kanban/mobile-card-archive-confirmation.spec.ts tests/task/mobile-action-confirmations.spec.ts tests/task/mobile-archive-task-redirect.spec.ts tests/task/mobile-archive-confirmation-preference.spec.ts tests/task/mobile-sidebar-task-actions.spec.ts tests/task/mobile-command-palette-task-actions.spec.ts)
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- apps/web/components/task/task-archive-confirmation.tsx and task-archive-confirm-dialog.tsx plus adjacent tests
- apps/web/components/task/task-cleanup-consequences.tsx and src/locales/*/task.json under apps/web
- Archive specs and shared session page in the scenario inputs

## Dependencies

None.

## Risks

Default Enter handling, stale cascade state and long translated headings.

## Parallelism

sequential

## Inputs

Use the linked design's single-task archive section and the existing cascade
and preference tests. Update the scenario inputs for any new shared file.

## Results

PR review identified a race between optimistic card removal and persisted
archive state. The desktop regression now polls the task GET after reload
and checks surviving descendants after the parent is confirmed archived.
All six cases in the focused Chromium spec passed after this change.
The receipts below record the original implementation run.

The commands above passed on the final inputs. Catalog, specification,
public documentation, formatting, type and changed-file checks passed.
The initial focused test run required polling after a file watcher error,
then failed on three new expectations before implementation. The first
browser runs exposed a one-level Kanban creation limit, a selector matching
hidden drawer labels and a fetch response assertion using method syntax.
Use the seed fixture for nested records, the visible heading and the fetch
boolean. A stale build required a fresh managed build. Repeat runs covered
the interrupted phone suite and the desktop setup failure.

```json
[
  {
    "id": "scope-reset",
    "attempt": 1,
    "revision": "902f6d2ae4 + compact archive working tree",
    "digest": "5fd9de353084112e302ebd9107a61e1799cfb52fbce629994ab7f03cee3c386f",
    "verdict": "pass",
    "observed": "Focused Vitest suites passed 95 tests including scope reset, failed lookup, pending state, bypass and bulk behavior.",
    "evidence": [
      "~/.cache/kdev-control/runs/compact-archive/unit.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/compact-archive/unit.log": "26e4a8ffe9f758920cf896a32d43061d2cdd33e60e61df42283507052bf8ad9b"
    },
    "review": {}
  },
  {
    "id": "compact-copy",
    "attempt": 1,
    "revision": "902f6d2ae4 + compact archive working tree",
    "digest": "5fd9de353084112e302ebd9107a61e1799cfb52fbce629994ab7f03cee3c386f",
    "verdict": "pass",
    "observed": "Keyboard and tap both showed the two branch rules and collapsed them without submitting. Cancel returned focus.",
    "evidence": [
      "~/.cache/kdev-control/runs/compact-archive/desktop.log",
      "~/.cache/kdev-control/runs/compact-archive/mobile.log",
      "~/.cache/kdev-control/runs/compact-archive/cascade.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/compact-archive/desktop.log": "80734c17813e3c34262a41505bf1d2a1b363faea9b916fbe1f3d34a62936d526",
      "~/.cache/kdev-control/runs/compact-archive/mobile.log": "1effd6a009e4ee89d02713460a34b89e762d044b478a0b1212cc76fbb7c148b1",
      "~/.cache/kdev-control/runs/compact-archive/cascade.log": "cf13adb5528c9e48e4d92682c62c5d6e8d3018d6e29fa6327409ae0678b4f1ad",
      "~/.cache/kdev-control/runs/compact-archive/archive-single.png": "597e6d6af40527bf683d09bc8b90cf7dc09a976286b67e37769672c2d17eec49",
      "~/.cache/kdev-control/runs/compact-archive/archive-expanded.png": "90a765c19c7f2e2b178b8408195bc72adf104ed299a6d0a06236de0c46b9c832",
      "~/.cache/kdev-control/runs/compact-archive/tablet-inline.png": "c7c21022028a2182c192d205c7d9dd42506d592ae7df76c5a90e8c6ba7e2d017",
      "~/.cache/kdev-control/runs/compact-archive/phone-branches.png": "38000e2cfd43e00e7972f2231b002767e6110a6f024ab752c0a05b19db7098c2"
    },
    "review": {
      "desktop/leaf": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/archive-single.png",
        "simplicity_verdict": "pass",
        "simplicity": "One task heading leads straight to cleanup.",
        "visual_verdict": "pass",
        "visual": "The two emphasized phrases stand out on the dark surface and the actions fit on one row."
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/archive-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The disclosure keeps focus and reveals both rules in place.",
        "visual_verdict": "pass",
        "visual": "The extra lines wrap above the footer within the anchored panel."
      },
      "tablet/inline": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/tablet-inline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row keeps the task and decision together.",
        "visual_verdict": "pass",
        "visual": "The title and session effect fit the sidebar above the touch actions."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/phone-branches.png",
        "simplicity_verdict": "pass",
        "simplicity": "Branch details expand within the current sheet.",
        "visual_verdict": "pass",
        "visual": "Both branch rules fit above the full-width actions in dark mode."
      }
    }
  },
  {
    "id": "recursive-choice",
    "attempt": 1,
    "revision": "902f6d2ae4 + compact archive working tree",
    "digest": "5fd9de353084112e302ebd9107a61e1799cfb52fbce629994ab7f03cee3c386f",
    "verdict": "pass",
    "observed": "After cancel and reopen, parent-only archive left both descendants active. Selecting Archive all removed all three. Reload and task GETs confirmed the stored states. Phone navigation skipped archived children.",
    "evidence": [
      "~/.cache/kdev-control/runs/compact-archive/cascade.log",
      "~/.cache/kdev-control/runs/compact-archive/mobile.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/compact-archive/cascade.log": "cf13adb5528c9e48e4d92682c62c5d6e8d3018d6e29fa6327409ae0678b4f1ad",
      "~/.cache/kdev-control/runs/compact-archive/mobile.log": "1effd6a009e4ee89d02713460a34b89e762d044b478a0b1212cc76fbb7c148b1",
      "~/.cache/kdev-control/runs/compact-archive/full-archive-dialog-warning.png": "4b7902ad719af62e10796f09d12d60e9d6a1e33089502c27b221a2f6f608d381",
      "~/.cache/kdev-control/runs/compact-archive/archive-all.png": "ac4e71679b57408335060e4bbe14f63cb52256eae26fddbfa573e67512d7a878",
      "~/.cache/kdev-control/runs/compact-archive/mobile-archive-parent.png": "49928bba1aa178588f2d87e3b7033f2423d461ae5df4e11ba3922eb57cc3f3c8",
      "~/.cache/kdev-control/runs/compact-archive/mobile-archive-subtasks.png": "308373ddf8de4373f9375aeac97a1fe747a9e91da2bf1f684df718120b28608d"
    },
    "review": {
      "desktop/unchecked": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/full-archive-dialog-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The unchecked label explains that subtasks stay active.",
        "visual_verdict": "pass",
        "visual": "The divider separates scope from the running-session warning."
      },
      "desktop/checked": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/archive-all.png",
        "simplicity_verdict": "pass",
        "simplicity": "The checkbox and confirmation both indicate recursive scope.",
        "visual_verdict": "pass",
        "visual": "The changed hint and button fit without shifting the layout."
      },
      "phone/unchecked": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/mobile-archive-parent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The helper states what stays active before submission.",
        "visual_verdict": "pass",
        "visual": "The title wraps and the two actions remain visible."
      },
      "phone/checked": {
        "capture": "~/.cache/kdev-control/runs/compact-archive/mobile-archive-subtasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The nested hint and Archive all agree.",
        "visual_verdict": "pass",
        "visual": "The selected checkbox aligns with its label above the stacked buttons."
      }
    }
  }
]
```
