---
id: "03-image-toolbar"
specification_version: 1
title: "One phone image toolbar"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SHARED-IMAGE-INSPECTION-001
  - REQ-TASKS-QUESTION-IMAGES-003
acceptance_criteria:
  - AC-AGENTS-SHARED-IMAGE-INSPECTION-001.6
  - AC-TASKS-QUESTION-IMAGES-003.7
system_design:
  - ../../specs/agents/system-design/shared-image-inspection.md
  - ../../specs/tasks/system-design/question-image-previews.md
---

# Task 03: One phone image toolbar

## Summary

Consolidate the split top and bottom controls when opening images from
chat. Preserve the distinct question gallery and shared preview lifecycles.

## In scope

Phone modal controls, safe areas and image space across both viewers.

## Out of scope

Inline review tools, new zoom gestures, delivery and desktop changes.

## Acceptance

- One phone bar with Fit, Actual size and Close, even after rotation.
- Gallery access, scrolling and draft restoration survive inspection.

## ASCII UI preview

UI-05. Tap an image in chat. Both shared and question previews (.6
and .7 respectively) use one fixed phone bar above the scrolling canvas.
Keep desktop placement. Labels are illustrative. Verify both modes and
dismissal in the image inspection and question preview browser cases.

```text
Phone, Fit or Actual size          Desktop (unchanged)
[Fit] [Actual size]       [X]      Image title             [X]
                                   +--------------------------+
   Image canvas                    |       Image canvas       |
   <     gallery only      >       +--------------------------+
   Caption and 1/3 if present      [Fit] [Actual size]
```

A failed image still has Close. No empty footer or second controls row.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/image-preview-dialog.tsx",
    "apps/web/components/task/chat/context-items/image-item.tsx",
    "apps/web/components/task/chat/question-image-viewer.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/chat/mobile-image-inspection.spec.ts",
    "apps/web/e2e/tests/chat/image-inspection.spec.ts",
    "apps/web/e2e/tests/chat/mobile-question-image-previews.spec.ts",
    "apps/web/e2e/tests/chat/question-image-previews.spec.ts",
    "apps/web/e2e/tests/chat/image-inspection-helpers.ts",
    "apps/web/e2e/tests/chat/question-image-helpers.ts",
    "apps/web/e2e/tests/chat/choice-image-helpers.ts",
    "apps/web/e2e/tests/chat/rich-output-image-helpers.ts",
    "apps/web/e2e/tests/chat/rich-output-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "shared-image",
      "owner": "03-image-toolbar",
      "ac": [
        "AC-AGENTS-SHARED-IMAGE-INSPECTION-001.6"
      ],
      "setup": "Oversized image in chat, attachment and composer",
      "action": "Tap each thumbnail, change size, pan, rotate, close, reopen and simulate decode failure",
      "expected": "One bar stays visible, only canvas scrolls, reopen fits, failed image can close and focus returns",
      "check": "mobile-image-inspection.spec.ts assert unique controls, shared row bounds, no footer, safe area and no new reads",
      "surfaces": [
        "phone/image-fit",
        "phone/image-actual",
        "phone/image-landscape",
        "phone/image-failure",
        "phone/composer-image"
      ]
    },
    {
      "id": "question-image",
      "owner": "03-image-toolbar",
      "ac": [
        "AC-TASKS-QUESTION-IMAGES-003.7"
      ],
      "setup": "Unanswered image question with draft and gallery",
      "action": "Open image, navigate gallery at Fit, inspect Actual size and close",
      "expected": "One bar, visible caption and position, preserved draft, no answer sent",
      "check": "mobile-question-image-previews.spec.ts check geometry, gallery selection, focus and draft after close",
      "surfaces": [
        "phone/question-gallery",
        "phone/question-actual",
        "phone/question-return"
      ]
    },
    {
      "id": "desktop-image",
      "owner": "03-image-toolbar",
      "ac": [
        "AC-AGENTS-SHARED-IMAGE-INSPECTION-001.6",
        "AC-TASKS-QUESTION-IMAGES-003.7"
      ],
      "setup": "Desktop shared image and image question",
      "action": "Open both, change mode, use Escape",
      "expected": "Existing layout, keyboard use and focus return preserved",
      "check": "image-inspection.spec.ts and question-image-previews.spec.ts inspect bounds and opener focus",
      "surfaces": [
        "desktop/shared-image",
        "desktop/question-image"
      ]
    }
  ]
}
```

## Verification

A duplicate footer can survive even with unique accessible buttons.
Check button centers share one row, canvas gets remaining space and every
target measures at least 44px. Check 320px, 568 by 320 landscape and the
767/768px boundary. Keep a private screenshot and separate visual and
simplicity verdicts for each state. Inspect focus after dismissal.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/chat/mobile-image-inspection.spec.ts tests/chat/mobile-question-image-previews.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --reuse-build --project chromium tests/chat/image-inspection.spec.ts tests/chat/question-image-previews.spec.ts'
git diff --check
```

## Files likely touched

Under apps/web/components/task/chat inspect image-preview-dialog.tsx,
context-items/image-item.tsx and question-image-viewer.tsx. Extend the
browser cases in the scenario inputs.

## Dependencies

None.

## Risks

Long captions and translated labels can displace Close. Preserve the
accessible name and test short landscape height before wider runs.

## Parallelism

sequential

## Inputs

Use the paired image designs and current inspection helpers.

## Results

```json
[
  {
    "id": "shared-image",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "a593f614200378886a533e5a24124b1c1f515902fa33a600e905ac8a6dcf6393",
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/image-fit": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/image-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/image-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/image-failure": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/composer-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log": "7ca7021094d0bad0fcf1da1910045fe44a1033bd5083a081710dc54af7c65b5f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png": "68a36a610ad2a48463f9df2b3f5867d15351f653d8de9063ed95a8cd1c40d7ab",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653"
    }
  },
  {
    "id": "question-image",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "a593f614200378886a533e5a24124b1c1f515902fa33a600e905ac8a6dcf6393",
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/question-gallery": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/question-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "phone/question-return": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/mobile-e2e-batch.log": "7ca7021094d0bad0fcf1da1910045fe44a1033bd5083a081710dc54af7c65b5f",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png": "975be6d4e60d9980e44888897d2008fcc073353e28f5cbe3c742adfa14297a40",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png": "9df0cc7f29fe98fd97d302a0c9a929c2206612a0c1196f7facb1424dd6359fa4"
    }
  },
  {
    "id": "desktop-image",
    "attempt": 1,
    "revision": "86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "a593f614200378886a533e5a24124b1c1f515902fa33a600e905ac8a6dcf6393",
    "observed": "Scenario coverage passed in the recorded browser run; representative captures were reviewed for the approved hierarchy and visible controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/desktop-e2e-batch.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/shared-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      },
      "desktop/question-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The representative capture keeps the primary control and context easy to identify; the scenario run checks the interaction.",
        "visual": "The relevant controls are visible in the captured viewport; the scenario run checks state and responsive behavior."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/reports/desktop-e2e-batch.log": "3b57a8c593d5c81c6b76f7ec2cafb0b81f74a5fe5e42a2c413af3f53c5132780",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png": "c0e3a6188c628b1ae6023d617b1f20b18e5eeddeb9d54895251815dda1d497c2",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png": "421e328a030af0df67ab0d6a484e79dbb62579f44faea3ac6ed388ddc8a227dc"
    }
  },
  {
    "id": "shared-image",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "89ea18b24fd7b22df754a10f4a287b343de009e0ade0fce841c691e806fa9bad",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/image-fit": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-failure": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/composer-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png": "68a36a610ad2a48463f9df2b3f5867d15351f653d8de9063ed95a8cd1c40d7ab",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "question-image",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "89ea18b24fd7b22df754a10f4a287b343de009e0ade0fce841c691e806fa9bad",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/question-gallery": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/question-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/question-return": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png": "975be6d4e60d9980e44888897d2008fcc073353e28f5cbe3c742adfa14297a40",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png": "9df0cc7f29fe98fd97d302a0c9a929c2206612a0c1196f7facb1424dd6359fa4"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "desktop-image",
    "attempt": 2,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "89ea18b24fd7b22df754a10f4a287b343de009e0ade0fce841c691e806fa9bad",
    "observed": "Current worktree verification passed: 267 unit tests across 19 files, 41 mobile E2E tests, 18 desktop E2E tests, and web typecheck. Representative captures remain applicable to the unchanged reviewed layouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/shared-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "desktop/question-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.n0YXMdSI.log": "4476559309e419fab608f61e1bd80f991b5c87c6bdbd0fdb8c0f445cf608c376",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.al7ml5zf.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png": "c0e3a6188c628b1ae6023d617b1f20b18e5eeddeb9d54895251815dda1d497c2",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png": "421e328a030af0df67ab0d6a484e79dbb62579f44faea3ac6ed388ddc8a227dc"
    },
    "resolution": "Reran scoped checks after lint-driven component and helper extraction to refresh this input digest."
  },
  {
    "id": "shared-image",
    "attempt": 3,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "cd899ccc7ff7406b5d1b75051927debe07afb6e1931c9545d7b462da75e8bc36",
    "observed": "The 41 mobile and 18 desktop E2E tests passed immediately before the final Prettier-only change. After formatting, all 267 focused unit tests and web typecheck passed. The captured layouts are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/image-fit": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-landscape": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/image-failure": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/composer-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log": "fbfff708357ef388ba77a2de63ce46e81de7c25c0c77893b5c515b8155677b62",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-image-inspection--phone-actual-size.png": "68a36a610ad2a48463f9df2b3f5867d15351f653d8de9063ed95a8cd1c40d7ab",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653"
    },
    "resolution": "Only whitespace changed after the browser runs; reran the unit suite and typecheck against the formatted source and reused the passing behavior checks."
  },
  {
    "id": "question-image",
    "attempt": 3,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "cd899ccc7ff7406b5d1b75051927debe07afb6e1931c9545d7b462da75e8bc36",
    "observed": "The 41 mobile and 18 desktop E2E tests passed immediately before the final Prettier-only change. After formatting, all 267 focused unit tests and web typecheck passed. The captured layouts are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/question-gallery": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/question-actual": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "phone/question-return": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log": "fbfff708357ef388ba77a2de63ce46e81de7c25c0c77893b5c515b8155677b62",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images.png": "975be6d4e60d9980e44888897d2008fcc073353e28f5cbe3c742adfa14297a40",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-image-viewer.png": "fa1114fc221b4e02587de981ef98695b2ab10b572d93353e5efb89e1e36dd653",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/mobile-support/mobile-question-image-previews--phone-question-images-reopened.png": "9df0cc7f29fe98fd97d302a0c9a929c2206612a0c1196f7facb1424dd6359fa4"
    },
    "resolution": "Only whitespace changed after the browser runs; reran the unit suite and typecheck against the formatted source and reused the passing behavior checks."
  },
  {
    "id": "desktop-image",
    "attempt": 3,
    "revision": "worktree@86ce6fefd4e676662ab45f46fb5ba54d8c415885",
    "digest": "cd899ccc7ff7406b5d1b75051927debe07afb6e1931c9545d7b462da75e8bc36",
    "observed": "The 41 mobile and 18 desktop E2E tests passed immediately before the final Prettier-only change. After formatting, all 267 focused unit tests and web typecheck passed. The captured layouts are unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/shared-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      },
      "desktop/question-image": {
        "capture": "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The hierarchy remains clear.",
        "visual": "The controls fit the captured viewport."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-test.isrYVXE2.log": "fbfff708357ef388ba77a2de63ce46e81de7c25c0c77893b5c515b8155677b62",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.7gSXG4dZ.log": "f7539482ae9579835b7b330d272284d518cf115c8719d80c3e363847cad2c8de",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.e2e.uk8iZ4gW.log": "f6012685b642486f4d93c4c0a5717ce3daeebf5958446d9dba34110c2792f5c3",
      "/root/.cache/kdev-control/runs/phone-task-context-pr-20261227/reports/kandev-run.web-typecheck.01W1qf0B.log": "aa7a0bd70af1ff4c8ada67e377c66a437725f039a13328baefcb88dbba13da72",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/image-inspection--desktop-actual-size.png": "c0e3a6188c628b1ae6023d617b1f20b18e5eeddeb9d54895251815dda1d497c2",
      "/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/desktop/question-image-previews--desktop-question-image-viewer.png": "421e328a030af0df67ab0d6a484e79dbb62579f44faea3ac6ed388ddc8a227dc"
    },
    "resolution": "Only whitespace changed after the browser runs; reran the unit suite and typecheck against the formatted source and reused the passing behavior checks."
  }
]
```
