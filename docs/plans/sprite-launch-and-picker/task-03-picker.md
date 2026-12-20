---
id: "03-picker"
specification_version: 1
title: "Compact executor choices and align the footer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.8
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 03: Compact executor choices and align the footer

## Summary

Replace only the inline estimate with row-specific info. Use the existing disclosure content and phone sheet, keep the selected trigger separate and center the desktop notice with md:self-center.

Opt in at task creation. Keep inline estimates by default in shared useExecutorProfileOptions and ExecutorProfileSelector consumers, including subtasks, automations, coordinators and quick chat. Extend option tests for both modes. Keep the selected trigger label unchanged and localize the row action with profile name interpolation in all nine locales.

Cover desktop Combobox and the separate TouchExecutorProfileSelector Command loop. Tie sibling help visibility to cmdk filtering and the selected group. Isolate pointer, click and Escape before parent selection or dismissal. Ensure the tooltip stacks above the popover. Use nested drawer handling for phone help, retaining the outer drawer, query and focus. Pass md:self-center only from the desktop footer row via an optional notice className. Leave the short viewport caller unchanged.

## In scope

- Worktree selected with a draft and filtered Sprites option
- Single repository Worktree and a wrapped multi-repository hint

## Out of scope

Live customer retries, provider migration and changes to launch defaults.

## Acceptance

- AC-PLATFORM-REMOTE-CONTINUITY-005.8 Both facts are accessible without selection or dismissal of the picker. Search and draft survive. Only explicit selection changes the profile
- AC-PLATFORM-REMOTE-CONTINUITY-005.8 Single-line hint and action centers differ by at most one CSS pixel. Wrapped text stays readable, controls remain reachable and restrictions remain visible

## ASCII UI preview

[Full plan](plan.md#ascii-ui-preview) for AC-PLATFORM-REMOTE-CONTINUITY-005.8

### UI-02: Create task with Worktree selected

Desktop menu and fixed action row, before and after. Keep the badge and check column aligned. Show both estimates together only on disclosure.

```text
Before
  Sprites                     Sprites.dev
  Files stay until the workspace is removed ...
  Worktree hint
                    [Cancel] [Start Plan Mode]

After
  Worktree                    Worktree     x
  Local                       Local
  Sprites (i)                 Sprites.dev
          +------------------------------------------+
          | Files stay until the workspace is removed |
          | Missed messages can be restored           |
          +------------------------------------------+
  Worktree hint     [Cancel] [Start Plan Mode]

Phone picker             Tap (i) -> sheet
  Worktree       x       Recovery estimates   [Close]
  Sprites (i)            File lifetime
                         Message recovery
```

The hint stands for the unchanged localized sentence. Center its whole block vertically on desktop. Keep the phone list scrollable and actions fixed outside it. Preserve the existing short viewport notice. Spacing and example labels are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-options.tsx",
    "apps/web/components/combobox.tsx",
    "apps/web/components/executor-recovery-estimate.tsx",
    "apps/web/components/task-create-dialog-form-body.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-supporting-notice.tsx",
    "apps/web/e2e/tests/task/remote-01-estimates.spec.ts",
    "apps/web/e2e/tests/task/mobile-remote-01-estimates.spec.ts",
    "apps/web/e2e/tests/task/remote-01-estimates-helpers.ts",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-computed.ts",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-options.test.tsx",
    "apps/web/components/executor-recovery-estimate.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "inspect",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.8"
      ],
      "owner": "03-picker",
      "setup": "Worktree selected with a draft and filtered Sprites option",
      "action": "Filter Sprites out and back, hover or focus info, press Escape, tap and dismiss nested phone help, then select normally",
      "expected": "Both facts are accessible without selection or dismissal of the picker. Search and draft survive. Only explicit selection changes the profile",
      "check": "Playwright asserts no orphan control, localized profile name, visible overlay, focus and search retention, unchanged default picker labels",
      "surfaces": [
        "desktop/menu",
        "desktop/tooltip",
        "phone/menu",
        "phone/sheet"
      ]
    },
    {
      "id": "align",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.8"
      ],
      "owner": "03-picker",
      "setup": "Single repository Worktree and a wrapped multi-repository hint",
      "action": "Open the desktop footer then check compact phone and disabled options",
      "expected": "Single-line hint and action centers differ by at most one CSS pixel. Wrapped text stays readable, controls remain reachable and restrictions remain visible",
      "check": "Managed Playwright compares bounding boxes and screenshots",
      "surfaces": [
        "desktop/footer",
        "desktop/wrapped",
        "phone/footer",
        "desktop/short"
      ]
    }
  ]
}
```

## Verification

- AC-PLATFORM-REMOTE-CONTINUITY-005.8 Worktree selected with a draft and filtered Sprites option. Hover, focus or tap info and dismiss, then select the row normally. Both facts are accessible without selection or dismissal of the picker. Search and draft survive. Only explicit selection changes the profile. Managed Playwright checks focus return, Escape, touch and selected value.
- AC-PLATFORM-REMOTE-CONTINUITY-005.8 Single repository Worktree and a wrapped multi-repository hint. Open the desktop footer then check compact phone and disabled options. Single-line hint and action centers differ by at most one CSS pixel. Wrapped text stays readable, controls remain reachable and restrictions remain visible. Managed Playwright compares bounding boxes and screenshots.

AC-PLATFORM-REMOTE-CONTINUITY-005.8 Filter out the profile and verify its localized action disappears. Restore it and check overlay stacking, Escape isolation, nested dismissal and the short viewport placement. Assert default consumers keep inline estimates in task-create-dialog-options.test.tsx.

Capture the pre-fix failure and passing output with attempt counts or screenshots for every listed surface. The first scenario is highest risk. Verify it through the actual boundary to catch a false success.

```bash
pnpm --dir apps/web exec vitest run components/task-create-dialog-options.test.tsx components/executor-recovery-estimate.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/remote-01-estimates.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts
```

## Files likely touched

- `apps/web/components/task-create-dialog-selectors.tsx`
- `apps/web/components/task-create-dialog-computed.ts`
- `apps/web/components/task-create-dialog-short-viewport-content.tsx`
- `apps/web/components/task-create-dialog-options.test.tsx`
- `apps/web/components/executor-recovery-estimate.test.tsx`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

- `apps/web/components/task-create-dialog-options.tsx`
- `apps/web/components/combobox.tsx`
- `apps/web/components/executor-recovery-estimate.tsx`
- `apps/web/components/task-create-dialog-form-body.tsx`
- `apps/web/components/task-create-dialog-footer-slot.tsx`
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/e2e/tests/task/remote-01-estimates.spec.ts`
- `apps/web/e2e/tests/task/mobile-remote-01-estimates.spec.ts`
- `apps/web/e2e/tests/task/remote-01-estimates-helpers.ts`

## Dependencies

None

## Risks

Orphaned icons can survive filtering. A tap can select a row or dismiss both drawers. Shared label changes could remove estimates elsewhere. Check focus return, clipping and short-viewport notice placement.

## Parallelism

sequential

## Inputs

See the linked design and AC-PLATFORM-REMOTE-CONTINUITY-005.8. Extend existing fixtures before adding new ones.

## Results

```json
[
  {
    "id": "inspect",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "8fc960b64b6c46cd97677e9b9cc0d22207ecd6672210ca4bce640c1cdfe82bc8",
    "observed": "Desktop and phone picker tests confirmed that filtered option actions disappear and return with the option, estimate facts open without selecting or closing the picker, Escape keeps the outer search state, and explicit selection preserves the draft. Shared default labels remain covered by unit tests. The phone helper now waits for the profile drawer to close before interacting with the selected-profile action.",
    "commands": [
      "pnpm --dir apps/web exec vitest run components/task-create-dialog-options.test.tsx components/executor-recovery-estimate.test.tsx",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-01-estimates.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.unit.cn2flWHm.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-limited-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-local-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates-320px.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-limited-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-local-estimates.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.unit.cn2flWHm.log": "66212f6a6796dad0393e7534eb1c2012a68fd5dcf590288159e7d7ed5c87f28d",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log": "4c1750d0a09e259827017d5e17b2e4b2ef9af59a25afbe367824025e2d7bc3ec",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log": "9d6ef46a0c329155ef14e59676d5aa7c7c6de163338fecea7da6b751631a6d05",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png": "a03d3a1a657fe61c9a2ce8ef446b0c896853f59d0c6be4a1ba5331b0d92d8463",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png": "9a6418e3f25bd5c1dbf69cab4e4076070b685eb5f0b5e5e9369eee4ed15218f4",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-limited-estimates.png": "2ebb9da138902bafa2dedf4b677a5ae3a549e1ddcf5286fa8f781003ec4318e2",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-local-estimates.png": "4106a9322755d827bb56420607e0e2705351a4a0ec7b644c9c97b3131512e982",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png": "08ec05204f0d195e48faead792906d7a47db8c7a1a4e89446863770d224a1b09",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png": "86cfdd9089303d0541484ed4a547c33c644eb20764208cd83cf51f34ed4c0abb",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates-320px.png": "6f0043e02f430c6b5a2c27d3008b9a7af59d778f92ee0d75cc944ae44f580a91",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-limited-estimates.png": "dd17e27b48f0ca5c6ef10933f63bbd21bd9385d419f82c09339e1fc10f24ec9e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-local-estimates.png": "09e86f69d7c04e05c29b1cdc3f3cc8242367d02886dc2513a54b50ecb67926c2"
    },
    "verdict": "pass",
    "review": {
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row keeps profile selection separate from its estimate action.",
        "visual_verdict": "pass",
        "visual": "The small info action sits at the end of the filtered option row without obscuring its label or provider badge."
      },
      "desktop/tooltip": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected-profile disclosure shows both recovery facts in one tooltip.",
        "visual_verdict": "pass",
        "visual": "The tooltip is positioned above the picker controls and stays clear of the task form."
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone option keeps the estimate sheet action separate from profile selection.",
        "visual_verdict": "pass",
        "visual": "The option row and info target fit inside the profile drawer at phone scale."
      },
      "phone/sheet": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet presents both workspace lifetime and missed-message facts.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the sheet with comfortable left, right and bottom insets."
      }
    }
  },
  {
    "id": "align",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "8fc960b64b6c46cd97677e9b9cc0d22207ecd6672210ca4bce640c1cdfe82bc8",
    "observed": "The desktop single-line notice centers within one CSS pixel of both footer actions. With two repositories the notice wraps and the Cancel and Start controls remain fully inside the 720×450 viewport. The phone Worktree notice and footer actions stay visible.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-01-estimates.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-worktree-footer.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log": "4c1750d0a09e259827017d5e17b2e4b2ef9af59a25afbe367824025e2d7bc3ec",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log": "9d6ef46a0c329155ef14e59676d5aa7c7c6de163338fecea7da6b751631a6d05",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png": "15ca31e8b0bf20372f31e68bcf08e8600e1d8c472c0ed5760f660f8d998b6811",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png": "5ecb9530748ec4782a65f17fa39cdfbaa2bde5cfd65c3c92e8ce9545990ccb2f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-worktree-footer.png": "62172151a98b45a8dde1a28eb6398d7d6d270bb12c3612fde694f9a3cb76112f"
    },
    "verdict": "pass",
    "review": {
      "desktop/footer": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The single-repository notice sits directly above the fixed action row without moving the task controls.",
        "visual_verdict": "pass",
        "visual": "The short notice and both desktop actions fit cleanly at 720×450 CSS pixels."
      },
      "desktop/wrapped": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png",
        "simplicity_verdict": "pass",
        "simplicity": "The longer repository notice remains readable while the task actions stay in the viewport.",
        "visual_verdict": "pass",
        "visual": "The two-line notice wraps at the top and the fixed footer actions remain fully visible below it."
      },
      "phone/footer": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-worktree-footer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone footer keeps the selected Worktree notice near the task actions.",
        "visual_verdict": "pass",
        "visual": "Notice, Cancel, Start, Plan mode and Create only stay visible and readable in the phone layout."
      },
      "desktop/short": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The compact desktop viewport preserves direct access to Cancel and Start.",
        "visual_verdict": "pass",
        "visual": "At the 720×450 zoom-equivalent viewport, the notice and actions remain within the visible area."
      }
    }
  },
  {
    "id": "inspect",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "bb10cfe659f5a14d13b6886f4a3a20845de9e35746c6d9f72a3e993574b3f5c5",
    "observed": "All 52 focused unit tests passed, and the desktop and phone picker E2E flows passed with the filtered option action, estimate disclosure, focus return, and draft preserved.",
    "commands": [
      "pnpm --dir apps/web exec vitest run components/task-create-dialog-options.test.tsx components/executor-recovery-estimate.test.tsx components/task/chat/remote-continuity-summary.test.tsx",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-01-estimates.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts tests/task/remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts tests/task/mobile-remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.unit.cn2flWHm.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-limited-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-local-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates-320px.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-limited-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-local-estimates.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/web-unit-tests.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-phone.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-limited-estimates.png": "2ebb9da138902bafa2dedf4b677a5ae3a549e1ddcf5286fa8f781003ec4318e2",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-local-estimates.png": "4106a9322755d827bb56420607e0e2705351a4a0ec7b644c9c97b3131512e982",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png": "a03d3a1a657fe61c9a2ce8ef446b0c896853f59d0c6be4a1ba5331b0d92d8463",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png": "9a6418e3f25bd5c1dbf69cab4e4076070b685eb5f0b5e5e9369eee4ed15218f4",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log": "4c1750d0a09e259827017d5e17b2e4b2ef9af59a25afbe367824025e2d7bc3ec",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log": "9d6ef46a0c329155ef14e59676d5aa7c7c6de163338fecea7da6b751631a6d05",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-limited-estimates.png": "dd17e27b48f0ca5c6ef10933f63bbd21bd9385d419f82c09339e1fc10f24ec9e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-local-estimates.png": "09e86f69d7c04e05c29b1cdc3f3cc8242367d02886dc2513a54b50ecb67926c2",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png": "08ec05204f0d195e48faead792906d7a47db8c7a1a4e89446863770d224a1b09",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates-320px.png": "6f0043e02f430c6b5a2c27d3008b9a7af59d778f92ee0d75cc944ae44f580a91",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png": "86cfdd9089303d0541484ed4a547c33c644eb20764208cd83cf51f34ed4c0abb",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.unit.cn2flWHm.log": "66212f6a6796dad0393e7534eb1c2012a68fd5dcf590288159e7d7ed5c87f28d",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-desktop.log": "216bf355cc6bb25d0e83559786c188bf1ece1f195905497386692635de84d304",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-phone.log": "efaf0a060b3706e1bd894414606b8f16583c7253b11b7dc0457859a11baf36b6",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log": "af87bd479f0e6ca0136ea21ec10c63b8cad9ac89276027b0d9b998ace450bc34",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log": "1358adc83ecaaa759736baa663cefc9561a53d8c42fd64d9a68013fdef04d62e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/web-unit-tests.log": "7b788395207fc6b8260560d99c7818fb255d4ba1ab2f812aff590b7e58b37082"
    },
    "verdict": "pass",
    "review": {
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-profile-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The row keeps profile selection separate from its estimate action.",
        "visual_verdict": "pass",
        "visual": "The small info action sits at the end of the filtered option row without obscuring its label or provider badge."
      },
      "desktop/tooltip": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-sprites-estimates.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected-profile disclosure shows both recovery facts in one tooltip.",
        "visual_verdict": "pass",
        "visual": "The tooltip is positioned above the picker controls and stays clear of the task form."
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-profile-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone option keeps the estimate sheet action separate from profile selection.",
        "visual_verdict": "pass",
        "visual": "The option row and info target fit inside the profile drawer at phone scale."
      },
      "phone/sheet": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-sprites-estimates.png",
        "simplicity_verdict": "pass",
        "simplicity": "One sheet presents both workspace lifetime and missed-message facts.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the sheet with comfortable left, right and bottom insets."
      }
    },
    "resolution": "Refreshed the picker evidence after rebasing onto origin/main e60a71ab. The added PR capture calls also passed on both viewport projects."
  },
  {
    "id": "align",
    "attempt": 2,
    "revision": "1877a532ec27463b6ebcd91de91d6f06bd456db4",
    "digest": "bb10cfe659f5a14d13b6886f4a3a20845de9e35746c6d9f72a3e993574b3f5c5",
    "observed": "The desktop Worktree notice remained centered on both footer actions at 720x450 CSS pixels. The phone notice and actions stayed visible. The fresh PR captures show the aligned desktop footer and phone layout.",
    "commands": [
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-01-estimates.spec.ts",
      "pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project chromium tests/task/remote-02-preparation.spec.ts tests/task/remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts tests/task/mobile-remote-01-estimates.spec.ts --grep 'initial remote upload|recovery estimate'"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-worktree-footer.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-phone.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-01-estimates--task-picker-worktree-footer-desktop.png",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-01-estimates--task-picker-worktree-footer-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png": "15ca31e8b0bf20372f31e68bcf08e8600e1d8c472c0ed5760f660f8d998b6811",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png": "5ecb9530748ec4782a65f17fa39cdfbaa2bde5cfd65c3c92e8ce9545990ccb2f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/e2e.log": "4c1750d0a09e259827017d5e17b2e4b2ef9af59a25afbe367824025e2d7bc3ec",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/e2e.log": "9d6ef46a0c329155ef14e59676d5aa7c7c6de163338fecea7da6b751631a6d05",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-phone-picker/phone-worktree-footer.png": "62172151a98b45a8dde1a28eb6398d7d6d270bb12c3612fde694f9a3cb76112f",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-desktop.log": "216bf355cc6bb25d0e83559786c188bf1ece1f195905497386692635de84d304",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-picker-phone.log": "efaf0a060b3706e1bd894414606b8f16583c7253b11b7dc0457859a11baf36b6",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-desktop.log": "af87bd479f0e6ca0136ea21ec10c63b8cad9ac89276027b0d9b998ace450bc34",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/e2e-pr-capture-phone.log": "1358adc83ecaaa759736baa663cefc9561a53d8c42fd64d9a68013fdef04d62e",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-01-estimates--task-picker-worktree-footer-phone.png": "b1af72aa6584b6c57f875ae33958c0f4a32620e19aa7cbcd64ab19f779b35f13",
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-01-estimates--task-picker-worktree-footer-desktop.png": "4d49087a08f8695368e3dd67d37d07d8cc3f968c88d1903d931feaed135fd171"
    },
    "verdict": "pass",
    "review": {
      "desktop/footer": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/remote-01-estimates--task-picker-worktree-footer-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The single-repository notice sits directly above the fixed action row without moving the task controls.",
        "visual_verdict": "pass",
        "visual": "The short notice and both desktop actions fit cleanly at 720×450 CSS pixels."
      },
      "desktop/wrapped": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-multiple-repositories.png",
        "simplicity_verdict": "pass",
        "simplicity": "The longer repository notice remains readable while the task actions stay in the viewport.",
        "visual_verdict": "pass",
        "visual": "The two-line notice wraps at the top and the fixed footer actions remain fully visible below it."
      },
      "phone/footer": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/rebased-1877a532/pr-assets-final/mobile-remote-01-estimates--task-picker-worktree-footer-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone footer keeps the selected Worktree notice near the task actions.",
        "visual_verdict": "pass",
        "visual": "Notice, Cancel, Start, Plan mode and Create only stay visible and readable in the phone layout."
      },
      "desktop/short": {
        "capture": "/root/.cache/kdev-control/runs/sprite-launch-implementation/final-desktop-picker/desktop-worktree-footer-200-percent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The compact desktop viewport preserves direct access to Cancel and Start.",
        "visual_verdict": "pass",
        "visual": "At the 720×450 zoom-equivalent viewport, the notice and actions remain within the visible area."
      }
    },
    "resolution": "Refreshed the desktop and phone geometry checks after rebasing. Both picker suites and the two capture runs passed."
  }
]
```
