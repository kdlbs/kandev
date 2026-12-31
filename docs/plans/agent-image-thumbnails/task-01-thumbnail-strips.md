---
id: "01-thumbnail-strips"
specification_version: 1
title: "Show agent images as thumbnail strips"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-IMAGE-THUMBNAILS-001
acceptance_criteria:
  - AC-TASKS-IMAGE-THUMBNAILS-001.1
  - AC-TASKS-IMAGE-THUMBNAILS-001.2
  - AC-TASKS-IMAGE-THUMBNAILS-001.3
  - AC-TASKS-IMAGE-THUMBNAILS-001.4
  - AC-TASKS-IMAGE-THUMBNAILS-001.5
  - AC-TASKS-IMAGE-THUMBNAILS-001.6
  - AC-TASKS-IMAGE-THUMBNAILS-001.7
  - AC-TASKS-IMAGE-THUMBNAILS-001.8
system_design:
  - ../../specs/tasks/system-design/agent-image-thumbnails.md
---

# Task 01: Show agent images as thumbnail strips

## Summary

Render agent images as fixed-size tiles and place consecutive image-only
messages side by side. Each tile still opens the current single-image preview.

## In scope

- `isImageOnlyMessage`, tiles, unavailable tiles, and compact image-only messages.
- The strip helper and its use in the native message list.
- The `tool-image-batch` mock scenario and the desktop and phone journeys.

## Out of scope

- Navigation in the preview, numbered names, and backend delivery.

## Acceptance

- A batch of three images uses one line on desktop and stays within the phone width.
- A tool call, the unread divider, or a new turn ends a strip.
- An appended image does not remount earlier rows, and reload gives the same strips.

## UI mocks

UI-01 and UI-02 in the [mock source](mocks.html), described in
[the plan](plan.md#ui-mocks). AC-TASKS-IMAGE-THUMBNAILS-001.1 to 001.8.

- Tiles keep arrival order, wrap, and never scroll sideways.
- An unavailable image keeps a tile of the same size.
- A thinking or tool row between images starts a new strip.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".agents/skills/feature-workflow/references/analysis.md",
    ".agents/skills/fix/SKILL.md",
    ".agents/skills/mobile-parity/SKILL.md",
    ".agents/skills/plan/SKILL.md",
    ".agents/skills/spec-driven-development/SKILL.md",
    ".agents/skills/tdd/SKILL.md",
    "docs/specs/guide/plans-and-work-orders.md",
    "docs/specs/guide/ui-mocks.md",
    "docs/plans/agent-image-thumbnails/mocks.html",
    "docs/specs/tasks/requirements/tool-result-images.md",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/scenarios_tool_images.go",
    "apps/web/components/task/chat/types.ts",
    "apps/web/components/task/chat/types.test.ts",
    "apps/web/components/task/chat/image-strips.tsx",
    "apps/web/components/task/chat/image-strips.test.tsx",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/messages/agent-message-content.tsx",
    "apps/web/components/task/chat/messages/rich-blocks.tsx",
    "apps/web/components/task/chat/messages/rich-blocks.test.tsx",
    "apps/web/e2e/tests/session/tool-result-images.helpers.ts",
    "apps/web/e2e/tests/session/tool-result-images.spec.ts",
    "apps/web/e2e/tests/session/mobile-tool-result-images.spec.ts"
  ],
  "scenarios": [
    {
      "id": "strip-rules",
      "ac": [
        "AC-TASKS-IMAGE-THUMBNAILS-001.2",
        "AC-TASKS-IMAGE-THUMBNAILS-001.3",
        "AC-TASKS-IMAGE-THUMBNAILS-001.4",
        "AC-TASKS-IMAGE-THUMBNAILS-001.5",
        "AC-TASKS-IMAGE-THUMBNAILS-001.6",
        "AC-TASKS-IMAGE-THUMBNAILS-001.7"
      ],
      "owner": "01-thumbnail-strips",
      "setup": "Rows with adjacent images, projected activity rows, unread divider, changed-files card, two turns, mixed text and invalid image",
      "action": "Render the rows, then append one image",
      "expected": "Strips contain only adjacent image-only rows of one turn; earlier rows stay mounted; only image-only messages lose the action row",
      "check": "Vitest types, image-strips and rich-blocks tests",
      "surfaces": []
    },
    {
      "id": "strip-journey",
      "ac": [
        "AC-TASKS-IMAGE-THUMBNAILS-001.1",
        "AC-TASKS-IMAGE-THUMBNAILS-001.2",
        "AC-TASKS-IMAGE-THUMBNAILS-001.3",
        "AC-TASKS-IMAGE-THUMBNAILS-001.4",
        "AC-TASKS-IMAGE-THUMBNAILS-001.5",
        "AC-TASKS-IMAGE-THUMBNAILS-001.7",
        "AC-TASKS-IMAGE-THUMBNAILS-001.8"
      ],
      "owner": "01-thumbnail-strips",
      "setup": "Mock agent sends three images, a tool call, one image; existing invalid-sibling scenario on ACP v1 and v2",
      "action": "Observe live delivery, measure tiles, reload, open and close one preview",
      "expected": "First three tiles share a line on desktop, the fourth is in a new strip, tiles are at most 96px high, no document overflow, same layout after reload",
      "check": "Managed Playwright tool-result-images specs plus UI review of captures",
      "surfaces": ["desktop/strip", "phone/strip", "desktop/unavailable", "phone/unavailable"]
    }
  ]
}
```

## Verification

The most likely failure is a strip that joins images from different steps when
activity is loaded through the timeline. Test the helper with projected activity
rows, and check the second strip in the browser.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/types.test.ts components/task/chat/image-strips.test.tsx components/task/chat/messages/rich-blocks.test.tsx components/task/chat/message-list-native.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/session/tool-result-images.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-tool-result-images.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- The flex container must not change row measurement for reading anchors.

## Parallelism

`sequential`

## Inputs

- Tiles and Strips in the [design](../../specs/tasks/system-design/agent-image-thumbnails.md).
- `wrapCompletedRows` as the existing row-wrapping pattern.

## Results

```json
[
 {
  "id": "strip-rules",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "58a8ce6bb4b56ba9f669c79d2bfad977c8b3237e9d3f1947f02797d69858c0d0",
  "observed": "Strips contain only adjacent image-only rows of one turn, earlier rows stay mounted, mixed messages keep their action row",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/vitest": "9af95d363c0a7d923f0c78c5dbc728e68af2c9e4be009f9ca1394568be34dc85"
  },
  "verdict": "pass"
 },
 {
  "id": "strip-journey",
  "attempt": 1,
  "revision": "369316d8fe",
  "digest": "58a8ce6bb4b56ba9f669c79d2bfad977c8b3237e9d3f1947f02797d69858c0d0",
  "observed": "Three tiles share a line, the fourth starts a new strip, layout is equal after reload, no overflow; final run passed on desktop and phone",
  "evidence": [
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop.log": "acd624f6d2e70bba569811c6a94acef97d59bb96f785b225331fdcff448136de",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile.log": "28bf811277dae0ee40fd19de971bb628e9e07b68d7793b83769387ca77999534",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-image-batch-shares-strips-across-live-delivery-and-reload--strip.png": "d289a7a32f9124db71e51a09c3fb47878e5ffe3ac71ce7a2592835e5d6c6484f",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-image-batch-shares-strips-on-phone-across-live-delivery-and-reload--strip.png": "e24fa8937ee496f7ba740f2d78fccc1c78ab37964fd02a1eb42d419965e8c091",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-images-survive-live-delivery-replay-and-reload--unavailable.png": "9cb1e57556dacb5820a2ec7402cc3ac73bc631d84591d6f85b138ae2ebe71aeb",
   "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-images-support-phone-previews-and-reload--unavailable.png": "2a77ce4b46051150fefaa630b9a7af685d67cf64398b9f4366203e034987c31b"
  },
  "verdict": "pass",
  "review": {
   "desktop/strip": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-image-batch-shares-strips-across-live-delivery-and-reload--strip.png",
    "simplicity_verdict": "pass",
    "simplicity": "Both strips are visible without scrolling",
    "visual_verdict": "pass",
    "visual": "Even 8px gaps and aligned tiles below each tool row"
   },
   "phone/strip": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-image-batch-shares-strips-on-phone-across-live-delivery-and-reload--strip.png",
    "simplicity_verdict": "pass",
    "simplicity": "Three tiles fit the phone width",
    "visual_verdict": "pass",
    "visual": "Tiles align with the text edge without clipping"
   },
   "desktop/unavailable": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/desktop-assets/tool-result-images-tool-images-survive-live-delivery-replay-and-reload--unavailable.png",
    "simplicity_verdict": "pass",
    "simplicity": "The failed image keeps its place",
    "visual_verdict": "pass",
    "visual": "Same tile size with centered text"
   },
   "phone/unavailable": {
    "capture": "~/.cache/kdev-control/runs/agent-image-thumbnails/mobile-assets/mobile-tool-result-images-tool-images-support-phone-previews-and-reload--unavailable.png",
    "simplicity_verdict": "pass",
    "simplicity": "The failed image keeps its place",
    "visual_verdict": "pass",
    "visual": "Message wraps inside the tile"
   }
  }
 }
]
```
