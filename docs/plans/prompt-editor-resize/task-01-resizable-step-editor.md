---
id: "01-resizable-step-editor"
specification_version: 1
title: "Resizable step instructions editor"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-PROMPT-EDITOR-RESIZE-001
acceptance_criteria:
  - AC-UI-PROMPT-EDITOR-RESIZE-001.1
  - AC-UI-PROMPT-EDITOR-RESIZE-001.2
  - AC-UI-PROMPT-EDITOR-RESIZE-001.3
  - AC-UI-PROMPT-EDITOR-RESIZE-001.4
  - AC-UI-PROMPT-EDITOR-RESIZE-001.5
  - AC-UI-PROMPT-EDITOR-RESIZE-001.6
  - AC-UI-PROMPT-EDITOR-RESIZE-001.7
system_design:
  - ../../specs/ui/system-design/prompt-editor-resize.md
---

# Task 01: Resizable step instructions editor

## Summary

Fit the workflow step instructions editor to its rendered content and add a
resize handle that works with mouse, touch, and keyboard.

## In scope

- Opt-in sizing on `SettingsPromptEditor`, content height from `ScriptEditor`,
  the handle, localized handle label in all locales, and tests.

## Out of scope

- Other prompt editors and persisted heights.

## Acceptance

- The editor fits wrapped content within 100 to 400 px.
- Manual height (up to 400 px or 80% of the viewport, whichever is larger)
  holds until reset.
- Resizing never changes text or save state.

## ASCII UI preview

UI-01 and UI-02 from [the plan](plan.md#ascii-ui-preview): handle on the bottom
edge of the editor frame; 44 px target on coarse pointers (AC .5).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/settings/settings-prompt-editor.tsx","apps/web/components/settings/settings-prompt-editor.test.tsx","apps/web/components/settings/prompt-editor-resize.tsx","apps/web/components/settings/prompt-editor-resize.test.tsx","apps/web/components/settings/workflow-step-prompt-section.tsx","apps/web/components/settings/profile-edit/script-editor.tsx","apps/web/e2e/tests/workflow/workflow-settings.spec.ts","apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"desktop-fit-resize","ac":["AC-UI-PROMPT-EDITOR-RESIZE-001.1","AC-UI-PROMPT-EDITOR-RESIZE-001.2","AC-UI-PROMPT-EDITOR-RESIZE-001.3","AC-UI-PROMPT-EDITOR-RESIZE-001.4","AC-UI-PROMPT-EDITOR-RESIZE-001.6","AC-UI-PROMPT-EDITOR-RESIZE-001.7"],"owner":"01-resizable-step-editor","setup":"workflow step with one long wrapped paragraph","action":"open the step, type more lines, drag the handle, double-click it","expected":"height fits, caps at 400 px, follows the drag, refits; resize alone leaves no unsaved state","check":"unit tests and chromium Playwright","surfaces":["desktop/fitted","desktop/resized"]},{"id":"phone-drag","ac":["AC-UI-PROMPT-EDITOR-RESIZE-001.5"],"owner":"01-resizable-step-editor","setup":"same workflow on a phone viewport","action":"touch drag the handle","expected":"editor grows, target is at least 44 px, no horizontal overflow","check":"mobile-chrome Playwright","surfaces":["phone/fitted","phone/resized"]}]}
```

## Verification

The likeliest failure is that the container resizes while Monaco keeps its old
layout. Playwright must measure the `.monaco-editor` box, not only the wrapper.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web test components/settings/prompt-editor-resize components/settings/settings-prompt-editor components/settings/workflow-step-prompt-section)
(cd apps && pnpm --filter @kandev/web run typecheck)
(cd apps && pnpm --filter @kandev/web lint && pnpm --filter @kandev/web i18n:check)
make build-backend build-web-e2e build-backend-linux-helpers build-e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture build-e2e-sso-fixture
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --shards 1 --project chromium -- tests/workflow/workflow-settings.spec.ts)
(cd apps/web && e2e/scripts/run-e2e.sh --host --no-build --shards 1 --project mobile-chrome -- tests/workflow/mobile-workflow-settings.spec.ts)
```

## Files likely touched

- The files in the scenario inputs, plus `apps/web/src/locales/*/settings.json`.

## Dependencies

None.

## Risks

- See [plan risks](plan.md#risks).

## Parallelism

`sequential`

## Inputs

- Requirements and system design above.
- `apps/web/components/app-sidebar/sidebar-navigation-split.tsx` for the handle pattern.

## Results

```json
[
 {
  "id": "desktop-fit-resize",
  "attempt": 1,
  "revision": "53e9dccbfb+uncommitted",
  "digest": "089b6d1a8c10f396afbe7666155acf79aab76879ba6bdb66262e9504ed727fee",
  "observed": "Height fits wrapped text, refits on width change, follows the drag, resets on double-click and caps at 400 px; resize alone leaves no unsaved state.",
  "evidence": [
   "~/.cache/kdev-control/runs/prompt-editor-resize/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/prompt-editor-resize/summary.txt": "7c5cdbb1e7d8e0280fcf0b0ba8c3befcc2915a7a59344e55985d54d5ed07d52a",
   "~/.cache/kdev-control/runs/prompt-editor-resize/desktop-fitted.png": "1393be00697430bb45d22238efb388a2afbbf067909fa764559d479ae09d63d2",
   "~/.cache/kdev-control/runs/prompt-editor-resize/desktop-resized.png": "aa875f0a864ccf8a5cae0260402f57cbef8bb680732281787ea9b5bdaa9836ba"
  },
  "verdict": "pass",
  "review": {
   "desktop/fitted": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/desktop-fitted.png",
    "simplicity_verdict": "pass",
    "simplicity": "No action is needed to read the whole text",
    "visual_verdict": "pass",
    "visual": "All wrapped lines are visible with no inner scroll"
   },
   "desktop/resized": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/desktop-resized.png",
    "simplicity_verdict": "pass",
    "simplicity": "One drag on a visible grip",
    "visual_verdict": "pass",
    "visual": "Editor, hint and grip stay aligned"
   }
  }
 },
 {
  "id": "phone-drag",
  "attempt": 1,
  "revision": "53e9dccbfb+uncommitted",
  "digest": "089b6d1a8c10f396afbe7666155acf79aab76879ba6bdb66262e9504ed727fee",
  "observed": "Touch drag grows the editor by the drag distance; target is at least 44 px and there is no horizontal overflow.",
  "evidence": [
   "~/.cache/kdev-control/runs/prompt-editor-resize/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/prompt-editor-resize/summary.txt": "7c5cdbb1e7d8e0280fcf0b0ba8c3befcc2915a7a59344e55985d54d5ed07d52a",
   "~/.cache/kdev-control/runs/prompt-editor-resize/phone-fitted.png": "c3ecdc6f30493cf48fb22513306758fcbc5bab13dbaa3899acb4a0fdec1f6445",
   "~/.cache/kdev-control/runs/prompt-editor-resize/phone-resized.png": "38f6f6317ec077205a29d372541c118b6e0a6a07e958be37497019d01daddfee"
  },
  "verdict": "pass",
  "review": {
   "phone/fitted": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/phone-fitted.png",
    "simplicity_verdict": "pass",
    "simplicity": "Text is fully visible on open",
    "visual_verdict": "pass",
    "visual": "Grip is centered below the hint; the 44 px target adds some empty space"
   },
   "phone/resized": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/phone-resized.png",
    "simplicity_verdict": "pass",
    "simplicity": "Drag changes only the height",
    "visual_verdict": "pass",
    "visual": "No overflow or leftover focus ring"
   }
  }
 },
 {
  "id": "desktop-fit-resize",
  "attempt": 2,
  "revision": "8838c8de13+uncommitted",
  "digest": "08ddc24c958fb7ac56ca096d5f25adda1e68997703cbab12ca0ab77281574519",
  "observed": "Height fits wrapped text, refits on width change, follows the drag, resets on double-click and caps at 400 px; resize alone leaves no unsaved state.",
  "evidence": [
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/summary.txt": "f50da3ebf4ab50d4e96f65981b05b0ad5ea695eac47ca46ec03f6e629883cf96",
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/desktop-fitted.png": "0362854a4b23da555269f748d28b964409aed5e416ee696f844b60928bd23a0e",
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/desktop-resized.png": "550578a8661b3352111464d7f6c7fe9ae7f365300a7d3b1c079ffc29dbbce1ee"
  },
  "verdict": "pass",
  "review": {
   "desktop/fitted": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/desktop-fitted.png",
    "simplicity_verdict": "pass",
    "simplicity": "No action is needed to read the whole text",
    "visual_verdict": "pass",
    "visual": "All wrapped lines are visible with no inner scroll"
   },
   "desktop/resized": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/desktop-resized.png",
    "simplicity_verdict": "pass",
    "simplicity": "One drag on a visible grip",
    "visual_verdict": "pass",
    "visual": "Editor, hint and grip stay aligned"
   }
  },
  "resolution": "Rerun after review fixes to drag return, second pointer, viewport resize and short viewports. The attempt 1 PNG captures were overwritten by this rerun and are no longer on disk."
 },
 {
  "id": "phone-drag",
  "attempt": 2,
  "revision": "8838c8de13+uncommitted",
  "digest": "08ddc24c958fb7ac56ca096d5f25adda1e68997703cbab12ca0ab77281574519",
  "observed": "Touch drag grows the editor by the drag distance; target is at least 44 px and there is no horizontal overflow.",
  "evidence": [
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/summary.txt"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/summary.txt": "f50da3ebf4ab50d4e96f65981b05b0ad5ea695eac47ca46ec03f6e629883cf96",
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/phone-fitted.png": "6e30bddd7183839f704667a8265a1d644dc85591c3062b010b1dd05516d87642",
   "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/phone-resized.png": "51149dd10d9166dc7b8563377c6023749c3aa29b65fa103a091d75ac5b76bb6d"
  },
  "verdict": "pass",
  "review": {
   "phone/fitted": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/phone-fitted.png",
    "simplicity_verdict": "pass",
    "simplicity": "Text is fully visible on open",
    "visual_verdict": "pass",
    "visual": "Grip is centered below the hint; the 44 px target adds some empty space"
   },
   "phone/resized": {
    "capture": "~/.cache/kdev-control/runs/prompt-editor-resize/attempt-2/phone-resized.png",
    "simplicity_verdict": "pass",
    "simplicity": "Drag changes only the height",
    "visual_verdict": "pass",
    "visual": "No overflow or leftover focus ring"
   }
  },
  "resolution": "Rerun after review fixes to drag return, second pointer, viewport resize and short viewports. The attempt 1 PNG captures were overwritten by this rerun and are no longer on disk."
 }
]
```
