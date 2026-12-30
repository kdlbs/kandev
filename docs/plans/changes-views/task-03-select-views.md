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
    "apps/web/components/settings/plugins/use-plugin-actions.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.test.tsx",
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
    "apps/web/components/task/changes-timeline-row-sizes.ts",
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
(cd apps/web && pnpm exec vitest run components/settings/plugins/use-plugin-actions.test.tsx components/task/changes-view-choice.test.tsx components/task/changes-panel-body-context.test.tsx components/task/changes-timeline-{model.test.ts,model-groups.test.ts,working-tree.test.tsx,viewport.test.tsx,interaction.test.tsx,interaction.test.ts} components/task/task-changes-panel-historical.test.tsx)
(cd apps/web && pnpm exec oxlint components/settings/plugins/use-plugin-actions{.ts,.test.tsx} components/task/changes-{panel-body.tsx,panel-timeline-content.tsx,panel-timeline-types.ts,timeline-interaction.test.tsx,timeline-interaction.ts,timeline-model.test.ts,timeline-model-groups.test.ts,timeline-model.ts,timeline-viewport-groups.ts,timeline-viewport.tsx,timeline-working-tree.test.tsx,timeline-working-tree.tsx,timeline-row-sizes.ts,view-choice.tsx,view-choice.test.tsx} e2e/tests/plugins/changes-views{.spec,-helpers}.ts e2e/tests/plugins/mobile-changes-views.spec.ts)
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
- `apps/web/components/settings/plugins/use-plugin-actions.ts`
- `apps/web/components/settings/plugins/use-plugin-actions.test.tsx`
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
- `apps/web/components/task/changes-timeline-row-sizes.ts`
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

## Earlier verification

A follow-up mobile Chrome run with 18 plugin views exposed keyboard focus
remaining on the opener. The Changes picker now opts into drawer autofocus.
The permanent test checks that focus starts on Close and Tab reaches Default.
Both the updated fixture journey and the external plugin exercise passed
in a fresh managed build. The latter selected the last option in landscape,
rotated back to portrait and restored Default with the keyboard. The five
choice tests and focused type, lint and formatting checks passed again.

The timeline tests first exposed missing headings and compact-tree folding. The choice and keyboard tests then failed on preference handling and heading focus. A separate failing archived-context test led to deferring the renderer for archived tasks. The final eight Vitest files pass all 69 checks, including visible failed saves, equal paths, replacement and recovery. Focused TypeScript diagnostics, Oxlint, formatting, locale checks and the fixture byte comparison passed.

The managed baseline needed a temporary directory on the larger volume and a fresh build after concurrent source edits. Early desktop attempts exposed asynchronous menu focus, an assertion about the active panel instead of the open diff, and premature reopening during dismissal. The final test waits for focus and dismissal and checks the actual diff, scroll owner, session and execution. All seven desktop and two mobile tests passed. Captures and logs are private. See the manifest for timings.

## Results

```json
[
{"id": "choice-state", "attempt": 1, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20", "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-red-timeline.log", "~/.cache/kdev-control/runs/changes-views/03-red-choice.log", "~/.cache/kdev-control/runs/changes-views/03-red-choice2.log", "~/.cache/kdev-control/runs/changes-views/03-hook.log", "~/.cache/kdev-control/runs/changes-views/03-archive-red.log", "~/.cache/kdev-control/runs/changes-views/03-units-final.log", "~/.cache/kdev-control/runs/changes-views/03-checks.log", "~/.cache/kdev-control/runs/changes-views/03-types2.log", "~/.cache/kdev-control/runs/changes-views/03-types-final.log", "~/.cache/kdev-control/runs/changes-views/check-types.cjs", "~/.cache/kdev-control/runs/changes-views/03-select.json"], "verdict": "pass"},
{"id": "desktop-views", "attempt": 1, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20", "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.", "evidence": ["~/.cache/kdev-control/runs/changes-views/baseline.log", "~/.cache/kdev-control/runs/changes-views/baseline2.log", "~/.cache/kdev-control/runs/changes-views/baseline3.log", "~/.cache/kdev-control/runs/changes-views/baseline-full.log", "~/.cache/kdev-control/runs/changes-views/desktop1-full.log", "~/.cache/kdev-control/runs/changes-views/desktop2-full.log", "~/.cache/kdev-control/runs/changes-views/desktop3-full.log", "~/.cache/kdev-control/runs/changes-views/desktopFinal.log", "~/.cache/kdev-control/runs/changes-views/desktopFinal-full.log"], "verdict": "pass"},
{"id": "phone-views", "attempt": 1, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "9f37e17711b16be769ff445825fa359c86b9a2b68ffa5407d48f44930e709d20", "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow.", "evidence": ["~/.cache/kdev-control/runs/changes-views/phoneFinal.log", "~/.cache/kdev-control/runs/changes-views/phoneFinal-full.log"], "verdict": "pass"},
{"id": "choice-state", "attempt": 2, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc", "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/03-units-final.log", "~/.cache/kdev-control/runs/changes-views/03-checks.log", "~/.cache/kdev-control/runs/changes-views/03-types-final.log"], "verdict": "pass", "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."},
{"id": "desktop-views", "attempt": 2, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc", "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/desktopFinal-full.log"], "verdict": "pass", "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."},
{"id": "phone-views", "attempt": 2, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "5978c17c1e223064f51b40368b01644a9e40bc71a65e07b6b5c36007f0f038fc", "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/phoneFinal-full.log"], "verdict": "pass", "resolution": "Declared the existing architecture decision as an input after the handoff check flagged the file. Documentation checks passed again. Verified the previous hashes and retained the results for unchanged code, tests and captures."},
{"id": "choice-state", "attempt": 3, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184", "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/03-units-final.log", "~/.cache/kdev-control/runs/changes-views/03-checks.log", "~/.cache/kdev-control/runs/changes-views/03-types-final.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log"], "verdict": "pass", "resolution": "Rechecked the existing evidence hashes and reran the five preference tests and focused type checks. The focus change is confined to the touch drawer. Desktop menu behavior and user key values are unchanged."},
{"id": "desktop-views", "attempt": 3, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184", "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/desktopFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log"], "verdict": "pass", "resolution": "Rechecked the existing evidence hashes and reran the five preference tests and focused type checks. The focus change is confined to the touch drawer. Desktop menu behavior and user key values are unchanged."},
{"id": "phone-views", "attempt": 3, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "578b7b2bd47276e5bfb2b7d5ba1cdcdc00e908bb926bc27dc2bf9049b1775184", "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/phoneFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/standalone-options3.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts", "~/.cache/kdev-control/runs/changes-views/concern-landscape.png"], "verdict": "pass", "resolution": "Enabled drawer autofocus for this picker and reran both the phone fixture and a long-list plugin exercise. Rechecked choice state after simplifying the equivalent user key branch."},
{"id": "choice-state", "attempt": 4, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0", "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/03-units-final.log", "~/.cache/kdev-control/runs/changes-views/03-checks.log", "~/.cache/kdev-control/runs/changes-views/03-types-final.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log"], "verdict": "pass", "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."},
{"id": "desktop-views", "attempt": 4, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0", "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/desktopFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log"], "verdict": "pass", "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."},
{"id": "phone-views", "attempt": 4, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "fc1bf699d06e54316c2ef7e59ad33726db203c49bb6dc3299c25ba24118f00f0", "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/phoneFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/standalone-options3.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts", "~/.cache/kdev-control/runs/changes-views/concern-landscape.png", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log"], "verdict": "pass", "resolution": "Moved the new contract, registry and timeline cases into focused test files to satisfy the commit hook. All 80 tests in the affected suites passed with focused TypeScript and lint checks. The browser and package evidence covers the same production code."},
{"id": "choice-state", "attempt": 5, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b", "observed": "Scope changes and malformed storage fell back without running the wrong provider. A failed removal announced the unsaved choice. A new generation reprojected the unchanged input and existing selection followed original file identities.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/03-units-final.log", "~/.cache/kdev-control/runs/changes-views/03-checks.log", "~/.cache/kdev-control/runs/changes-views/03-types-final.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log", "~/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"], "verdict": "pass", "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."},
{"id": "desktop-views", "attempt": 5, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b", "observed": "The keyboard switch preserved the diff and scroll owner. The next Git edit and released agent output appeared before reload. Search survived a switch and the empty result kept the picker. Git listed exactly apps/web/alpha.ts and tests/alpha.test.ts in the index. Invalid output restored native rows and explicit recovery survived reload. At 650px the fine pointer opened the touch picker.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/desktopFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log", "~/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"], "verdict": "pass", "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."},
{"id": "phone-views", "attempt": 5, "revision": "295305842679a9280da25607aec5f21f5e894310 + working tree", "digest": "7aee3fbb62057200aa6e2f21a78dd3dd42de8bcf12e15f665110bd52f0cea51b", "observed": "Touch selection, dismissal, focus return, a working diff, original agent output, reload, search and a new file all passed. Restore persisted and the picker remained reachable at 568 by 320. Touch targets measured at least 44 CSS pixels. The single options region scrolls vertically with no page overflow. The picker initially let Tab reach background staging controls. After enabling drawer autofocus, Tab moved from Close to Default, including after rotating the 18-view example.", "evidence": ["~/.cache/kdev-control/runs/changes-views/03-docs-rechecked.log", "~/.cache/kdev-control/runs/changes-views/03-handoff-undeclared.json", "~/.cache/kdev-control/runs/changes-views/phoneFinal-full.log", "~/.cache/kdev-control/runs/changes-views/focus-types.log", "~/.cache/kdev-control/runs/changes-views/focus-unit.log", "~/.cache/kdev-control/runs/changes-views/standalone-options3.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.log", "~/.cache/kdev-control/runs/changes-views/standalone-options4.spec.ts", "~/.cache/kdev-control/runs/changes-views/concern-landscape.png", "~/.cache/kdev-control/runs/changes-views/publish-test-split.log", "~/.cache/kdev-control/runs/changes-views/publish-highlight-validation.log"], "verdict": "pass", "resolution": "Declared and validated the release highlight assigned to PR 6217. The previous checks cover the same implementation and tests. Verified the retained evidence hashes."},
{"id": "choice-state", "attempt": 6, "revision": "8639e0482e8755d3796bea63fb50d7fce82a95df + working tree", "digest": "8112add7188984e93080350d6221fdb7b8ad6f99e3f76ac66f5d85935696a8bd", "observed": "All 175 focused tests passed. Settings supplies a versioned URL without unloading first. A failed replacement retains the previous view. Removing the last provider lets Restore default return focus to the list.", "evidence": ["~/.cache/kdev-control/runs/r01-6vbus5nr/unit", "~/.cache/kdev-control/runs/r01-6vbus5nr/red", "~/.cache/kdev-control/runs/r01-6vbus5nr/green", "~/.cache/kdev-control/runs/r01-6vbus5nr/check", "~/.cache/kdev-control/runs/r01-6vbus5nr/sdk", "~/.cache/kdev-control/runs/r01-6vbus5nr/pack"], "verdict": "pass", "resolution": "Rechecked Settings replacement and keyboard recovery with the grouped-model suite included."},
{"id": "desktop-views", "attempt": 6, "revision": "8639e0482e8755d3796bea63fb50d7fce82a95df + working tree", "digest": "8112add7188984e93080350d6221fdb7b8ad6f99e3f76ac66f5d85935696a8bd", "observed": "Seven Chromium tests passed. Keyboard recovery focused the picker. The same execution continued and only the two selected paths reached the Git index. A separate By concern install retained its updated grouping after duplicate registration, then recovered focus on the list after uninstall.", "evidence": ["~/.cache/kdev-control/runs/r01-6vbus5nr/desktop.log", "~/.cache/kdev-control/runs/r01-6vbus5nr/standalone.log", "~/.cache/kdev-control/runs/r01-6vbus5nr/r01-standalone.spec.ts"], "verdict": "pass", "resolution": "Rechecked Settings replacement and keyboard recovery with the grouped-model suite included."},
{"id": "phone-views", "attempt": 6, "revision": "8639e0482e8755d3796bea63fb50d7fce82a95df + working tree", "digest": "8112add7188984e93080350d6221fdb7b8ad6f99e3f76ac66f5d85935696a8bd", "observed": "Both mobile Chrome tests passed. The touch sheet preserved the running session and recovery restored the native list after reload.", "evidence": ["~/.cache/kdev-control/runs/r01-6vbus5nr/phone.log"], "verdict": "pass", "resolution": "Rechecked Settings replacement and keyboard recovery with the grouped-model suite included."},
{"id": "choice-state", "attempt": 7, "revision": "c1f97f28e8", "digest": "9c4e1c2d7be50a70f25350a27e1fe4a62058683ea00014ea2fdfef4ea0800f9d", "observed": "175 tests passed, including replacement and recovery.", "evidence": ["~/.cache/kdev-control/runs/r1s/u"], "verdict": "pass", "resolution": "Synced main."},
{"id": "desktop-views", "attempt": 7, "revision": "c1f97f28e8", "digest": "9c4e1c2d7be50a70f25350a27e1fe4a62058683ea00014ea2fdfef4ea0800f9d", "observed": "7 passed. Staged only the selected pair. Turn continued.", "evidence": ["~/.cache/kdev-control/runs/r1s/c"], "verdict": "pass", "resolution": "Synced main."},
{"id": "phone-views", "attempt": 7, "revision": "c1f97f28e8", "digest": "9c4e1c2d7be50a70f25350a27e1fe4a62058683ea00014ea2fdfef4ea0800f9d", "observed": "2 passed. Touch recovery survived reload.", "evidence": ["~/.cache/kdev-control/runs/r1s/m"], "verdict": "pass", "resolution": "Synced main."},
{"id": "choice-state", "attempt": 8, "revision": "48342991de0f65923ba9e70600d672677daad161", "digest": "d7182c94a0184cf89eddc0c1aa3ac47891f6f9972c333decae5adfcf8a1c4d37", "observed": "90 focused tests passed, including choice scope, storage failure, replacement and recovery. Locale generation, duplicate-key JSON parsing and the three-way locale audit passed.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync/vitest.log", "~/.cache/kdev-control/runs/r01-6217-main-sync/oxlint.txt", "~/.cache/kdev-control/runs/r01-6217-main-sync/i18n-check.log", "~/.cache/kdev-control/runs/r01-6217-main-sync/locale-generation.txt", "~/.cache/kdev-control/runs/r01-6217-main-sync/json-audit.txt"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync/vitest.log": "9ccd971428c9b99ad374406c5fb70f0c8c4a6ee0ef68607c57aa012d268b7967", "~/.cache/kdev-control/runs/r01-6217-main-sync/oxlint.txt": "8468da5789dd9b5d9eae9763b5e673c1a694ae720666fba450e083ae8ed20a7c", "~/.cache/kdev-control/runs/r01-6217-main-sync/i18n-check.log": "56c10f0924b2aed21c264a775261a5dffa217a060bff5fd3d7f19dd7a565fda6", "~/.cache/kdev-control/runs/r01-6217-main-sync/locale-generation.txt": "895deadd18fab88bd2090ada8b4e0d5a28bdb1a7b961f25701eae477f355c666", "~/.cache/kdev-control/runs/r01-6217-main-sync/json-audit.txt": "f983f7210e2e1d4601546e915bd510cd46289d9f6afb2369bc78e38b3e4a2879"}, "verdict": "pass", "resolution": "Synced the latest main base and regenerated derived locale catalogs; full prior receipt history retained at ~/.cache/kdev-control/runs/r01-6217-main-sync/prior-results-before-current-sync.json (sha256 e9e68554a1ffd1536202bf9cbff89db77e894f841fca4a7809e130696ff3759a)."},
{"id": "desktop-views", "attempt": 8, "revision": "48342991de0f65923ba9e70600d672677daad161", "digest": "d7182c94a0184cf89eddc0c1aa3ac47891f6f9972c333decae5adfcf8a1c4d37", "observed": "7 Chromium E2E tests passed. The fixture retained its active turn and diff across the switch and asserted exact staged targets; five desktop captures passed visual review.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-e2e.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-e2e.log": "9adc820b7fc2513c6731e4f33aa977cea9df6f630b54f2d94e7131996645df6e", "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-default.png": "7a2d4a5b6388ae73baf9d1a0a235b8987f5669c85b90ead1d35323a34d68184b", "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-menu.png": "19ffa172f31c701380826af206ce262b1603d8c936cfe03dac2b3205f5fc18ea", "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-grouped.png": "c590de8ed913b8296716c2d6451c359fb230f553425603037cc06a8f90a733d4", "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-fallback.png": "1b09b0575036b09cf350abcb7eaeba8df6178014f84918b4001fbf54ec1ffd47", "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-restored.png": "73d4c34d8bf78e648fca4c84562e598dab9b00ba9dac5921e7eac5f282f596e7"}, "verdict": "pass", "review": {"desktop/default": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-default.png", "simplicity_verdict": "pass", "simplicity": "Native folder layout remains the default.", "visual_verdict": "pass", "visual": "Selector fits the Changes header with file controls clear."}, "desktop/menu": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-menu.png", "simplicity_verdict": "pass", "simplicity": "Each choice names its provider.", "visual_verdict": "pass", "visual": "Labels fit in the menu beside the active diff."}, "desktop/grouped": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-grouped.png", "simplicity_verdict": "pass", "simplicity": "Frontend, Tests and Other distinguish file roles.", "visual_verdict": "pass", "visual": "Grouped rows and actions fit the panel."}, "desktop/fallback": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-fallback.png", "simplicity_verdict": "pass", "simplicity": "Restore default sits beside the failure notice.", "visual_verdict": "pass", "visual": "Status fits above staged and unstaged sections."}, "desktop/restored": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/desktop-restored.png", "simplicity_verdict": "pass", "simplicity": "Native rows return after recovery.", "visual_verdict": "pass", "visual": "Staging controls stay aligned with the file groups."}}, "resolution": "Synced the latest main base and regenerated derived locale catalogs; full prior receipt history retained at ~/.cache/kdev-control/runs/r01-6217-main-sync/prior-results-before-current-sync.json (sha256 e9e68554a1ffd1536202bf9cbff89db77e894f841fca4a7809e130696ff3759a)."},
{"id": "phone-views", "attempt": 8, "revision": "48342991de0f65923ba9e70600d672677daad161", "digest": "d7182c94a0184cf89eddc0c1aa3ac47891f6f9972c333decae5adfcf8a1c4d37", "observed": "2 mobile Chrome E2E tests passed. The picker and recovery retained the running task; five phone captures passed visual review.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync/mobile-e2e.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync/mobile-e2e.log": "a6f83d04d296a9aca14ed4201748de7afc45850e8cb23f109cb715a1ec7077a9", "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-default.png": "849cebdaa866da95511f323d231712f788de357e4a82a3671f5466ad783564fb", "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-picker.png": "7cafef4918fdd420b904f22fb6750f7878f985bfb43dfb35c272856b2a4790aa", "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-grouped.png": "443df7a4a34ca7c9519eee1cb6a8c9ded3d154d59ea38c69e1aea8943941ef0b", "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-fallback.png": "355c6e9892886ae3103f8c2e5364b8cd682507d67f9048069f321f77a078fd1b", "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-restored.png": "c13cdbe7779e35de706f53c2173e75686451317c25590862b78d776211daa6d1"}, "verdict": "pass", "review": {"phone/default": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-default.png", "simplicity_verdict": "pass", "simplicity": "The selector uses one row.", "visual_verdict": "pass", "visual": "Folder controls fit without clipping."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "The selected option is checked and Close is reachable.", "visual_verdict": "pass", "visual": "All choices fit above the bottom inset."}, "phone/grouped": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-grouped.png", "simplicity_verdict": "pass", "simplicity": "The three headings distinguish file roles.", "visual_verdict": "pass", "visual": "Paths remain distinct under each heading."}, "phone/fallback": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-fallback.png", "simplicity_verdict": "pass", "simplicity": "Restore default is next to the status.", "visual_verdict": "pass", "visual": "The action fits above native rows."}, "phone/restored": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync/phone-restored.png", "simplicity_verdict": "pass", "simplicity": "The recovery notice is gone.", "visual_verdict": "pass", "visual": "All file paths remain readable after reload."}}, "resolution": "Synced the latest main base and regenerated derived locale catalogs; full prior receipt history retained at ~/.cache/kdev-control/runs/r01-6217-main-sync/prior-results-before-current-sync.json (sha256 e9e68554a1ffd1536202bf9cbff89db77e894f841fca4a7809e130696ff3759a)."},
{"id": "choice-state", "attempt": 9, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "08eba532104b7998ddc9c20aeb97d0b71686c37802d28946f0155d73e16c9d32", "observed": "91 focused tests passed, including ignored rows listed after plugin groups and left out of the count. Lint and locale checks passed.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-vitest.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-oxlint.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-i18n.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-vitest.log": "08f88ae875928eaec338fdc54ab30d991508b567e270b753e55a6ea87b432dfd", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-oxlint.log": "1e5464368abb5de0079169f5e16c4f43bed262bfa4bc87383d69aae61d08d7e2", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/03-i18n.log": "b2cb5fbf3d86fa0581d034d886b4243fa1944433a04af65c614c09f9cb35daa2"}, "verdict": "pass", "review": {}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "desktop-views", "attempt": 9, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "08eba532104b7998ddc9c20aeb97d0b71686c37802d28946f0155d73e16c9d32", "observed": "All 8 Chromium tests passed on the rerun. The first run failed the 50,000-file filter test once: a gap over 1px between visible rows lasted 5 seconds on a loaded host. The same build then passed that test 15 times in repeats and again in the full rerun. Cause unconfirmed and plain main was not compared.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-e2e.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-e2e-first-failed.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-50k-repeat12.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-e2e.log": "b9ede417d54e980e8c8ecc67e22b6c4406adf024fbdbe9783ed607b4aa33f3d0", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-e2e-first-failed.log": "948e19f95184f4696b5d0be3cc37256e1bf20532353db0195f49f65cd5da51c1", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/desktop-50k-repeat12.log": "1df4d68b32b4ea980de438dafefa7c164579571a5d1a966bcbcb2e3684a3507c", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-default.png": "a81395421e5f0d0562d8b02b52cf54393791becd220eec6390903a37add3dcf2", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-menu.png": "6887ed9d91490a497f1ee699afd6542affe3b2965697f5d78a17ec4991fd4abd", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-grouped.png": "9f5fa24c0ca59aeb299d7502b4072758b946f9bd960be8471e588975d3ff81cc", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-fallback.png": "4d0769d3d195934850730dfd49152a32a96cad9b0f5ed276029c9d58ca5810a4", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-restored.png": "143290fdbdff122c7781544b6c852f9f1440147408e9a5431f91c2ae01074eff"}, "verdict": "pass", "review": {"desktop/default": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-default.png", "simplicity_verdict": "pass", "simplicity": "The native list is unchanged below one selector row.", "visual_verdict": "pass", "visual": "Folders, files and actions align without clipping."}, "desktop/menu": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-menu.png", "simplicity_verdict": "pass", "simplicity": "A short menu names each view and its plugin.", "visual_verdict": "pass", "visual": "The menu stays inside the window and marks the current choice."}, "desktop/grouped": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-grouped.png", "simplicity_verdict": "pass", "simplicity": "Group headings are the only addition to the file list.", "visual_verdict": "pass", "visual": "Headings and file rows are readable and evenly spaced."}, "desktop/fallback": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-fallback.png", "simplicity_verdict": "pass", "simplicity": "One status line offers one recovery action above the native list.", "visual_verdict": "pass", "visual": "The message and Restore default are visible without overlap."}, "desktop/restored": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/desktop-restored.png", "simplicity_verdict": "pass", "simplicity": "The recovery message is gone and the native list returns.", "visual_verdict": "pass", "visual": "Folders and files align without clipping."}}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "phone-views", "attempt": 9, "revision": "eb82ad3ef021 merged with main fe528ad74e2b, working tree", "digest": "08eba532104b7998ddc9c20aeb97d0b71686c37802d28946f0155d73e16c9d32", "observed": "All 3 mobile Chrome tests passed, including ignored files on the phone.", "evidence": ["~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/mobile-e2e.log", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/mobile-capture.log"], "sha256": {"~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/mobile-e2e.log": "1e77f84c93f7761d1ca2ee48dc4996ad571c2c71bfe710092f9b33c21886a77c", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/mobile-capture.log": "57a3b4abd23608ab45df015aba5b09aa25120f44db6c903587469eb53c6dcdae", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-default.png": "51e35ac5b0c7ecb67b6a1aab86f476c2f3eefb69c8e17526e32f49f08ac3719b", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-picker.png": "550080ee662a6e3ba3f07503b3f16bb1a436c93ad48ab46f131f777f0dd7d0c4", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-grouped.png": "d5f7bb83e749275f3fa8f633085210520f42b988ed0764500efb7db48d3c1d66", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-fallback.png": "d3440edcce18a7a22bf0051f83f25ff398faa67183bc4010cad878110bebed32", "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-restored.png": "6d4bb7b9a100dbb7c989759fae6cea59af043e1e2236a7692157e2352468360b"}, "verdict": "pass", "review": {"phone/default": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-default.png", "simplicity_verdict": "pass", "simplicity": "The native list is unchanged below one selector row.", "visual_verdict": "pass", "visual": "Folders, files and actions align without clipping."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "One sheet lists each view and its plugin.", "visual_verdict": "pass", "visual": "The sheet fits the screen with a clear close button and selection."}, "phone/grouped": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-grouped.png", "simplicity_verdict": "pass", "simplicity": "Group headings are the only addition to the file list.", "visual_verdict": "pass", "visual": "Headings and file rows are readable and evenly spaced."}, "phone/fallback": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-fallback.png", "simplicity_verdict": "pass", "simplicity": "One status line offers one recovery action above the native list.", "visual_verdict": "pass", "visual": "The message and Restore default are visible without overlap."}, "phone/restored": {"capture": "~/.cache/kdev-control/runs/r01-6217-main-sync-fe528ad/shots/phone-restored.png", "simplicity_verdict": "pass", "simplicity": "The recovery message is gone and the native list returns.", "visual_verdict": "pass", "visual": "Folders and files align without clipping."}}, "resolution": "Synced main, including ignored files in Changes."},
{"id": "choice-state", "attempt": 10, "revision": "8bb228ff30999e13632a31e7681bf7107dea0cd5", "digest": "dc0d7d53332fe6c731e183036c9a8e9fbdc4e3917c22b94cb84a9533213cb9ac", "observed": "The combined Vitest run passed 185 tests in 17 files, including preference scope, failed writes, projection refresh, selection, ignored placement and Outside repositories actions. Changed TypeScript lint and locale checks passed.", "evidence": ["~/.cache/kdev-control/runs/r01-dec30/vitest.log", "~/.cache/kdev-control/runs/r01-dec30/oxlint.log", "~/.cache/kdev-control/runs/r01-dec30/i18n.log"], "sha256": {"~/.cache/kdev-control/runs/r01-dec30/i18n.log": "42dd64a650141816b9938a39033e1eba8529fb67d2be9f43a80f8fd418293dea", "~/.cache/kdev-control/runs/r01-dec30/oxlint.log": "70e64c2717678130e5aed3bd038ba2c87825eb5652d34a186ce0417260ff78d8", "~/.cache/kdev-control/runs/r01-dec30/vitest.log": "32c848cae91c668fcf00f5d5b28a6fc57336bda571caa2cda01bc6d0bd36bef1"}, "verdict": "pass", "review": {}, "resolution": "Refreshed after merging main at 8c3c89b04dd7."},
{"id": "desktop-views", "attempt": 10, "revision": "8bb228ff30999e13632a31e7681bf7107dea0cd5", "digest": "dc0d7d53332fe6c731e183036c9a8e9fbdc4e3917c22b94cb84a9533213cb9ac", "observed": "17 managed Chromium checks passed at 1280 × 720, including the live-turn, diff, exact index, ignored-file and Outside repositories journeys plus light and dark captures. The unchanged 50,000-file check passed in 6.7 seconds. A separate diagnostic run completed three cases with zero-pixel measured gaps and observed an unfiltered viewport after the input had updated in one case. The probe received SIGTERM while starting its fourth case. The historical gap remains unexplained.", "evidence": ["~/.cache/kdev-control/runs/r01-dec30/desktop-e2e.log", "~/.cache/kdev-control/runs/r01-dec30/geometry-first.log", "~/.cache/kdev-control/runs/r01-dec30/geometry-first-status.log", "~/.cache/kdev-control/runs/r01-dec30/shots/desktop-light-ignored-outside.png", "~/.cache/kdev-control/runs/r01-dec30/shots/desktop-dark-ignored-outside.png"], "sha256": {"~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-default.png": "76b285c59097f7f3fe389d1da6825e4a5efa98cb633120c603aca68b4641307b", "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-fallback.png": "cb969813bc9d3b65ae1b2bb9f40cceeb5ecb4432fa6c1f863da714747e4741fd", "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-grouped.png": "eaab1d35a70ca5195d80054f06e1da2ff716b7de6ab57acd96b5077c01b1f858", "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-menu.png": "a344bca691ced9ecda733342a332f2fe6c8c4dda3ad97f1ce9c821e8531a631d", "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-restored.png": "c41880f050ca180cc8583da8621881c3f74a4960495ebadfa813b51d42b809c3", "~/.cache/kdev-control/runs/r01-dec30/desktop-e2e.log": "6c7895d975435a7df046b53df1d7c7ea85ab0251cf7fa27d693f7997ed7c6462", "~/.cache/kdev-control/runs/r01-dec30/geometry-first-status.log": "55206aeeca8d34a6f9a293222ba923b4056ce198348b644722dd5910eb6ef147", "~/.cache/kdev-control/runs/r01-dec30/geometry-first.log": "33bd4ebc9d5c59e8a109106d5407ce6655fc490d345e5ed759c07f553fb66d0e", "~/.cache/kdev-control/runs/r01-dec30/shots/desktop-dark-ignored-outside.png": "d959dd3faaf7e67e7698682c161c2e7d7b4f4038c1657ff9c8534aa614f591ff", "~/.cache/kdev-control/runs/r01-dec30/shots/desktop-light-ignored-outside.png": "053bebbe362bb0c12153c9835505125b2d604d83ef9fc3d827886aa007f14f78"}, "verdict": "pass", "review": {"desktop/default": {"capture": "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-default.png", "simplicity_verdict": "pass", "simplicity": "Default is visible in the selector above the native list.", "visual_verdict": "pass", "visual": "The selector and three folder paths fit the panel."}, "desktop/menu": {"capture": "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-menu.png", "simplicity_verdict": "pass", "simplicity": "The menu identifies each alternative by its name and owner.", "visual_verdict": "pass", "visual": "The menu remains within the right panel and marks the selected default."}, "desktop/grouped": {"capture": "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-grouped.png", "simplicity_verdict": "pass", "simplicity": "The headings make the layer order clear while the diff stays open.", "visual_verdict": "pass", "visual": "The three rows are readable, and the focused selector outline remains visible."}, "desktop/fallback": {"capture": "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-fallback.png", "simplicity_verdict": "pass", "simplicity": "Restore default is adjacent to the unavailable status.", "visual_verdict": "pass", "visual": "Both fit on one line above the staged rows."}, "desktop/restored": {"capture": "~/.cache/kdev-control/runs/r01-dec30/chromium-artifacts/plugins-changes-views-work-c1f81-ff-and-exact-staged-targets-chromium/desktop-restored.png", "simplicity_verdict": "pass", "simplicity": "Default is shown after reload and the staged and unstaged sections are distinct.", "visual_verdict": "pass", "visual": "The status row is gone and the file actions align at the right edge."}}, "resolution": "Refreshed after merging main at 8c3c89b04dd7."},
{"id": "phone-views", "attempt": 10, "revision": "8bb228ff30999e13632a31e7681bf7107dea0cd5", "digest": "dc0d7d53332fe6c731e183036c9a8e9fbdc4e3917c22b94cb84a9533213cb9ac", "observed": "7 managed Pixel 5 Chromium checks passed, including the live-turn, picker focus and touch bounds, filtering, fallback and reload, ignored files and Outside repositories actions. The light and dark captures show the ignored file after the three provider groups, with Outside repositories below the Git timeline. Long names wrap while row actions remain visible.", "evidence": ["~/.cache/kdev-control/runs/r01-dec30/mobile-e2e.log", "~/.cache/kdev-control/runs/r01-dec30/shots/phone-light-ignored-outside.png", "~/.cache/kdev-control/runs/r01-dec30/shots/phone-dark-ignored-outside.png"], "sha256": {"~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-default.png": "51e35ac5b0c7ecb67b6a1aab86f476c2f3eefb69c8e17526e32f49f08ac3719b", "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-fallback.png": "d3440edcce18a7a22bf0051f83f25ff398faa67183bc4010cad878110bebed32", "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-grouped.png": "d5f7bb83e749275f3fa8f633085210520f42b988ed0764500efb7db48d3c1d66", "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-picker.png": "550080ee662a6e3ba3f07503b3f16bb1a436c93ad48ab46f131f777f0dd7d0c4", "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-restored.png": "6d4bb7b9a100dbb7c989759fae6cea59af043e1e2236a7692157e2352468360b", "~/.cache/kdev-control/runs/r01-dec30/mobile-e2e.log": "2260a9b47572c219d636bead5cece4ae755ae65a5769290c85260b97b99a9d9b", "~/.cache/kdev-control/runs/r01-dec30/shots/phone-dark-ignored-outside.png": "390c7c7b456cf117c63db67a2963c37d5cccfe977372b56b020b6b1ca25f35d0", "~/.cache/kdev-control/runs/r01-dec30/shots/phone-light-ignored-outside.png": "808376ce2897642f096e81699356b9e5e3cb9e4fa07bb6a8493e65873d901f47"}, "verdict": "pass", "review": {"phone/default": {"capture": "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-default.png", "simplicity_verdict": "pass", "simplicity": "The selector shows Default above the native folders.", "visual_verdict": "pass", "visual": "All three paths and their row controls are visible."}, "phone/picker": {"capture": "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-picker.png", "simplicity_verdict": "pass", "simplicity": "The selected view has a checkmark, and each extension names its provider.", "visual_verdict": "pass", "visual": "The sheet fits above the bottom inset with its close action visible."}, "phone/grouped": {"capture": "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-grouped.png", "simplicity_verdict": "pass", "simplicity": "Frontend, Tests and Other distinguish the three paths.", "visual_verdict": "pass", "visual": "Names and folders fit beside the stage and overflow actions."}, "phone/fallback": {"capture": "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-fallback.png", "simplicity_verdict": "pass", "simplicity": "Restore default is visible beside the failure status.", "visual_verdict": "pass", "visual": "The status and action fit above the first native row."}, "phone/restored": {"capture": "~/.cache/kdev-control/runs/r01-dec30/mobile-chrome-artifacts/plugins-mobile-changes-vie-dc56b-king-files-after-a-bad-view-mobile-chrome/phone-restored.png", "simplicity_verdict": "pass", "simplicity": "The status clears and Default remains selected after reload.", "visual_verdict": "pass", "visual": "The native folder layout shows both test files and leaves their controls visible."}}, "resolution": "Refreshed after merging main at 8c3c89b04dd7."}
]
```
