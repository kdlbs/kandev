---
id: "01-diagram-height"
specification_version: 1
title: "Show full diagram height"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MERMAID-RENDERING-004
acceptance_criteria:
  - AC-UI-MERMAID-RENDERING-004.4
system_design:
  - ../../specs/ui/system-design/mermaid-frame-height.md
---

# Task 01: Show full diagram height

## Summary

Remove the half-viewport cap so a diagram's automatic height follows its drawing in chat and plans.

## In scope

- Automatic height in `MermaidBlock` and `MermaidNodeView`.
- Horizontal scrollbar allowance.
- Desktop and phone regression with a flowchart taller than the viewport.

## Out of scope

- Zoom, manual resize behavior and initial plan zoom.

## Acceptance

- At initial zoom the frame has no vertical overflow for tall or horizontally overflowing drawings.
- Manual resize, reset and zoom retain their current behavior.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

UI-01: Tall diagram in chat or a plan, automatic height (AC-UI-MERMAID-RENDERING-004.4)

```text
Before                       After
+---------------------+     +---------------------+
|  [Available]       ^|     |  [Available]        |
|      |             ||     |      |              |
|  [Suspended]       v|     |  [Suspended]        |
+--------===----------+     |      |              |
(rest needs scrolling)      |  [Retired]          |
                            |      |              |
                            |  [Replacement]      |
                            +--------===----------+
```

Phone uses the same composition with the existing taller touch grip.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/shared/mermaid-block.tsx",
    "apps/web/components/editors/tiptap/tiptap-mermaid-extension.ts",
    "apps/web/e2e/tests/chat/mermaid-fit.spec.ts",
    "apps/web/e2e/tests/chat/mobile-mermaid-fit.spec.ts",
    "apps/web/e2e/tests/chat/mermaid-fit-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "full-height",
      "setup": "Seed a flowchart taller than the viewport in chat and a plan, plus a wide plan diagram",
      "action": "Open the task, then resize, reset and zoom the diagram",
      "expected": "scrollHeight is within 1px of clientHeight initially and after reset. The transcript stays at latest when following. Zoom keeps the frame size.",
      "check": "Managed Playwright mermaid-fit and mobile-mermaid-fit",
      "surfaces": [
        "desktop/chat",
        "desktop/plan",
        "phone/chat"
      ],
      "ac": [
        "AC-UI-MERMAID-RENDERING-004.4"
      ],
      "owner": "01-diagram-height"
    }
  ]
}
```

## Verification

Run the new assertion before the change and confirm it fails for the expected reason. Then run:

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/shared/mermaid-block.test.tsx components/shared/mermaid-block-streaming.test.tsx components/editors/tiptap/tiptap-plan-editor.test.tsx)
(cd apps/web && pnpm e2e:run -- e2e/tests/chat/mermaid-fit.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome -- e2e/tests/chat/mobile-mermaid-fit.spec.ts)
```

## Files likely touched

- `apps/web/components/shared/mermaid-block.tsx`
- `apps/web/components/editors/tiptap/tiptap-mermaid-extension.ts`
- `apps/web/e2e/tests/chat/mermaid-fit.spec.ts`
- `apps/web/e2e/tests/chat/mobile-mermaid-fit.spec.ts`
- `apps/web/e2e/tests/chat/mermaid-fit-helpers.ts`

## Dependencies

None.

## Risks

- The plan inset must stay at least as tall as the app's 10px scrollbars.

## Parallelism

`parallel-safe`

## Inputs

- The [system design](../../specs/ui/system-design/mermaid-frame-height.md) and the existing tests listed above.

## Results

The new desktop case first failed on scroll overflow with the half-viewport cap in place. The first run after the change failed because the test tried to enlarge a frame that already showed a drawing taller than the window. The design bounds growth there, so the case now checks shrinking and reset. The existing cases still cover enlarging and zooming. Verification passed.

```json
[
  {
    "id": "full-height",
    "attempt": 1,
    "revision": "ac47e7a835+dirty",
    "digest": "0878336da2bfd22c14227ba2a9e833fa1b00c935082d90c68b8f401012c439d2",
    "observed": "Tall chat and plan diagrams and a wide plan diagram had no vertical overflow. Reset restored full height. Chat stayed at latest. Existing resize and zoom cases passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop.log": "c326383c2e3e2bb38cbe816ed3aa48f9adb1ca9b6f5187a57c213464fb5b6cf2",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone.log": "93a91977e5a603a373a440266ee908bc7c09f238d2739c01961d1369372c89a7",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-chat.png": "9526d91b215557b919e8c3b90b8db9d6d0acf7ffad6adc57139deaba2c7923dc",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-plan.png": "cd95ec75bcfb0d4734ef2384af02a4cea4092a4c7c2263b6537348cebe97c3cf",
      "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone-chat.png": "6661497df8c09b54e78b8a8443a104f6feca53823932adabbce922a39d189c66"
    },
    "verdict": "pass",
    "review": {
      "desktop/chat": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The whole drawing reads with one page scroll instead of a nested one.",
        "visual_verdict": "pass",
        "visual": "The frame ends just below the last node."
      },
      "desktop/plan": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/desktop-plan.png",
        "simplicity_verdict": "pass",
        "simplicity": "Plans read with the panel scroll only.",
        "visual_verdict": "pass",
        "visual": "The last node and grip are fully visible."
      },
      "phone/chat": {
        "capture": "/Users/cfl12/.cache/kdev-control/runs/chat-settings-polish/phone-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "A swipe scrolls the conversation without getting caught in the frame.",
        "visual_verdict": "pass",
        "visual": "The drawing fits the width and ends above the grip."
      }
    }
  }
]
```
