---
id: "03-select-views"
specification_version: 1
title: "Select and recover working file views"
status: done
wave: 2
depends_on:
  - "01-register-views"
  - "02-project-files"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CHANGES-VIEWS-001
acceptance_criteria:
  - AC-PLUGINS-CHANGES-VIEWS-001.2
  - AC-PLUGINS-CHANGES-VIEWS-001.3
  - AC-PLUGINS-CHANGES-VIEWS-001.4
  - AC-PLUGINS-CHANGES-VIEWS-001.5
  - AC-PLUGINS-CHANGES-VIEWS-001.6
system_design:
  - ../../specs/plugins/system-design/changes-views.md
---

# Task 03: Select and recover working file views

## Summary

Connect the official and plugin renderers to the shared timeline. Deliver a reversible personal choice with a working external-style example and real host checks.

## In scope

- Resolve the selected descriptor from the committed registry. Apply the projection before range selection. Retain the native flat/tree implementation, compact phone rows, collapsed sections, history, file actions and viewport. Include heading row estimates for touch and desktop.
- Use a shared scoped chooser above the Changes scroll owner with desktop menu and mobile picker. Persist choices in this browser by user and resolved task workspace. Test missing and mismatched scope, malformed storage, failed writes, replacement and recovery. Localize across all supported catalogs and generate derived locales.
- Extend the real E2E plugin fixture source with an optional By layer provider for apps/web, tests and other files, and a deliberately invalid choice for recovery. Use the managed build to regenerate its tracked mirror. Document the controls and trusted code boundary in public plugin guidance.

## Out of scope

Fork editor, remote package publishing, general app manifests, arbitrary React panel takeover, session restarts, changing the existing user layout schema.

## Acceptance

- The native panel has no extra toolbar when there are no providers or saved choices. The installed fixture can group current working files and restore Default on both layouts.
- Visible order and actions agree after update, filtering, multi-selection and replacement. The session, open diff and panel survive.
- Choice readback is scoped. A broken or removed provider leaves working host controls and a visible recovery path.

## ASCII UI preview

UI-01 Desktop, task > Changes, with an enabled alternative. The fixed
chooser opens a radio menu. The list below scrolls in the existing viewport.

```text
Changes                     [Search] [...]
Working files             [By layer v]
                          ( ) Default
                          (*) By layer / Example
v Unstaged (3)
  Frontend
    app.tsx                         +2
  Tests
    app.test.ts                     +4
  Other
    README.md                       +1
v Commits
```

UI-02 Phone, task Views > Changes. Tap the fixed chooser to open a single
inset sheet. Choosing a row closes it and returns to the grouped list.

```text
Changes           [Search]
Working files [By layer v]
v Unstaged (3)
  Frontend
    app.tsx             +2
+------------------------+
| Working files      [x] |
|   Default              |
| * By layer             |
|   Example              |
+------------------------+
```

UI-03 Both layouts, selected provider unavailable or invalid. Host controls
remain outside the provider and precede the usable native list.

```text
Working files   [Default v]
View unavailable. [Restore default]
v Unstaged (3)
```

Require this hierarchy, selected indicator, readable owner, status and
recovery. Text and spacing are illustrative. With no choices or override,
omit the row entirely. Loading uses the native list or last good provider,
with no destructive preference reset. Announce failed saves in the same
status area. Use a 28px desktop trigger, 44px phone/coarse targets, focus
return, keyboard dismissal, safe-area clearance and one internally scrolling
option list like `mobile/plugin-panel-picker.tsx`. Test UI-01 and UI-02
against AC-PLUGINS-CHANGES-VIEWS-001.2 through .5 and UI-03 against .6 in
the desktop and phone journeys.

[Complete plan preview](plan.md#ascii-ui-preview) panel and recovery states apply here.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6217.json",
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "scripts/pluginsdk/pack-candidate.mjs",
    "scripts/pluginsdk/pack-config.json",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/registry-registration-types.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "apps/web/lib/plugins/registry.test.ts",
    "apps/web/lib/plugins/registry-changes-views.test.ts",
    "docs/plans/plugins/PLUGIN-API.md",
    "docs/public/plugins-authoring.md",
    "apps/web/components/task/changes-view-projection.ts",
    "apps/web/components/task/changes-view-projection.test.ts",
    "apps/web/components/task/changes-panel-helpers.ts",
    "apps/web/components/task/changes-timeline-selection.ts",
    "apps/web/components/task/changes-timeline-selection.test.ts",
    "apps/web/lib/group-by-repo.ts",
    "apps/web/components/task/changes-view-choice.tsx",
    "apps/web/components/task/changes-view-choice.test.tsx",
    "apps/web/components/task/changes-panel-body.tsx",
    "apps/web/components/task/changes-panel-body-context.test.tsx",
    "apps/web/components/task/changes-panel-timeline-content.tsx",
    "apps/web/components/task/changes-panel.tsx",
    "apps/web/components/task/mobile/mobile-changes-panel.tsx",
    "apps/web/components/task/mobile/mobile-picker-sheet.tsx",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/changes-timeline-working-tree.test.tsx",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-model.test.ts",
    "apps/web/components/task/changes-timeline-model-groups.test.ts",
    "apps/web/components/task/changes-timeline-viewport.tsx",
    "apps/web/components/task/changes-timeline-viewport.test.tsx",
    "apps/web/components/task/changes-panel-file-row.tsx",
    "apps/web/components/task/changes-panel-file-filter.ts",
    "apps/web/hooks/use-multi-select.ts",
    "apps/web/lib/state/slices/auth/types.ts",
    "apps/web/lib/plugins/active-plugin.ts",
    "apps/web/scripts/build-e2e-plugin.mjs",
    "apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js",
    "apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/helpers/git-helper.ts",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/plugins/changes-views.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-changes-views.spec.ts",
    "apps/web/e2e/tests/git/changes-file-filter-helpers.ts",
    "apps/web/e2e/tests/git/large-changes-helpers.ts",
    "apps/web/e2e/tests/git/changes-file-filter.spec.ts",
    "apps/web/e2e/tests/git/mobile-changes-file-filter.spec.ts",
    "apps/web/e2e/tests/changes-panel-multi-select.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "docs/public/plugins.md",
    "apps/web/components/task/changes-panel-body-test-helpers.tsx",
    "apps/web/components/task/changes-panel-timeline-types.ts",
    "apps/web/components/task/changes-timeline-row-size.ts",
    "apps/web/components/task/changes-timeline-interaction.ts",
    "apps/web/components/task/changes-timeline-interaction.test.ts",
    "apps/web/components/task/changes-timeline-interaction.test.tsx",
    "apps/web/components/task/changes-timeline-viewport-groups.ts",
    "apps/web/components/task/task-panel-context.tsx",
    "apps/web/components/task/task-archived-context.tsx",
    "apps/web/components/task/task-changes-panel-historical.test.tsx",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/tests/plugins/changes-views-helpers.ts",
    "apps/web/e2e/helpers/mock-turn-gate.ts",
    "apps/web/e2e/helpers/animations.ts",
    "apps/web/e2e/helpers/seed-repository-checkout.ts",
    "apps/web/e2e/tests/git/diff-update-helpers.ts",
    "docs/decisions/2026-12-25-replaceable-changes-views.md"
  ],
  "scenarios": [
    {
      "id": "choice-state",
      "owner": "03-select-views",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.4",
        "AC-PLUGINS-CHANGES-VIEWS-001.5",
        "AC-PLUGINS-CHANGES-VIEWS-001.6"
      ],
      "setup": "Mount the panel with two identities, two workspaces and a committed provider.",
      "action": "Change identity, deny storage, replace the selected callback, remove it and restore.",
      "expected": "No stale render or write in another scope. Failed saves are announced. A new generation reprojects unchanged files and preserves valid selection.",
      "check": "Run the Vitest block below. Inspect scope keys, action targets, status and callback counts.",
      "surfaces": []
    },
    {
      "id": "desktop-views",
      "owner": "03-select-views",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.2",
        "AC-PLUGINS-CHANGES-VIEWS-001.3",
        "AC-PLUGINS-CHANGES-VIEWS-001.4",
        "AC-PLUGINS-CHANGES-VIEWS-001.5",
        "AC-PLUGINS-CHANGES-VIEWS-001.6"
      ],
      "setup": "Use the packaged fixture and an agent-backed repository with files in three groups. Start with no plugin.",
      "action": "Inspect default, install, choose by keyboard, reload, filter, switch while a turn is streaming and a diff is open, range-select and stage, break the view and restore.",
      "expected": "Default is unchanged before installation. Choice persists. Only displayed targets move. New Git data and agent output arrive on the same session. Failure shows native rows and restore clears the choice after reload.",
      "check": "Run chromium below. Inspect staged paths via git diff --cached --name-only in the seeded repo, compare session and panel identities, and review captures against UI-01 and UI-03.",
      "surfaces": [
        "desktop/default",
        "desktop/menu",
        "desktop/grouped",
        "desktop/fallback",
        "desktop/restored"
      ],
      "cadence": "integrated",
      "phase": "implement",
      "blocking_gate": "implement"
    },
    {
      "id": "phone-views",
      "owner": "03-select-views",
      "ac": [
        "AC-PLUGINS-CHANGES-VIEWS-001.2",
        "AC-PLUGINS-CHANGES-VIEWS-001.3",
        "AC-PLUGINS-CHANGES-VIEWS-001.4",
        "AC-PLUGINS-CHANGES-VIEWS-001.5",
        "AC-PLUGINS-CHANGES-VIEWS-001.6"
      ],
      "setup": "Use the same packaged fixture and a running task in the Pixel 5 project.",
      "action": "Open Changes from Views, dismiss and reopen picker, choose By layer, reload, filter, open a diff and return, observe new files, choose invalid and restore.",
      "expected": "Group membership updates, the session continues, Default survives reload, recovery stays reachable and targets are at least 44px without page overflow.",
      "check": "Run mobile-chrome below. Inspect touch bounds, safe area, scroll and focus in the picker. Compare captures with UI-02 and UI-03.",
      "surfaces": [
        "phone/default",
        "phone/picker",
        "phone/grouped",
        "phone/fallback",
        "phone/restored"
      ],
      "cadence": "integrated",
      "phase": "implement",
      "blocking_gate": "implement"
    }
  ]
}
```

## Verification

Before integration run `(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/git/changes-file-filter.spec.ts)` and retain default timings. After editing catalogs run `(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo)`. Run managed projects sequentially. Use the existing Git helper and fixture install/cleanup. Do not edit the generated bundle manually.

The highest risk is staging the wrong file. Arrange paths so native and grouped ranges differ, stage a Shift-click range, read the index independently and assert the excluded path stayed unstaged. In the component suite include matching paths across repositories, a live registry publication, archived behavior and a filter with no matches. Check a narrow fine-pointer viewport in chromium. Verify continuity before manually reloading for preference readback. Observe a later output chunk from the original turn. Keep a screenshot per surface and inspect hierarchy, clipping, focus and touch behavior per [UI review](../../../.agents/skills/qa/references/ui-review.md). Record the same-host timing comparison separately from setup.

Run from the repository root. In a fresh checkout first run `(cd apps && pnpm install --frozen-lockfile)`. Retain the focused command logs and observed outcomes per scenario.

```bash
(cd apps/web && pnpm exec vitest run components/task/changes-view-choice.test.tsx components/task/changes-panel-body-context.test.tsx components/task/changes-timeline-{model.test.ts,working-tree.test.tsx,viewport.test.tsx,interaction.test.tsx,interaction.test.ts} components/task/task-changes-panel-historical.test.tsx)
(cd apps/web && pnpm exec oxlint components/task/changes-{panel-body.tsx,panel-timeline-content.tsx,panel-timeline-types.ts,timeline-interaction.test.tsx,timeline-interaction.ts,timeline-model.test.ts,timeline-model.ts,timeline-viewport-groups.ts,timeline-viewport.tsx,timeline-working-tree.test.tsx,timeline-working-tree.tsx,timeline-row-size.ts,view-choice.tsx,view-choice.test.tsx} e2e/tests/plugins/changes-views{.spec,-helpers}.ts e2e/tests/plugins/mobile-changes-views.spec.ts)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/plugins/changes-views.spec.ts tests/git/changes-file-filter.spec.ts tests/changes-panel-multi-select.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/plugins/mobile-changes-views.spec.ts tests/git/mobile-changes-file-filter.spec.ts)
cmp apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/changes-view-choice.tsx`
- `apps/web/components/task/changes-view-choice.test.tsx`
- `apps/web/components/task/changes-panel-body.tsx`
- `apps/web/components/task/changes-panel-body-context.test.tsx`
- `apps/web/components/task/changes-panel-timeline-content.tsx`
- `apps/web/components/task/changes-panel.tsx`
- `apps/web/components/task/mobile/mobile-changes-panel.tsx`
- `apps/web/components/task/mobile/mobile-picker-sheet.tsx`
- `apps/web/components/task/changes-timeline-working-tree.tsx`
- `apps/web/components/task/changes-timeline-working-tree.test.tsx`
- `apps/web/components/task/changes-timeline-model.ts`
- `apps/web/components/task/changes-timeline-model.test.ts`
- `apps/web/components/task/changes-timeline-model-groups.test.ts`
- `apps/web/components/task/changes-timeline-viewport.tsx`
- `apps/web/components/task/changes-timeline-viewport.test.tsx`
- `apps/web/components/task/changes-panel-file-row.tsx`
- `apps/web/components/task/changes-panel-file-filter.ts`
- `apps/web/hooks/use-multi-select.ts`
- `apps/web/lib/state/slices/auth/types.ts`
- `apps/web/lib/plugins/active-plugin.ts`
- `apps/web/scripts/build-e2e-plugin.mjs`
- `apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js`
- `apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js`
- `apps/web/e2e/helpers/plugin-fixture.ts`
- `apps/web/e2e/helpers/git-helper.ts`
- `apps/web/e2e/helpers/mobile-task-views.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/playwright.config.ts`
- `apps/web/e2e/pages/session-page.ts`
- `apps/web/e2e/tests/plugins/changes-views.spec.ts`
- `apps/web/e2e/tests/plugins/mobile-changes-views.spec.ts`
- `apps/web/e2e/tests/git/changes-file-filter-helpers.ts`
- `apps/web/e2e/tests/git/large-changes-helpers.ts`
- `apps/web/e2e/tests/git/changes-file-filter.spec.ts`
- `apps/web/e2e/tests/git/mobile-changes-file-filter.spec.ts`
- `apps/web/e2e/tests/changes-panel-multi-select.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `docs/public/plugins.md`
- `apps/web/components/task/changes-panel-body-test-helpers.tsx`
- `apps/web/components/task/changes-panel-timeline-types.ts`
- `apps/web/components/task/changes-timeline-row-size.ts`
- `apps/web/components/task/changes-timeline-interaction.ts`
- `apps/web/components/task/changes-timeline-interaction.test.ts`
- `apps/web/components/task/changes-timeline-interaction.test.tsx`
- `apps/web/components/task/changes-timeline-viewport-groups.ts`
- `apps/web/components/task/task-panel-context.tsx`
- `apps/web/components/task/task-archived-context.tsx`
- `apps/web/components/task/task-changes-panel-historical.test.tsx`
- `apps/web/hooks/use-responsive-breakpoint.ts`
- `apps/web/e2e/tests/plugins/changes-views-helpers.ts`
- `apps/web/e2e/helpers/mock-turn-gate.ts`
- `apps/web/e2e/helpers/animations.ts`
- `apps/web/e2e/helpers/seed-repository-checkout.ts`
- `apps/web/e2e/tests/git/diff-update-helpers.ts`
- `docs/decisions/2026-12-25-replaceable-changes-views.md`

## Dependencies

01-register-views and 02-project-files. Both outputs are required for host integration.

## Risks

Dropping a heading into file focus order, remounting state on replacement or reusing the wrong workspace can misdirect user actions. No browser build can demonstrate isolation of untrusted JavaScript.

## Parallelism

`sequential`

## Inputs

[Requirement](../../specs/plugins/requirements/changes-views.md) and [design](../../specs/plugins/system-design/changes-views.md). The scenario manifest includes runtime and test references alongside edit targets.

## Results

A follow-up mobile Chrome run with 18 plugin views exposed keyboard focus
remaining on the opener. The Changes picker now opts into drawer autofocus.
The permanent test checks that focus starts on Close and Tab reaches Default.
Both the updated fixture journey and the external plugin exercise passed
in a fresh managed build. The latter selected the last option in landscape,
rotated back to portrait and restored Default with the keyboard. The five
choice tests and focused type, lint and formatting checks passed again.

The timeline tests first exposed missing headings and compact-tree folding. The choice and keyboard tests then failed on preference handling and heading focus. A separate failing archived-context test led to deferring the renderer for archived tasks. The final eight Vitest files pass all 69 checks, including visible failed saves, equal paths, replacement and recovery. Focused TypeScript diagnostics, Oxlint, formatting, locale checks and the fixture byte comparison passed.

The managed baseline needed a temporary directory on the larger volume and a fresh build after concurrent source edits. Early desktop attempts exposed asynchronous menu focus, an assertion about the active panel instead of the open diff, and premature reopening during dismissal. The final test waits for focus and dismissal and checks the actual diff, scroll owner, session and execution. All seven desktop and two mobile tests passed. Captures and logs are private. See the manifest for timings.

```json
[
  {
    "id": "choice-state",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20",
    "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-red-timeline.log",
      "/root/.cache/kdev-control/runs/changes-views/03-red-choice.log",
      "/root/.cache/kdev-control/runs/changes-views/03-red-choice2.log",
      "/root/.cache/kdev-control/runs/changes-views/03-hook.log",
      "/root/.cache/kdev-control/runs/changes-views/03-archive-red.log",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types2.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log",
      "/root/.cache/kdev-control/runs/changes-views/check-types.cjs",
      "/root/.cache/kdev-control/runs/changes-views/03-select.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-red-timeline.log": "cd757783bd07f4bd3b3fa21a357e5d546adf29924165e0a254c069864ea1483c",
      "/root/.cache/kdev-control/runs/changes-views/03-red-choice.log": "026005c569738492957d5e4976df732665f0b6af2c46d5c84ae1acb84bee0715",
      "/root/.cache/kdev-control/runs/changes-views/03-red-choice2.log": "b9a1c29be1ce96cbe3fdb6f8f47b2224dc1b9d673025a02335a4e10bdc05e0d3",
      "/root/.cache/kdev-control/runs/changes-views/03-hook.log": "954b87f121373ee0435c52e683b97b520dda6db70986d11b4712cc9acfda9d06",
      "/root/.cache/kdev-control/runs/changes-views/03-archive-red.log": "a8350735bc4dcdac4589a6cb415b8b6be4393274268748f67ed27b17daa003d9",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log": "90571fbc36210ec20b2b880228e7aff3e9af29061fa6785ae9f75b42a09b68d6",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log": "4e0d21873b397e7bc4471e3085073db7a934dec07db529391e898379a7458cf6",
      "/root/.cache/kdev-control/runs/changes-views/03-types2.log": "ca0ca5910e12cb30f590aae44703c8284c1796da027c8aed0ceaadae7d4cc237",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log": "ddb5032246fcc4c23f140b9ce1358fa94bbe201afa0c6493f94ec7181221c274",
      "/root/.cache/kdev-control/runs/changes-views/check-types.cjs": "069ba43f7de6f33d4a55e1da42ef2ed9294ec53b9c76200e9d1a4457ba2b7d83",
      "/root/.cache/kdev-control/runs/changes-views/03-select.json": "52cb4c03c3fc87c98ca93f35d88b7f5e5b9841eaad4b9f7ab5bd1c0ae9a17899"
    },
    "verdict": "pass",
    "review": {}
  },
  {
    "id": "desktop-views",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20",
    "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/baseline.log",
      "/root/.cache/kdev-control/runs/changes-views/baseline2.log",
      "/root/.cache/kdev-control/runs/changes-views/baseline3.log",
      "/root/.cache/kdev-control/runs/changes-views/baseline-full.log",
      "/root/.cache/kdev-control/runs/changes-views/desktop1-full.log",
      "/root/.cache/kdev-control/runs/changes-views/desktop2-full.log",
      "/root/.cache/kdev-control/runs/changes-views/desktop3-full.log",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal.log",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/baseline.log": "64c223dc14bc14e2e5ed081721cf6dcdc07d6ee86d0f281529ae7772989ea0a2",
      "/root/.cache/kdev-control/runs/changes-views/baseline2.log": "d712c0fa308d9d286a8a3458ec58acc09ba9a0300eaf8c153bb41a64ffc2338d",
      "/root/.cache/kdev-control/runs/changes-views/baseline3.log": "21948deef105099352497bbd1f19cd1a9524490a163de31700946dd75d7ebc36",
      "/root/.cache/kdev-control/runs/changes-views/baseline-full.log": "3ec4634cb4b1418bdd6c24317385c876cd00c9cf871b9f6b65cc56b3a7acac10",
      "/root/.cache/kdev-control/runs/changes-views/desktop1-full.log": "864e7800192d95f9c22a8b31df4daa05cd65ba2364d08577f6eff8027cbf2a38",
      "/root/.cache/kdev-control/runs/changes-views/desktop2-full.log": "fcd381bddcbcd8f097a7efcb5f41b6660968d63ee05cd7d000c5899f249aba35",
      "/root/.cache/kdev-control/runs/changes-views/desktop3-full.log": "18914a6f004e45b92bd66cc1b83a51d9704d9bde5c0786e6ebb9a50aa1325561",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal.log": "1806108dd892bd2d3992471192d15ba658bc8c8f6fe2d02fbd98ccecfb994cca",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log": "b7f8206fe5a26bf5cc1239523877caafd771bb4cbc7c06b7d5218d1e81db3d51",
      "/root/.cache/kdev-control/runs/changes-views/desktop-default.png": "3065c8eb23064d95eb3ad2559a7041c3af0e7d8114d2e8630addf48d7798879b",
      "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea",
      "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png": "d1728aac0f78098c8993548eee702a0742a4723507a1be8852cfa7dd96f2c5ff",
      "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png": "ecbdbc96ddaf9aff0731fb4aa8b5a91bdb13e009f317fb320406f4b350323e4f",
      "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png": "af44130967582eec24fa8614de13b25f279770d8f4466ea0e1e72a854ab2f8b1"
    },
    "verdict": "pass",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selector above Unstaged leaves search and staging in place.",
        "visual_verdict": "pass",
        "visual": "Default sits opposite the label. The tree and all three file names are readable."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "One menu offers the default and both installed choices.",
        "visual_verdict": "pass",
        "visual": "The check mark distinguishes Default and both owner labels fit below their titles."
      },
      "desktop/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same diff stays open alongside the three groups.",
        "visual_verdict": "pass",
        "visual": "The returning focus ring outlines By layer. Each muted heading sits above its file."
      },
      "desktop/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One restore action accompanies the working native tree.",
        "visual_verdict": "pass",
        "visual": "The message and action share a line above the two staging sections. Remaining rows scroll inside the panel."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the usual tree with no warning or extra action.",
        "visual_verdict": "pass",
        "visual": "Default and both staging counts are visible. File controls remain aligned."
      }
    }
  },
  {
    "id": "phone-views",
    "attempt": 1,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20",
    "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal.log",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal.log": "b2b226f5fe35d919d2b29e0712216e6c6126657b59e3629f718727bf6346a78d",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log": "7b8359313aef73d96eca2ca648dddc86b76752f4627e85639abe1aac4d504993",
      "/root/.cache/kdev-control/runs/changes-views/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb",
      "/root/.cache/kdev-control/runs/changes-views/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa",
      "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b",
      "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b",
      "/root/.cache/kdev-control/runs/changes-views/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1"
    },
    "verdict": "pass",
    "review": {
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working files sits between the toolbar and the native tree.",
        "visual_verdict": "pass",
        "visual": "Default is right aligned and the three original rows fit at phone width."
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet offers the three options and a visible close control.",
        "visual_verdict": "pass",
        "visual": "The checked row and owner subtitles are distinct. The inset sheet clears the lower edge."
      },
      "phone/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping a choice returns to the list with no extra navigation.",
        "visual_verdict": "pass",
        "visual": "Group labels, file names and directory subtitles are readable. Overflow actions align on the right."
      },
      "phone/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap restores the default while all four files are available.",
        "visual_verdict": "pass",
        "visual": "The status and restore control fit on one line and leave room for the tree."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "After reload only the normal selector remains above the file list.",
        "visual_verdict": "pass",
        "visual": "All four paths are visible in their folders with no horizontal clipping."
      }
    }
  },
  {
    "id": "choice-state",
    "attempt": 2,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc",
    "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log": "90571fbc36210ec20b2b880228e7aff3e9af29061fa6785ae9f75b42a09b68d6",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log": "4e0d21873b397e7bc4471e3085073db7a934dec07db529391e898379a7458cf6",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log": "ddb5032246fcc4c23f140b9ce1358fa94bbe201afa0c6493f94ec7181221c274"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."
  },
  {
    "id": "desktop-views",
    "attempt": 2,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc",
    "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log": "b7f8206fe5a26bf5cc1239523877caafd771bb4cbc7c06b7d5218d1e81db3d51",
      "/root/.cache/kdev-control/runs/changes-views/desktop-default.png": "3065c8eb23064d95eb3ad2559a7041c3af0e7d8114d2e8630addf48d7798879b",
      "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea",
      "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png": "d1728aac0f78098c8993548eee702a0742a4723507a1be8852cfa7dd96f2c5ff",
      "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png": "ecbdbc96ddaf9aff0731fb4aa8b5a91bdb13e009f317fb320406f4b350323e4f",
      "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png": "af44130967582eec24fa8614de13b25f279770d8f4466ea0e1e72a854ab2f8b1"
    },
    "verdict": "pass",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selector above Unstaged leaves search and staging in place.",
        "visual_verdict": "pass",
        "visual": "Default sits opposite the label. The tree and all three file names are readable."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "One menu offers the default and both installed choices.",
        "visual_verdict": "pass",
        "visual": "The check mark distinguishes Default and both owner labels fit below their titles."
      },
      "desktop/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same diff stays open alongside the three groups.",
        "visual_verdict": "pass",
        "visual": "The returning focus ring outlines By layer. Each muted heading sits above its file."
      },
      "desktop/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One restore action accompanies the working native tree.",
        "visual_verdict": "pass",
        "visual": "The message and action share a line above the two staging sections. Remaining rows scroll inside the panel."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the usual tree with no warning or extra action.",
        "visual_verdict": "pass",
        "visual": "Default and both staging counts are visible. File controls remain aligned."
      }
    },
    "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."
  },
  {
    "id": "phone-views",
    "attempt": 2,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc",
    "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log": "7b8359313aef73d96eca2ca648dddc86b76752f4627e85639abe1aac4d504993",
      "/root/.cache/kdev-control/runs/changes-views/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb",
      "/root/.cache/kdev-control/runs/changes-views/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa",
      "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b",
      "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b",
      "/root/.cache/kdev-control/runs/changes-views/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1"
    },
    "verdict": "pass",
    "review": {
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working files sits between the toolbar and the native tree.",
        "visual_verdict": "pass",
        "visual": "Default is right aligned and the three original rows fit at phone width."
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet offers the three options and a visible close control.",
        "visual_verdict": "pass",
        "visual": "The checked row and owner subtitles are distinct. The inset sheet clears the lower edge."
      },
      "phone/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping a choice returns to the list with no extra navigation.",
        "visual_verdict": "pass",
        "visual": "Group labels, file names and directory subtitles are readable. Overflow actions align on the right."
      },
      "phone/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap restores the default while all four files are available.",
        "visual_verdict": "pass",
        "visual": "The status and restore control fit on one line and leave room for the tree."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "After reload only the normal selector remains above the file list.",
        "visual_verdict": "pass",
        "visual": "All four paths are visible in their folders with no horizontal clipping."
      }
    },
    "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."
  },
  {
    "id": "choice-state",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184",
    "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log": "90571fbc36210ec20b2b880228e7aff3e9af29061fa6785ae9f75b42a09b68d6",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log": "4e0d21873b397e7bc4471e3085073db7a934dec07db529391e898379a7458cf6",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log": "ddb5032246fcc4c23f140b9ce1358fa94bbe201afa0c6493f94ec7181221c274",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Rechecked the existing evidence hashes and reran the five preference tests and focused type checks. The focus change is confined to the touch drawer. Desktop menu behavior and user key values are unchanged."
  },
  {
    "id": "desktop-views",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184",
    "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log": "b7f8206fe5a26bf5cc1239523877caafd771bb4cbc7c06b7d5218d1e81db3d51",
      "/root/.cache/kdev-control/runs/changes-views/desktop-default.png": "3065c8eb23064d95eb3ad2559a7041c3af0e7d8114d2e8630addf48d7798879b",
      "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea",
      "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png": "d1728aac0f78098c8993548eee702a0742a4723507a1be8852cfa7dd96f2c5ff",
      "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png": "ecbdbc96ddaf9aff0731fb4aa8b5a91bdb13e009f317fb320406f4b350323e4f",
      "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png": "af44130967582eec24fa8614de13b25f279770d8f4466ea0e1e72a854ab2f8b1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7"
    },
    "verdict": "pass",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selector above Unstaged leaves search and staging in place.",
        "visual_verdict": "pass",
        "visual": "Default sits opposite the label. The tree and all three file names are readable."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "One menu offers the default and both installed choices.",
        "visual_verdict": "pass",
        "visual": "The check mark distinguishes Default and both owner labels fit below their titles."
      },
      "desktop/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same diff stays open alongside the three groups.",
        "visual_verdict": "pass",
        "visual": "The returning focus ring outlines By layer. Each muted heading sits above its file."
      },
      "desktop/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One restore action accompanies the working native tree.",
        "visual_verdict": "pass",
        "visual": "The message and action share a line above the two staging sections. Remaining rows scroll inside the panel."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the usual tree with no warning or extra action.",
        "visual_verdict": "pass",
        "visual": "Default and both staging counts are visible. File controls remain aligned."
      }
    },
    "resolution": "Rechecked the existing evidence hashes and reran the five preference tests and focused type checks. The focus change is confined to the touch drawer. Desktop menu behavior and user key values are unchanged."
  },
  {
    "id": "phone-views",
    "attempt": 3,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184",
    "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log": "7b8359313aef73d96eca2ca648dddc86b76752f4627e85639abe1aac4d504993",
      "/root/.cache/kdev-control/runs/changes-views/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb",
      "/root/.cache/kdev-control/runs/changes-views/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa",
      "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b",
      "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b",
      "/root/.cache/kdev-control/runs/changes-views/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log": "bdb5316f1cf26bb6fc70a400a5a0673059d194143bd48a0522b22118792c478b",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log": "1a51b16ae74f9ec7193c1d39273f1a541579ec9dbaa6fb7a75656417d205973d",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts": "db653298fd1531c30cd275764da369112b18166ca65ce0bb5426d8e1c7a80c41",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png": "fce631f5f403be13499b4b4e0a9b91d510fe9745e9bee2197a1a7dd3d3057852"
    },
    "verdict": "pass",
    "review": {
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working files sits between the toolbar and the native tree.",
        "visual_verdict": "pass",
        "visual": "Default is right aligned and the three original rows fit at phone width."
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet offers the three options and a visible close control.",
        "visual_verdict": "pass",
        "visual": "The checked row and owner subtitles are distinct. The inset sheet clears the lower edge."
      },
      "phone/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping a choice returns to the list with no extra navigation.",
        "visual_verdict": "pass",
        "visual": "Group labels, file names and directory subtitles are readable. Overflow actions align on the right."
      },
      "phone/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap restores the default while all four files are available.",
        "visual_verdict": "pass",
        "visual": "The status and restore control fit on one line and leave room for the tree."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "After reload only the normal selector remains above the file list.",
        "visual_verdict": "pass",
        "visual": "All four paths are visible in their folders with no horizontal clipping."
      }
    },
    "resolution": "Enabled drawer autofocus for this picker and reran both the phone fixture and a long-list plugin exercise. Rechecked choice state after simplifying the equivalent user key branch."
  },
  {
    "id": "choice-state",
    "attempt": 4,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0",
    "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log": "90571fbc36210ec20b2b880228e7aff3e9af29061fa6785ae9f75b42a09b68d6",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log": "4e0d21873b397e7bc4471e3085073db7a934dec07db529391e898379a7458cf6",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log": "ddb5032246fcc4c23f140b9ce1358fa94bbe201afa0c6493f94ec7181221c274",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."
  },
  {
    "id": "desktop-views",
    "attempt": 4,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0",
    "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log": "b7f8206fe5a26bf5cc1239523877caafd771bb4cbc7c06b7d5218d1e81db3d51",
      "/root/.cache/kdev-control/runs/changes-views/desktop-default.png": "3065c8eb23064d95eb3ad2559a7041c3af0e7d8114d2e8630addf48d7798879b",
      "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea",
      "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png": "d1728aac0f78098c8993548eee702a0742a4723507a1be8852cfa7dd96f2c5ff",
      "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png": "ecbdbc96ddaf9aff0731fb4aa8b5a91bdb13e009f317fb320406f4b350323e4f",
      "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png": "af44130967582eec24fa8614de13b25f279770d8f4466ea0e1e72a854ab2f8b1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7"
    },
    "verdict": "pass",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selector above Unstaged leaves search and staging in place.",
        "visual_verdict": "pass",
        "visual": "Default sits opposite the label. The tree and all three file names are readable."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "One menu offers the default and both installed choices.",
        "visual_verdict": "pass",
        "visual": "The check mark distinguishes Default and both owner labels fit below their titles."
      },
      "desktop/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same diff stays open alongside the three groups.",
        "visual_verdict": "pass",
        "visual": "The returning focus ring outlines By layer. Each muted heading sits above its file."
      },
      "desktop/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One restore action accompanies the working native tree.",
        "visual_verdict": "pass",
        "visual": "The message and action share a line above the two staging sections. Remaining rows scroll inside the panel."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the usual tree with no warning or extra action.",
        "visual_verdict": "pass",
        "visual": "Default and both staging counts are visible. File controls remain aligned."
      }
    },
    "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."
  },
  {
    "id": "phone-views",
    "attempt": 4,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0",
    "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log": "7b8359313aef73d96eca2ca648dddc86b76752f4627e85639abe1aac4d504993",
      "/root/.cache/kdev-control/runs/changes-views/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb",
      "/root/.cache/kdev-control/runs/changes-views/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa",
      "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b",
      "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b",
      "/root/.cache/kdev-control/runs/changes-views/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log": "bdb5316f1cf26bb6fc70a400a5a0673059d194143bd48a0522b22118792c478b",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log": "1a51b16ae74f9ec7193c1d39273f1a541579ec9dbaa6fb7a75656417d205973d",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts": "db653298fd1531c30cd275764da369112b18166ca65ce0bb5426d8e1c7a80c41",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png": "fce631f5f403be13499b4b4e0a9b91d510fe9745e9bee2197a1a7dd3d3057852",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7"
    },
    "verdict": "pass",
    "review": {
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working files sits between the toolbar and the native tree.",
        "visual_verdict": "pass",
        "visual": "Default is right aligned and the three original rows fit at phone width."
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet offers the three options and a visible close control.",
        "visual_verdict": "pass",
        "visual": "The checked row and owner subtitles are distinct. The inset sheet clears the lower edge."
      },
      "phone/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping a choice returns to the list with no extra navigation.",
        "visual_verdict": "pass",
        "visual": "Group labels, file names and directory subtitles are readable. Overflow actions align on the right."
      },
      "phone/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap restores the default while all four files are available.",
        "visual_verdict": "pass",
        "visual": "The status and restore control fit on one line and leave room for the tree."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "After reload only the normal selector remains above the file list.",
        "visual_verdict": "pass",
        "visual": "All four paths are visible in their folders with no horizontal clipping."
      }
    },
    "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."
  },
  {
    "id": "choice-state",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b",
    "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/03-units-final.log": "90571fbc36210ec20b2b880228e7aff3e9af29061fa6785ae9f75b42a09b68d6",
      "/root/.cache/kdev-control/runs/changes-views/03-checks.log": "4e0d21873b397e7bc4471e3085073db7a934dec07db529391e898379a7458cf6",
      "/root/.cache/kdev-control/runs/changes-views/03-types-final.log": "ddb5032246fcc4c23f140b9ce1358fa94bbe201afa0c6493f94ec7181221c274",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log": "beff440afbbfdaed852b0550c774b005289b5da0a13ae2cd8ac96252e8cb0876"
    },
    "verdict": "pass",
    "review": {},
    "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."
  },
  {
    "id": "desktop-views",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b",
    "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/desktopFinal-full.log": "b7f8206fe5a26bf5cc1239523877caafd771bb4cbc7c06b7d5218d1e81db3d51",
      "/root/.cache/kdev-control/runs/changes-views/desktop-default.png": "3065c8eb23064d95eb3ad2559a7041c3af0e7d8114d2e8630addf48d7798879b",
      "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea",
      "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png": "d1728aac0f78098c8993548eee702a0742a4723507a1be8852cfa7dd96f2c5ff",
      "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png": "ecbdbc96ddaf9aff0731fb4aa8b5a91bdb13e009f317fb320406f4b350323e4f",
      "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png": "af44130967582eec24fa8614de13b25f279770d8f4466ea0e1e72a854ab2f8b1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log": "beff440afbbfdaed852b0550c774b005289b5da0a13ae2cd8ac96252e8cb0876"
    },
    "verdict": "pass",
    "review": {
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "One selector above Unstaged leaves search and staging in place.",
        "visual_verdict": "pass",
        "visual": "Default sits opposite the label. The tree and all three file names are readable."
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "One menu offers the default and both installed choices.",
        "visual_verdict": "pass",
        "visual": "The check mark distinguishes Default and both owner labels fit below their titles."
      },
      "desktop/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same diff stays open alongside the three groups.",
        "visual_verdict": "pass",
        "visual": "The returning focus ring outlines By layer. Each muted heading sits above its file."
      },
      "desktop/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One restore action accompanies the working native tree.",
        "visual_verdict": "pass",
        "visual": "The message and action share a line above the two staging sections. Remaining rows scroll inside the panel."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the usual tree with no warning or extra action.",
        "visual_verdict": "pass",
        "visual": "Default and both staging counts are visible. File controls remain aligned."
      }
    },
    "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."
  },
  {
    "id": "phone-views",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree",
    "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b",
    "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.",
    "evidence": [
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log": "1036e60ca88839ebce0d6d6954354f646ae05385e79a34bad621ce2d6cd73f4f",
      "/root/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json": "d1c1c718b2de582c19d7468bdb213709ed2bd043eb6d3279876f17264baf4411",
      "/root/.cache/kdev-control/runs/changes-views/phoneFinal-full.log": "7b8359313aef73d96eca2ca648dddc86b76752f4627e85639abe1aac4d504993",
      "/root/.cache/kdev-control/runs/changes-views/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb",
      "/root/.cache/kdev-control/runs/changes-views/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa",
      "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b",
      "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b",
      "/root/.cache/kdev-control/runs/changes-views/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1",
      "/root/.cache/kdev-control/runs/changes-views/focus-types.log": "eb02ede6af926fe5d2a59ae5bd4ade686ef69ec8c2a7f9fd5c4c893d41cedea2",
      "/root/.cache/kdev-control/runs/changes-views/focus-unit.log": "3106afefcfb40750ae29c59da16051a28ce8c6d3acc989fafff923d5cc8a61a7",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options3.log": "bdb5316f1cf26bb6fc70a400a5a0673059d194143bd48a0522b22118792c478b",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.log": "1a51b16ae74f9ec7193c1d39273f1a541579ec9dbaa6fb7a75656417d205973d",
      "/root/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts": "db653298fd1531c30cd275764da369112b18166ca65ce0bb5426d8e1c7a80c41",
      "/root/.cache/kdev-control/runs/changes-views/concern-landscape.png": "fce631f5f403be13499b4b4e0a9b91d510fe9745e9bee2197a1a7dd3d3057852",
      "/root/.cache/kdev-control/runs/changes-views/publish-test-split.log": "87ab5e275ee5a8c540d3b7d6daab3714c8432c8350ec9dc1e53534f89fae9ee7",
      "/root/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log": "beff440afbbfdaed852b0550c774b005289b5da0a13ae2cd8ac96252e8cb0876"
    },
    "verdict": "pass",
    "review": {
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Working files sits between the toolbar and the native tree.",
        "visual_verdict": "pass",
        "visual": "Default is right aligned and the three original rows fit at phone width."
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-picker.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet offers the three options and a visible close control.",
        "visual_verdict": "pass",
        "visual": "The checked row and owner subtitles are distinct. The inset sheet clears the lower edge."
      },
      "phone/grouped": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-grouped.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping a choice returns to the list with no extra navigation.",
        "visual_verdict": "pass",
        "visual": "Group labels, file names and directory subtitles are readable. Overflow actions align on the right."
      },
      "phone/fallback": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-fallback.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap restores the default while all four files are available.",
        "visual_verdict": "pass",
        "visual": "The status and restore control fit on one line and leave room for the tree."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/changes-views/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "After reload only the normal selector remains above the file list.",
        "visual_verdict": "pass",
        "visual": "All four paths are visible in their folders with no horizontal clipping."
      }
    },
    "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."
  }
]
```
