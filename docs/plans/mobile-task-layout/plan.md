---
created: 2026-12-16
status: done
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
  - REQ-UI-MOBILE-TASK-LAYOUT-002
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
legacy_specs: []
---

# Mobile task layout

## Overview

Follow the List to Create to chat journey in Task 01. Start with the wide phone where creation can block the rest of the flow.

## Scope

Restore reachable actions and tab spacing. Exclude backend, copy, navigation and desktop redesign.

## Technical approach

Keep the existing components and state. In task-create-dialog.tsx and task-create-dialog-footer.tsx align TaskCreateDialogContent and TaskCreateDialogFooter at md and separate form scrolling from submission. Use the visual viewport for keyboard-sized dialog bounds. In mobile-tasks-page-client.tsx and sidebar-view-chips.tsx inset the phone-only tab faces. The phone composer action sizing is already present in base commit `004d2389ba9e`; preserve it, reserve the measured docked composer height in the footer allocation, and keep the latest response visible across keyboard viewport changes when the reader was already at the bottom. Cover usage, resize, keyboard-active sending, focus, and consecutive sends.

Task 02 independently tightens the phone Files and Changes panels. Apply local padding overrides in TaskFilesPanel and MobileChangesPanel, align measured file rows with their virtualizer estimates and flow tree statistics beside short names. Keep shared primitives unchanged.

## ASCII UI preview

UI-01. Phone List + opens creation (.1). The screenshot loses the right edge. Fill the screen and pin the footer, including when Create is disabled or the keyboard reduces height.

```text
Before: [worktree hint ...       | offscreen actions
After:  +------------------------+
        | Repositories           |
        | Prompt                 |
        | Agent / workspace      | scroll
        | Workflow / step        |
        | Advanced settings v    |
        | Options and hints      |
        +------------------------+
        | [Cancel] [Create task] | fixed
        +------------------------+
```

UI-02. Phone task chat with usage (.2). Keep the latest response and typing line visible with the keyboard open. Keep usage, attachment, model, More, and Send reachable in the primary row; put secondary tools in More while docked and restore their normal row after keyboard dismissal. Omit empty usage space.

```text
Before: |           usage cost |
        +--- clipped actions --+
After:  | Latest response       |
        | Continue working...  |
        |           usage cost |
        | [+] [Model v] [...] [Send] |
```

UI-03. Phone List at rest (.3). Keep the tabs above scrolling results.

```text
Before: --------header--------     After: --------header--------
        [All tasks] Archived
        First result                      [All tasks] Archived

                                          First result
```

UI-04. Desktop reference (.4), unchanged entry points.

```text
List with sidebar    Centered dialog          Task chat
[views] | results    [prompt and settings]    [editor           ]
        |            [hint] [Cancel] [Create] [tools ...] [Send]
```

Grouping and containment are required. Labels and widths illustrate existing localized actions. Verify each view against the corresponding scenario.

UI-05. Views > Files and Views > Changes, phone (.1 to .3 of REQ-UI-MOBILE-TASK-LAYOUT-002). The screenshots show nested insets and stacked counts even on short paths. Use a single gutter and contiguous rows. Toolbars and review progress stay fixed while each tree scrolls.

```text
Before Files                  Before Changes
    > apps             ...        plan.md       ...
                                  +90
Phone Files                   Phone Changes
[path ...] [+] [...] [find]   [Diff] [Review] [more]
v apps                 ...    Unstaged (7)  [Stage all]
  v web                ...    v docs
    index.ts           ...      plan.md +90 A       ...
  config.ts            ...      long-file-name.md   ...
                                  +25 -14 M
                              ----------- 0/7 reviewed

Desktop unchanged
[Files | tree ...] [Editor] [Changes | file +/- actions]
```

Names and icons illustrate grouping. Keep existing toolbar commands, wrapping fallback and separate menu targets. Check geometry, menu dismissal and navigation in Task 02.

## Tests

Rendered geometry and touch dispatch need a browser. Use the existing fixtures and extend the following Playwright cases.

## E2E tests

- AC-UI-MOBILE-TASK-LAYOUT-001.1 in `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts` (mobile-chrome), phone Create Task retains visible touch submission.
- AC-UI-MOBILE-TASK-LAYOUT-001.2 in `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts` (mobile-chrome), keeps the composer focused across consecutive touch sends.
- AC-UI-MOBILE-TASK-LAYOUT-001.3 in `apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts` (mobile-chrome), saved views: phone List selects the saved view for its active workspace.
- AC-UI-MOBILE-TASK-LAYOUT-001.4 in `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts` (mobile-chrome), delayed More options leaves Plan mode readable and hit-testable; in `apps/web/e2e/tests/task/task-create-composition.spec.ts` (chromium), responsive task layout retains desktop controls and its Ctrl+Enter tooltip.

- AC-UI-MOBILE-TASK-LAYOUT-002.1 in task/mobile-large-file-tree-virtualization.spec.ts and git/mobile-large-changes-virtualization.spec.ts, extend bounded row window and tree directory checks on mobile-chrome.
- AC-UI-MOBILE-TASK-LAYOUT-002.2 in task/mobile-changes-panel.spec.ts, extend compact file rows and deep tree rows on mobile-chrome.
- AC-UI-MOBILE-TASK-LAYOUT-002.3 in the same mobile suites and task/large-file-tree-virtualization.spec.ts and git/large-changes-virtualization.spec.ts on chromium, verify last-row navigation and desktop resize recovery.

## Work orders

- [x] [Task 01 – Mobile task layout](task-01-mobile-layout.md)
- [x] [Task 02 – Compact Files and Changes](task-02-panel-spacing.md)

## Verification results

Implementation and local verification are complete on base `f38f26d97a8edcdc6c5dca45cbafd852865f7c65`. The current delivery candidate is HEAD `7a4374383189069631fd051656739bbc860a7054` with the local fast-wheel response-alignment correction; it is awaiting renewed independent review. Delivery remains on hold until that review accepts the exact candidate. Typecheck, lint, focused unit tests, production build, mobile and desktop browser tests, work-order validation, failed attempts, screenshots, and the Chromium-only keyboard simulation limitation are recorded in the [verification report](evidence/verification.md).

## Risks

The 640px dialog transition can hide submission even when the element is mounted. A fixed editor height can clip Send only after usage appears. Shared chip styling can affect desktop.

Stale row estimates can cause jumps when opening deeply nested changes.

## Decision history

- 2026-12-17, delivery review thread `PRRT_kwDOQ2-eWs7Fk27g` (Greptile P1): extend AC-UI-MOBILE-TASK-LAYOUT-001.2 to require the latest response remain readable above a keyboard-docked composer when the reader is at the transcript end. The thread identified that fixed positioning covered the latest response in long conversations. The previous criterion covered composer controls and sending only; this correction replaces that narrower expectation for overlay keyboard resizing. Verification now seeds a long transcript, begins at the latest response, resizes the simulated keyboard, checks response/composer bounds and hit testing, sends before dismissal, and checks focus and follow-up typing. The thread remains open until the corrected implementation and evidence are independently reviewed.
- 2026-12-17, independent review session `a8229063-4c8b-494e-b1a7-5ea6377d0784` (v11): at 360×727 with a simulated visual viewport of 415px, responsive width and viewport changes left the latest response about 22px below the transcript's clipping edge. Extend AC-UI-MOBILE-TASK-LAYOUT-001.2 verification to wait for stable transcript geometry, check the latest response bounds and hit target at 360–393px widths, and repeat the check after keyboard dismissal. This correction clarifies the existing criterion and replaces none of its requirements.
- 2026-12-17, independent review session `a8229063-4c8b-494e-b1a7-5ea6377d0784` (v11 narrow composer repro): at 360×727, a two-line draft and 415px simulated visual viewport left only 28px of transcript, clipping the latest response; at 393×727, growing the draft to five lines reduced the transcript to zero height. Extend AC-UI-MOBILE-TASK-LAYOUT-001.2 verification to cover both widths and draft sizes after settling, then verify the same response is reachable after keyboard dismissal. The phone toolbar now keeps the essential usage and submission controls in one visible row while secondary actions remain accessible through More and return to their normal row after dismissal. This refines verification and the UI preview; no acceptance criterion is replaced.
- 2026-12-17, [CodeRabbit review on PR #5971](https://github.com/kdlbs/kandev/pull/5971#pullrequestreview-6392104859): address the current AC-UI-MOBILE-TASK-LAYOUT-001.1/.2/.3/.4 and 002.3 behavior at their existing boundaries. Corrections preserve task-create recovery and error visibility, keep Quick Chat untransformed while phone keyboard docking is active, close a file menu when its actions disappear, reserve the measured docked composer height, and strengthen causal waits, normal Tab activation, finite-animation waits and below/above-breakpoint assertions. This review changed no acceptance criterion and replaced none; the existing requirements remain authoritative.
- 2026-12-18, independent review session `a8229063-4c8b-494e-b1a7-5ea6377d0784` (v18): at 393×727 with a focused two-line draft, moving the simulated visual viewport from top 0/height 415px to top 210/height 350px left the latest response above the visible top edge. Extend AC-UI-MOBILE-TASK-LAYOUT-001.2 verification to allocate transcript space against both visible viewport edges, then check response readability, composer focus and Send hit targets after panning, after return to top 0/height 415px, and after keyboard dismissal. This clarifies the existing criterion; no requirement was replaced.
- 2026-12-18, independent review session `a8229063-4c8b-494e-b1a7-5ea6377d0784` (v27): after keyboard-active send at 393×727 and simulated visualViewport top 0/height 415px, two deliberate wheel gestures toward the end of an oversized latest response caused its final paragraph to snap out of view. Clarify AC-UI-MOBILE-TASK-LAYOUT-001.2 behavior: automatic alignment may preserve the response beginning, but a deliberate scroll to the transcript end must preserve the response end there through subsequent scroll and resize events. Add a settled 125px plus 100px wheel regression, tail bounds and hit testing. This clarifies the existing readability requirement; no acceptance criterion was replaced.
