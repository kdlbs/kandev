---
id: "01-toggleable-background-work-popover"
specification_version: 1
title: "Toggleable background work popover and mobile drawer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-005.1
  - AC-AGENTS-BACKGROUND-WORK-005.2
  - AC-AGENTS-BACKGROUND-WORK-005.3
  - AC-AGENTS-BACKGROUND-WORK-005.4
  - AC-AGENTS-BACKGROUND-WORK-005.5
  - AC-AGENTS-BACKGROUND-WORK-005.7
  - AC-AGENTS-BACKGROUND-WORK-005.8
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Task 01: Toggleable background work popover and mobile drawer

## Summary

Replace the inline full-width `RunningWorkSummary` inside `ChatStatusBar` with a
toggleable `@kandev/ui/popover` on desktop fine pointers and an inset bottom
`Drawer` on phone and coarse pointers while keeping `BackgroundWorkChip` mounted
in the chips row. Update unit and Playwright E2E coverage across desktop and
mobile viewports.

## In scope

- Keep `BackgroundWorkChip` mounted in `ChatStatusBar` whenever running jobs > 0
  with stable width and active muted toggle styling while open.
- Render `RunningWorkSummary` in `@kandev/ui/popover` (`side="top"`,
  `align="start"`, `sideOffset={6}`, `w-96`, `max-w-[calc(100vw-1rem)]`,
  `max-h-56` scroll list) on desktop without a Close (`×`) button.
- Render `RunningWorkSummary` in an inset bottom `@kandev/ui/drawer` on phone
  and coarse pointers (`isMobile || !isFinePointer`) with `View all`, 44px
  `Close` button, 44px job rows, internal scroll, and safe-area padding.
- Coordinate phone summary drawer and full-height `InspectionDrawer` so only one
  drawer is open at a time, preserving `Back` return to the summary drawer when
  the inspected job is still running and `Close` returning directly to chat.
- Remove obsolete `has-[[data-background-summary]]` rules from
  `apps/web/components/task/chat/chat-status-bar.tsx`.
- Update unit tests and affected desktop/mobile Playwright E2E specs and
  helpers.

## Out of scope

- Backend workload lifecycle, API contracts, overview tab content, Dockview tab
  title capping, command copy/provenance, and locale catalog additions.

## Acceptance

- Clicking `background-work-chip` on desktop toggles the floating popover open
  and closed in place without unmounting the chip or shifting `ChatStatusBar` or
  the transcript; Escape, outside click, row click, `View all`, and zero-running
  dismiss it cleanly.
- Tapping `background-work-chip` on phone or coarse pointers opens an inset
  bottom drawer with 44px touch targets, safe-area clearance, and zero
  horizontal overflow; opening detail closes the summary drawer without stacking
  drawers, `Back` returns appropriately, and `Close` returns to chat.
- Live updates preserve open state, drafts, search, selection, and inspection;
  when the last running job finishes, an open popover/drawer closes and
  displaced focus returns to the composer without stealing unrelated typing
  focus.

## ASCII UI preview

See the full before/after preview in [plan.md](plan.md#ascii-ui-preview).

### UI-01: Desktop composer popover

```text
           +--------------------------------------+
           | Background activity       View all ↗ |  <- fixed header (no ×)
           +--------------------------------------+
           | :: Task for PR #6251: re...  2m 14s ›|  <- scroll body (max-h-56)
           | :: [Monitor] CI check watch...  48s  |
           | :: pnpm test:e2e (60s limit)    19s  |
           +--------------------------------------+
  [Plan] [PR!] [~ 3 background]        [Nav] [Graph] <- chip stays mounted
  [ Queue instructions to the agent...             ]
```

### UI-02: Phone / coarse-pointer inset bottom drawer

```text
  +-----------------------------------------------+
  |                    -----                      |  <- drag handle
  | Background activity          View all ↗    ×  |  <- fixed header (44px)
  +-----------------------------------------------+
  | :: Task for PR #6251: rebase...    2m 14s  ›  |  <- 44px touch rows
  | :: [Monitor] CI check watcher...      48s  ›  |     single scroll body
  | :: pnpm test:e2e (60s limit)          19s  ›  |
  +-----------------------------------------------+
  [             safe-area inset bottom            ]
```

Maps to `AC-AGENTS-BACKGROUND-WORK-005.1`, `005.2`, `005.3`, `005.4`, `005.7`,
and `005.8`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work-summary.tsx",
    "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
    "apps/web/components/task/chat/background-work/presentation.ts",
    "apps/web/components/task/chat/background-work/presentation.test.ts",
    "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
    "apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts",
    "apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts",
    "apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts",
    "apps/web/e2e/tests/task/omp-background-work.helpers.ts"
  ],
  "scenarios": [
    {
      "id": "popover-toggle",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-005.1",
        "AC-AGENTS-BACKGROUND-WORK-005.5",
        "AC-AGENTS-BACKGROUND-WORK-005.7"
      ],
      "owner": "01-toggleable-background-work-popover",
      "setup": "Seed a running shell, a running Monitor, a waiting job, and a completed job with long titles and varied start times.",
      "action": "On desktop click the background chip to open, verify it stays mounted at the same coordinates, click the chip again to close, reopen and press Escape; on phone tap the chip to open the inset bottom drawer, verify 44px targets and containment at 390px and 320px, then tap Close.",
      "expected": "Chip counts running jobs only, stays in the status row with zero layout shift, toggles a floating desktop popover (no Close button) or phone bottom drawer (with Close), displays Monitor and valid elapsed times, and has no horizontal overflow.",
      "check": "Compare rendered desktop and phone captures against UI-01 and UI-02 via Vitest and Playwright viewer suites; assert chip bounding box stability before/after open, popover above chip, drawer viewport containment, and 44px phone targets.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "inspection-recovery",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-005.2",
        "AC-AGENTS-BACKGROUND-WORK-005.3",
        "AC-AGENTS-BACKGROUND-WORK-005.4",
        "AC-AGENTS-BACKGROUND-WORK-005.8"
      ],
      "owner": "01-toggleable-background-work-popover",
      "setup": "Enter a composer draft and keep a running job in each of two sessions.",
      "action": "Open the popover/drawer, open a job row and View all, verify only one drawer is active on phone, tap Back while running and again after completion, switch sessions, and let the final running job finish while the popover/drawer holds focus.",
      "expected": "Desktop opens Dockview tabs and closes the popover; phone transitions cleanly without stacked drawers, returns via Back to the summary drawer while running or overview History after completion, preserves the draft across all updates, scopes open state per session, and restores displaced focus to the composer at zero.",
      "check": "Run desktop and mobile Playwright viewer, Monitor, OMP, OpenCode, and process-end regression suites plus Vitest focus/clear-window tests; inspect desktop and phone recovery captures.",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Highest-risk journey: tapping a running job from the phone bottom drawer,
inspecting detail while the job completes, and tapping `Back` or `Close` without
leaving a stuck Vaul backdrop/scroll lock or losing focus/draft; on desktop,
re-clicking the `PopoverTrigger` chip to close must not immediately reopen via
outside-pointer racing. Verify rendered desktop (1280px) and phone (390px and
320px) captures against `UI-01` and `UI-02`.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/background-work/background-work.test.tsx components/task/chat/background-work/presentation.test.ts components/task/chat/background-work/background-work-clear-window.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/chat-status-bar.tsx components/task/chat/background-work/background-work-chip.tsx components/task/chat/background-work/background-work-summary.tsx components/task/chat/background-work/background-work-mobile-surface.tsx components/task/chat/background-work/background-work.test.tsx e2e/tests/task/background-work-viewer.spec.ts e2e/tests/task/mobile-background-work-viewer.spec.ts e2e/tests/task/claude-monitor-lifecycle.helpers.ts e2e/tests/task/omp-background-work.helpers.ts)
(cd apps/web && pnpm run typecheck)
make build-web
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/background-work-viewer.spec.ts tests/task/background-work-narrow-toolbar.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/task/mobile-background-work-viewer.spec.ts)
(cd apps/web && pnpm e2e:raw --project=chromium --project=mobile-chrome tests/task/claude-monitor-lifecycle.spec.ts tests/task/omp-background-work.spec.ts tests/task/mobile-claude-monitor-lifecycle.spec.ts tests/task/mobile-omp-background-work.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/background-work/background-work-summary.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/web/components/task/chat/background-work/background-work.test.tsx`
- `apps/web/e2e/tests/task/background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts`
- `apps/web/e2e/tests/task/omp-background-work.helpers.ts`

## Dependencies

None.

## Risks

- Radix `PopoverTrigger` double-toggle if custom `onClick` fights `onOpenChange`;
  delegate toggling cleanly through `Popover` controlled `open`/`onOpenChange`.
- Vaul drawer stacking when opening `InspectionDrawer` from the phone summary
  drawer; close the summary drawer when entering inspection and reopen only on
  explicit `Back` while the job still runs.
- Existing E2E tests asserting `chat-status-bar` contains
  `background-work-summary-list` or expecting `background-work-chip` to hide
  while expanded must be updated to assert the chip stays visible and the
  portaled summary opens above it.

## Parallelism

`sequential`

## Inputs

- `docs/specs/agents/requirements/background-work.md` (`REQ-AGENTS-BACKGROUND-WORK-005`)
- `docs/specs/agents/system-design/background-work.md` (`Composer and independent entry`, `Phone composition and focus`)
- `apps/web/components/task/task-dependency-chip.tsx` and `apps/web/components/task/chat/agent-goal-chip.tsx` (desktop Popover + phone Drawer precedents)

## Results

TDD progression:
- RED: `background-work.test.tsx` failed 2/25 (`renders a running-only chip and toggles a floating popover in place` failed with chip unmounted after click; `opens an inset bottom drawer on phone, avoids stacking drawers, and restores summary on Back` failed with `background-work-summary-drawer` missing).
- GREEN: Vitest passed 59/59 across 4 files (`background-work.test.tsx`, `presentation.test.ts`, `background-work-clear-window.test.tsx`, `chat-status-bar.test.tsx`), Oxlint passed with 0 warnings/0 errors across 9 files, `pnpm run typecheck` passed, `make build-web` succeeded, and Playwright E2E passed 24/24 across Chromium (13 viewer/narrow-toolbar + 3 Monitor/OMP) and Mobile Chrome (6 phone viewer + 2 phone Monitor/OMP).

```json
[
  {
    "id": "popover-toggle",
    "attempt": 1,
    "revision": "2d07ee808dc9",
    "digest": "f4d69788cb2aa8a1a736cfc94b43b5193e4faf963c1136fb2e4391fbf831a103",
    "observed": "Desktop chip stays mounted at identical y/width while toggling the floating Popover above ChatStatusBar with no desktop Close button, active muted fill, Monitor badge, and Escape/click-to-toggle dismissal; 320px and 390px phone viewports open the inset bottom Drawer with 44px touch targets and zero horizontal overflow.",
    "evidence": [
      "apps/web/.pr-assets/manifest.json",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary.png",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary-with-monitor.png",
      "apps/web/.pr-assets/background-work-viewer--background-work-narrow-320-summary.png",
      "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary-with-monitor.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/manifest.json": "f4a4a47ae21254b38ee9d3e4e93df8c3c341f2b5c1704be0b0bea354a2f33bdf",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary.png": "d6a79b779b5beff671ad332b1da94912ffaa1581da1fcb15f12b60e2671eaf8d",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary-with-monitor.png": "75d3c0cd19d5b5aeb1f8e2b89dfee828a44871033ecc3a8238cb1edc4ed1b986",
      "apps/web/.pr-assets/background-work-viewer--background-work-narrow-320-summary.png": "3cd287474b97967fdbe893b9c5b08b6fca8aaa35942dc7d3a3f6effb80eeb5b5",
      "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary-with-monitor.png": "a6fe11b933dad4556af27aa152e2d178c533fdedd15c58c9c7a78528715567e4"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/background-work-viewer--background-work-running-summary-with-monitor.png",
        "simplicity_verdict": "pass",
        "simplicity": "Clicking the chip toggles the floating list in place without hiding the status bar or requiring a separate Close button.",
        "visual_verdict": "pass",
        "visual": "Popover floats cleanly above the active chip with crisp contrast, Monitor badge alignment, and zero transcript or status-bar shift."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary-with-monitor.png",
        "simplicity_verdict": "pass",
        "simplicity": "Tapping the chip opens a focused bottom drawer with View all, Close, and one tap per running job.",
        "visual_verdict": "pass",
        "visual": "Inset drawer keeps 44px rows, clear truncation at 320px and 390px, drag handle, and clean spacing without horizontal overflow."
      }
    }
  },
  {
    "id": "inspection-recovery",
    "attempt": 1,
    "revision": "2d07ee808dc9",
    "digest": "f4d69788cb2aa8a1a736cfc94b43b5193e4faf963c1136fb2e4391fbf831a103",
    "observed": "Desktop row activation and View all close the popover and open Dockview tabs; phone transitions cleanly from summary drawer to full-height detail without stacking drawers, Back restores the summary drawer while running or History after completion, drafts survive, open state stays session-local, and zero-running dismisses and restores composer focus.",
    "evidence": [
      "apps/web/.pr-assets/manifest.json",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary.png",
      "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary.png"
    ],
    "sha256": {
      "apps/web/.pr-assets/manifest.json": "f4a4a47ae21254b38ee9d3e4e93df8c3c341f2b5c1704be0b0bea354a2f33bdf",
      "apps/web/.pr-assets/background-work-viewer--background-work-running-summary.png": "d6a79b779b5beff671ad332b1da94912ffaa1581da1fcb15f12b60e2671eaf8d",
      "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary.png": "0aefd7fa1a50d9113e8441a787f90eecd5b04a5c772f2130ed1e86c95720b64a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "apps/web/.pr-assets/background-work-viewer--background-work-running-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Row click and View all jump directly to central Dockview panels and dismiss the popover in one action.",
        "visual_verdict": "pass",
        "visual": "Single-job popover stays compact above the composer while leaving adjacent chat controls unobstructed."
      },
      "phone": {
        "capture": "apps/web/.pr-assets/mobile-background-work-viewer--mobile-background-work-summary.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only one drawer mounts at a time; Back returns to the summary drawer while running and Close returns directly to chat.",
        "visual_verdict": "pass",
        "visual": "Summary drawer header, Close button, and touch row stay inside the viewport on portrait and 568x320 landscape."
      }
    }
  }
]
```
