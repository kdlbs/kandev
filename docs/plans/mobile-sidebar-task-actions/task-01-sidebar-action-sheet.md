---
id: "01-sidebar-action-sheet"
title: "Ship the touch-scrollable sidebar action sheet"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001
acceptance_criteria:
  - AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.1
  - AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.2
  - AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.3
  - AC-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001.4
system_design:
  - ../../specs/ui/system-design/mobile-sidebar-task-actions.md
---

# Task 01 — Ship the touch-scrollable sidebar action sheet

## Summary

Route sidebar task actions to one native-scrolling bottom sheet on phones. Reuse the current action and confirmation handlers behind a fixed header and pageable list of choices.

## In scope

- Explicit launcher and long-press handoff in both sidebar surfaces.
- Task title, Close, scroll cue, nested pages, and focus and scroll restoration.
- Regression checks for gesture scrolling, drag protection, and desktop compatibility. Update the existing public sidebar instructions in `docs/public/tasks-and-workflows.md`.

## Out of scope

- Workflows, permissions, action availability rules, and other menus' responsive geometry.

## Acceptance

1. Both phone entry points open a viewport-contained sheet. A finger swipe reaches Archive or Delete without moving the sidebar or the row.
2. Choice pages occupy the same sheet. Back restores the prior scroll offset and focus. Close dismisses the sheet from either level.
3. Representative Priority and Archive choices preserve their existing results. The desktop menu, keyboard action entry, and long-press drag cancellation pass their targeted regressions.

## ASCII UI preview

**UI-01 — Phone, root** and **UI-02 — Phone, child**. Fixed header above a movable list. See the [complete preview including the anchored desktop view](plan.md#ascii-ui-preview). Covers criteria 001.1 through 001.4.

```text
  +------------------------+     +-------------------------+
  | Task actions   [Close] |     | [Back] Priority [Close] |
  | Review deployment      |     | Review deployment       |
  +------------------------+     +-------------------------+
  | Pin                    |     | Critical                |
  | Priority             > |     | High           Selected |
  | ... more actions       |     | Medium                  |
  |     [overflow fade]    |     | Low                     |
  +------------------------+     +-------------------------+
```

## Verification

Run from the repository root. Start the new swipe check against the current menu and record the failure before routing to the new sheet. On a fresh checkout, install the workspace first. After updating mobile selectors, run any further affected specs located by the caller audit.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec vitest run components/task/task-switcher-context-menu.test.tsx components/task/task-management-drawer.test.tsx
pnpm --dir apps/web run typecheck
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-sidebar-task-actions.spec.ts tests/task/mobile-sidebar-action-keyboard.spec.ts tests/task/mobile-subtask-reparent-drag-drop.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/task-menu-grouping.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The swipe check uses browser-level touch events and checks the actual scroll offset and item intersection. A programmatic visibility scroll does not prove user scrolling. Check an overflowed list at 393 × 480 and one landscape layout at 667 × 375. Check the phone breakpoint at 767 and 768 CSS pixels, including a narrow fine-pointer case. Confirm the fixed header, 44px targets, safe-area containment, and document width in the rendered geometry.

## Files likely touched

- `apps/web/components/task/task-switcher-context-menu.tsx` and its action groups, gesture coordination, and focused tests.
- `apps/web/components/task/task-switcher-row.tsx`, `task-item-trailing.tsx`, and `task-item-menu-button.tsx`.
- A phone sheet beside the sidebar components. Reuse the supported shell from `task-management-drawer.tsx` where practical.
- `apps/web/e2e/tests/task/mobile-sidebar-task-actions.spec.ts` and the affected sidebar action scenarios.
- `docs/public/tasks-and-workflows.md`.

## Dependencies

None.

## Risks

Preserve focus and pointer ownership when an action opens a form. Revalidate nested choices after live option changes. Cancel any armed touch drag when a row long-press opens the sheet.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/ui/requirements/mobile-sidebar-task-actions.md)
- [System design](../../specs/ui/system-design/mobile-sidebar-task-actions.md)
- [Compact Drawer precedent](../../../apps/web/components/task/task-management-drawer.tsx)

## Results

- Red check on the original production build. The real swipe left the menu at 0 CSS pixels and failed the scroll assertion.
- Focused Vitest command above. All 21 tests passed.
- Targeted phone Playwright command above. All 21 tests passed, including both sidebar entry points, the real swipes, nested focus restoration, archive and editor handoffs, and long-press drag cancellation.
- Desktop Playwright command above. The grouping and priority mutation passed. The same test verified the fine-pointer phone sheet at 767 CSS pixels and anchored menu at 768 CSS pixels.
- Reviewed the rendered 393 × 480 root sheet and 667 × 375 Priority page in Chromium. The task title, controls, and overflow cue matched the plan. Physical devices and Safari remain unverified.
- Typecheck, changed-component Oxlint, i18n checks, public docs validation, specification checks, and whitespace checks passed.
- The affected caller audit found 83 mobile Playwright cases across 33 files. Every case passed across the managed run and focused follow-ups. The first run exposed obsolete selectors and ended before its first shard finished. Focused runs covered the corrected confirmation and PR-unlink cases, Quick Chat compatibility, and the remaining Office nesting case.
- CI exposed more desktop menu selectors in the phone tests for deletion, archive, and external links. The tests now select the buttons within the phone sheet. All 24 focused phone and desktop cases passed with retries disabled.
- A separate CI trace showed that the New Session dialog closed, but the role and text query took longer than the assertion deadline. The test now locates the dialog by its content marker and Advanced settings control. The desktop spec passed all five cases, and the affected case passed three focused runs with retries disabled.
- The long-press trace showed that releasing the opener could select Priority under the finger. The original build failed two of three local Chromium runs. The fix consumes only the touch that opened the sheet. All ten repeated Chromium runs and 27 focused unit tests passed. Six focused browser tests also passed for dragging, keyboard entry, scrolling from both sidebars, and the shared backdrop.
