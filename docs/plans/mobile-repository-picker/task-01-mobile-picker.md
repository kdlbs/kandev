---
id: "01-mobile-picker"
specification_version: 1
title: "Show the mobile selection and group the sheet actions"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-004
acceptance_criteria:
  - AC-TASKS-MIXED-REPOSITORIES-004.2
  - AC-TASKS-MIXED-REPOSITORIES-004.4
  - AC-TASKS-MIXED-REPOSITORIES-004.7
  - AC-TASKS-MIXED-REPOSITORIES-004.10
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
---

# Task 01. Show the mobile selection and group the sheet actions

## Summary

Show the current repository or folder on the task form. Use the existing sheet to manage selections and add another item.

## In scope

1. Extend the existing tests for visible labels and navigation. Replace both hidden count assertions in the selection test and recovery helper with visible fixture names.
2. Derive the first name, branch and extra count from the ordered selection. Use the branch shown by the row. Preserve branch intent and additional base controls inside the sheet. Use folder display names or path leaves. Keep unresolved rows accessible by type.
3. Style the inline button and grouped rows as in the [plan](plan.md#technical-approach). Keep the existing trigger ref, test IDs, refresh handlers and local creation dismissal guards. Do not mount duplicate chips. Keep toolbar mode separate.
4. Translate new labels and accessible names in the task namespace. Include the visible name, type, branch when known and total count in the selected button's accessible name. Update the phone steps under Add workspace contents in the public guide.

## Out of scope

No new source types, provider checks, draft storage, prompt toolbar changes or desktop redesign.

## Acceptance

- The button matches the current draft, including empty and unresolved states.
- The grouped action opens Add in place. Users can return without losing work or bypassing locks.
- All targets stay reachable at phone widths. Desktop and Quick Chat retain their existing controls.

## ASCII UI preview

[Full views and annotations](plan.md#ascii-ui-preview). UI-01 covers 004.4 and 004.10. UI-02 and UI-03 cover 004.7 and the desktop reference in 004.2.

```text
UI-01  Phone before prompt
[ </> kandev  Y main v ]   or   [ + Add repository or folder v ]

UI-02  Phone sheet                UI-03  Same sheet after Add
Repositories (1)        Done      Add to workspace       Back
| </> kandev   Y main v   x |     Repositories  Folders  Sets
| + Add repository or folder >|   [ Search or paste URL     ]
                                   All sources v   Sort Refresh

UI-03  Desktop reference
[ kandev from: main x ] [ + Add ]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-mobile-sources.css",
    "apps/web/components/task-create-dialog-mobile-mixed-repository-surface.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx",
    "apps/web/components/task-create-dialog-workspace-repo-chips.tsx",
    "apps/web/components/task-create-dialog-remote-repo-chip.tsx",
    "apps/web/components/task-create-dialog-workspace-folder-chip.tsx",
    "apps/web/components/task-create-dialog-repo-chip-parts.tsx",
    "apps/web/components/task-create-dialog-repo-chip-utils.tsx",
    "apps/web/components/task-create-dialog-repo-chips.tsx",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-repository-picker-source.tsx",
    "apps/web/components/task-create-dialog-workspace-source-menu.tsx",
    "apps/web/components/task-create-dialog-repository-picker.test.tsx",
    "apps/web/components/folder-picker.test.tsx",
    "apps/web/components/folder-picker.tsx",
    "apps/web/components/folder-picker-browser.tsx",
    "apps/web/e2e/tests/task/mobile-create-task-repository-sets.spec.ts",
    "apps/web/components/task-create-dialog-repositories-state.ts",
    "apps/web/components/task-create-dialog-source-types.ts",
    "apps/web/components/task-create-dialog-mobile-branch-hydrators.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-actions.ts",
    "apps/web/components/task-create-dialog-pill.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task/new-subtask-form-parts.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-layout.tsx",
    "apps/web/hooks/use-compact-task-chrome.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/task-repository-picker.ts",
    "apps/web/e2e/helpers/control-sizing.ts",
    "apps/web/e2e/helpers/layout-assertions.ts",
    "apps/web/e2e/pages/mobile-kanban-page.ts",
    "apps/web/e2e/tests/task/task-create-recovery-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-opening-composer.spec.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/task/mobile-create-task-repository-selection.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-recovery.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-contention.spec.ts",
    "apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "summary",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.7",
        "AC-TASKS-MIXED-REPOSITORIES-004.10"
      ],
      "owner": "01-mobile-picker",
      "setup": "Render ordered local, folder, remote, placeholder and locked fixtures. Include a pasted URL without safe metadata.",
      "action": "Change branch, replace the first source, inspect the accessible name and open locked management.",
      "expected": "Labels follow draft order. No invented branch, raw URL, placeholder count or forbidden edits.",
      "check": "Vitest MixedRepositoryChips cases in Verification. Inspect text and accessible names after rerender.",
      "surfaces": []
    },
    {
      "id": "entry",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.4",
        "AC-TASKS-MIXED-REPOSITORIES-004.7",
        "AC-TASKS-MIXED-REPOSITORIES-004.10"
      ],
      "owner": "01-mobile-picker",
      "setup": "Pixel 5 with E2E Repo and a draft prompt.",
      "action": "Tap the visible summary, Add and Back. Try a duplicate. Remove the last item, dismiss and reopen.",
      "expected": "One sheet, no duplicate, draft intact, scratch hint below, full empty action opens tabs directly. Done returns focus.",
      "check": "mobile-create-task-repository-selection, inspect UI-01 through UI-03 and measure targets. Check all three tabs in mobile-create-task-workspace-contents and mobile-create-task-repository-sets.",
      "surfaces": [
        "phone/selected",
        "phone/manage",
        "phone/add",
        "phone/empty",
        "phone/empty-add",
        "phone/add-repositories",
        "phone/add-folders",
        "phone/add-sets"
      ]
    },
    {
      "id": "mixed",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.7",
        "AC-TASKS-MIXED-REPOSITORIES-004.10"
      ],
      "owner": "01-mobile-picker",
      "setup": "Seed existing local and mock remote sources, a host folder and an editable subtask.",
      "action": "Add and edit sources, inspect the count and reopen. Submit the mixed task and read it back.",
      "expected": "Rows and branches match the form and saved order. Folder contributes to the count and has no branch. Subtask keeps its parent defaults until edited.",
      "check": "mobile-create-task-mixed-repositories, mobile-create-task-workspace-contents and mobile-create-subtask-mixed-repositories. Inspect UI-01 and UI-02 and API readback.",
      "surfaces": [
        "phone/multiple",
        "phone/folder",
        "phone/subtask"
      ]
    },
    {
      "id": "fit",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.7",
        "AC-TASKS-MIXED-REPOSITORIES-004.10"
      ],
      "owner": "01-mobile-picker",
      "setup": "Use long names and enough rows for overflow. Start with a short landscape phone.",
      "action": "Scroll to Add, activate its trailing edge, return and test keyboard navigation. Resize across the short sheet boundary.",
      "expected": "Final row stays reachable. One scrolling list, stable header, no overlap, background scroll or horizontal overflow.",
      "check": "Extend mobile-create-task-repository-selection with the size checks in Verification. Capture UI-01 and UI-02.",
      "surfaces": [
        "phone/landscape",
        "phone/resized",
        "phone/narrow",
        "phone/long"
      ]
    },
    {
      "id": "compatibility",
      "ac": [
        "AC-TASKS-MIXED-REPOSITORIES-004.2",
        "AC-TASKS-MIXED-REPOSITORIES-004.4",
        "AC-TASKS-MIXED-REPOSITORIES-004.10"
      ],
      "owner": "01-mobile-picker",
      "setup": "Use Chromium at normal width and 767px with a fine pointer. Use mobile-chrome with Quick Chat and task recovery fixtures.",
      "action": "Clear and restore a selection, cross 768px with a draft, open the chat picker and recover a submission.",
      "expected": "Only inline phone creation changes. Desktop retains contextual Add and popover. Existing chat and recovery flows complete.",
      "check": "create-task-mixed-repositories and mobile chat, contention and recovery cases below. Inspect desktop and narrow entry.",
      "surfaces": [
        "desktop/selected",
        "desktop/empty",
        "phone/fine-pointer",
        "phone/chat",
        "phone/recovery"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Start with a failing visible-label check. Use the managed runner for fresh builds. Run the grouped browser checks sequentially.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task-create-dialog-mixed-repository-chips.test.tsx components/task-create-dialog-repository-picker.test.tsx components/folder-picker.test.tsx)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task-create-dialog-*.tsx components/folder-picker{,-browser}.tsx e2e/tests/task/task-create-recovery-helpers.ts e2e/tests/task/*create-task*repositories.spec.ts e2e/tests/task/mobile-create-task-repository-selection.spec.ts e2e/tests/task/mobile-create-task-workspace-contents.spec.ts e2e/tests/task/mobile-create-task-repository-sets.spec.ts e2e/tests/task/mobile-create-subtask-mixed-repositories.spec.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-create-task-repository-selection.spec.ts tests/task/mobile-create-task-mixed-repositories.spec.ts tests/task/mobile-create-task-workspace-contents.spec.ts tests/task/mobile-create-task-repository-sets.spec.ts tests/task/mobile-create-subtask-mixed-repositories.spec.ts tests/task/mobile-task-create-recovery.spec.ts tests/task/mobile-task-create-contention.spec.ts tests/chat/mobile-quick-chat-opening-composer.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/create-task-mixed-repositories.spec.ts
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The main risk is that a stale summary can send a task to the wrong repository. Change a branch, add another source and remove the first. Compare the remaining summary with the sheet. Check the saved source order and branches through the existing mixed task readback. Retain the ordered submission case as well.

For each visual scenario, save private captures and assertion results. Follow the [UI review](../../../.agents/skills/qa/references/ui-review.md). Record simplicity and visual quality separately. Record the browser, viewport, theme, input mode and mock providers.

1. At 568x320, scroll to the final action. Tap it. Resize across 420px height with the sheet open. Check the final result, Back and Done with touch and keyboard.
2. Check 320, 360 and 390px widths. Verify the 36px face, 44px minimum targets, alignment, actual edge hits and parent bounds. Check both themes and enlarged translated text. Keep the count and chevron visible.
3. At 767 and 768px with a fine pointer, check the selected control, computed size and draft retention. Confirm the desktop Add action stays 28px tall within 1px. Check touch tablet routing at 768px.
4. Check that the sheet stays the same height when switching tabs. Check the source label, search width, placeholders and tap targets. Apply a set and check its saved branches.
5. Verify visible focus on return. Check the scratch hint after removal. Inspect the active list with no results and confirm Back preserves the draft.

## Files likely touched

Under `apps/web/components/`, edit the task creation files for mixed repository chips, their mobile surface, and the local, remote and folder rows. The scenario inputs list exact paths, tests, locale catalogs and fixtures. Update `docs/public/tasks-and-workflows.md` during implementation. Include any new inputs before recording proof.

## Dependencies

None. Use local seeded workspaces and the existing mock provider.

## Risks

The Quick Chat toolbar shares the trigger. Keep its portal and presentation intact. Avoid duplicate branch requests while the sheet is closed.

## Parallelism

sequential

## Inputs

- [Workspace contents](../../specs/tasks/requirements/mixed-repository-selection.md#req-tasks-mixed-repositories-004-workspace-contents-and-shared-add-menu)
- [Mobile composition](../../specs/tasks/system-design/mixed-repository-selection.md#mobile-composition)
- [Button pattern](../../../apps/web/components/task/mobile/mobile-pill-button.tsx) and [sheet](../../../apps/web/components/task/mobile/mobile-picker-sheet.tsx)

## Results

```json
[
{
  "id":"summary",
  "attempt":1,
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"6df21703458e98db437a8607f258acc742f4c6086a96e7c02e23038294193d86",
  "observed":"All 11 cases passed. The edited base branch returned after removing the leading folder. A pasted URL did not appear in the summary.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/unit2.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/red.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/i18n.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/docs.txt"],
  "verdict":"pass",
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/unit2.txt":"5e3fed79cc9890211584b79222efcd60e6bbe89bb0f1ba49efd2649c7dba4e18",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/red.txt":"fbd7d33314478547bbdbedfded495e3326798f5395060c1faf82188fe7d9b6b8",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/i18n.txt":"8dda32df03c35f02feb623665ef522db6fa3faf72ee09cd6c884c641a049cf4a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/docs.txt":"eaeb22044008378dec6ff83ae33692c35acb9f482a06cc166df4b5456ded2269"
  }
},
{
  "id":"entry",
  "attempt":1,
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"6df21703458e98db437a8607f258acc742f4c6086a96e7c02e23038294193d86",
  "observed":"Tapping the name opened management. Add and Back kept the draft. Removing the last row exposed scratch, and the empty action opened the tabs.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/initial.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile2.txt"],
  "verdict":"pass",
  "review":{
    "phone/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-selected.png","simplicity_verdict":"pass","simplicity":"The first name and branch share one button above the draft.","visual_verdict":"pass","visual":"The leading edge aligns with the form. The muted branch and chevron stay legible."},
    "phone/manage":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-manage.png","simplicity_verdict":"pass","simplicity":"One group contains the selection and the action to add another source.","visual_verdict":"pass","visual":"A thin divider and aligned plus distinguish Add from removal."},
    "phone/add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-no-matches.png","simplicity_verdict":"pass","simplicity":"Back remains available when the search has no matches.","visual_verdict":"pass","visual":"The empty result sits below the controls and above local creation."},
    "phone/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-empty.png","simplicity_verdict":"pass","simplicity":"The empty action names both available source types.","visual_verdict":"pass","visual":"The full label fits in one line and the scratch hint stays at the bottom."},
    "phone/empty-add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-empty-add.png","simplicity_verdict":"pass","simplicity":"Empty drafts open on the three tabs with Done.","visual_verdict":"pass","visual":"The header stays apart from results and the bottom action."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt":"830c14e2e801c2768325e7a044662f74ba26c4feebf683a471e48b1a006fc766",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/initial.txt":"d5432bbbb0e1dd891bc526fe8b331508632b16aaba254a197a3a9a4578a05fd3",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile2.txt":"5815f00fb949b44d2beb3edd9385f82460a298ffa534abfbd32f7ba25abe249e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-selected.png":"9fbb696046af9230d57f7cbd9b37d92ba9fc3557e3ef17a82452d689702f5782",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-manage.png":"cd1fc0b287dd71a54496db2697df62b2234552e30a2febaed881041a7418e18e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-no-matches.png":"3c65bf59bf8f5aa0fa922e3dbaadfe8b6861b9e058a9427b9b2c4fa9dbbced6c",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-empty.png":"7e37a6ec6da11119b547a37a82681fdd85a52520fd99373322ffb36e7d932971",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-empty-add.png":"bf5740b80358ab4d4d3cbc3c9f42b201e8c659ca54c1d0f3b88230de7b124aaf"
  }
},
{
  "id":"mixed",
  "attempt":1,
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"6df21703458e98db437a8607f258acc742f4c6086a96e7c02e23038294193d86",
  "observed":"The mixed task retained order and branch data on readback. The folder stayed in position 1. The editable subtask used one sheet.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/multiple":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png","simplicity_verdict":"pass","simplicity":"Local and remote selections share one ordered list.","visual_verdict":"pass","visual":"The remote name truncates before the settings and remove controls."},
    "phone/folder":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-workspace-contents--picker-folder.png","simplicity_verdict":"pass","simplicity":"The folder has a remove action and no branch.","visual_verdict":"pass","visual":"Folder and repository names align above Add."},
    "phone/subtask":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png","simplicity_verdict":"pass","simplicity":"An editable subtask can return from search with Back.","visual_verdict":"pass","visual":"The remote result and provider selector fit inside the sheet."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt":"830c14e2e801c2768325e7a044662f74ba26c4feebf683a471e48b1a006fc766",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png":"0e14248a26663e79098101b7012000518ac1712c787e753e93eba7e993e0994d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-workspace-contents--picker-folder.png":"791b14a76227339bf5e01fc4bed94f6e3549d45130e075335b5d3c56e9ba64d4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png":"aae98ec2860ef13268613194a32a4b880916edd431de66b3758c655cabe04396"
  }
},
{
  "id":"fit",
  "attempt":1,
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"6df21703458e98db437a8607f258acc742f4c6086a96e7c02e23038294193d86",
  "observed":"The trailing edge of Add worked after scrolling. Back and Done accepted Enter and focus returned. French labels fit at 125% after reflow.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/narrow-red.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/narrow-green.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-translated.png"],
  "verdict":"pass",
  "review":{
    "phone/landscape":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-landscape.png","simplicity_verdict":"pass","simplicity":"Scrolling brings the final action into reach without dismissing the picker.","visual_verdict":"pass","visual":"The title and Done remain above the last folders and Add at 568 × 320."},
    "phone/resized":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-resized.png","simplicity_verdict":"pass","simplicity":"Back stays available after resizing to 568 × 450.","visual_verdict":"pass","visual":"Search, tabs and first result fit above the bottom action."},
    "phone/narrow":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-narrow.png","simplicity_verdict":"pass","simplicity":"The first folder and extra count summarize eight sources.","visual_verdict":"pass","visual":"At 320px the name shortens before the count and chevron."},
    "phone/long":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-long.png","simplicity_verdict":"pass","simplicity":"Each folder keeps its remove control.","visual_verdict":"pass","visual":"The rows use one column. The last action spans the group."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt":"830c14e2e801c2768325e7a044662f74ba26c4feebf683a471e48b1a006fc766",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/narrow-red.txt":"c1cf40f35debff56902e024c20640edca8e72a2ffc4683818918630a49dbc162",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/narrow-green.txt":"3aa256c6d8cdad17be2a3ded5dd45e9d0ebe6f86dab00bd968f8e8cf769edac4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-translated.png":"424cfadddc2ae03c825616f94bb6130374f3c87e3973383b4dd41697e2913f1b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-landscape.png":"97fe7390404d15b5be28c82ea6ca22818f24276e89b77b01ec4158fd33f3f18d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-resized.png":"6d2587c76e58fd7017d91c48ae190a1ab7f05bd59bea5b33a57a63f4bc634855",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-narrow.png":"be99497db33456d24e439458db48504115fe9e952ecec162a34dedce29dff9d7",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-create-task-repository-selection--picker-long.png":"9b4795496e6e1470b261d3148e5954b5aadf8074043519bffe185af29ff92e6f"
  }
},
{
  "id":"compatibility",
  "attempt":1,
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"6df21703458e98db437a8607f258acc742f4c6086a96e7c02e23038294193d86",
  "observed":"A fine pointer crossed 767 and 768px without losing text. Desktop controls stayed compact. Quick Chat, contention and recovery passed.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2-checks.txt"],
  "verdict":"pass",
  "review":{
    "desktop/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-desktop.png","simplicity_verdict":"pass","simplicity":"The inline desktop chips still offer the short Add button.","visual_verdict":"pass","visual":"The name, branch and action stay in one row."},
    "desktop/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-desktop-empty.png","simplicity_verdict":"pass","simplicity":"The empty desktop action still opens a popover.","visual_verdict":"pass","visual":"The full desktop label fits its 28px control at 768px."},
    "phone/fine-pointer":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-fine.png","simplicity_verdict":"pass","simplicity":"The compact button appears at 767px with the draft retained.","visual_verdict":"pass","visual":"The button has a 36px face inside its 44px target."},
    "phone/chat":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png","simplicity_verdict":"pass","simplicity":"Quick Chat keeps its source action in the toolbar.","visual_verdict":"pass","visual":"The toolbar remains within the composer."},
    "phone/recovery":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-task-create-recovery--task-create-recovery-phone.png","simplicity_verdict":"pass","simplicity":"The recovery controls remain accessible after a lost response.","visual_verdict":"pass","visual":"The recovery text and actions remain distinct."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3-checks.txt":"830c14e2e801c2768325e7a044662f74ba26c4feebf683a471e48b1a006fc766",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2-checks.txt":"ea02ef8705cf9c0fe6f554ffbacbcba7cb4fb97346dab32a2bdeba99f8473b5a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-desktop.png":"65e3cfe02f96d07723e504d821dd9a34c7a295ac30d16a1f235e16ad6fac9279",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-desktop-empty.png":"6782ce6e2cbf5e971faea545e9b3ca2f71b3c9afd1a20fc35c5fcf0a9a2a22fb",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/desktop2/create-task-mixed-repositories--picker-fine.png":"6bea1f757d508abc6ac9ea6fb2bc63f0f47dbf6177bf63a6c2e4e43a6aa7da7d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png":"1f93e06b6446795e54b577c11f6c1b5aab3291e09275aed9cb14bfe125f721d1",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/mobile3/mobile-task-create-recovery--task-create-recovery-phone.png":"8fbfc2be679f44359d7f92301cc436c5d8ca4395b58d1b00fc9432760dab6f4b"
  }
},
{
  "id":"summary",
  "attempt":2,
  "resolution":"Rechecked after the sheet spacing and typography correction. The path remains visible while folder entries scroll on short screens.",
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"0672a8ac6f190b82c721e583ab901e89b816e429500bb0eed5ab168690696e2c",
  "observed":"All 40 cases passed. The edited base branch returned after removing the leading folder. A pasted URL did not appear in the summary.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/unit2.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/i18n.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/docs.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/checks.txt"],
  "verdict":"pass",
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/unit2.txt":"c15944687eb2593df2e5e0bd4bf67ee7d4cb8017c5309b4290971a3333bec8d4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/i18n.txt":"8dda32df03c35f02feb623665ef522db6fa3faf72ee09cd6c884c641a049cf4a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/docs.txt":"7546215044e97976da5f393628244779e3cacfa84724c9a05a270d487dfbdcab",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/checks.txt":"ee93a2cc2f0b2501c6d5bee5f7f70b13b5b5f818215aa714e4be2b349fd243d5"
  }
},
{
  "id":"entry",
  "attempt":2,
  "resolution":"Rechecked after the sheet spacing and typography correction. The path remains visible while folder entries scroll on short screens.",
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"0672a8ac6f190b82c721e583ab901e89b816e429500bb0eed5ab168690696e2c",
  "observed":"Tapping the name opened management. Add and Back kept the draft. Removing the last row exposed scratch, and the empty action opened the tabs.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/red.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/live/sizes.json"],
  "verdict":"pass",
  "review":{
    "phone/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-selected.png","simplicity_verdict":"pass","simplicity":"The first name and branch share one button above the draft.","visual_verdict":"pass","visual":"The leading edge aligns with the form. The muted branch and chevron stay legible."},
    "phone/manage":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-manage.png","simplicity_verdict":"pass","simplicity":"One group contains the selection and the action to add another source.","visual_verdict":"pass","visual":"A thin divider and aligned plus distinguish Add from removal."},
    "phone/add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-no-matches.png","simplicity_verdict":"pass","simplicity":"Back remains available when the search has no matches.","visual_verdict":"pass","visual":"The empty result sits below the controls and above local creation."},
    "phone/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-empty.png","simplicity_verdict":"pass","simplicity":"The empty action names both available source types.","visual_verdict":"pass","visual":"The full label fits in one line and the scratch hint stays at the bottom."},
    "phone/empty-add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-empty-add.png","simplicity_verdict":"pass","simplicity":"Empty drafts open on the three tabs with Done.","visual_verdict":"pass","visual":"The header stays apart from results and the bottom action."},
    "phone/add-repositories":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png","simplicity_verdict":"pass","simplicity":"Search uses a full row. The filter remains next to sort and refresh.","visual_verdict":"pass","visual":"The segmented tabs align with the search field. There is no divider under the tabs."},
    "phone/add-folders":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png","simplicity_verdict":"pass","simplicity":"A path and the directory list share the same sheet.","visual_verdict":"pass","visual":"The smaller path hint matches search and the folder action remains reachable."},
    "phone/add-sets":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-sets--picker-add-sets.png","simplicity_verdict":"pass","simplicity":"A single tap applies a set and saves both base branches.","visual_verdict":"pass","visual":"The search hint and segmented tabs keep the same alignment as the other views."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt":"2266593163fcf47889376830d424e2ccc382768d48cdc8cd6c6fa9454963ae5f",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/red.txt":"5b49530376f679c4d18c3fbb3d297bd55c2cb40ebc154fd824b9bb870126d44e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/live/sizes.json":"282fb831d9b11ddde7103e5ceeebf20adfcd196023ac05fd1863775b70c5b147",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-selected.png":"9fbb696046af9230d57f7cbd9b37d92ba9fc3557e3ef17a82452d689702f5782",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-manage.png":"cd1fc0b287dd71a54496db2697df62b2234552e30a2febaed881041a7418e18e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-no-matches.png":"6981e6d9ef5b5b895b824fdf29e253183880488c89cc7cf911dbad1882044902",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-empty.png":"7e37a6ec6da11119b547a37a82681fdd85a52520fd99373322ffb36e7d932971",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-empty-add.png":"ea6a0c50ac8875a5b74763e7c44c25ef0e136f84b2ebac56e300bbeae98cc58e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png":"d440e5c909a21b57be1ed9149c3d461a58649d8619cd1e0f63b88d46b474b371",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png":"2c93eab069df925a8727f97712fb1c9e2f5a4be16dce7913682e3466050ba1cc",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-sets--picker-add-sets.png":"caa98d7d38f3ace17c01e75ade11316cf40a6c3d8f635720b6a20e15308a8740"
  }
},
{
  "id":"mixed",
  "attempt":2,
  "resolution":"Rechecked after the sheet spacing and typography correction. The path remains visible while folder entries scroll on short screens.",
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"0672a8ac6f190b82c721e583ab901e89b816e429500bb0eed5ab168690696e2c",
  "observed":"The mixed task retained order and branch data on readback. The folder stayed in position 1. The editable subtask used one sheet.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/multiple":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png","simplicity_verdict":"pass","simplicity":"Local and remote selections share one ordered list.","visual_verdict":"pass","visual":"The remote name truncates before the settings and remove controls."},
    "phone/folder":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-folder.png","simplicity_verdict":"pass","simplicity":"The folder has a remove action and no branch.","visual_verdict":"pass","visual":"Folder and repository names align above Add."},
    "phone/subtask":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png","simplicity_verdict":"pass","simplicity":"An editable subtask can return from search with Back.","visual_verdict":"pass","visual":"The remote result and provider selector fit inside the sheet."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt":"2266593163fcf47889376830d424e2ccc382768d48cdc8cd6c6fa9454963ae5f",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png":"0e14248a26663e79098101b7012000518ac1712c787e753e93eba7e993e0994d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-workspace-contents--picker-folder.png":"791b14a76227339bf5e01fc4bed94f6e3549d45130e075335b5d3c56e9ba64d4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png":"b8c0f52515d8a4ae0dd9520e1b21a01d528e1583b5054e128945695166bc69ea"
  }
},
{
  "id":"fit",
  "attempt":2,
  "resolution":"Rechecked after the sheet spacing and typography correction. The path remains visible while folder entries scroll on short screens.",
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"0672a8ac6f190b82c721e583ab901e89b816e429500bb0eed5ab168690696e2c",
  "observed":"The trailing edge of Add worked after scrolling. Back and Done accepted Enter and focus returned. French labels fit at 125% after reflow. A full folder row fits at 568 × 320 after scrolling.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/short-fix/phone--scrolled.png","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/short-fix/phone--folder.png","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-translated.png"],
  "verdict":"pass",
  "review":{
    "phone/landscape":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-landscape.png","simplicity_verdict":"pass","simplicity":"Scrolling brings the final action into reach without dismissing the picker.","visual_verdict":"pass","visual":"The title and Done remain above the last folders and Add at 568 × 320."},
    "phone/resized":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-resized.png","simplicity_verdict":"pass","simplicity":"Back stays available after resizing to 568 × 450.","visual_verdict":"pass","visual":"Search, tabs and first result fit above the bottom action."},
    "phone/narrow":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-narrow.png","simplicity_verdict":"pass","simplicity":"The first folder and extra count summarize eight sources.","visual_verdict":"pass","visual":"At 320px the name shortens before the count and chevron."},
    "phone/long":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-long.png","simplicity_verdict":"pass","simplicity":"Each folder keeps its remove control.","visual_verdict":"pass","visual":"The rows use one column. The last action spans the group."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt":"2266593163fcf47889376830d424e2ccc382768d48cdc8cd6c6fa9454963ae5f",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/short-fix/phone--scrolled.png":"056daec8637f1a8f4a742ddb59f1a8c1c42593e1b836739b875d409cf64c60ad",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/short-fix/phone--folder.png":"2eec7555fbcdc875ad44c6ccb1202adffc81d65713545ae25eb03efeb3bf3353",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-translated.png":"424cfadddc2ae03c825616f94bb6130374f3c87e3973383b4dd41697e2913f1b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-landscape.png":"97fe7390404d15b5be28c82ea6ca22818f24276e89b77b01ec4158fd33f3f18d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-resized.png":"8d1f8bfc8342a6a939db2e07a92f142e072f4e4a63c11a45529dbafe96953783",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-narrow.png":"be99497db33456d24e439458db48504115fe9e952ecec162a34dedce29dff9d7",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-create-task-repository-selection--picker-long.png":"9b4795496e6e1470b261d3148e5954b5aadf8074043519bffe185af29ff92e6f"
  }
},
{
  "id":"compatibility",
  "attempt":2,
  "resolution":"Rechecked after the sheet spacing and typography correction. The path remains visible while folder entries scroll on short screens.",
  "revision":"c3b72fdf3729d2e56e8b7367b60ffa31220ae113",
  "digest":"0672a8ac6f190b82c721e583ab901e89b816e429500bb0eed5ab168690696e2c",
  "observed":"A fine pointer crossed 767 and 768px without losing text. Desktop controls stayed compact. Quick Chat, contention and recovery passed.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "desktop/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-desktop.png","simplicity_verdict":"pass","simplicity":"The inline desktop chips still offer the short Add button.","visual_verdict":"pass","visual":"The name, branch and action stay in one row."},
    "desktop/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-desktop-empty.png","simplicity_verdict":"pass","simplicity":"The empty desktop action still opens a popover.","visual_verdict":"pass","visual":"The full desktop label fits its 28px control at 768px."},
    "phone/fine-pointer":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-fine.png","simplicity_verdict":"pass","simplicity":"The compact button appears at 767px with the draft retained.","visual_verdict":"pass","visual":"The button has a 36px face inside its 44px target."},
    "phone/chat":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png","simplicity_verdict":"pass","simplicity":"Quick Chat keeps its source action in the toolbar.","visual_verdict":"pass","visual":"The toolbar remains within the composer."},
    "phone/recovery":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png","simplicity_verdict":"pass","simplicity":"The recovery controls remain accessible after a lost response.","visual_verdict":"pass","visual":"The recovery text and actions remain distinct."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final-checks.txt":"2266593163fcf47889376830d424e2ccc382768d48cdc8cd6c6fa9454963ae5f",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final-checks.txt":"5a3309e54c03e7626f3bd887039c6e23762197c12d1a1a33359b9df252f8402b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-desktop.png":"65e3cfe02f96d07723e504d821dd9a34c7a295ac30d16a1f235e16ad6fac9279",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-desktop-empty.png":"789a6802b7cf60776a5438238c04ca399510eeea2ea4b5507bb1e1161d5b4851",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/desktop-final/create-task-mixed-repositories--picker-fine.png":"6bea1f757d508abc6ac9ea6fb2bc63f0f47dbf6177bf63a6c2e4e43a6aa7da7d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png":"1f93e06b6446795e54b577c11f6c1b5aab3291e09275aed9cb14bfe125f721d1",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png":"8fc92ff4cf529c509afafdf2fab3bba9a51a28897e0640641582649265d34c1d"
  }
},
{
  "id":"summary",
  "attempt":3,
  "resolution":"Retested with the Quick Chat toolbar changes from main.",
  "revision":"325dd3b0544177a922ef15131d1630517da77621",
  "digest":"83ec53a0e8523e0ddfe204419d5b9a0eb36bae652790d0d541056dc678bf7556",
  "observed":"All 40 cases passed. The edited base branch returned after removing the leading folder. A pasted URL did not appear in the summary.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/unit2.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/i18n.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/docs.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/checks.txt"],
  "verdict":"pass",
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/unit2.txt":"5c7a787ec866722830229c50881dea9bac4a3e2671018462014a54f94c7fc414",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/i18n.txt":"b78db69346bd3b65603463a5f17f4017dc72f573d4b554c3eeff4944f654c543",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/docs.txt":"a8764c9edc18d6dd3e2350aa60c3743cc0118ebb008ffbe69a15e3b7c7a2c21b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/checks.txt":"ee93a2cc2f0b2501c6d5bee5f7f70b13b5b5f818215aa714e4be2b349fd243d5"
  }
},
{
  "id":"entry",
  "attempt":3,
  "resolution":"Retested with the Quick Chat toolbar changes from main.",
  "revision":"325dd3b0544177a922ef15131d1630517da77621",
  "digest":"83ec53a0e8523e0ddfe204419d5b9a0eb36bae652790d0d541056dc678bf7556",
  "observed":"Tapping the name opened management. Add and Back kept the draft. Removing the last row exposed scratch, and the empty action opened the tabs.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-selected.png","simplicity_verdict":"pass","simplicity":"The first name and branch share one button above the draft.","visual_verdict":"pass","visual":"The leading edge aligns with the form. The muted branch and chevron stay legible."},
    "phone/manage":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-manage.png","simplicity_verdict":"pass","simplicity":"One group contains the selection and the action to add another source.","visual_verdict":"pass","visual":"A thin divider and aligned plus distinguish Add from removal."},
    "phone/add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-no-matches.png","simplicity_verdict":"pass","simplicity":"Back remains available when the search has no matches.","visual_verdict":"pass","visual":"The empty result sits below the controls and above local creation."},
    "phone/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-empty.png","simplicity_verdict":"pass","simplicity":"The empty action names both available source types.","visual_verdict":"pass","visual":"The full label fits in one line and the scratch hint stays at the bottom."},
    "phone/empty-add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-empty-add.png","simplicity_verdict":"pass","simplicity":"Empty drafts open on the three tabs with Done.","visual_verdict":"pass","visual":"The header stays apart from results and the bottom action."},
    "phone/add-repositories":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png","simplicity_verdict":"pass","simplicity":"Search uses a full row. The filter remains next to sort and refresh.","visual_verdict":"pass","visual":"The segmented tabs align with the search field. There is no divider under the tabs."},
    "phone/add-folders":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png","simplicity_verdict":"pass","simplicity":"A path and the directory list share the same sheet.","visual_verdict":"pass","visual":"The smaller path hint matches search and the folder action remains reachable."},
    "phone/add-sets":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-sets--picker-add-sets.png","simplicity_verdict":"pass","simplicity":"A single tap applies a set and saves both base branches.","visual_verdict":"pass","visual":"The search hint and segmented tabs keep the same alignment as the other views."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt":"e0f1be1ad6713c6cd3eca44dde0458eb44ac8fc5c8daf9a769f6979a95fb5651",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-selected.png":"9fbb696046af9230d57f7cbd9b37d92ba9fc3557e3ef17a82452d689702f5782",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-manage.png":"cd1fc0b287dd71a54496db2697df62b2234552e30a2febaed881041a7418e18e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-no-matches.png":"6981e6d9ef5b5b895b824fdf29e253183880488c89cc7cf911dbad1882044902",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-empty.png":"7e37a6ec6da11119b547a37a82681fdd85a52520fd99373322ffb36e7d932971",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-empty-add.png":"4ddb3fdef6ef1f4e955cd83e1a2459e40a08943709673606a3fc212be001b4c0",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png":"c5acbc817437ee51a71ecd831dc19c3e48f863704631c997c185939926451475",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png":"79abe011219512dd94c691fc57c7322e1e11451e6a9a2be38a517b6d34c201ef",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-sets--picker-add-sets.png":"caa98d7d38f3ace17c01e75ade11316cf40a6c3d8f635720b6a20e15308a8740"
  }
},
{
  "id":"mixed",
  "attempt":3,
  "resolution":"Retested with the Quick Chat toolbar changes from main.",
  "revision":"325dd3b0544177a922ef15131d1630517da77621",
  "digest":"83ec53a0e8523e0ddfe204419d5b9a0eb36bae652790d0d541056dc678bf7556",
  "observed":"The mixed task retained order and branch data on readback. The folder stayed in position 1. The editable subtask used one sheet.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/multiple":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png","simplicity_verdict":"pass","simplicity":"Local and remote selections share one ordered list.","visual_verdict":"pass","visual":"The remote name truncates before the settings and remove controls."},
    "phone/folder":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-folder.png","simplicity_verdict":"pass","simplicity":"The folder has a remove action and no branch.","visual_verdict":"pass","visual":"Folder and repository names align above Add."},
    "phone/subtask":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png","simplicity_verdict":"pass","simplicity":"An editable subtask can return from search with Back.","visual_verdict":"pass","visual":"The remote result and provider selector fit inside the sheet."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt":"e0f1be1ad6713c6cd3eca44dde0458eb44ac8fc5c8daf9a769f6979a95fb5651",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png":"0e14248a26663e79098101b7012000518ac1712c787e753e93eba7e993e0994d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-workspace-contents--picker-folder.png":"791b14a76227339bf5e01fc4bed94f6e3549d45130e075335b5d3c56e9ba64d4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png":"b8c0f52515d8a4ae0dd9520e1b21a01d528e1583b5054e128945695166bc69ea"
  }
},
{
  "id":"fit",
  "attempt":3,
  "resolution":"Retested with the Quick Chat toolbar changes from main.",
  "revision":"325dd3b0544177a922ef15131d1630517da77621",
  "digest":"83ec53a0e8523e0ddfe204419d5b9a0eb36bae652790d0d541056dc678bf7556",
  "observed":"The trailing edge of Add worked after scrolling. Back and Done accepted Enter and focus returned. French labels fit at 125% after reflow.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-translated.png"],
  "verdict":"pass",
  "review":{
    "phone/landscape":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-landscape.png","simplicity_verdict":"pass","simplicity":"Scrolling brings the final action into reach without dismissing the picker.","visual_verdict":"pass","visual":"The title and Done remain above the last folders and Add at 568 × 320."},
    "phone/resized":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-resized.png","simplicity_verdict":"pass","simplicity":"Back stays available after resizing to 568 × 450.","visual_verdict":"pass","visual":"Search, tabs and first result fit above the bottom action."},
    "phone/narrow":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-narrow.png","simplicity_verdict":"pass","simplicity":"The first folder and extra count summarize eight sources.","visual_verdict":"pass","visual":"At 320px the name shortens before the count and chevron."},
    "phone/long":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-long.png","simplicity_verdict":"pass","simplicity":"Each folder keeps its remove control.","visual_verdict":"pass","visual":"The rows use one column. The last action spans the group."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt":"e0f1be1ad6713c6cd3eca44dde0458eb44ac8fc5c8daf9a769f6979a95fb5651",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-translated.png":"424cfadddc2ae03c825616f94bb6130374f3c87e3973383b4dd41697e2913f1b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-landscape.png":"97fe7390404d15b5be28c82ea6ca22818f24276e89b77b01ec4158fd33f3f18d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-resized.png":"999b558a106805083de97af205c9b381c7af502b77be22a451e2b5cf3528e9e7",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-narrow.png":"be99497db33456d24e439458db48504115fe9e952ecec162a34dedce29dff9d7",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-create-task-repository-selection--picker-long.png":"9b4795496e6e1470b261d3148e5954b5aadf8074043519bffe185af29ff92e6f"
  }
},
{
  "id":"compatibility",
  "attempt":3,
  "resolution":"Retested with the Quick Chat toolbar changes from main.",
  "revision":"325dd3b0544177a922ef15131d1630517da77621",
  "digest":"83ec53a0e8523e0ddfe204419d5b9a0eb36bae652790d0d541056dc678bf7556",
  "observed":"A fine pointer crossed 767 and 768px without losing text. Desktop controls stayed compact. Quick Chat, contention and recovery passed.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "desktop/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--picker-desktop.png","simplicity_verdict":"pass","simplicity":"The inline desktop chips still offer the short Add button.","visual_verdict":"pass","visual":"The name, branch and action stay in one row."},
    "desktop/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--new-task-source-label-desktop.png","simplicity_verdict":"pass","simplicity":"The empty desktop action still opens a popover.","visual_verdict":"pass","visual":"The full desktop label fits its 28px control at 768px."},
    "phone/fine-pointer":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--picker-fine.png","simplicity_verdict":"pass","simplicity":"The compact button appears at 767px with the draft retained.","visual_verdict":"pass","visual":"The button has a 36px face inside its 44px target."},
    "phone/chat":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png","simplicity_verdict":"pass","simplicity":"Quick Chat keeps its source action in the toolbar.","visual_verdict":"pass","visual":"The toolbar remains within the composer."},
    "phone/recovery":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png","simplicity_verdict":"pass","simplicity":"The recovery controls remain accessible after a lost response.","visual_verdict":"pass","visual":"The recovery text and actions remain distinct."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final-checks.txt":"e0f1be1ad6713c6cd3eca44dde0458eb44ac8fc5c8daf9a769f6979a95fb5651",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final-checks.txt":"425283029daa5c5b4c47dc040ad8f9581be28ab212424a7971587630fa2d7a7f",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--picker-desktop.png":"43ac5cf8b9376c0be80ab762c71afa892b73fe12fe02abf1c43cc2ea2a662cc8",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--new-task-source-label-desktop.png":"4441a85b25ecbd46447ed09088d4c739f432456c28d189c6215d601b57e941f1",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/desktop-final/create-task-mixed-repositories--picker-fine.png":"6bea1f757d508abc6ac9ea6fb2bc63f0f47dbf6177bf63a6c2e4e43a6aa7da7d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png":"87cce201ce80bbbde799243694347543b892131c925b12cb031dfa712d151e50",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/integrated/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png":"c3f2650f983be9f6a318147a26df17699f66710ec8736d829e57a7579ad41e04"
  }
},
{
  "id":"summary",
  "attempt":4,
  "resolution":"Verified nested drawers at 767px and keyboard traversal on a short phone.",
  "revision":"7ca99bd98feb87097a76e6eed94df3638ffae048",
  "digest":"2d0eb8833f33e96ee1f1e10424164ffd1ca9c38cf2311ba4dcc4b447538fc704",
  "observed":"All 40 cases passed. The edited base branch returned after removing the leading folder. A pasted URL did not appear in the summary.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/unit2.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/lint"],
  "verdict":"pass",
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/unit2.txt":"16fc9d54815a8805e2ea1a4fce7efddc0a578da4e777d3e767b2fdd1eb376d57",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/checks.txt":"44a90b60731171674e74bf39612a763de541c79512d7a7df3b0e02969487b47d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/lint":"382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2"
  }
},
{
  "id":"entry",
  "attempt":4,
  "resolution":"Verified nested drawers at 767px and keyboard traversal on a short phone.",
  "revision":"7ca99bd98feb87097a76e6eed94df3638ffae048",
  "digest":"2d0eb8833f33e96ee1f1e10424164ffd1ca9c38cf2311ba4dcc4b447538fc704",
  "observed":"Tapping the name opened management. Add and Back kept the draft. Removing the last row exposed scratch, and the empty action opened the tabs.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-selected.png","simplicity_verdict":"pass","simplicity":"The first name and branch share one button above the draft.","visual_verdict":"pass","visual":"The leading edge aligns with the form. The muted branch and chevron stay legible."},
    "phone/manage":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-manage.png","simplicity_verdict":"pass","simplicity":"One group contains the selection and the action to add another source.","visual_verdict":"pass","visual":"A thin divider and aligned plus distinguish Add from removal."},
    "phone/add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-no-matches.png","simplicity_verdict":"pass","simplicity":"Back remains available when the search has no matches.","visual_verdict":"pass","visual":"The empty result sits below the controls and above local creation."},
    "phone/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-empty.png","simplicity_verdict":"pass","simplicity":"The empty action names both available source types.","visual_verdict":"pass","visual":"The full label fits in one line and the scratch hint stays at the bottom."},
    "phone/empty-add":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-empty-add.png","simplicity_verdict":"pass","simplicity":"Empty drafts open on the three tabs with Done.","visual_verdict":"pass","visual":"The header stays apart from results and the bottom action."},
    "phone/add-repositories":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png","simplicity_verdict":"pass","simplicity":"Search uses a full row. The filter remains next to sort and refresh.","visual_verdict":"pass","visual":"The segmented tabs align with the search field. There is no divider under the tabs."},
    "phone/add-folders":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png","simplicity_verdict":"pass","simplicity":"A path and the directory list share the same sheet.","visual_verdict":"pass","visual":"The smaller path hint matches search and the folder action remains reachable."},
    "phone/add-sets":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-sets--picker-add-sets.png","simplicity_verdict":"pass","simplicity":"A single tap applies a set and saves both base branches.","visual_verdict":"pass","visual":"The search hint and segmented tabs keep the same alignment as the other views."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt":"7987410468f46798b55c5fee9c13a1a9ba4c174daa3ce9c358074da470887f6a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-selected.png":"9fbb696046af9230d57f7cbd9b37d92ba9fc3557e3ef17a82452d689702f5782",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-manage.png":"cd1fc0b287dd71a54496db2697df62b2234552e30a2febaed881041a7418e18e",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-no-matches.png":"6981e6d9ef5b5b895b824fdf29e253183880488c89cc7cf911dbad1882044902",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-empty.png":"7e37a6ec6da11119b547a37a82681fdd85a52520fd99373322ffb36e7d932971",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-empty-add.png":"74e1af834b730dd989e433a310db681a5b15b90ef590ab3a9171a90f0b8e3f54",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-add-repositories.png":"c87eb5d5213f723ee30df5f5b0005049bb3c53e5e2c72c1b9bb46f864c1c1616",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-add-folders.png":"b4da6d983a35019a26a86c820fc653f137c357c47469b5f3097a2b0b2142d1cf",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-sets--picker-add-sets.png":"caa98d7d38f3ace17c01e75ade11316cf40a6c3d8f635720b6a20e15308a8740"
  }
},
{
  "id":"mixed",
  "attempt":4,
  "resolution":"Verified nested drawers at 767px and keyboard traversal on a short phone.",
  "revision":"7ca99bd98feb87097a76e6eed94df3638ffae048",
  "digest":"2d0eb8833f33e96ee1f1e10424164ffd1ca9c38cf2311ba4dcc4b447538fc704",
  "observed":"The mixed task retained order and branch data on readback. The folder stayed in position 1. The editable subtask used one sheet.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt"],
  "verdict":"pass",
  "review":{
    "phone/multiple":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png","simplicity_verdict":"pass","simplicity":"Local and remote selections share one ordered list.","visual_verdict":"pass","visual":"The remote name truncates before the settings and remove controls."},
    "phone/folder":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-folder.png","simplicity_verdict":"pass","simplicity":"The folder has a remove action and no branch.","visual_verdict":"pass","visual":"Folder and repository names align above Add."},
    "phone/subtask":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png","simplicity_verdict":"pass","simplicity":"An editable subtask can return from search with Back.","visual_verdict":"pass","visual":"The remote result and provider selector fit inside the sheet."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt":"7987410468f46798b55c5fee9c13a1a9ba4c174daa3ce9c358074da470887f6a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-mixed-repositories--mobile-mixed-repository-task.png":"0e14248a26663e79098101b7012000518ac1712c787e753e93eba7e993e0994d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-workspace-contents--picker-folder.png":"791b14a76227339bf5e01fc4bed94f6e3549d45130e075335b5d3c56e9ba64d4",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-subtask-mixed-repositories--mobile-new-subtask-repository-picker-unclipped.png":"b8c0f52515d8a4ae0dd9520e1b21a01d528e1583b5054e128945695166bc69ea"
  }
},
{
  "id":"fit",
  "attempt":4,
  "resolution":"Verified nested drawers at 767px and keyboard traversal on a short phone.",
  "revision":"7ca99bd98feb87097a76e6eed94df3638ffae048",
  "digest":"2d0eb8833f33e96ee1f1e10424164ffd1ca9c38cf2311ba4dcc4b447538fc704",
  "observed":"The trailing edge of Add worked after scrolling. Back and Done accepted Enter and focus returned. French labels fit at 125% after reflow.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-translated.png"],
  "verdict":"pass",
  "review":{
    "phone/landscape":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-landscape.png","simplicity_verdict":"pass","simplicity":"Scrolling brings the final action into reach without dismissing the picker.","visual_verdict":"pass","visual":"The title and Done remain above the last folders and Add at 568 × 320."},
    "phone/resized":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-resized.png","simplicity_verdict":"pass","simplicity":"Back stays available after resizing to 568 × 450.","visual_verdict":"pass","visual":"Search, tabs and first result fit above the bottom action."},
    "phone/narrow":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-narrow.png","simplicity_verdict":"pass","simplicity":"The first folder and extra count summarize eight sources.","visual_verdict":"pass","visual":"At 320px the name shortens before the count and chevron."},
    "phone/long":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-long.png","simplicity_verdict":"pass","simplicity":"Each folder keeps its remove control.","visual_verdict":"pass","visual":"The rows use one column. The last action spans the group."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt":"7987410468f46798b55c5fee9c13a1a9ba4c174daa3ce9c358074da470887f6a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-translated.png":"424cfadddc2ae03c825616f94bb6130374f3c87e3973383b4dd41697e2913f1b",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-landscape.png":"97fe7390404d15b5be28c82ea6ca22818f24276e89b77b01ec4158fd33f3f18d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-resized.png":"75dcb6e91823770464b9ccbb35740f31bd786ea24b7a60fe1531afe9bebdd3e1",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-narrow.png":"cc413f7d8412c56151d9052207f6aecddeb1596eeb17371face309589b5a4fdf",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-create-task-repository-selection--picker-long.png":"0ad2ae3022cf762dc5b08b906d14b571b9f3dec40c5802c4c5d58f8849739ddc"
  }
},
{
  "id":"compatibility",
  "attempt":4,
  "resolution":"Verified nested drawers at 767px and keyboard traversal on a short phone.",
  "revision":"7ca99bd98feb87097a76e6eed94df3638ffae048",
  "digest":"2d0eb8833f33e96ee1f1e10424164ffd1ca9c38cf2311ba4dcc4b447538fc704",
  "observed":"A fine pointer crossed 767 and 768px without losing text. The mouse selected E2E Repo and main inside nested drawers. Desktop controls stayed compact. Quick Chat, contention and recovery passed.",
  "evidence":["~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final-checks.txt","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/red","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/green","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine-repository.png","~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine-branch.png"],
  "verdict":"pass",
  "review":{
    "desktop/selected":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-desktop.png","simplicity_verdict":"pass","simplicity":"The inline desktop chips still offer the short Add button.","visual_verdict":"pass","visual":"The name, branch and action stay in one row."},
    "desktop/empty":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--new-task-source-label-desktop.png","simplicity_verdict":"pass","simplicity":"The empty desktop action still opens a popover.","visual_verdict":"pass","visual":"The full desktop label fits its 28px control at 768px."},
    "phone/fine-pointer":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine.png","simplicity_verdict":"pass","simplicity":"The compact button appears at 767px with the draft retained.","visual_verdict":"pass","visual":"The button has a 36px face inside its 44px target."},
    "phone/chat":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png","simplicity_verdict":"pass","simplicity":"Quick Chat keeps its source action in the toolbar.","visual_verdict":"pass","visual":"The toolbar remains within the composer."},
    "phone/recovery":{"capture":"~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png","simplicity_verdict":"pass","simplicity":"The recovery controls remain accessible after a lost response.","visual_verdict":"pass","visual":"The recovery text and actions remain distinct."}
  },
  "sha256":{
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final-checks.txt":"7987410468f46798b55c5fee9c13a1a9ba4c174daa3ce9c358074da470887f6a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final-checks.txt":"954c31b1332f19416e489a3b30f9921220983567f42a9404af9d1263cae40a42",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/red":"2fd6f5dd767d048795cf3b9799ff4066f36b089f73db2ae423530524a80385f7",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/green":"28e546070d3734caf6ee1db037a661fc838c93a4789e5845497f414c5777a83a",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine-repository.png":"16517b42705b606082e862e6d77e927ff7992edfdde4ee3006d10daff4379bdd",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine-branch.png":"7643d65e1d3daec8860965eefca46e227b64b12b0ebcc26071b78298fd2b3961",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-desktop.png":"65e3cfe02f96d07723e504d821dd9a34c7a295ac30d16a1f235e16ad6fac9279",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--new-task-source-label-desktop.png":"e66458dec8692c91e193acfb28661571220e5ea9d7abbe3f8265cb5711ecb972",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/desktop-final/create-task-mixed-repositories--picker-fine.png":"6bea1f757d508abc6ac9ea6fb2bc63f0f47dbf6177bf63a6c2e4e43a6aa7da7d",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-quick-chat-opening-composer--source-picker-focus-return-phone.png":"87cce201ce80bbbde799243694347543b892131c925b12cb031dfa712d151e50",
    "~/.cache/kdev-control/runs/mobile-picker-f7e2/spacious/fix/phone-final/mobile-task-create-recovery--task-create-recovery-phone.png":"7eaead8dda21749436a4d001112f84c306ec4e7142c7d56673f4602ffa83f2b6"
  }
}
]
```
