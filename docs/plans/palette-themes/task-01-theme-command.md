---
id: "01-theme-command"
specification_version: 1
title: "Select an application theme from the palette"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-APP-THEMES-003
acceptance_criteria:
  - AC-UI-APP-THEMES-003.1
  - AC-UI-APP-THEMES-003.2
  - AC-UI-APP-THEMES-003.3
  - AC-UI-APP-THEMES-003.4
  - AC-UI-APP-THEMES-003.5
system_design:
  - ../../specs/ui/system-design/application-themes.md
---

# Task 01: Select an application theme from the palette

## Summary

Connect nested commands to the theme provider. Keep the saved choice
consistent across the palette, Appearance and reload.

## In scope

- Start with a failing test for a selection without cached colors. Add
  guarded loading and reuse the provider's storage and rendering path.
- Register a localized Preferences command with stable child IDs and keywords.
  Keep the quick switch and Settings discovery intact.
- Protect drafts, surface failures, test both layouts and update the Appearance guide.

## Out of scope

Package management, backend changes, renderer changes and new palette modes.

## Acceptance

1. Users can find and select each eligible choice by keyboard and touch.
   Back restores the query without changing the theme.
2. The first selection works after a fresh load. The exact choice survives
   reload and appears in Settings.
3. Failed or obsolete requests cannot overwrite the saved choice. Appearance
   retains unsaved edits.

## ASCII UI preview

[Full views and behavior](plan.md#ascii-ui-preview). UI-01 and UI-02 cover
AC-UI-APP-THEMES-003.1 through .3. UI-03 covers .4 and .5.

```text
UI-01: Desktop dialog
  Change theme >
  Switch to Light Mode
[< Change theme] [ Search themes...  ]
  System   (first row)
  Light
  Dark
  Midnight          *
  Aurora

UI-02: Phone drawer
                        [X]
[< Change theme]
[ aurora                  ]
  Midnight          *
  Aurora
  Dawn
  Aurora

UI-03: Recovery on either layout
[ Could not change the theme. Try again.            ]
[ Save or discard your theme preview in Appearance. ]
```

Keep search and Back above one scrolling list. The checkmark identifies the saved
choice. Names and spacing are examples. Show only the relevant error.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/global-commands.tsx",
    "apps/web/components/global-commands.test.tsx",
    "apps/web/components/command-panel.tsx",
    "apps/web/components/command-panel-results.tsx",
    "apps/web/components/command-panel-footer.tsx",
    "apps/web/components/command-panel-dialog.tsx",
    "apps/web/hooks/use-command-children.ts",
    "apps/web/lib/commands/types.ts",
    "apps/web/lib/commands/search.ts",
    "apps/web/components/theme/app-theme.tsx",
    "apps/web/components/theme/app-theme.test.tsx",
    "apps/web/components/theme/theme-toggle.ts",
    "apps/web/components/settings/general-settings.tsx",
    "apps/web/components/settings/general-settings.test.tsx",
    "apps/web/components/settings/theme-settings-card.tsx",
    "apps/web/hooks/domains/plugins/theme-loader.ts",
    "apps/web/hooks/domains/plugins/use-theme-inventory.ts",
    "apps/web/hooks/domains/plugins/use-theme-inventory.test.ts",
    "apps/web/lib/api/domains/themes-api.ts",
    "apps/web/lib/state/slices/plugins/plugins-slice.ts",
    "apps/web/lib/theme/theme-resolver.ts",
    "apps/web/lib/theme/theme-types.ts",
    "apps/web/lib/theme/theme-dom.ts",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/fr/common.json",
    "apps/web/src/locales/ja/common.json",
    "apps/web/src/locales/ko/common.json",
    "apps/web/src/locales/pt-pt/common.json",
    "apps/web/src/locales/zh-cn/common.json",
    "apps/web/src/locales/zh-hk/common.json",
    "apps/web/src/locales/zh-tw/common.json",
    "apps/web/src/locales/pseudo/common.json",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/helpers/pr-capture.ts",
    "apps/packages/ui/src/command.tsx",
    "apps/web/e2e/tests/settings/theme-flow.ts",
    "apps/web/e2e/tests/settings/application-themes.spec.ts",
    "apps/web/e2e/tests/settings/mobile-application-themes.spec.ts",
    "docs/public/appearance.md"
  ],
  "scenarios": [
    {
      "id": "choices",
      "owner": "01-theme-command",
      "ac": ["AC-UI-APP-THEMES-003.1","AC-UI-APP-THEMES-003.3"],
      "setup": "Render GlobalCommands with System on a dark OS, then duplicate variant names and a missing saved reference.",
      "action": "Filter children by name and package. Change locale and remove a package.",
      "expected": "Unique stable choices follow the inventory. Only an exact saved match has a checkmark. The mode switch still targets Light.",
      "check": "Vitest global-commands.test.tsx with real command search and locale switching. Retain the report.",
      "surfaces": []
    },
    {
      "id": "keyboard",
      "owner": "01-theme-command",
      "ac": ["AC-UI-APP-THEMES-003.1","AC-UI-APP-THEMES-003.2","AC-UI-APP-THEMES-003.3"],
      "setup": "Use a fresh desktop page with Dark saved and Monokai study installed but never selected.",
      "action": "Search theme, enter Change theme, filter, press Escape and check the prior query. Reopen, select the variant with Enter, reload, inspect Appearance and return to System.",
      "expected": "Browsing changes nothing. Selection closes the dialog on the same route. The colors and checkmark survive reload. System follows an OS change.",
      "check": "Chromium application-themes.spec.ts. Record the request, exact storage value, computed background and captures. Exercise the quick switch too.",
      "surfaces": ["desktop/command","desktop/choices","desktop/restored","desktop/system"]
    },
    {
      "id": "touch",
      "owner": "01-theme-command",
      "ac": ["AC-UI-APP-THEMES-003.1","AC-UI-APP-THEMES-003.2","AC-UI-APP-THEMES-003.3"],
      "setup": "Use the phone board and a long installed list with a distinctive last choice.",
      "action": "Tap app navigation, Search tasks, Commands and Change theme. Filter, tap Back, check the query, reopen, scroll and tap the final variant. Reload.",
      "expected": "The drawer stays contained. Back preserves the theme. The last row is reachable and the exact theme persists.",
      "check": "Mobile Chrome mobile-application-themes.spec.ts. Measure targets and overflow, read the reference and colors, and capture the drawer and result.",
      "surfaces": ["phone/command","phone/filtered","phone/last-row","phone/restored","narrow-767/choices","desktop-768/choices"]
    },
    {
      "id": "recovery",
      "owner": "01-theme-command",
      "ac": ["AC-UI-APP-THEMES-003.2","AC-UI-APP-THEMES-003.4"],
      "setup": "Start from a saved built-in. Intercept the uncached definition request.",
      "action": "Fail the request, reopen and retry. Separately delay the response across a newer selection, removal or owner change. Reject a storage write.",
      "expected": "A current failure explains retry and preserves saved and visible state. Retry succeeds. Superseded completions have no effect.",
      "check": "Chromium and mobile application theme specs for failure and retry. Vitest app-theme.test.tsx for deferred responses and storage failures. Save reports and captures.",
      "surfaces": ["desktop/error","desktop/retry","phone/error","phone/retry"]
    },
    {
      "id": "draft",
      "owner": "01-theme-command",
      "ac": ["AC-UI-APP-THEMES-003.5"],
      "setup": "In Appearance, edit Chat animations and preview another theme.",
      "action": "Try Change theme. Discard the preview, edit only Chat animations and select a theme from the palette. Discard the remaining edit.",
      "expected": "The first action explains the conflict and preserves both edits. The second updates only the theme. Discard keeps the palette choice.",
      "check": "Chromium application-themes.spec.ts and Vitest general-settings.test.tsx. Capture preview feedback, field values and dirty state. Delay an unrelated Save response in the unit test.",
      "surfaces": ["desktop/preview-conflict","desktop/dirty-setting"]
    }
  ]
}
```

## Verification

The highest risk is a first switch that silently fails because the provider
only knows the descriptor. Split the installation step from `importAndSelectTheme`
in `theme-flow.ts`. Preserve existing import coverage. Start the new flow on a
fresh page with Dark saved. Arm the definition response wait before Enter.
Check the exact inventory reference, a computed background of `#272822` and
the Appearance value after reload. A dark class alone cannot prove success.
Remove fixture packages in cleanup.

For each rendered state, follow the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Inspect focus, Back, full-row hit testing, long names and safe areas.
Check the phone drawer at Pixel 5 size. Measure at least 44px per target
there and at 767px with a fine pointer. Check desktop density at 768px.
Record the revision, commands, observed effects and private evidence hashes.
Give separate verdicts for simplicity and visual quality per layout.

Run from the repository root. Generate Traditional Chinese and pseudo catalogs
after adding the new messages. Inspect the diff before verification.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/global-commands.test.tsx components/theme/app-theme.test.tsx components/settings/general-settings.test.tsx hooks/domains/plugins/use-theme-inventory.test.ts)
(cd apps/web && pnpm run i18n:check && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/application-themes.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-application-themes.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/global-commands.tsx`, `theme/app-theme.tsx` and
  `settings/general-settings.tsx` with their adjacent tests.
- `apps/web/hooks/domains/plugins/{theme-loader,use-theme-inventory}.ts`.
- `apps/web/components/command-panel-results.tsx` and `command-panel-footer.tsx`
  for narrow fine-pointer targets if necessary.
- `apps/web/src/locales/*/common.json` and the three settings E2E files in Scenarios.
- `docs/public/appearance.md`.

## Dependencies

None.

## Risks

The active theme loader cancels older requests. Keep preparation of the next
choice independent of an active theme request. Check the latest store state
after awaiting content.

## Parallelism

Sequential.

## Inputs

Use [REQ-UI-APP-THEMES-003](../../specs/ui/requirements/application-themes.md#req-ui-app-themes-003-theme-selection-from-the-command-palette)
and [Command palette selection](../../specs/ui/system-design/application-themes.md#command-palette-selection).
Follow the phone entry in `e2e/tests/task/mobile-recent-task-status.spec.ts`
and nested navigation in `mobile-command-palette-task-actions.spec.ts`.

## Results

The commands in Verification passed on Linux with the changes in this
checkout. The managed browser runs used Desktop Chrome at 1280 × 720,
a fine pointer at 767 and 768 × 800, and Pixel 5 emulation at 393 × 727.
The touch test added 28 fixture rows before a real installed variant.
The import, definition request, save and reload used the running application.

- Before implementation, eight unit tests failed. The choices and selection
  action were missing. Appearance also kept System when the saved theme
  changed. Three desktop cases and one phone case could not find Change theme.
- The provider now loads a first selection before saving. A request loses
  authority on a later choice, preview or account change. Appearance rebases
  clean fields. The storage failure test now spies on the test environment's
  actual storage object.
- Early browser setup failed on service startup, Chromium dependencies and
  an outdated backend binary. Isolating the host configuration, loading the
  browser libraries and rebuilding the artifacts resolved these failures.
  A later desktop run stopped with exit 143 after three passes. Repeating
  the full suite with `--no-build` on those same artifacts passed all four.
- Lint flagged the provider length, nested condition and test complexity.
  Extracting the preference hook and Back check and simplifying the package
  label fixed all three. The final runs passed 38 focused unit tests, 63
  related tests, four desktop cases and two phone cases. Type checking,
  lint, localization, documentation, specification and diff checks passed.
  The localization check still reports unused catalog entries.
- UI-01 and UI-02 use the shared trailing checkmark and one search field.
  The phone header fits on one line in the tested locale. UI-03 uses the
  existing notification area. The review below records each rendered state.
  Review the uncached request and cancellation path first.

The first failures and the final runs have separate private reports.
The first attempts cover the original implementation. The second attempts
cover the review corrections. Three regression checks first reproduced a
stale preview, a stale commit and a write over a second tab's choice.
The provider now guards delayed writes with the selection revision and
stored value. Appearance restores previews only after a real theme commit.
All 40 focused and 90 related tests passed. Both browser suites passed
again with the same layouts. Web and documentation checks passed.

```json
[
  {
    "id": "choices",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9 with unstaged changes",
    "digest": "20abd687c8279cc91409c4fde33c5dbea3da19e93d4dfd9bf1aff92e5621fd92",
    "observed": "Localized choices kept separate IDs for Night variants. Search found a package and its ID. Only System was checked. Removing the saved variant cleared the mark. The quick action still offered Light.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/adjacent.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/red-unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/lint.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/lint.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/i18n:check.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/typecheck.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt": "10b7dd5ef039cffdc081f9063b5d3c796c23a01ab8121caf8252b19fccb7df9b",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/adjacent.txt": "6fd84516907d2a43cfea5bbcb65b25adbb709ac44b313ed0154d646d2db2ca95",
      "~/.cache/kdev-control/runs/palette-2f45080d/red-unit.txt": "4374ad0e1fdea49dd1c1753e40e9a18f4569120361852a584248f32306349530",
      "~/.cache/kdev-control/runs/palette-2f45080d/lint.txt": "c67407b79f075d73b8b0e28f3f9491689c812d901eb308cb27a7b5205da2275d",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/lint.txt": "e96ad539e0c1944c230b17e8370062415d6aaad13adb12a76888004f9ffc7758",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/i18n:check.txt": "d9648de667c9696b9f80b003d0ec39989b5aad588f00e9ad06375572381da212",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/typecheck.txt": "7c16f6d7276938bfee1fc52dee80921444d73db889ad229d47765c8d8c1935ce",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/docs.txt": "979828f9cc9b300e6965f8ac6b745fd543980bf96bbfb67fa044c52d7cfb9f33"
    }
  },
  {
    "id": "keyboard",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9 with unstaged changes",
    "digest": "20abd687c8279cc91409c4fde33c5dbea3da19e93d4dfd9bf1aff92e5621fd92",
    "observed": "Escape restored the query. Enter selected the uncached Monokai study on the same board. The exact theme reference and #272822 survived reload. Appearance showed Monokai study. System tracked both OS modes and the quick switch persisted Dark.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop-red2.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop2-terminated.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/red-e2e.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop-red.txt"
    ],
    "review": {
      "desktop/command": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-command.png",
        "simplicity_verdict": "pass",
        "simplicity": "The exact match comes first. The arrow shows the next step.",
        "visual_verdict": "pass",
        "visual": "The icon and action share a row. Settings results remain in their own group."
      },
      "desktop/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The three built-ins and installed theme share one list and one filter.",
        "visual_verdict": "pass",
        "visual": "The dark theme has a trailing check while System has focus. Users can distinguish the two."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filtering returns the selected variant directly after reload.",
        "visual_verdict": "pass",
        "visual": "The check stays at the right edge with room for the name and keyboard hints."
      },
      "desktop/system": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-system.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current choice appears in Appearance without an extra save.",
        "visual_verdict": "pass",
        "visual": "System remains legible in the picker as the page follows the light OS setting."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt": "f8cba85339a55b32cb9044d6acc0df3083e2f12280f4a2a46d4fed858a9de8d0",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop-red2.txt": "2a6c5088cd433365da1f842aaf13af83ff97c1a713f8316424f255c05ef35f53",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop2-terminated.txt": "6b1b9fb45eaf3e95535d3e064eacb1916b7c55ff85a8473adda9dca17cb35278",
      "~/.cache/kdev-control/runs/palette-2f45080d/red-e2e.txt": "9b86ff669dccc657dc220f140da7767acebffd2dace49d2de0006bccb996f4ca",
      "~/.cache/kdev-control/runs/palette-2f45080d/desktop-red.txt": "c963a361ed157d3d762e0eaade79e2c20ad9f24eea12b59990f0572f5fd5ad27",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-command.png": "d950337c316ef44a4e78b8b5e8adce82b7241585d0146d80f30de1301a70890d",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-choices.png": "a9c43fb721dbaccb15df1ad74c10805afa2c44ea7b6dc6803b3ee9874d133484",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-restored.png": "ab2bd39e7181520f09ccd27041d65dbf2ad62c7bb8acd8702af91ff0bc87df45",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-system.png": "253e7d817652c634d22a62776c217c5768bf871ef101cc435d83782ddd39a327"
    }
  },
  {
    "id": "touch",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9 with unstaged changes",
    "digest": "20abd687c8279cc91409c4fde33c5dbea3da19e93d4dfd9bf1aff92e5621fd92",
    "observed": "Back restored the query. The last of 32 items was fully visible and at least 44px tall with no horizontal overflow. A tap selected the installed variant. Reload restored its colors and checkmark. The fine-pointer row was at least 44px at 767px and compact at 768px.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/final/mobile.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red3.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red2.txt"
    ],
    "review": {
      "phone/command": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-command.png",
        "simplicity_verdict": "pass",
        "simplicity": "Typing Change theme puts the action first. The arrow shows that it opens another list.",
        "visual_verdict": "pass",
        "visual": "The label and arrow fit between the drawer insets. The active Commands tab stays distinct."
      },
      "phone/filtered": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-filtered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query leaves a single variant. Back returns to the original search.",
        "visual_verdict": "pass",
        "visual": "The short query fits beside Back. The highlight spans the row and its label remains readable."
      },
      "phone/last-row": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-last-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "The header stays available at the end of one scrollable list.",
        "visual_verdict": "pass",
        "visual": "Monokai study clears the bottom inset. Its full target is visible below the longer package rows."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single checkmark confirms the choice after reload.",
        "visual_verdict": "pass",
        "visual": "The mark has clear space at the right edge of the highlighted row."
      },
      "narrow-767/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/narrow-767-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "Back and filtering stay together above the three built-ins.",
        "visual_verdict": "pass",
        "visual": "The inset drawer provides full-width 44px rows with room for the check."
      },
      "desktop-768/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-768-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The dialog keeps the same actions at the layout boundary.",
        "visual_verdict": "pass",
        "visual": "Compact rows fit between the header and shortcut hints. No labels overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/final/mobile.txt": "0413144ea95929f4063b1a29b506b2a7853b5c18c56a724c6577d3a3097da27f",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt": "f8cba85339a55b32cb9044d6acc0df3083e2f12280f4a2a46d4fed858a9de8d0",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red3.txt": "d39a4e388e362223ae6046ec3c4c4972854f88053235ab77dabf87e5c9a57836",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red.txt": "44ecc09add3e8c71dccf6935808704f6bef16871be239f98e9eba723f1e16f4d",
      "~/.cache/kdev-control/runs/palette-2f45080d/mobile-red2.txt": "2031368c1528c030351ca675d952cd7178751bd6428fdd43e4ec6076d226ca4d",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-command.png": "d2c820dcf2d8a76970c05788a72ba1df61415f521afe1c49394b9bf8c3f2c0f6",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-filtered.png": "282d90ee367027a519f8e030bb20f81c3d1d8c4867f739a7416392558eaccee7",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-last-row.png": "dca4e53f54971228f05f8940ce4a5fb4b78728ad119b71bae007cae33e226ac2",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-restored.png": "734010a1293d4ef5a7fabeaf1858e14cbe1c957c5465e365ddd3c884fba23564",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/narrow-767-choices.png": "5443dd10c060ac31766a3298af57d7fe409ae180d003728651e6ddb133ce10cd",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-768-choices.png": "3e97ff213f752e47c8f7160580e64b009826613951f3fde888e846027a151389"
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9 with unstaged changes",
    "digest": "20abd687c8279cc91409c4fde33c5dbea3da19e93d4dfd9bf1aff92e5621fd92",
    "observed": "HTTP 503 kept Dark and showed retry guidance on both layouts. HTTP 200 on retry applied the imported variant. Delayed responses after a newer action, removal or logout did not change the stored choice. A rejected write kept Dark.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/mobile.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/provider.txt"
    ],
    "review": {
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry message keeps the user on the board.",
        "visual_verdict": "pass",
        "visual": "The icon and short text are clear against the red panel. The page keeps its prior colors."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting again returns directly to the board.",
        "visual_verdict": "pass",
        "visual": "The notification clears and the new background fills the board without moving the columns."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "One short message tells the user to retry without leaving the board.",
        "visual_verdict": "pass",
        "visual": "The warning icon and text fit within the top inset. The board keeps its dark background."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer closes on selection. The heading and column stay in place.",
        "visual_verdict": "pass",
        "visual": "The new background appears behind the same navigation. The old message clears."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt": "10b7dd5ef039cffdc081f9063b5d3c796c23a01ab8121caf8252b19fccb7df9b",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt": "f8cba85339a55b32cb9044d6acc0df3083e2f12280f4a2a46d4fed858a9de8d0",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/mobile.txt": "0413144ea95929f4063b1a29b506b2a7853b5c18c56a724c6577d3a3097da27f",
      "~/.cache/kdev-control/runs/palette-2f45080d/provider.txt": "df407bd3a675782d5b9a22ccc4df50959af879d37e39ed85488039d76f4d7c97",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-error.png": "9eb14fc7554257d2f4dccc43df61288454695a4ce97b8a7b6cf76291d1609e54",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-retry.png": "e00420d837eeff5d83a5b0ceba3e7c9d61e82c219965d25a45d0f350584392da",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-error.png": "e2306eaad9a76d57f46aa84a1a273e6c04c081ea4230363d42c40fe453fb6fcc",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/phone-retry.png": "d136653da28d1bdd0972e8db9c18eea76cd0ca033f5ff870cd130392a317720b"
    }
  },
  {
    "id": "draft",
    "attempt": 1,
    "revision": "a6c2b6791ab5cb43fc172650abf8a2f689d98cf9 with unstaged changes",
    "digest": "20abd687c8279cc91409c4fde33c5dbea3da19e93d4dfd9bf1aff92e5621fd92",
    "observed": "The preview and Chat animations edit survived the attempted switch. After Reset, a new switch updated only Color Theme. Reset and a delayed settings response preserved the new theme.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt"
    ],
    "review": {
      "desktop/preview-conflict": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-preview-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message explains how to finish the preview. Save and Reset remain available.",
        "visual_verdict": "pass",
        "visual": "The message sits above the edited rows. The two unsaved controls retain their outlines."
      },
      "desktop/dirty-setting": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-dirty-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The palette selection leaves only the unrelated edit for Reset or Save.",
        "visual_verdict": "pass",
        "visual": "The theme outline clears and the animation outline stays. On a rapid retry the previous message briefly remains above the controls."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop.txt": "f8cba85339a55b32cb9044d6acc0df3083e2f12280f4a2a46d4fed858a9de8d0",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/unit.txt": "10b7dd5ef039cffdc081f9063b5d3c796c23a01ab8121caf8252b19fccb7df9b",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-preview-conflict.png": "6a4d0991958217abe4e27116600d3c4972456354248e4a77cf5d9e3ae7bced4e",
      "~/.cache/kdev-control/runs/palette-2f45080d/final/desktop-dirty-setting.png": "d7dc9239e2b1e24fb0ea8702936c188a7d33dd9b0bfc0546c5be819e6498d045"
    }
  },
  {
    "id": "choices",
    "attempt": 2,
    "revision": "3dfef422aeeed45e698605ec154efe91187c2875 with unstaged corrections",
    "digest": "09970d015008491f47b7d692a4f5f10555fd612da50304e33bb16a471f14c982",
    "observed": "Localized choices kept separate IDs for Night variants. Search found a package and its ID. Only System was checked. Removing the saved variant cleared the mark. The quick action still offered Light.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/adjacent.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/lint.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/i18n:check.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/typecheck.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/docs.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt": "55fceac0538e28f75d3666e3c4c67d00b6128473ed43800951cd9a91c27059af",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/adjacent.txt": "0572f81f81ab80bfc0a97dad8ebbf99a7b5dfd89b2f1a03ba197e6dc98b68abc",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/lint.txt": "e96ad539e0c1944c230b17e8370062415d6aaad13adb12a76888004f9ffc7758",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/i18n:check.txt": "d9648de667c9696b9f80b003d0ec39989b5aad588f00e9ad06375572381da212",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/typecheck.txt": "9622235bbd1c0fadd95baf2e51d7bda7e9b942fedc125e786e941043dc4a6a1f",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/docs.txt": "5d550b7d6fd14aa26b145c2efea88b1755394282e571de083bf70367699552b9"
    },
    "resolution": "Rechecked the selection flow after guarding delayed theme writes."
  },
  {
    "id": "keyboard",
    "attempt": 2,
    "revision": "3dfef422aeeed45e698605ec154efe91187c2875 with unstaged corrections",
    "digest": "09970d015008491f47b7d692a4f5f10555fd612da50304e33bb16a471f14c982",
    "observed": "Escape restored the query. Enter selected the uncached Monokai study on the same board. The exact theme reference and #272822 survived reload. Appearance showed Monokai study. System tracked both OS modes and the quick switch persisted Dark.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt"
    ],
    "review": {
      "desktop/command": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-command.png",
        "simplicity_verdict": "pass",
        "simplicity": "The exact match comes first. The arrow shows the next step.",
        "visual_verdict": "pass",
        "visual": "The icon and action share a row. Settings results remain in their own group."
      },
      "desktop/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The three built-ins and installed theme share one list and one filter.",
        "visual_verdict": "pass",
        "visual": "The dark theme has a trailing check while System has focus. Users can distinguish the two."
      },
      "desktop/restored": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filtering returns the selected variant directly after reload.",
        "visual_verdict": "pass",
        "visual": "The check stays at the right edge with room for the name and keyboard hints."
      },
      "desktop/system": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-system.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current choice appears in Appearance without an extra save.",
        "visual_verdict": "pass",
        "visual": "System remains legible in the picker as the page follows the light OS setting."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt": "7d014607f4181111a77062bf941799d66191cb00e6a6805ea9d70c44d8eaa93f",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-command.png": "f96b1b1b38e6187bcdb091fd043214b4ddb7520a3a8c502eb7bafa9ed7339e41",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-choices.png": "899894cbf18c8eed58303358a5a705b24fe68d7f279e4aaad330972c31d8b3c3",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-restored.png": "ab2bd39e7181520f09ccd27041d65dbf2ad62c7bb8acd8702af91ff0bc87df45",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-system.png": "253e7d817652c634d22a62776c217c5768bf871ef101cc435d83782ddd39a327"
    },
    "resolution": "Rechecked the selection flow after guarding delayed theme writes."
  },
  {
    "id": "touch",
    "attempt": 2,
    "revision": "3dfef422aeeed45e698605ec154efe91187c2875 with unstaged corrections",
    "digest": "09970d015008491f47b7d692a4f5f10555fd612da50304e33bb16a471f14c982",
    "observed": "Back restored the query. The last of 32 items was fully visible and at least 44px tall with no horizontal overflow. A tap selected the installed variant. Reload restored its colors and checkmark. The fine-pointer row was at least 44px at 767px and compact at 768px.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/mobile.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt"
    ],
    "review": {
      "phone/command": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-command.png",
        "simplicity_verdict": "pass",
        "simplicity": "Typing Change theme puts the action first. The arrow shows that it opens another list.",
        "visual_verdict": "pass",
        "visual": "The label and arrow fit between the drawer insets. The active Commands tab stays distinct."
      },
      "phone/filtered": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-filtered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query leaves a single variant. Back returns to the original search.",
        "visual_verdict": "pass",
        "visual": "The short query fits beside Back. The highlight spans the row and its label remains readable."
      },
      "phone/last-row": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-last-row.png",
        "simplicity_verdict": "pass",
        "simplicity": "The header stays available at the end of one scrollable list.",
        "visual_verdict": "pass",
        "visual": "Monokai study clears the bottom inset. Its full target is visible below the longer package rows."
      },
      "phone/restored": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single checkmark confirms the choice after reload.",
        "visual_verdict": "pass",
        "visual": "The mark has clear space at the right edge of the highlighted row."
      },
      "narrow-767/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/narrow-767-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "Back and filtering stay together above the three built-ins.",
        "visual_verdict": "pass",
        "visual": "The inset drawer provides full-width 44px rows with room for the check."
      },
      "desktop-768/choices": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-768-choices.png",
        "simplicity_verdict": "pass",
        "simplicity": "The dialog keeps the same actions at the layout boundary.",
        "visual_verdict": "pass",
        "visual": "Compact rows fit between the header and shortcut hints. No labels overlap."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/mobile.txt": "389eedbbeb381e37bc5d5b068a90b93b2557d87bf4cc0565bdeef6452eacb306",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt": "7d014607f4181111a77062bf941799d66191cb00e6a6805ea9d70c44d8eaa93f",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-command.png": "d2c820dcf2d8a76970c05788a72ba1df61415f521afe1c49394b9bf8c3f2c0f6",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-filtered.png": "282d90ee367027a519f8e030bb20f81c3d1d8c4867f739a7416392558eaccee7",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-last-row.png": "dca4e53f54971228f05f8940ce4a5fb4b78728ad119b71bae007cae33e226ac2",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-restored.png": "734010a1293d4ef5a7fabeaf1858e14cbe1c957c5465e365ddd3c884fba23564",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/narrow-767-choices.png": "5443dd10c060ac31766a3298af57d7fe409ae180d003728651e6ddb133ce10cd",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-768-choices.png": "215286d267a416bb3790a17267e013280df41edf74fe26dbb55d20ae53b9ba0c"
    },
    "resolution": "Rechecked the selection flow after guarding delayed theme writes."
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "3dfef422aeeed45e698605ec154efe91187c2875 with unstaged corrections",
    "digest": "09970d015008491f47b7d692a4f5f10555fd612da50304e33bb16a471f14c982",
    "observed": "HTTP 503 kept Dark and showed retry guidance on both layouts. HTTP 200 on retry applied the imported variant. Delayed responses after a newer action, removal or logout did not change the stored choice. A rejected write kept Dark. A simulated write from another tab kept Light when the earlier download finished.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/mobile.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/review-red"
    ],
    "review": {
      "desktop/error": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry message keeps the user on the board.",
        "visual_verdict": "pass",
        "visual": "The icon and short text are clear against the red panel. The page keeps its prior colors."
      },
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "Selecting again returns directly to the board.",
        "visual_verdict": "pass",
        "visual": "The notification clears and the new background fills the board without moving the columns."
      },
      "phone/error": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "One short message tells the user to retry without leaving the board.",
        "visual_verdict": "pass",
        "visual": "The warning icon and text fit within the top inset. The board keeps its dark background."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer closes on selection. The heading and column stay in place.",
        "visual_verdict": "pass",
        "visual": "The new background appears behind the same navigation. The old message clears."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt": "55fceac0538e28f75d3666e3c4c67d00b6128473ed43800951cd9a91c27059af",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt": "7d014607f4181111a77062bf941799d66191cb00e6a6805ea9d70c44d8eaa93f",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/mobile.txt": "389eedbbeb381e37bc5d5b068a90b93b2557d87bf4cc0565bdeef6452eacb306",
      "~/.cache/kdev-control/runs/palette-2f45080d/review-red": "c3fa140a67c5d6c145a0c9b2178da904bc78435d30ec7e3d975d21df3b26194c",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-error.png": "51135ac77d9d2d1363097dcd744de50b6ee5c209799888cab62c6c616c3679d7",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-retry.png": "5cd115a9567c2d6853be1b49e683f241995e7a94a1f08fa3c3e954e0fbc9c3ce",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-error.png": "e2306eaad9a76d57f46aa84a1a273e6c04c081ea4230363d42c40fe453fb6fcc",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/phone-retry.png": "d136653da28d1bdd0972e8db9c18eea76cd0ca033f5ff870cd130392a317720b"
    },
    "resolution": "Rechecked the selection flow after guarding delayed theme writes."
  },
  {
    "id": "draft",
    "attempt": 2,
    "revision": "3dfef422aeeed45e698605ec154efe91187c2875 with unstaged corrections",
    "digest": "09970d015008491f47b7d692a4f5f10555fd612da50304e33bb16a471f14c982",
    "observed": "The preview and Chat animations edit survived the attempted switch. After Reset, a new switch updated only Color Theme. Reset and a delayed settings response preserved the new theme. A delayed response with or without a submitted theme did not call commit or preview after the palette saved Dark.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt",
      "~/.cache/kdev-control/runs/palette-2f45080d/review-red"
    ],
    "review": {
      "desktop/preview-conflict": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-preview-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message explains how to finish the preview. Save and Reset remain available.",
        "visual_verdict": "pass",
        "visual": "The message sits above the edited rows. The two unsaved controls retain their outlines."
      },
      "desktop/dirty-setting": {
        "capture": "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-dirty-setting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The palette selection leaves only the unrelated edit for Reset or Save.",
        "visual_verdict": "pass",
        "visual": "The theme outline clears and the animation outline stays. On a rapid retry the previous message briefly remains above the controls."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop.txt": "7d014607f4181111a77062bf941799d66191cb00e6a6805ea9d70c44d8eaa93f",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/unit.txt": "55fceac0538e28f75d3666e3c4c67d00b6128473ed43800951cd9a91c27059af",
      "~/.cache/kdev-control/runs/palette-2f45080d/review-red": "c3fa140a67c5d6c145a0c9b2178da904bc78435d30ec7e3d975d21df3b26194c",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-preview-conflict.png": "6a4d0991958217abe4e27116600d3c4972456354248e4a77cf5d9e3ae7bced4e",
      "~/.cache/kdev-control/runs/palette-2f45080d/recheck/desktop-dirty-setting.png": "d7dc9239e2b1e24fb0ea8702936c188a7d33dd9b0bfc0546c5be819e6498d045"
    },
    "resolution": "Rechecked the selection flow after guarding delayed theme writes."
  }
]
```
