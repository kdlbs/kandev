---
id: "02-preview-navigation"
specification_version: 1
title: "Navigate between images in the preview"
status: done
wave: 2
depends_on: ["01-thumbnail-strips"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-IMAGE-THUMBNAILS-002
acceptance_criteria:
  - AC-TASKS-IMAGE-THUMBNAILS-002.1
  - AC-TASKS-IMAGE-THUMBNAILS-002.2
  - AC-TASKS-IMAGE-THUMBNAILS-002.3
  - AC-TASKS-IMAGE-THUMBNAILS-002.4
  - AC-TASKS-IMAGE-THUMBNAILS-002.5
  - AC-TASKS-IMAGE-THUMBNAILS-002.6
system_design:
  - ../../specs/tasks/system-design/agent-image-thumbnails.md
---

# Task 02: Navigate between images in the preview

## Summary

Let the shared preview step through all loaded agent images of the turn, with
the controls that the clarification image viewer already has.

## In scope

- The gallery provider for task, quick chat, Office, and simple transcripts.
- Shared controls extracted from the question viewer.
- One numbered image label in every locale.

## Out of scope

- Navigation for other `ImagePreviewDialog` callers and across turns.

## Acceptance

- Previous and Next cross strip boundaries within the turn and stop at the ends.
- Streaming text does not render existing thumbnails again.
- The question viewer behaves as before with the shared controls.

## UI mocks

UI-03 in the [mock source](mocks.html), described in
[the plan](plan.md#ui-mocks). AC-TASKS-IMAGE-THUMBNAILS-002.1 to 002.6.

- Previous and Next overlay the left and right image edges.
- The counter is below the image. The phone keeps one toolbar above it.
- The image area owns scrolling. With one image, handles and counter are absent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/agents/requirements/shared-image-inspection.md",
    "apps/web/app/office/tasks/[id]/advanced-panels/chat-panel.tsx",
    "apps/web/components/task/simple/components/agent-turn-panel.tsx",
    "apps/web/components/task/chat/agent-image-gallery.tsx",
    "apps/web/components/task/chat/agent-image-gallery.test.tsx",
    "apps/web/components/task/chat/image-gallery-controls.tsx",
    "apps/web/components/task/chat/image-preview-dialog.tsx",
    "apps/web/components/task/chat/image-preview-dialog.test.tsx",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/messages/chat-message.tsx",
    "apps/web/components/task/chat/messages/chat-message.test.tsx",
    "apps/web/components/task/chat/messages/rich-blocks.tsx",
    "apps/web/components/task/chat/messages/rich-blocks.test.tsx",
    "apps/web/components/task/chat/question-image-viewer.tsx",
    "apps/web/components/task/chat/question-image-viewer.test.tsx",
    "apps/web/components/task/chat/question-image-gallery.test.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/session/tool-result-images.helpers.ts",
    "apps/web/e2e/tests/session/tool-result-images.spec.ts",
    "apps/web/e2e/tests/session/mobile-tool-result-images.spec.ts"
  ],
  "scenarios": [
    {
      "id": "gallery-rules",
      "ac": [
        "AC-TASKS-IMAGE-THUMBNAILS-002.1",
        "AC-TASKS-IMAGE-THUMBNAILS-002.2",
        "AC-TASKS-IMAGE-THUMBNAILS-002.3",
        "AC-TASKS-IMAGE-THUMBNAILS-002.4",
        "AC-TASKS-IMAGE-THUMBNAILS-002.6"
      ],
      "owner": "02-preview-navigation",
      "setup": "Two turns with several images, one unavailable image, one single-image turn",
      "action": "Open, step by control and key in Fit and Actual size, append an image, stream text",
      "expected": "Turn-scoped order and totals, Fit after each step, shown image retained on append, stable gallery value during text updates",
      "check": "Vitest gallery, dialog, rich-blocks and question viewer tests",
      "surfaces": []
    },
    {
      "id": "navigation-journey",
      "ac": [
        "AC-TASKS-IMAGE-THUMBNAILS-002.1",
        "AC-TASKS-IMAGE-THUMBNAILS-002.2",
        "AC-TASKS-IMAGE-THUMBNAILS-002.3",
        "AC-TASKS-IMAGE-THUMBNAILS-002.5",
        "AC-TASKS-IMAGE-THUMBNAILS-002.6"
      ],
      "owner": "02-preview-navigation",
      "setup": "Mock batch of three images, a tool call, one image",
      "action": "Open image 3, go to image 4 by key on desktop and swipe on phone, try to go past the end, close",
      "expected": "Counter shows 4 of 4 and Next is disabled; focus returns to thumbnail 3 and the conversation does not move; handles are at least 44px on phone",
      "check": "Managed Playwright tool-result-images specs plus UI review of captures; existing question-image-previews specs for the shared controls",
      "surfaces": ["desktop/preview", "phone/preview"]
    }
  ]
}
```

## Verification

The most likely failure is navigation limited to one strip. The journey steps
from the first strip to the second.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/agent-image-gallery.test.tsx components/task/chat/image-preview-dialog.test.tsx components/task/chat/messages/rich-blocks.test.tsx components/task/chat/question-image-viewer.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/session/tool-result-images.spec.ts e2e/tests/chat/question-image-previews.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-tool-result-images.spec.ts e2e/tests/chat/mobile-question-image-previews.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

- 01-thumbnail-strips.

## Risks

- An unstable context value would render all thumbnails on each streamed token.

## Parallelism

`sequential`

## Inputs

- Gallery and Preview controls in the [design](../../specs/tasks/system-design/agent-image-thumbnails.md).
- `question-image-viewer.tsx` as the source of the controls.

## Results

```json
[
 {
  "id": "gallery-rules",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "34d5b592b09e5c48add9e196c35cfdfea6fb01580387f961e5638c8006928d52",
  "observed": "Turn-scoped order and totals, Fit after each step, image retained on append, stable gallery value during text updates",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest": "9af95d363c0a7d923f0c78c5dbc728e68af2c9e4be009f9ca1394568be34dc85"
  },
  "verdict": "pass"
 },
 {
  "id": "navigation-journey",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "34d5b592b09e5c48add9e196c35cfdfea6fb01580387f961e5638c8006928d52",
  "observed": "Image 3 steps to 4 of 4 by key and by swipe, stops at the end, focus returns to tile 3; question viewer journeys pass",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log": "acd624f6d2e70bba569811c6a94acef97d59bb96f785b225331fdcff448136de",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log": "28bf811277dae0ee40fd19de971bb628e9e07b68d7793b83769387ca77999534",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-image-batch-shares-strips-across-live-delivery-and-reload--preview.png": "81dfeebe198d4186c4cc4e6ad6caf0ef4f73156a9b76d477e20b21f20a637561",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-image-batch-shares-strips-on-phone-across-live-delivery-and-reload--preview.png": "0cd9492d0c2e85d04a9eb7fe20625227bf240b54809deb8491b6acff8e5b9ea4"
  },
  "verdict": "pass",
  "review": {
   "desktop/preview": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-image-batch-shares-strips-across-live-delivery-and-reload--preview.png",
    "simplicity_verdict": "pass",
    "simplicity": "One step reaches the image of the next strip",
    "visual_verdict": "pass",
    "visual": "Handle and counter are clear, unavailable Next is hidden and keeps focus, round handles"
   },
   "phone/preview": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-image-batch-shares-strips-on-phone-across-live-delivery-and-reload--preview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Swipe and handle both step",
    "visual_verdict": "pass",
    "visual": "One toolbar row, counter below the image"
   }
  }
 }
]
```
