---
id: 01-mobile-layout
specification_version: 1
title: Mobile task layout
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
acceptance_criteria:
  - AC-UI-MOBILE-TASK-LAYOUT-001.1
  - AC-UI-MOBILE-TASK-LAYOUT-001.2
  - AC-UI-MOBILE-TASK-LAYOUT-001.3
  - AC-UI-MOBILE-TASK-LAYOUT-001.4
---




# Task 01 – Mobile task layout

## Summary

Keep controls visible across the phone task journey. Reproduce clipping before changing the local sizing rules.

## In scope

Phone form and footer, chat composer and transcript allocation during keyboard overlays, and List tab geometry. Preserve desktop behavior.

## Out of scope

Submission logic, changes to shared dialog defaults, new preferences and new copy.

## Acceptance

- Creation fills the available phone viewport with reachable actions throughout editing.
- Chat accommodates secondary controls and Send together.
- List tabs have balanced separation and touch targets without desktop regressions.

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

UI-02. Phone task chat with usage (.2). Keep the latest response and the draft visible above both action groups. Omit empty usage space.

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

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-5971.json",
    "apps/packages/ui/src/dialog.tsx",
    "apps/web/app/globals.css",
    "apps/web/app/tasks/mobile-tasks-page-client.tsx",
    "apps/web/components/kanban-with-preview.tsx",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-pending-discard-modal.tsx",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-submit.test.tsx",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-viewport.test.ts",
    "apps/web/components/task-create-dialog-viewport.ts",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task/chat/chat-input-area-docked-layout.test.ts",
    "apps/web/components/task/chat/chat-input-area-docked-layout.ts",
    "apps/web/components/task/chat/chat-input-area-text.ts",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-body-classes.test.ts",
    "apps/web/components/task/chat/chat-input-body-classes.ts",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx",
    "apps/web/components/task/chat/message-list-types.ts",
    "apps/web/components/task/chat/phone-composer-tools.tsx",
    "apps/web/components/task/chat/transcript-response-alignment.test.ts",
    "apps/web/components/task/chat/transcript-response-alignment.ts",
    "apps/web/components/task/chat/transcript-viewport-resize.test.ts",
    "apps/web/components/task/chat/transcript-viewport-resize.ts",
    "apps/web/components/task/chat/use-chat-input-container.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.test.tsx",
    "apps/web/components/task/chat/use-chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-composer-caret-visibility.test.ts",
    "apps/web/components/task/chat/use-composer-caret-visibility.ts",
    "apps/web/components/task/sidebar-filter/sidebar-view-chips.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/helpers/session.ts",
    "apps/web/e2e/tests/chat/composer-focus-after-send-helpers.ts",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-chat-status-bar.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts",
    "apps/web/e2e/tests/chat/mobile-prompt-mention-composer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-idle-dot.spec.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-recovery.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition-helpers.ts",
    "apps/web/e2e/tests/task/task-create-composition.spec.ts",
    "apps/web/hooks/use-keep-focused-task-prompt-caret-visible.ts",
    "apps/web/hooks/use-mobile-keyboard-dock.ts",
    "apps/web/hooks/use-resizable-input.ts",
    "apps/web/hooks/use-visual-viewport-offset.test.ts",
    "apps/web/hooks/use-visual-viewport-offset.ts",
    "apps/web/lib/workspace-source-error-copy.test.ts",
    "apps/web/lib/workspace-source-error-copy.ts",
    "docs/plans/mobile-task-layout/evidence/desktop/manifest.json",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--composition-desktop.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-360.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-767.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
    "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--five-line-keyboard-growth-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--five-lines-before-keyboard-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--growth-recovered-two-lines-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-dismissed-response-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-dismissed-response-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-five-line-growth-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-overlay-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-overlay-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-resized-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-resized-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--keyboard-two-line-narrow-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v19.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-dismissed-response-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-dismissed-response-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-dismissed-response.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-fast-wheel-response-tail-v28.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-lines-before-keyboard-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-lines-before-keyboard-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-lines-before-keyboard-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-growth-recovered-two-lines-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-growth-recovered-two-lines-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-growth-recovered-two-lines-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v19.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v21.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v22.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v22.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-dismissed-after-send-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-dismissed-after-send-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-dismissed-after-send-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay-v12.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-pan-recovered-v20.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-pan-recovered-v22.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-pan-recovered-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v20.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v22.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-resized-v12.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-resized-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-resized-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-resized-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-sized.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v23.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-350-wide-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-350-wide-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-350-wide-v18.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-two-line-narrow-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-two-line-narrow-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-two-lines-keyboard-open-wide-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-two-lines-keyboard-open-wide-v17.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send-v13.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send-v15.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send-v16.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--two-line-narrow-v14.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--keyboard-dismissed.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--mobile-composer-prompt-menu.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--overlay-keyboard.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--panned-keyboard.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-quick-chat-idle-dot--mobile-quick-chat-keyboard.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-419.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-260.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-panned.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-restored.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-recovery--task-create-recovery-phone.png",
    "docs/plans/mobile-task-layout/evidence/verification.md"
  ],
  "scenarios": [
    {
      "id": "create",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.1"
      ],
      "owner": "01-mobile-layout",
      "setup": "Seed a workspace with repository and workflow. Open List + at 669x951.",
      "action": "Check disabled empty state, cancel, reopen, type a unique prompt, expand Advanced and focus the prompt. Simulate visual viewport heights of 330px and 260px, a panned top offset of 380px at 330px height, and the 419px to 420px boundary. After settling at 330px, tap More options once at (321,291), wait 450ms, dismiss and reopen it, then choose Create without starting agent. Restore the viewport and check prompt focus and persisted task state.",
      "expected": "No cancelled task. Cancel and Start task remain within visible bounds; only the body scrolls and the focused prompt caret remains inside its clipping bounds. Opening More options leaves POST count and API readback at zero. An intentional alternate choice creates exactly one task, and focus and draft survive viewport restoration.",
      "check": "Playwright task/mobile-task-create-composition.spec.ts with settled touch dispatch, 450ms negative POST/API readback, intentional-create count and payload, stable dialog/body/editor/caret geometry across animation frames, exact caret/body bounds, WebKit safe-motion positioning styles, screenshots, computed styles, ancestor bounds and edge hit tests; viewport-style unit test for normalized keyboard anchors and margins",
      "surfaces": [
        "phone/empty",
        "phone/expanded-keyboard",
        "phone/short-options",
        "phone/caret-boundary",
        "phone/created"
      ]
    },
    {
      "id": "send",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.2"
      ],
      "owner": "01-mobile-layout",
      "setup": "Seed idle task with usage controls, a long transcript ending in a unique response, and minimum editor height. Include a three-line response taller than the transcript at a 360px phone viewport and an oversized generated response after a five-line prompt.",
      "action": "Run the settled viewport matrix and panning/recovery checks with a two-line draft, then a five-line draft, at 360/375/390/393px. Separately send while the keyboard is open at 393x727 / offsetTop 0 / height 415. After the send, seed a deterministic five-paragraph latest response taller than the transcript, sample stability and hit testing, then wheel 125px over the transcript, wait 900ms, wheel 100px and wait 900ms. Confirm the final paragraph remains readable and hit-testable at the transcript end. Dismiss the keyboard and verify the full response, focus, follow-up send and reload persistence.",
      "expected": "The width and simulated visible viewport are recorded at each check; the final width before the keyboard-active send is 393px. Response, focused draft, usage row, one editable line and complete Send stay usable at the visible top and bottom, including while panned, and recover after pan and keyboard dismissal. After deliberate scrolling reaches the end of an oversized latest response, its final paragraph stays aligned to the transcript end and hit-testable. The new response remains reachable during the active send and fully visible after dismissal; focus and the next draft remain available.",
      "check": "Playwright chat/mobile-composer-focus-after-send.spec.ts with separate layout and active-send cases, long seeded history, width assertions at 360/375/390/393px, 415-to-500-to-415px viewport changes, viewport-width/top/height values in transcript stability logs, 30 stable samples at 393x727 / offsetTop 0 / height 415 before and after send, deterministic oversized response bounds and hit testing while open, complete Send center/lower-edge hits, pan to offsetTop 210 / height 350 and recovery, keyboard-active wheel gestures of 125px then 100px separated and followed by 900ms settling, final paragraph bounds/hit test/end alignment, full response after dismissal, focus/draft, API persistence, follow-up send, reload, and screenshots.",
      "surfaces": [
        "phone/usage",
        "phone/two-line-narrow",
        "phone/five-line-growth",
        "phone/keyboard-latest-response",
        "phone/keyboard-resized",
        "phone/keyboard-dismissed-response",
        "phone/restored",
        "phone/keyboard-panned",
        "phone/keyboard-pan-recovered",
        "phone/response-tail-scroll"
      ]
    },
    {
      "id": "views",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.3"
      ],
      "owner": "01-mobile-layout",
      "setup": "Seed distinct All tasks and Archived results.",
      "action": "Tap Archived then All tasks at the target edges. Open and close search.",
      "expected": "Correct rows return and painted tab bounds clear divider and first result by at least 8px at rest.",
      "check": "Playwright task/mobile-list-saved-views.spec.ts with screenshots, computed styles, ancestor bounds, edge hit tests and result assertions",
      "surfaces": [
        "phone/list",
        "phone/archived"
      ]
    },
    {
      "id": "bounds",
      "ac": [
        "AC-UI-MOBILE-TASK-LAYOUT-001.4"
      ],
      "owner": "01-mobile-layout",
      "setup": "Use same fixtures at Pixel 5, 360, 639, 640, 767, 768 and 1280 CSS px, including narrow fine pointer.",
      "action": "Resize with a draft, check all three surfaces and return to desktop. At 360x740 with visualViewport 330px, open More options and wait 2.5 seconds. Verify the Plan mode center hit-test, then deliberately select Plan mode. Hover the empty phone submit for its disabled reason and the desktop submit for its shortcut hint.",
      "expected": "No page overflow, lost draft or submission from opening More options. The delayed menu has no shortcut overlay; Plan mode remains readable, hit-testable and creates once only after deliberate selection. Phone disabled reasons remain available without shortcut keys. Desktop retains its Ctrl+Enter tooltip and existing actions.",
      "check": "Playwright task/mobile-task-create-composition.spec.ts and task/task-create-composition.spec.ts with stable layout sampling before responsive and caret bounds assertions, delayed tooltip dwell, zero pre-choice POST/API readback, center hit-test, deliberate Plan mode POST/API readback, disabled-reason assertion, desktop shortcut assertion, screenshots, computed styles and bounds",
      "surfaces": [
        "phone/narrow",
        "phone/wide",
        "desktop/boundary",
        "desktop/regular",
        "phone/disabled-reason",
        "phone/short-options-delayed",
        "phone/plan-mode-created",
        "desktop/shortcut"
      ]
    }
  ]
}
```

## Verification

- AC-UI-MOBILE-TASK-LAYOUT-001.1 (create) Seed a workspace with repository and workflow. At 360x740, enter valid title and prompt, expand Advanced and focus the prompt. Simulate visual viewport 330px, then 260px, then top offset 380px with 330px height, then 419px and 420px. Cancel and Start task remain reachable while the body scrolls; the focused caret remains inside the body's clipping bounds. After settling at 330px, tap More options once at (321,291), wait 450ms, and verify zero POSTs and zero matching API tasks. Dismiss and reopen, choose Create without starting agent, and verify one POST and one persisted task. Restore the viewport and verify prompt and focus.
- AC-UI-MOBILE-TASK-LAYOUT-001.2 (send) Seed a long transcript, unique latest response and usage controls. The layout test checks 415-to-500-to-415px changes, widths 360/375/390/393px, five-line growth and recovery, panning, focus and response visibility. A separate send test verifies 393x727 / offsetTop 0 / height 415 before tapping Send while the keyboard remains open, then inserts a deterministic five-paragraph latest response taller than the transcript. Require a hit-testable visible portion and 30 stable scroll/bounds samples while open, then the full response after dismissal. Verify the draft stays focused and follow-up submission survives reload.
- AC-UI-MOBILE-TASK-LAYOUT-001.3 (views) Seed distinct All tasks and Archived results. Tap Archived then All tasks at the target edges. Open and close search. Correct rows return and painted tab bounds clear divider and first result by at least 8px at rest.
- AC-UI-MOBILE-TASK-LAYOUT-001.4 (bounds) Use same fixtures at Pixel 5, 360, 639, 640, 767, 768 and 1280 CSS px, including narrow fine pointer. Resize with a draft, check all three surfaces and return to desktop. At 360x740 with simulated visualViewport 330px, open More options once, wait 2.5 seconds, verify no shortcut tooltip overlaps the Plan mode choice, and hit-test its center. Assert no create request or matching task before deliberately selecting Plan mode, then assert one plan-mode request and one task. Hover the empty phone submit and verify its disabled-reason text without shortcut keys. On desktop, hover the submit and verify Ctrl+Enter remains available. No page overflow or lost draft; phone targets at least 44px and unobstructed; desktop remains centered and bounded.

Highest risk is a user filling the form with no reachable submit action. At 669px check both horizontal edges before any automatic scrolling and compare footer bottom with visualViewport after simulated keyboard resize. Record screenshots for each surface, control rectangles, computed styles, edge hit tests and persisted task/message counts. Repeat on a physical phone for real keyboard occlusion when available and distinguish simulation. No independent nonvisual contract changes.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm exec vitest run components/task-create-dialog-viewport.test.ts)
make build-web
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-create-composition.spec.ts)
(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts)
(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/task-create-dialog-viewport.ts`
- `apps/web/components/task-create-dialog-viewport.test.ts`
- `apps/web/components/kanban-with-preview.tsx`
- `apps/web/components/task-create-dialog.tsx`
- `apps/web/components/task-create-dialog-footer.tsx`
- `apps/web/components/task-create-dialog-pending-discard-modal.tsx`
- `apps/web/hooks/use-visual-viewport-offset.ts`
- `apps/web/hooks/use-visual-viewport-offset.test.ts`
- `apps/web/app/tasks/mobile-tasks-page-client.tsx`
- `apps/web/components/task/sidebar-filter/sidebar-view-chips.tsx`
- `apps/web/e2e/tests/task/task-create-composition-helpers.ts`
- `apps/web/e2e/tests/chat/composer-focus-after-send-helpers.ts`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts`
- `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts`
- `apps/web/components/task/task-chat-panel.tsx`
- `apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts`
- `apps/web/e2e/tests/task/task-create-composition.spec.ts`

Superseded passing records were compacted to keep Results within the parser limit. Every failed attempt remains; the final pre-refresh pass and the refreshed current pass are recorded for each scenario.

## Dependencies

None.

## Risks

The 640px dialog transition can hide submission even when the element is mounted. A fixed editor height can clip Send only after usage appears. Shared chip styling can affect desktop.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/ui/requirements/mobile-task-layout.md) and [design](../../specs/ui/system-design/mobile-task-layout.md). Reuse the composition, saved-view and consecutive-send fixtures.

## Results

```json
[{"id":"create","attempt":1,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"First mobile run passed 7/10; the dialog extended left to about x=-115px, clipping its actions. Historical runner output was not retained; see the verification report.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","sha256":{}},{"id":"create","attempt":2,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"A later keyboard sample saw the old 855px bounds before the requested 520px visual-viewport transition settled; a tap at width-1 also hit the adjacent target. Historical runner output was not retained; see the verification report.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","resolution":"The dialog width was corrected after the clipped edge. The browser check now waits for the reduced visual viewport to settle and taps within the button hit area.","sha256":{}},{"id":"create","attempt":3,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"The reviewer reproduced an unintended task creation twice at 360x740: one touch at (321,291), after settling at visualViewport 330px/top 0, opened More options and posted a task. At the 419px to 420px transition, the focused prompt caret left the body bounds.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/native-trigger.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/trace-0.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/trace-1.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/boundary-420.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/bounds.jpg","/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/log"],"verdict":"fail","resolution":"Defer compact-phone menu opening until the touch click has returned, keep the prompt caret visible during body resizes, and add request-count, API-readback and caret-bound checks.","sha256":{}},{"id":"create","attempt":4,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"The first local rerun after the review finding still measured the caret 6.84px below the form body at 260px after settling. Escape did not dismiss the dropdown in the modal flow.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","resolution":"Observe body and prompt size changes, apply the caret correction after layout frames, and dismiss the dropdown by tapping the title field while asserting the dialog remains open.","sha256":{}},{"id":"create","attempt":5,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"The next mobile rerun passed the focused-caret viewport cases and verified that opening the menu did not POST or persist a task. It failed only because the test expected start_agent:false, while the established no-agent request contract sends state:CREATED and prepare_session:true.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts"],"verdict":"fail","resolution":"Assert the existing no-agent request contract and verify the resulting task through the API list.","sha256":{}},{"id":"create","attempt":6,"revision":"5ae8ba25ee4b-before-prompt-caret-inset","digest":"not-recorded","observed":"The integrated mobile run exposed one panned prompt case: caret bottom was 188.84px while the form body clipped at 182px, a 6.84px overflow.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"sha256":{},"verdict":"fail","resolution":"Increased the caret inset from 4px to 8px and added geometry to assertion failures. The focused panned case and final 29-test mobile run passed."},{"id":"create","attempt":7,"revision":"reviewer-c9a94d64-ebeb80d0","digest":"not-recorded","observed":"Reviewer exact repeat failed 1/5 before synchronization: focused caret bottom 188.84px exceeded the 182px body edge; reviewer frame capture shows scrollTop settling to 49 on the following frame.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/exact","/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/frames"],"sha256":{},"verdict":"fail","resolution":"The test now waits for settled frame geometry while retaining focus and strict clipping assertions; repeated current runs pass."},{"id":"send","attempt":1,"revision":"5ae8ba25ee4b-before-chat-bottom-padding","digest":"not-recorded","observed":"The first integrated-base mobile run had 28 passes and one failure: with the simulated keyboard, the fixed composer bottom inset measured 9px while the padded MobileChatArea baseline was 17px.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"sha256":{},"verdict":"fail","resolution":"Added the matching 0.5rem dock spacing, rebuilt the web bundle, then reran the focused overlay check and full mobile suite."},{"id":"send","attempt":2,"revision":"5ae8ba25ee4b-stale-no-build-bundle","digest":"not-recorded","observed":"The first source-only retry used --no-build and still served the old bundle, so the overlay assertion continued to report the 9px inset.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"sha256":{},"verdict":"fail","resolution":"Rebuilt the application before rerunning. The focused overlay check and final mobile suite passed with the 17px inset."},{"id":"send","attempt":3,"revision":"69bbc29e-dirty-review-correction","digest":"pending","observed":"The first keyboard transcript reservation consumed the chat body; after measuring the composer height, the existing scroll offset still left the latest response outside the shortened list. A first auto-scroll alignment also placed the response above its clipping edge.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","resolution":"Reserve only the measured composer height and center the last rendered agent response inside the transcript only when the reader was already at the latest position. Do not steal focus from the editor.","sha256":{}},{"id":"send","attempt":4,"revision":"reviewer-v11-composer-overlap","digest":"pending-refresh","observed":"Independent review reproduced a settled latest-response clip at 360x727: response bottom 155.375px exceeded the transcript bottom at 133px after width and simulated keyboard viewport changes.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","resolution":"Keep the latest response aligned after final transcript resize measurements while the reader was at latest; synchronize width and viewport regression checks to stable geometry, assert transcript/viewport/composer bounds and hit testing, and verify recovery after keyboard dismissal.","sha256":{}},{"id":"views","attempt":1,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"The first mobile run measured the List view chip at 40px, below the 44px target. Historical runner output was not retained; see the verification report.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","sha256":{}},{"id":"bounds","attempt":1,"revision":"a238eeaed126-dirty","digest":"not-recorded","observed":"The responsive desktop test failed at exactly 768px because crossing the breakpoint unmounted the dialog. Historical runner output was not retained; see the verification report.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","sha256":{}},{"id":"bounds","attempt":2,"revision":"8bd12f0a08130445ce1e3f16b16327729caba53805442ed66e0959ec9c025179","digest":"not-recorded","observed":"The reviewer reproduced the delayed shortcut tooltip over the Plan mode choice at 360x740 and simulated visualViewport height 330px. After waiting 1.2–2.5 seconds, a tap at the item center hit the tooltip and dismissed the menu, leaving zero create requests. The first run of the delayed regression then observed two active shortcut key groups where zero were expected after 2.5 seconds.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/delay-0.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/trace-0.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/trace-1.png","/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/tooltip.png","docs/plans/mobile-task-layout/evidence/verification.md"],"sha256":{},"verdict":"fail","resolution":"The mobile submit footer still allowed the delayed Ctrl+Enter tooltip to render over the open menu; the new delayed hit-test regression failed on the active shortcut keys."},{"id":"bounds","attempt":3,"revision":"5ae8ba25ee4b-path-filtered-desktop-run","digest":"not-recorded","observed":"The first Chromium desktop command ran from a checkout path containing on-mobile and was filtered by the project ignore rule, producing No tests found.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"sha256":{},"verdict":"fail","resolution":"Ran the same suite from the workspace bind mount outside the matching path; all 9 desktop tests passed without changing Playwright configuration."},{"id":"send","attempt":5,"revision":"reviewer-48468bdd-ebeb80d0","digest":"pending-refresh","observed":"The reviewer found that at 393x727, after panning the simulated viewport from top 0/height 415px to top 210/height 350px, the transcript remained at y104-200 and the latest response at y171.25-192.375, above the visible top. The initial local allocation unit and browser regressions failed on the same condition.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v18-review/review.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v18-review/mobile-review-panned.spec.ts","/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/pan-e2e-red.log","/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/docked-layout-red.log"],"verdict":"fail","resolution":"Allocate transcript space against both visible viewport edges and add settled pan, Send hit-test, focus/draft, recovery and dismissal checks.","sha256":{"/root/.cache/kdev-control/runs/layout-review-1797422121075/v18-review/review.md":"184ea38d1207c3620b7ec59035161443d33f21d48a2e11dfe5efd6bd51a2fbbe","/root/.cache/kdev-control/runs/layout-review-1797422121075/v18-review/mobile-review-panned.spec.ts":"e137d23dd96366adde8acfbb6a9c56d01b97ffac76482815ab1ba592b0cc8da3","/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/pan-e2e-red.log":"577fc76503e1da378bd5715f0818a2e36f11f744b86875f82cfd832e916e3131","/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/docked-layout-red.log":"1930ff017f07deba841171ce7eb2238a2bbd4f70f9655593c71f128ab822658c"}},{"id":"send","attempt":6,"revision":"827da651-width-assertion-red","digest":"e27e4821a5c1c2f06aab4526f509592456c242a54fe44565212fbf8939286e26","observed":"The independent panning report is for candidate e06373fd. In the current test, a new width guard exposed that the preceding width loop ended at 360px: the active-send assertion expected 393 and received 360. The current 393px panning regression itself passes.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v19-review/review.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/width-red.log"],"verdict":"fail","resolution":"End the responsive width loop at 393px, assert the width before keyboard-active send, and include layout width plus visualViewport top/height in the stability evidence.","sha256":{"/root/.cache/kdev-control/runs/layout-review-1797422121075/v19-review/review.md":"b853941a966c2c9518b229344faf992de55b6e25b882d1e80c99eee4ad1a2b6c","/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/width-red.log":"874321ce3a069a66ee9f98ea484d644648d544ac9a5f0ff5dc3141832ecf444a"}},{"id":"create","attempt":8,"revision":"022294239df329fb2bec565ba019709a3dabe396+v23-documentation-correction","digest":"91eaeb00f6eb64cdabfb459930c1b0b4435a1917440756b27ee6765643ce8a21","observed":"No code changed; prior result remains applicable after report cleanup.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/desktop-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed proof hash after report cleanup."},{"id":"send","attempt":7,"revision":"022294239df329fb2bec565ba019709a3dabe396+v23-documentation-correction","digest":"91eaeb00f6eb64cdabfb459930c1b0b4435a1917440756b27ee6765643ce8a21","observed":"No code changed; prior result remains applicable after report cleanup.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-integrated-captured-final.log","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/desktop-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed proof hash after report cleanup."},{"id":"views","attempt":2,"revision":"022294239df329fb2bec565ba019709a3dabe396+v23-documentation-correction","digest":"91eaeb00f6eb64cdabfb459930c1b0b4435a1917440756b27ee6765643ce8a21","observed":"No code changed; prior result remains applicable after report cleanup.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed proof hash after report cleanup."},{"id":"bounds","attempt":4,"revision":"022294239df329fb2bec565ba019709a3dabe396+v23-documentation-correction","digest":"91eaeb00f6eb64cdabfb459930c1b0b4435a1917440756b27ee6765643ce8a21","observed":"No code changed; prior result remains applicable after report cleanup.","evidence":["/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/desktop-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed proof hash after report cleanup."},{"id":"create","attempt":9,"revision":"d72be62e1231e6397c9af303a3e210ad64e8d042+plan-input-refresh","digest":"d3a2c618ffe16b135e27cc265a72c76702368cf1bbc2e2ea68433a82a6084077","observed":"Pass: mobile task creation 7/7 and workflow step previews 3/3 after the desktop overflow correction; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed the current input fingerprint and evidence hashes; all failed attempts remain recorded."},{"id":"send","attempt":8,"revision":"d72be62e1231e6397c9af303a3e210ad64e8d042+plan-input-refresh","digest":"d3a2c618ffe16b135e27cc265a72c76702368cf1bbc2e2ea68433a82a6084077","observed":"Pass: mobile prompt composer 3/3 and keyboard focus, active send, panning, and recovery 2/2; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-integrated-captured-final.log"],"verdict":"pass","resolution":"Refreshed the current input fingerprint and evidence hashes; all failed attempts remain recorded."},{"id":"views","attempt":3,"revision":"d72be62e1231e6397c9af303a3e210ad64e8d042+plan-input-refresh","digest":"d3a2c618ffe16b135e27cc265a72c76702368cf1bbc2e2ea68433a82a6084077","observed":"Pass: the saved-view scenarios remain unchanged; verification report and evidence hashes refreshed for current inputs.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed the current input fingerprint and evidence hashes; all failed attempts remain recorded."},{"id":"bounds","attempt":5,"revision":"d72be62e1231e6397c9af303a3e210ad64e8d042+plan-input-refresh","digest":"d3a2c618ffe16b135e27cc265a72c76702368cf1bbc2e2ea68433a82a6084077","observed":"Pass: responsive task layout and desktop workflow popover scrolling passed; mobile, desktop, and delayed-choice checks are recorded in verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log","/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/desktop-scope-integrated.log"],"verdict":"pass","resolution":"Refreshed the current input fingerprint and evidence hashes; all failed attempts remain recorded."},{"id":"create","attempt":10,"revision":"86162a09448784c307a91bd61f725e59a8a20369+integrated-tests","digest":"dde4bb88d9f86f6c77b875466eb5a406c2714a3dce15f34b17b916cd3fd714c6","observed":"Current-base integrated phone task creation passed 7/7 and desktop workflow previews passed 3/3; exact commands, logs and captures are in verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-regression-integrated.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-regression-integrated.log"],"verdict":"pass","resolution":"The current-base integrated checks and evidence were refreshed for the final inputs; prior failures and independent findings remain preserved above."},{"id":"send","attempt":9,"revision":"86162a09448784c307a91bd61f725e59a8a20369+pre-assertion-correction","digest":"8ab930da1d775af4f10370e7fc636edd0309c4b2e1621e139278bee5009965e6","observed":"The integrated mobile suite failed only because it required full containment of a 105.625px generated reply inside a 96px transcript while the keyboard was open. The visible portion remained reachable; the complete response is checked after dismissal.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-regression-integrated.log"],"verdict":"fail","resolution":"Align the regression with the approved keyboard-open contract: assert the visible reply portion and hit target are reachable and stable while open, then assert the full oversized reply after dismissal. Add deterministic five-paragraph content and 30 stationary samples.","sha256":{"docs/plans/mobile-task-layout/evidence/verification.md":"712eaab02d4d972ac0f74b96c6357ad4520b70df6a134a35a66b99eb118d8479","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-regression-integrated.log":"d84f23ad937c1584b7f3bc36d9dfe435f3ac67eb1ee066c40187a65bfbd22ee1"}},{"id":"send","attempt":10,"revision":"86162a09448784c307a91bd61f725e59a8a20369+integrated-tests","digest":"dde4bb88d9f86f6c77b875466eb5a406c2714a3dce15f34b17b916cd3fd714c6","observed":"The corrected mobile composer suite passed 3/3. Keyboard-active send at 393x727 / offsetTop 0 / height 415 kept the 237.25px latest reply stable and hit-testable in a 96px transcript over 30 samples; dismissal exposed the full reply, and focus, follow-up send and reload persistence passed.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-final-integrated.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-active-send-oversized-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-current-final.log"],"verdict":"pass","resolution":"The current-base integrated checks and evidence were refreshed for the final inputs; prior failures and independent findings remain preserved above."},{"id":"views","attempt":4,"revision":"86162a09448784c307a91bd61f725e59a8a20369+integrated-tests","digest":"dde4bb88d9f86f6c77b875466eb5a406c2714a3dce15f34b17b916cd3fd714c6","observed":"Saved-view phone navigation and search scenarios passed in the current-base integrated mobile suite; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-regression-integrated.log"],"verdict":"pass","resolution":"The current-base integrated checks and evidence were refreshed for the final inputs; prior failures and independent findings remain preserved above."},{"id":"bounds","attempt":6,"revision":"86162a09448784c307a91bd61f725e59a8a20369+integrated-tests","digest":"dde4bb88d9f86f6c77b875466eb5a406c2714a3dce15f34b17b916cd3fd714c6","observed":"Responsive phone task behavior, delayed Plan choice, desktop Create Task, Files and Changes scenarios passed in the current-base integrated suites; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-regression-integrated.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-regression-integrated.log"],"verdict":"pass","resolution":"The current-base integrated checks and evidence were refreshed for the final inputs; prior failures and independent findings remain preserved above."},{"id":"create","attempt":11,"revision":"15d94308250fbc0ec04a682b7d62db5bfd49a7d7+current-main-checks","digest":"268163143e56282a0a747b65d62a0565b25a886dd3691f50972dd966ca1f6d97","observed":"Latest-main managed build and current integrated checks passed: mobile Create Task 7/7, desktop Create Task 3/3, and focused submission/viewport Vitest 54/54. These include the scrolled error reveal, no-submit-on-menu-open, deliberate Plan choice, and persisted task checks.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-merge-offset29.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-merge.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-main-merge-create-final.log"],"verdict":"pass","resolution":"Refreshed the proof for the latest main integration; the scenario behavior and acceptance criteria are unchanged."},{"id":"send","attempt":11,"revision":"15d94308250fbc0ec04a682b7d62db5bfd49a7d7+current-main-checks","digest":"268163143e56282a0a747b65d62a0565b25a886dd3691f50972dd966ca1f6d97","observed":"The current-main mobile composer file passed 3/3. At 393×727 and simulated visualViewport top 0/height 415, the keyboard-active send kept the 237.25px latest response stable and hit-testable in a 96px transcript across 30 samples; dismissal exposed the full reply, and focus, follow-up send, panning/recovery, and reload persistence passed.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-after-main-merge.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-current-final.log"],"verdict":"pass","resolution":"Refreshed the proof for the latest main integration; the scenario behavior and acceptance criteria are unchanged."},{"id":"views","attempt":5,"revision":"15d94308250fbc0ec04a682b7d62db5bfd49a7d7+current-main-checks","digest":"268163143e56282a0a747b65d62a0565b25a886dd3691f50972dd966ca1f6d97","observed":"The current-main mobile saved Views suite passed 6/6, including search, ordering, pagination, and task navigation; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-saved-views-after-main-merge.log"],"verdict":"pass","resolution":"Refreshed the proof for the latest main integration; the scenario behavior and acceptance criteria are unchanged."},{"id":"bounds","attempt":7,"revision":"15d94308250fbc0ec04a682b7d62db5bfd49a7d7+current-main-checks","digest":"268163143e56282a0a747b65d62a0565b25a886dd3691f50972dd966ca1f6d97","observed":"Current-main mobile Create Task passed 7/7 and desktop Create Task passed 3/3 across narrow, short, and desktop bounds, delayed Plan choice, and restored draft states; see verification.md.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-merge-offset29.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-merge.log"],"verdict":"pass","resolution":"Refreshed the proof for the latest main integration; the scenario behavior and acceptance criteria are unchanged."},{"id":"create","attempt":12,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"On the integrated main base, Mobile Create Task passed 7/7 and Desktop Create Task passed 3/3. Opening More options caused no POST or persisted task; deliberate Plan selection created once.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-f38.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-f38.log"],"verdict":"pass","resolution":"Refreshed the implementation fingerprint after the v28 composer correction; this scenario’s source behavior and existing tested surfaces are unchanged.","review":{"phone/empty":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/expanded-keyboard":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-260.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/short-options":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/caret-boundary":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/created":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."}},"sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-f38.log":"aa082c4cd5d9b9a22411389ab925fce20772fba0a2f1996fe860dc7f8d29305f","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-f38.log":"bc2e99c752ef00ad5c3368ffa38dce1b480b922ddea43db53b2984168522f1e1","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png":"bd649e2b38d9e1ff116f761450351191bf76238c07dac49328ca20061b66abbf","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png":"6438944849291b6e00d10ef82624e33b41905546a592b748de80b65f1d0f339b","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-260.png":"57d1484758d8f43440e38e72c12f194a91341330f68c91df445cf2b799ecf76e","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png":"2a4889dba77cce90f1c443cc947d3e77b2772f1c1fc488faf8ae26f65478fc0e","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png":"dacee171da19f0a83f2e24d6503cdb33c369abb1e0920e399ae54f1ff42b2f1e","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"send","attempt":12,"revision":"7639fbf8dafdb5b22c73ed18e140411fd8c77fa3","digest":"1133f97fbcf1959b35df6f3fccda5f6bd136ba118c6c6955b718048bfd28bfdd","observed":"Mobile composer passed 3/3. At 393x727 / visible height 415, the keyboard-active oversized response remained stable and hit-testable across 30 samples; panning, recovery, follow-up send and reload passed.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-after-main-f38.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-after-main-f38.log"],"verdict":"pass","resolution":"Reran this scope after merging origin/main at f38f26d; prior attempts remain preserved."},{"id":"views","attempt":6,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"Mobile saved Views passed 6/6 after the main integration, including saved-view switching, search, draft recovery, sort and pagination.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-saved-views-after-main-f38.log"],"verdict":"pass","resolution":"Refreshed the implementation fingerprint after the v28 composer correction; this scenario’s source behavior and existing tested surfaces are unchanged.","review":{"phone/list":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/archived":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."}},"sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-saved-views-after-main-f38.log":"df981dfe19b36e311b99077176aa02b7494287a44770229772717563a5341a59","docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png":"ea396895d9261a5b15827880adf73cd42b02a53548b1c7d28ab1cc3c2b10e202","docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png":"5715e0422e40fe045dbc04ad2df0c11e0fd5de497a52a8d50df4261827681355","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"bounds","attempt":8,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"Mobile Create Task passed 7/7 and desktop Create Task passed 3/3 after the main integration. Short-screen submission, delayed Plan choice, responsive widths and desktop controls passed.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-f38.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-f38.log"],"verdict":"pass","resolution":"Refreshed the implementation fingerprint after the v28 composer correction; this scenario’s source behavior and existing tested surfaces are unchanged.","review":{"phone/narrow":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/wide":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"desktop/boundary":{"capture":"docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"desktop/regular":{"capture":"docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/disabled-reason":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/short-options-delayed":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/plan-mode-created":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"desktop/shortcut":{"capture":"docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."}},"sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-f38.log":"aa082c4cd5d9b9a22411389ab925fce20772fba0a2f1996fe860dc7f8d29305f","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-f38.log":"bc2e99c752ef00ad5c3368ffa38dce1b480b922ddea43db53b2984168522f1e1","docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png":"e419c577b14e1860b2dcde251ce28684fe518ea6f31d6496858660a579f9f9a1","docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png":"47ac64eabe03388551177b66603d3adc0bd6302bc146d6132a256849ce60a071","docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png":"5efcf58ee060726ff150e706043db759313a8918e03810e8b6e6864ca53b6b73","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png":"e4cac8eea333ab3ab5c998171dd58d0e8ddbda25ef78bd5fb0cde8e798a2d2db","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png":"988c710cc68715b2d5e59974852203da9997c566602e306f44c195e3db985b0d","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png":"2a4889dba77cce90f1c443cc947d3e77b2772f1c1fc488faf8ae26f65478fc0e","docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png":"dacee171da19f0a83f2e24d6503cdb33c369abb1e0920e399ae54f1ff42b2f1e","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"send","attempt":13,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"Independent v27 review reproduced a fast-wheel snapback on the 393x727 / 415px keyboard viewport: after 125px and 100px wheel gestures, the oversized response moved from above the transcript to below it and the final paragraph failed hit testing.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md"],"verdict":"fail","resolution":"Track automatic start alignment separately from intentional end alignment. Keep the final paragraph at the transcript end after deliberate scrolling, and add settled bounds and hit-test coverage.","sha256":{"docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"send","attempt":14,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"The first local retry required the whole transcript to end at the scroll limit. The final response paragraph remained at the intended visible edge, but 77px of trailing transcript content made that broader assertion fail.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix.log"],"verdict":"fail","resolution":"Assert the response paragraph’s visible bounds, hit target and end alignment directly; do not treat unrelated trailing transcript height as a failure.","sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix.log":"471077741be879961ec610479fc1a29195ad5674b914dd839a06a50338bfaf0c","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"send","attempt":15,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"The captured retry passed the response bounds, hit-test and end-alignment assertions, then failed at screenshot capture because the callback had not requested the prCapture fixture.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-no-build.log"],"verdict":"fail","resolution":"Request the existing prCapture fixture in the test callback and rerun the captured case.","sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-no-build.log":"1078af6504c8305f0d62e21e130e7cc87501bae17a0bb321bcdeb46231bacc6a","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}},{"id":"send","attempt":16,"revision":"7a4374383189069631fd051656739bbc860a7054+v28-fast-wheel-fix","digest":"82455cf0956cf67337f3d5ebdd7a0c4c01a50c6411e81b08617f94dfb0f50e5e","observed":"Mobile composer passed 3/3 after the fast-wheel correction. At 393x727 with visualViewport top 0/height 415, after keyboard-active send and settled 125px then 100px wheel gestures, the final paragraph remained at y157.375–199.625 inside the transcript y104–200; its center hit test succeeded.","evidence":["docs/plans/mobile-task-layout/evidence/verification.md","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-suite.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-final-all.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-capture-final-strict.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-wheel-fix-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/typecheck-wheel-fix-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/lint-wheel-fix-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/prettier-wheel-fix-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/docs-wheel-fix-final.log","/root/.cache/kdev-control/runs/layout-delivery-20261218/spec-lint-wheel-fix-final.log"],"verdict":"pass","resolution":"Keep automatic response-start alignment for keyboard changes and switch to stable response-end alignment only when the reader deliberately reaches the transcript end. The final regression passes bounds, hit-test and recovery checks.","review":{"phone/usage":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/two-line-narrow":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/five-line-growth":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/keyboard-latest-response":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/keyboard-resized":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/keyboard-dismissed-response":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-dismissed-after-send-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/restored":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/keyboard-panned":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/keyboard-pan-recovered":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-pan-recovered-v23.png","simplicity_verdict":"pass","simplicity":"UI unchanged.","visual_verdict":"pass","visual":"Capture unchanged."},"phone/response-tail-scroll":{"capture":"docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-fast-wheel-response-tail-v28.png","simplicity_verdict":"pass","simplicity":"The existing transcript behavior changes alignment edge based on the reader’s scroll intent.","visual_verdict":"pass","visual":"The final response paragraph stays readable and hit-testable at the transcript end after both settled wheel gestures."}},"sha256":{"/root/.cache/kdev-control/runs/layout-delivery-20261218/docs-wheel-fix-final.log":"e3bf59601b88eddca1e994a0a2a6b7209fc50e7180f2cd8045b4f98bc0a243ab","/root/.cache/kdev-control/runs/layout-delivery-20261218/lint-wheel-fix-final.log":"54e388afabd866e6f61805f27e15bab03c5d807e7f33309a6ffb4c997b8b09df","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-capture-final-strict.log":"1b893c0c7651f1522872320da18f075855d7dbe2d459229285982bc43b0e0c31","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-final-all.log":"14bb5e9d5db3b145b8e652c181fca923adc94348c34fbdc0a1edd30339e7ef99","/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-suite.log":"c3767148f7cb0cba3254c5f0d80dee61fc717f4e5dca4710535cb3bdd7ddec4b","/root/.cache/kdev-control/runs/layout-delivery-20261218/prettier-wheel-fix-final.log":"17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20","/root/.cache/kdev-control/runs/layout-delivery-20261218/spec-lint-wheel-fix-final.log":"24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce","/root/.cache/kdev-control/runs/layout-delivery-20261218/typecheck-wheel-fix-final.log":"3fe8d1d3c974885e31a67f997c21017e939240820aa89b92168f45ef287e60a4","/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-wheel-fix-final.log":"e23c6d7f590acf28aed17f3de61af483c95f490a57af62609da468b07546101e","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v23.png":"92361de458c552608a2d34627afa549e6c458d32838aa56c1055e2bc28d7f837","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-fast-wheel-response-tail-v28.png":"04666259a1c5acf65a5428d9cd29120cfd92a2eabd2863d10da3279db5a74820","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-five-line-keyboard-growth-v23.png":"096fb54da1cd1b79714f22ed08b37edd2c3f5af0f942ca731ff7f49943016a4f","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-after-send-v23.png":"a72c39afbd58d41651db178920e5352ef955727fa7cdef37d53689677cce0e0a","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-active-ready-to-send-v23.png":"5e90578f88a8b6f94140626533478c104776ae590208e237dc692397a5342dc7","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-dismissed-after-send-v23.png":"de975451e8a2bd38764ecc5af5391832741f1d0847a1e0b6efbb817d5d719671","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-pan-recovered-v23.png":"8a11b14b51f4e36c5030508f7f2cb4955d436e45d679f94527762ccb3b200769","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v23.png":"02bcceaa9ee119e02edd8d938e694ea8a8c83ff733f20769530c2a8715b3281c","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored-v23.png":"de975451e8a2bd38764ecc5af5391832741f1d0847a1e0b6efbb817d5d719671","docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-short-height-330-wide-v23.png":"7d57ef26e659d51a80c20852b4e6db5da1b2539c04ed3ebb6178913b01843dd4","docs/plans/mobile-task-layout/evidence/verification.md":"6e5aec12b385042cd9c29ef584b7e8caff75768cc0c03ac626d9883305538a88"}}]
```
