---
id: "03-diagrams"
title: "Fit diagrams above horizontal scrollbars"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-MERMAID-RENDERING-004
acceptance_criteria:
  - AC-UI-MERMAID-RENDERING-004.4
system_design:
  - ../../specs/ui/system-design/mermaid-frame-height.md
---

# Task 03: Fit diagrams above horizontal scrollbars

## Summary

In `mermaid-block.tsx` and `tiptap-mermaid-extension.ts`, account for the occupied horizontal scrollbar at initial layout. Extend the existing fit tests with wide content that hits the minimum fit scale. Correct the existing diagram plan wording to describe measured geometry.

- A wide diagram can scroll horizontally and does not scroll vertically at automatic height on classic-scrollbar browsers.
- Overlay scrollbars add no blank height. Zoom and manual frame controls keep their current contracts.

The scrollbar stays underneath the drawing in the [plan preview](plan.md#ascii-ui-preview).

## Verification

- `cd apps/web && pnpm e2e:run --project chromium tests/chat/mermaid-fit.spec.ts`
- `cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-mermaid-fit.spec.ts`

## Results

Implemented:

- The automatic height adds the horizontal scrollbar height that a probe measures (0 under overlay scrollbars), but only when the drawing is wider than the viewport at its initial scale. It applies to the chat frame in `mermaid-block.tsx` and to the editor extension in `tiptap-mermaid-extension.ts`. Zoom and the manual height override are unchanged.
- The plan editor (`tiptap-mermaid-extension.ts`) observes its viewport width with `observeContentWidth`, so a pane resize refreshes the allowance before the next zoom. Teardown disconnects the observer.
- The measured geometry rule is in `docs/specs/ui/system-design/mermaid-frame-height.md`, which already describes it.

Verified:

- RED: `scrollbarFrameAllowance` was missing ("is not a function") before its unit cases were added. A later review found that rounding can add a scrollbar allowance to a drawing that fits; a 1px overflow tolerance fixed it, with a RED case first (`expected 15 to be 0`). The Mermaid unit suite passes with 55 tests.
- E2E: `tests/chat/mermaid-classic-scrollbar.spec.ts` (new; classic scrollbars enabled with `ignoreDefaultArgs: ["--hide-scrollbars"]`) and `tests/chat/mermaid-fit.spec.ts` on chromium: 6 passed.
- `pnpm e2e:run --project mobile-chrome tests/chat/mobile-mermaid-fit.spec.ts`: 4 passed.
- The RED state of the new E2E case was not demonstrated separately.
- Review round: `observeContentWidth` has a unit test that controls the viewport width and the observer callback. The browser `ResizeObserver` does not deliver callbacks in this test environment, so the plan-editor wiring has no browser-level regression. `tests/chat/mermaid-classic-scrollbar.spec.ts` now asserts a single region before measuring (`toHaveCount(1)`); with `mermaid-fit.spec.ts`, 6 passed.
