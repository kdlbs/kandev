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

Phone form and footer, regression coverage of the existing chat action allocation, and List tab geometry. Preserve desktop behavior.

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

UI-02. Phone task chat with usage (.2). The draft scrolls above both action groups. Omit empty usage space.

```text
Before: |           usage cost |
        +--- clipped actions --+
After:  | Continue working...  |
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
    "apps/packages/ui/src/dialog.tsx",
    "apps/web/app/globals.css",
    "apps/web/app/tasks/mobile-tasks-page-client.tsx",
    "apps/web/components/kanban-with-preview.tsx",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-pending-discard-modal.tsx",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-viewport.ts",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task/chat/chat-input-area-text.ts",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/sidebar-filter/sidebar-view-chips.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/helpers/session.ts",
    "apps/web/e2e/tests/chat/composer-focus-after-send-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts",
    "apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition-helpers.ts",
    "apps/web/e2e/tests/task/task-create-composition.spec.ts",
    "apps/web/hooks/use-keep-focused-task-prompt-caret-visible.ts",
    "apps/web/hooks/use-mobile-keyboard-dock.ts",
    "apps/web/hooks/use-visual-viewport-offset.test.ts",
    "apps/web/hooks/use-visual-viewport-offset.ts",
    "docs/plans/mobile-task-layout/evidence/desktop/manifest.json",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--composition-desktop.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-360.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-767.png",
    "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
    "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-sized.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--keyboard-dismissed.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--mobile-composer-prompt-menu.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--overlay-keyboard.png",
    "docs/plans/mobile-task-layout/evidence/mobile/mobile-prompt-mention-composer--panned-keyboard.png",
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
      "check": "Playwright task/mobile-task-create-composition.spec.ts with settled touch dispatch, 450ms negative POST/API readback, intentional-create count and payload, stable dialog/body/editor/caret geometry across animation frames, exact caret/body bounds, screenshots, computed styles, ancestor bounds and edge hit tests",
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
      "setup": "Seed idle task with usage and cost indicators visible and minimum editor height.",
      "action": "Type a multiline draft, keep the 393x727 layout viewport while simulating a 415px visual viewport, verify the editor and actions, tap Send before dismissing the keyboard, restore the viewport, then type and send again.",
      "expected": "Both rows and one typing line fit. One outgoing message, focus and next draft retained.",
      "check": "Playwright chat/mobile-composer-focus-after-send.spec.ts with screenshots, computed styles, ancestor bounds, edge hit tests and result assertions",
      "surfaces": [
        "phone/usage",
        "phone/keyboard",
        "phone/restored"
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
- AC-UI-MOBILE-TASK-LAYOUT-001.2 (send) Keep the layout viewport at 393x727 with usage controls and a multiline draft. Simulate visual viewport height 415px at offsetTop 0, send while the overlay is active, restore, then type and send again. Usage, one editable line and Send stay inside the visible viewport; focus and the next draft remain available.
- AC-UI-MOBILE-TASK-LAYOUT-001.3 (views) Seed distinct All tasks and Archived results. Tap Archived then All tasks at the target edges. Open and close search. Correct rows return and painted tab bounds clear divider and first result by at least 8px at rest.
- AC-UI-MOBILE-TASK-LAYOUT-001.4 (bounds) Use same fixtures at Pixel 5, 360, 639, 640, 767, 768 and 1280 CSS px, including narrow fine pointer. Resize with a draft, check all three surfaces and return to desktop. At 360x740 with simulated visualViewport 330px, open More options once, wait 2.5 seconds, verify no shortcut tooltip overlaps the Plan mode choice, and hit-test its center. Assert no create request or matching task before deliberately selecting Plan mode, then assert one plan-mode request and one task. Hover the empty phone submit and verify its disabled-reason text without shortcut keys. On desktop, hover the submit and verify Ctrl+Enter remains available. No page overflow or lost draft; phone targets at least 44px and unobstructed; desktop remains centered and bounded.

Highest risk is a user filling the form with no reachable submit action. At 669px check both horizontal edges before any automatic scrolling and compare footer bottom with visualViewport after simulated keyboard resize. Record screenshots for each surface, control rectangles, computed styles, edge hit tests and persisted task/message counts. Repeat on a physical phone for real keyboard occlusion when available and distinguish simulation. No independent nonvisual contract changes.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck && pnpm run lint)
make build-web
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-create-composition.spec.ts)
(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts)
(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts)
git diff --check
```

## Files likely touched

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
- `apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts`
- `apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts`
- `apps/web/e2e/tests/task/mobile-list-saved-views.spec.ts`
- `apps/web/e2e/tests/task/task-create-composition.spec.ts`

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
[
  {
    "id": "create",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "First mobile run passed 7/10; the dialog extended left to about x=-115px, clipping its actions. Historical runner output was not retained; see the verification report.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "fail"
  },
  {
    "id": "create",
    "attempt": 2,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "A later keyboard sample saw the old 855px bounds before the requested 520px visual-viewport transition settled; a tap at width-1 also hit the adjacent target. Historical runner output was not retained; see the verification report.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "fail",
    "resolution": "The dialog width was corrected after the clipped edge. The browser check now waits for the reduced visual viewport to settle and taps within the button hit area."
  },
  {
    "id": "create",
    "attempt": 3,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "Cancel and disabled submit remain visible in the empty state; Advanced settings scroll above the pinned footer; the footer stays inside the simulated 520px visual viewport; valid submission creates one task and dismissal creates none.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts"
    ],
    "resolution": "The dialog now fills the phone viewport; the geometry helper waits for resize settling and the edge tap uses width-8 with a hit-test assertion."
  },
  {
    "id": "send",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "Both action rows and an editable line stay visible with usage controls present. One send occurs; focus and a second draft remain after resizing and restoring the viewport.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-sized.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts"
    ]
  },
  {
    "id": "views",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "The first mobile run measured the List view chip at 40px, below the 44px target. Historical runner output was not retained; see the verification report.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "fail"
  },
  {
    "id": "views",
    "attempt": 2,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "Archived and All tasks are selectable at opposite target edges, maintain at least 8px from the header divider and first result, and show their respective rows.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts",
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-list-saved-views.spec.ts"
    ],
    "resolution": "The chip now meets the 44px target; both selected states and expected results are captured and verified."
  },
  {
    "id": "bounds",
    "attempt": 1,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "The responsive desktop test failed at exactly 768px because crossing the breakpoint unmounted the dialog. Historical runner output was not retained; see the verification report.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "fail"
  },
  {
    "id": "bounds",
    "attempt": 2,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "At 360, 669, 767, 768 and 1280 CSS pixels the dialog remains mounted across resize, the draft survives, phone controls meet target sizing, and desktop actions remain visible in a centered dialog.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-360.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-767.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
      "docs/plans/mobile-task-layout/evidence/desktop/manifest.json",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--composition-desktop.png"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts",
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts"
    ],
    "resolution": "The board and dialog now remain mounted across the breakpoint, and the resize helper waits for animation before checking geometry."
  },
  {
    "id": "create",
    "attempt": 4,
    "observed": "At 360x740 with Advanced expanded and the prompt focused, Cancel and Start task stayed inside the visual bounds at heights 330px and 260px and at offsetTop 380px/height 330px. The form body remained scrollable, the More options target measured at least 44px, and the prompt and focus survived restoration to 740px.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-260.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-panned.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-restored.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts",
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts -- --grep 'short and panned|alternate submit actions'"
    ],
    "resolution": "Keyboard presence now follows visual viewport height reduction independently of panning. Short-screen content and alternate submit actions reflow, and restoration geometry is measured after dialog animations settle.",
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0"
  },
  {
    "id": "send",
    "attempt": 2,
    "observed": "With the layout viewport unchanged at 393x727 and visualViewport simulated at 415px/offsetTop 0, the editor, toolbar and 44px Send target stayed within the visible viewport. The first message was sent before restoring the viewport; after restoration, focus remained in the editor and a second draft was sent.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts -- --grep 'short and panned|fits usage|keeps the row window|50,000 list files'",
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts"
    ],
    "resolution": "The mobile composer docks to the visual viewport bottom when keyboard height is reduced; the regression sends while the overlay is active, then checks focus and consecutive sending after recovery.",
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0"
  },
  {
    "id": "views",
    "attempt": 3,
    "observed": "The saved-view chip retains a 44px target and at least 8px separation from both the header divider and first result. Edge taps select Archived and All tasks and return the expected rows.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts"
    ],
    "resolution": "The full mobile suite was rerun against the current worktree and the List edge-tap and spacing assertions pass.",
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0"
  },
  {
    "id": "bounds",
    "attempt": 3,
    "observed": "Responsive Create Task flows retain the draft and controls at 360, 639, 640, 767, 768 and 1280px, with no horizontal page overflow. The desktop dialog remains centered and the short-screen More options target is at least 44px square.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-767.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
      "docs/plans/mobile-task-layout/evidence/desktop/manifest.json"
    ],
    "verdict": "pass",
    "commands": [
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts",
      "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts"
    ],
    "resolution": "The desktop responsive suite and current mobile suite pass at the breakpoint and phone widths, including the short-screen secondary action target.",
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0"
  },
  {
    "id": "create",
    "attempt": 5,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "The reviewer reproduced an unintended task creation twice at 360x740: one touch at (321,291), after settling at visualViewport 330px/top 0, opened More options and posted a task. At the 419px to 420px transition, the focused prompt caret left the body bounds.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/native-trigger.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/trace-0.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/trace-1.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/boundary-420.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/bounds.jpg",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/log"
    ],
    "verdict": "fail",
    "resolution": "Defer compact-phone menu opening until the touch click has returned, keep the prompt caret visible during body resizes, and add request-count, API-readback and caret-bound checks."
  },
  {
    "id": "create",
    "attempt": 6,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "The first local rerun after the review finding still measured the caret 6.84px below the form body at 260px after settling. Escape did not dismiss the dropdown in the modal flow.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "fail",
    "resolution": "Observe body and prompt size changes, apply the caret correction after layout frames, and dismiss the dropdown by tapping the title field while asserting the dialog remains open."
  },
  {
    "id": "create",
    "attempt": 7,
    "revision": "a238eeaed126-dirty",
    "digest": "not-recorded",
    "observed": "The next mobile rerun passed the focused-caret viewport cases and verified that opening the menu did not POST or persist a task. It failed only because the test expected start_agent:false, while the established no-agent request contract sends state:CREATED and prepare_session:true.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts"
    ],
    "verdict": "fail",
    "resolution": "Assert the existing no-agent request contract and verify the resulting task through the API list."
  },
  {
    "id": "create",
    "attempt": 8,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "At 360x740, the focused prompt caret stays within the form body at visualViewport heights 330px, 260px, panned top 380px/height 330px, and across 419px to 420px. After a settled 330px viewport, one touch opens More options with zero POSTs and zero matching API tasks after 450ms. Dismiss and reopen, choose Create without starting agent, and verify one POST with state:CREATED and prepare_session:true plus exactly one persisted task. Prompt text and focus survive viewport restoration.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-260.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-panned.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-419.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-restored.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png"
    ],
    "verdict": "pass",
    "commands": [
      "E2E_PORT_OFFSET=11 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts --grep 'short and panned keyboard viewports|short-screen submit options'"
    ],
    "resolution": "The overflow menu now opens after the touch click dispatch, and caret visibility is reconciled after body/prompt resizes and animation frames. The browser check proves no submission on open, exact creation on choice, and caret visibility at short, panned, and boundary viewport heights."
  },
  {
    "id": "bounds",
    "attempt": 4,
    "revision": "8bd12f0a08130445ce1e3f16b16327729caba53805442ed66e0959ec9c025179",
    "digest": "not-recorded",
    "observed": "The reviewer reproduced the delayed shortcut tooltip over the Plan mode choice at 360x740 and simulated visualViewport height 330px. After waiting 1.2–2.5 seconds, a tap at the item center hit the tooltip and dismissed the menu, leaving zero create requests. The first run of the delayed regression then observed two active shortcut key groups where zero were expected after 2.5 seconds.",
    "evidence": [
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/delay-0.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/trace-0.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/trace-1.png",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/tooltip.png",
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {},
    "verdict": "fail",
    "resolution": "The mobile submit footer still allowed the delayed Ctrl+Enter tooltip to render over the open menu; the new delayed hit-test regression failed on the active shortcut keys."
  },
  {
    "id": "bounds",
    "attempt": 5,
    "revision": "a238eeaed126-dirty",
    "digest": "d9849c0ce14dfa7bd2f7c47bce940f3438cfe30e9e94c95646a3c17c160e22d0",
    "observed": "At 360x740 with Advanced expanded, the prompt focused and visualViewport height 330px, More options remains open after 2.5 seconds. The Plan choice center hit-test resolves to Plan mode; before selection there are zero create POSTs and zero matching API records. Deliberately choosing Plan mode makes one POST with plan_mode:true and exactly one persisted task. The phone disabled reason remains readable without shortcut keys, and desktop retains Ctrl+Enter.",
    "evidence": [
      "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
      "apps/web/e2e/tests/task/task-create-composition-helpers.ts",
      "docs/plans/mobile-task-layout/evidence/mobile/manifest.json",
      "docs/plans/mobile-task-layout/evidence/desktop/manifest.json",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "verdict": "pass",
    "commands": [
      "(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts)",
      "(cd /tmp/kandev-layout-bind/apps/web && E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts)"
    ],
    "resolution": "The shared tooltip can omit shortcut keys while retaining descriptions. The mobile task footer disables the valid-action tooltip on phone and keeps disabled-reason text; the desktop footer retains Ctrl+Enter. The delayed regression now waits 2.5 seconds and verifies no request before deliberate Plan selection."
  },
  {
    "id": "send",
    "attempt": 3,
    "revision": "5ae8ba25ee4b-before-chat-bottom-padding",
    "digest": "not-recorded",
    "observed": "The first integrated-base mobile run had 28 passes and one failure: with the simulated keyboard, the fixed composer bottom inset measured 9px while the padded MobileChatArea baseline was 17px.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/verification.md": "8ab013f1cd6efc65ca185569c3720349e693ac387e68b0be7c8cc83a181febd0"
    },
    "verdict": "fail",
    "resolution": "Added the matching 0.5rem dock spacing, rebuilt the web bundle, then reran the focused overlay check and full mobile suite."
  },
  {
    "id": "send",
    "attempt": 4,
    "revision": "5ae8ba25ee4b-stale-no-build-bundle",
    "digest": "not-recorded",
    "observed": "The first source-only retry used --no-build and still served the old bundle, so the overlay assertion continued to report the 9px inset.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/verification.md": "8ab013f1cd6efc65ca185569c3720349e693ac387e68b0be7c8cc83a181febd0"
    },
    "verdict": "fail",
    "resolution": "Rebuilt the application before rerunning. The focused overlay check and final mobile suite passed with the 17px inset."
  },
  {
    "id": "create",
    "attempt": 9,
    "revision": "5ae8ba25ee4b-before-prompt-caret-inset",
    "digest": "not-recorded",
    "observed": "The integrated mobile run exposed one panned prompt case: caret bottom was 188.84px while the form body clipped at 182px, a 6.84px overflow.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/verification.md": "8ab013f1cd6efc65ca185569c3720349e693ac387e68b0be7c8cc83a181febd0"
    },
    "verdict": "fail",
    "resolution": "Increased the caret inset from 4px to 8px and added geometry to assertion failures. The focused panned case and final 29-test mobile run passed."
  },
  {
    "id": "bounds",
    "attempt": 6,
    "revision": "5ae8ba25ee4b-path-filtered-desktop-run",
    "digest": "not-recorded",
    "observed": "The first Chromium desktop command ran from a checkout path containing on-mobile and was filtered by the project ignore rule, producing No tests found.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/verification.md": "8ab013f1cd6efc65ca185569c3720349e693ac387e68b0be7c8cc83a181febd0"
    },
    "verdict": "fail",
    "resolution": "Ran the same suite from the workspace bind mount outside the matching path; all 9 desktop tests passed without changing Playwright configuration."
  },
  {
    "id": "create",
    "attempt": 10,
    "revision": "754bd756046be063af071afd2b78d68de628eb61-dirty",
    "digest": "cc7d0630fe52ee4322dd85ec3147eb6c801898f0bf3299f3e13a62875efd63cd",
    "observed": "Rechecked on base 754bd75: all 29 mobile cases passed, including short and panned keyboard viewports, caret recovery, menu no-submit, delayed Plan hit testing and API readback.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png": "089802c6cd95b3b66b45404be397c4c7b8f26c72019412a6a6a318e2480126a4",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png": "6438944849291b6e00d10ef82624e33b41905546a592b748de80b65f1d0f339b",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png": "95add6d825ce04e30866c8807964d83430e774c4cbf05b462a3e218351f43a16",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png": "a91bc000fdafe42a64e4b05c8e6a50b1f4185b7b14825f113439d664bb4088cb",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png": "030a1eb9bce4f627f6f408a57b30df22543781ad5ed942d30b5a77e73955b58b",
      "docs/plans/mobile-task-layout/evidence/verification.md": "743cec9da4c12ef6b3e6e532ea3ec9860083f4dedd45177faa5b87f593de6ad1"
    },
    "verdict": "pass",
    "resolution": "Rebuilt after the caret inset correction and reran the complete current-base mobile suite; all Create Task viewport and submit cases passed.",
    "review": {
      "phone/empty": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The empty state keeps Cancel and the disabled action understandable.",
        "visual_verdict": "pass",
        "visual": "The form remains contained within the phone viewport."
      },
      "phone/expanded-keyboard": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
        "simplicity_verdict": "pass",
        "simplicity": "The form fields remain in a single scroll region above the fixed actions.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and primary action fit in the short viewport."
      },
      "phone/short-options": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "The alternate action is separate from the primary submit.",
        "visual_verdict": "pass",
        "visual": "Both choices remain visible and readable."
      },
      "phone/caret-boundary": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused editor stays available during the compact-layout transition.",
        "visual_verdict": "pass",
        "visual": "The prompt caret remains inside the form body."
      },
      "phone/created": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved task is easy to identify after reload.",
        "visual_verdict": "pass",
        "visual": "The created task remains legible in the list."
      }
    }
  },
  {
    "id": "send",
    "attempt": 5,
    "revision": "754bd756046be063af071afd2b78d68de628eb61-dirty",
    "digest": "cc7d0630fe52ee4322dd85ec3147eb6c801898f0bf3299f3e13a62875efd63cd",
    "observed": "Rechecked on base 754bd75: chat overlay with usage and a multiline draft, consecutive sends, focus and draft recovery all passed in the 29-case mobile run.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "c7a6d3dc5141dfe59669d62677aa995e8ae5a5a0d2f42fa251829608c28b8ad7",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png": "dafb6c519e0e092c3e820b0d1853537e4a5a740c903ee50b77fcf04bf49d3463",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png": "f5ca6c301a68a197bbb4418295ccd4568dc858e91242d389062441ad14a8ef37",
      "docs/plans/mobile-task-layout/evidence/verification.md": "743cec9da4c12ef6b3e6e532ea3ec9860083f4dedd45177faa5b87f593de6ad1"
    },
    "verdict": "pass",
    "resolution": "Rebuilt after the dock spacing correction; the focused overlay test and complete current-base mobile suite passed.",
    "review": {
      "phone/usage": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
        "simplicity_verdict": "pass",
        "simplicity": "Send stays adjacent to the composing controls.",
        "visual_verdict": "pass",
        "visual": "Usage has its own row and the send action is visible."
      },
      "phone/keyboard": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "The editor retains a typing line above its actions.",
        "visual_verdict": "pass",
        "visual": "The composer and Send fit above the simulated keyboard."
      },
      "phone/restored": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "The draft editor remains ready after sending.",
        "visual_verdict": "pass",
        "visual": "The composer returns to its normal layout after viewport restoration."
      }
    }
  },
  {
    "id": "views",
    "attempt": 4,
    "revision": "754bd756046be063af071afd2b78d68de628eb61-dirty",
    "digest": "cc7d0630fe52ee4322dd85ec3147eb6c801898f0bf3299f3e13a62875efd63cd",
    "observed": "Rechecked on base 754bd75: saved-view selection, draft persistence, search and pagination passed in the 29-case mobile run.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png": "3491d47e4b426d727bf7385344d8743b0433ebb21bf8472265fb02f43c6ee8c0",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png": "8af2cb383e07ef4a3cfc8422fc08680ed22116dce0dd58eb9f5de4d2c49680b2",
      "docs/plans/mobile-task-layout/evidence/verification.md": "743cec9da4c12ef6b3e6e532ea3ec9860083f4dedd45177faa5b87f593de6ad1"
    },
    "verdict": "pass",
    "resolution": "Reran the saved-view tests within the complete current-base mobile E2E suite; both view selections and search checks passed.",
    "review": {
      "phone/list": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "All tasks is easy to distinguish from Archived.",
        "visual_verdict": "pass",
        "visual": "The active tab and first result have clear separation."
      },
      "phone/archived": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
        "simplicity_verdict": "pass",
        "simplicity": "Archived is a separate, direct selection.",
        "visual_verdict": "pass",
        "visual": "The tab face and result list remain legible."
      }
    }
  },
  {
    "id": "bounds",
    "attempt": 7,
    "revision": "754bd756046be063af071afd2b78d68de628eb61-dirty",
    "digest": "cc7d0630fe52ee4322dd85ec3147eb6c801898f0bf3299f3e13a62875efd63cd",
    "observed": "Rechecked on base 754bd75: mobile passed 29/29 and desktop passed 9/9; delayed Plan selection, disabled reason and desktop Ctrl+Enter all passed.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md"
    ],
    "sha256": {
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png": "15755d1c4640b633009b32033261372ac205da69555ffaee15fed73b1a20b4a6",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png": "2518fc18f0db3cb6d1182ccb2c5763a11f969392e032ce949f86bb727b0d3213",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png": "ef56cffd1a758c1e770fdd03eae90b8545ced971d694e53d809261d2b75522df",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png": "988c710cc68715b2d5e59974852203da9997c566602e306f44c195e3db985b0d",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png": "a9786cce2e2eeef9a46af3c290bd281ca0c9e2091d5697f62a69da4d38ec09eb",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png": "97ae4b5d76679439ef32ca2b02107eceacbc7385a2f43ae65432b293df9ab9dd",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png": "563541161751375e5fb152271c5ca40c4e560fa6ef4009eee24e6540e6e8b0a2",
      "docs/plans/mobile-task-layout/evidence/verification.md": "743cec9da4c12ef6b3e6e532ea3ec9860083f4dedd45177faa5b87f593de6ad1"
    },
    "verdict": "pass",
    "resolution": "Captured the mobile run and reran the responsive desktop suite from the bind mount; all 29 mobile and 9 desktop tests passed.",
    "review": {
      "phone/narrow": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action remains identifiable after narrowing the viewport.",
        "visual_verdict": "pass",
        "visual": "The short keyboard viewport contains the menu and actions."
      },
      "phone/wide": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The expanded settings remain grouped and scrollable.",
        "visual_verdict": "pass",
        "visual": "Advanced controls and the footer remain visible."
      },
      "desktop/boundary": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "The dialog remains a distinct centered form at the breakpoint.",
        "visual_verdict": "pass",
        "visual": "The full footer fits within the dialog."
      },
      "desktop/regular": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop form keeps the same primary action hierarchy.",
        "visual_verdict": "pass",
        "visual": "The dialog remains centered and bounded."
      },
      "phone/disabled-reason": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The disabled action has a direct reason.",
        "visual_verdict": "pass",
        "visual": "The hint fits without keyboard shortcut text."
      },
      "phone/short-options-delayed": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Plan mode is a separate, readable choice.",
        "visual_verdict": "pass",
        "visual": "The label remains unobstructed after the delayed tooltip dwell."
      },
      "phone/plan-mode-created": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chosen mode is visible after selection.",
        "visual_verdict": "pass",
        "visual": "The Plan badge is clear in the restored session."
      },
      "desktop/shortcut": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop retains its shortcut hint.",
        "visual_verdict": "pass",
        "visual": "Ctrl+Enter stays above the submit control."
      }
    }
  },
  {
    "id": "create",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty",
    "digest": "38c3f4ef3cef5a6fb600cdb5d14a7dadf28c1d277ebe49b547735f9e6644a355",
    "observed": "Current-base mobile E2E kept Cancel, the primary action and focused prompt usable at 330px, 260px, panned 380/330px and the 419/420px boundary. Opening More options caused no POST or persisted task; deliberate Create without starting agent created exactly one task.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v6/implementer-current-base/mobile-suite-capture-pass.log",
      "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v6/implementer-current-base/mobile-suite-capture-pass.log": "f5a72318db7ceccdd4cbee80f3743a10a36939cd87192af2a5d2cfed77ead485",
      "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts": "cd54b31d16ef067289cccd8393d76895d355dd602bc65df385a13ad4879c23b2",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png": "accda85586d6a71a726d39be54fa661ab17bb7dd2e87d27a8c9d8d573a9c6acc",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png": "6438944849291b6e00d10ef82624e33b41905546a592b748de80b65f1d0f339b",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png": "e579d67b82b81c3947056be1d02fc7f66b86c9b6d210f8d56f49bb6282dc3bdd",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png": "863149f0e2e03c477544f8740a569045285c1c7e08adfb59e5e09fc0ebbe4131",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png": "bc1bfd95bcca7dce03b3e726e70f7e34322393f53c9dedc8feb4daa908b6f43f",
      "docs/plans/mobile-task-layout/evidence/verification.md": "773b2626dc899d64b539719710f04b0d62368a5774b07e4367dd7e0bdeea14b5"
    },
    "verdict": "pass",
    "resolution": "Reran create composition after current-base integration; the delayed menu and caret recovery remained correct with zero unintended writes.",
    "review": {
      "phone/empty": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cancel and the disabled primary are clear before details are entered.",
        "visual_verdict": "pass",
        "visual": "The dialog footer and Cancel stay inside the phone viewport."
      },
      "phone/expanded-keyboard": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
        "simplicity_verdict": "pass",
        "simplicity": "Advanced fields stay in the scrollable body while submit stays fixed.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and primary remain visible in the reduced viewport."
      },
      "phone/short-options": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "Alternate creation modes are grouped under More options.",
        "visual_verdict": "pass",
        "visual": "Both choices fit above the bottom edge and remain readable."
      },
      "phone/caret-boundary": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png",
        "simplicity_verdict": "pass",
        "simplicity": "The prompt remains editable as the keyboard inset crosses the compact breakpoint.",
        "visual_verdict": "pass",
        "visual": "The focused caret stays within the body at the 420px viewport."
      },
      "phone/created": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task is created only after an explicit alternate action.",
        "visual_verdict": "pass",
        "visual": "The created task is visible after viewport restoration."
      }
    }
  },
  {
    "id": "send",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty-after-commit-hook-fix",
    "digest": "cac78243695e507c94135a2bceb20e881ce6fc580052d2faa67a6caff159fc5e",
    "observed": "After the hook-driven render extraction, the captured mobile suite passed 34/34, including keyboard overlay Send, focus recovery and the next draft.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log": "5e71814cf59361439a63d191f4b4cc3c2c732355de4e1c6539c227e835494a32",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png": "3d28a9465c3673eac03181e62da6a7b0daf20d6cc05ed061a4d7b858b10259c3",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png": "4efa2119de589512050e85f8d29d05cf64a67a207874667237a33c2f78a509fd",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png": "d69acb26244743efbb969e461c95de8b7d9fe8b9492dabfa9fa03effc8472758",
      "docs/plans/mobile-task-layout/evidence/verification.md": "e4c6f9057916a004b216278325a58eed92d2b2053b3356a7843f146b6ac2f2cd"
    },
    "verdict": "pass",
    "resolution": "Reran composer overlay and recovery after current-base integration; both sends and focus recovery passed.",
    "review": {
      "phone/usage": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-send.png",
        "simplicity_verdict": "pass",
        "simplicity": "Usage controls and Send share the composer without crowding the draft.",
        "visual_verdict": "pass",
        "visual": "The multiline draft and action controls are visible together."
      },
      "phone/keyboard": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png",
        "simplicity_verdict": "pass",
        "simplicity": "The composer keeps one editable line with both action rows.",
        "visual_verdict": "pass",
        "visual": "Usage controls and Send remain inside the simulated visible viewport."
      },
      "phone/restored": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-composer-focus-after-send--mobile-composer-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Typing can continue after the keyboard viewport is restored.",
        "visual_verdict": "pass",
        "visual": "The composer retains focus and the next draft remains visible."
      }
    }
  },
  {
    "id": "views",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty-after-commit-hook-fix",
    "digest": "cac78243695e507c94135a2bceb20e881ce6fc580052d2faa67a6caff159fc5e",
    "observed": "After the hook-driven render extraction, the captured mobile suite passed 34/34, including saved-view switching, expected rows and search behavior.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log": "5e71814cf59361439a63d191f4b4cc3c2c732355de4e1c6539c227e835494a32",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png": "8440b4b74abd2bd44fd40b390cb389cc0d98b28d055166baba4ed539e09234eb",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png": "142b9d5268d772290b3e84d243c80c5e8f9449ea081de18c08ae8ffd214c783e",
      "docs/plans/mobile-task-layout/evidence/verification.md": "e4c6f9057916a004b216278325a58eed92d2b2053b3356a7843f146b6ac2f2cd"
    },
    "verdict": "pass",
    "resolution": "Reran saved-view selection and result checks after current-base integration; both views and search remained correct.",
    "review": {
      "phone/list": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-all-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "All tasks is a direct saved-view choice.",
        "visual_verdict": "pass",
        "visual": "The active tab and first result remain clearly separated."
      },
      "phone/archived": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-list-saved-views--mobile-list-views-before.png",
        "simplicity_verdict": "pass",
        "simplicity": "Archived is a separate, direct selection.",
        "visual_verdict": "pass",
        "visual": "The tab face and results remain legible on phone."
      }
    }
  },
  {
    "id": "bounds",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty-after-commit-hook-fix",
    "digest": "cac78243695e507c94135a2bceb20e881ce6fc580052d2faa67a6caff159fc5e",
    "observed": "After the hook-driven render extraction, the mobile suite passed 34/34 and desktop Create Task, Files and Changes passed 9/9; current captures retain phone and desktop controls.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/desktop-suite-capture.log",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-focus-capture.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/desktop-suite-capture.log": "8aa2442f391535ab98d52b4ec62afba5b11642b0c3e8938774b71404823463ee",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-focus-capture.log": "045548c5a6891dd0310cab94dd20e04ab410f8ca5b6a8255febbb50697eac8db",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log": "5e71814cf59361439a63d191f4b4cc3c2c732355de4e1c6539c227e835494a32",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png": "208c104acfbfbee44c1f009d0216d6cbd14f957c32522127d46bb8b92f13136d",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png": "8651cf28161640ac30c1205ec6001cc0e37eda009db8845480d40d1b04315e70",
      "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png": "7f5d35ea6e6f519347b1356617f2cf5a26c9927df175dafb6c3d3bbec8867d3b",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png": "e4cac8eea333ab3ab5c998171dd58d0e8ddbda25ef78bd5fb0cde8e798a2d2db",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png": "988c710cc68715b2d5e59974852203da9997c566602e306f44c195e3db985b0d",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png": "b7aad4f3474ae27d6a755cd442df231e821e36e63dade14241c0244dd0d088a9",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png": "b0d67d7036af13fc5f063877db3e28156b8b4bd68982055147ba331a0da6d1e8",
      "docs/plans/mobile-task-layout/evidence/verification.md": "e4c6f9057916a004b216278325a58eed92d2b2053b3356a7843f146b6ac2f2cd"
    },
    "verdict": "pass",
    "resolution": "Sample geometry until two consecutive animation frames are stable, then retain strict focus and caret bounds; rerun the shared desktop helper path.",
    "review": {
      "phone/narrow": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary action and alternate menu remain easy to distinguish on a short screen.",
        "visual_verdict": "pass",
        "visual": "The delayed Plan choice stays visible and unobstructed."
      },
      "phone/wide": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--composition-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expanded settings remain grouped and scrollable.",
        "visual_verdict": "pass",
        "visual": "The phone layout retains reachable controls at the wider viewport."
      },
      "desktop/boundary": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-768.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop dialog retains its familiar action order at the breakpoint.",
        "visual_verdict": "pass",
        "visual": "The footer fits inside the centered dialog at 768px."
      },
      "desktop/regular": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-responsive-1280.png",
        "simplicity_verdict": "pass",
        "simplicity": "The desktop form keeps its established primary-action hierarchy.",
        "visual_verdict": "pass",
        "visual": "The dialog remains centered and bounded at 1280px."
      },
      "phone/disabled-reason": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The disabled action explains the missing title.",
        "visual_verdict": "pass",
        "visual": "The reason is available without a shortcut overlay."
      },
      "phone/short-options-delayed": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-delayed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Plan mode remains a separate, readable choice.",
        "visual_verdict": "pass",
        "visual": "The delayed shortcut tooltip does not cover the target."
      },
      "phone/plan-mode-created": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-plan-mode-chosen.png",
        "simplicity_verdict": "pass",
        "simplicity": "Plan mode is clear after deliberate selection.",
        "visual_verdict": "pass",
        "visual": "The selected mode is visible in the restored session."
      },
      "desktop/shortcut": {
        "capture": "docs/plans/mobile-task-layout/evidence/desktop/task-create-composition--task-create-desktop-shortcut.png",
        "simplicity_verdict": "pass",
        "simplicity": "Desktop retains its shortcut hint.",
        "visual_verdict": "pass",
        "visual": "Ctrl+Enter remains above the submit control."
      }
    }
  },
  {
    "id": "create",
    "attempt": 12,
    "revision": "reviewer-c9a94d64-ebeb80d0",
    "digest": "not-recorded",
    "observed": "Reviewer exact repeat failed 1/5 before synchronization: focused caret bottom 188.84px exceeded the 182px body edge; reviewer frame capture shows scrollTop settling to 49 on the following frame.",
    "evidence": [
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/exact",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/frames"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/exact": "c0809b93b913f94d162f9a2b72ee5b05f090fb2345fd170fee9ae196f223e4b7",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/frames": "b0c85b6a2328dad29808e35f5f95659d8e50f9b3e60535fd8506cc92cac4e871"
    },
    "verdict": "fail",
    "resolution": "The test now waits for settled frame geometry while retaining focus and strict clipping assertions; repeated current runs pass."
  },
  {
    "id": "create",
    "attempt": 13,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66-dirty-after-commit-hook-fix",
    "digest": "cac78243695e507c94135a2bceb20e881ce6fc580052d2faa67a6caff159fc5e",
    "observed": "After the hook-driven render extraction, the captured mobile suite passed 34/34, including all six Create Task cases; the focused keyboard/caret capture also passed 1/1.",
    "evidence": [
      "docs/plans/mobile-task-layout/evidence/verification.md",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-focus-capture.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/empty": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Cancel and the disabled primary are clear before details are entered.",
        "visual_verdict": "pass",
        "visual": "The dialog footer and Cancel stay inside the phone viewport."
      },
      "phone/expanded-keyboard": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png",
        "simplicity_verdict": "pass",
        "simplicity": "Advanced fields stay in the scrollable body while submit stays fixed.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and primary remain visible in the reduced viewport."
      },
      "phone/short-options": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png",
        "simplicity_verdict": "pass",
        "simplicity": "Alternate creation modes are grouped under More options.",
        "visual_verdict": "pass",
        "visual": "Both choices fit above the bottom edge and remain readable."
      },
      "phone/caret-boundary": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png",
        "simplicity_verdict": "pass",
        "simplicity": "The prompt remains editable as the keyboard inset crosses the compact breakpoint.",
        "visual_verdict": "pass",
        "visual": "The focused caret stays within the body at the 420px viewport."
      },
      "phone/created": {
        "capture": "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task is created only after an explicit alternate action.",
        "visual_verdict": "pass",
        "visual": "The created task is visible after viewport restoration."
      }
    },
    "resolution": "Wait for two consecutive stable animation-frame geometry samples before retaining the original focus, caret and clipping assertions.",
    "sha256": {
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-focus-capture.log": "045548c5a6891dd0310cab94dd20e04ab410f8ca5b6a8255febbb50697eac8db",
      "/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/mobile-suite-capture.log": "5e71814cf59361439a63d191f4b4cc3c2c732355de4e1c6539c227e835494a32",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-compact-boundary-420.png": "9a99c7ea26d68abab544f42f0120ede3666022e5688a66d00da540e34a304aa8",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-empty.png": "6438944849291b6e00d10ef82624e33b41905546a592b748de80b65f1d0f339b",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-keyboard-330.png": "394691b181522b6790db1d1cf64b3de10f0ecad9a5b37667b7abe744848518d0",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-chosen.png": "863149f0e2e03c477544f8740a569045285c1c7e08adfb59e5e09fc0ebbe4131",
      "docs/plans/mobile-task-layout/evidence/mobile/mobile-task-create-composition--mobile-create-options-open.png": "bc1bfd95bcca7dce03b3e726e70f7e34322393f53c9dedc8feb4daa908b6f43f",
      "docs/plans/mobile-task-layout/evidence/verification.md": "e4c6f9057916a004b216278325a58eed92d2b2053b3356a7843f146b6ac2f2cd"
    }
  }
]
```
