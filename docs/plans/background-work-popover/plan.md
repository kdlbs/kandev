---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation Plan: Toggleable Background Work Popover

## Overview

Replace the full-width inline background-work summary tray above the chat
composer with a toggleable floating `@kandev/ui/popover` on desktop and an inset
bottom `Drawer` on phone and coarse pointers. The `background-work-chip` button
stays mounted in `ChatStatusBar` at constant width so opening or closing the
list causes zero horizontal or vertical layout shift. Delivery is one focused
work order because the component, status bar cleanup, unit tests, and E2E tests
share one atomic interaction contract.

## Scope

### In scope

- Keep `BackgroundWorkChip` mounted in `ChatStatusBar` as a toggle button with
  active muted styling while open.
- Render `RunningWorkSummary` inside `@kandev/ui/popover` (`side="top"`,
  `align="start"`, `sideOffset={6}`, `w-96`, `max-w-[calc(100vw-1rem)]`,
  scrollable list capped at `max-h-56`) on desktop fine pointers, omitting the
  redundant desktop Close (`×`) button.
- Render `RunningWorkSummary` inside an inset bottom `@kandev/ui/drawer` on
  phone and coarse pointers (`isMobile || !isFinePointer`) with `View all`,
  44px Close button, 44px job rows, internal scroll, and bottom safe-area
  clearance.
- Close the summary drawer when transitioning into full-height
  `InspectionDrawer` so two Vaul drawers never stack, while preserving `Back`
  from a still-running job back to the summary drawer and `Close` back to chat.
- Remove the inline `has-[[data-background-summary]]` layout overrides from
  `ChatStatusBar`.
- Update unit tests and desktop/mobile Playwright E2E suites for the portaled
  popover/drawer contract and zero-shift chip toggling.

### Out of scope

- Backend workload observation, admission, stop/interrupt semantics, overview
  tabs, dock tab sizing, command provenance, and provider adapters stay
  unchanged.
- No new locale keys are required; existing `task:background*` keys are reused.

## Technical approach

This is the simplest sufficient solution: reuse the existing `@kandev/ui/popover`
and `@kandev/ui/drawer` primitives already used by sibling chips
(`TaskDependencyChip`, `AgentGoalChip`, `TodoIndicator`) in `ChatStatusBar`,
keeping `useBackgroundWork`, `RunningWorkSummary` row rendering/clock logic,
Dockview opening, and `BackgroundWorkMobileSurface` intact.

- **`apps/web/components/task/chat/background-work/background-work-chip.tsx`**:
  - Keep `<button data-testid="background-work-chip">` mounted whenever
    `count > 0`, with `aria-expanded={open}` and active muted fill + subtle ring
    when open (`bg-muted text-foreground ring-1 ring-foreground/10`).
  - Branch presentation on `usesDrawer = isMobile || !isFinePointer`:
    - Desktop: wrap the chip in `<Popover open={open} onOpenChange={setOpen}>`
      with `<PopoverTrigger asChild>` and
      `<PopoverContent side="top" align="start" sideOffset={6} className="w-96 max-w-[calc(100vw-1rem)] p-0 gap-0">`.
    - Phone / coarse pointer: render `<Drawer open={open} onOpenChange={setOpen}>`
      with `<DrawerTrigger asChild>` and an inset bottom `DrawerContent`
      hosting `RunningWorkSummary` (`showClose`, `touchTargets`).
  - Opening a job row or `View all`:
    - Desktop: sets `open(false)` and opens/activates the Dockview panel.
    - Phone / coarse pointer: sets `open(false)` and mounts `InspectionDrawer`
      with `fromSummary: true` (so only one drawer is active). Tapping `Back`
      on a still-running job closes `InspectionDrawer` and reopens the summary
      drawer (focusing that job row); tapping `Close` closes inspection cleanly
      without reopening the summary drawer.
  - Zero-running transition: when `count === 0`, close `open` and, if focus was
    owned by the chip or open summary (and no `InspectionDrawer` is open), call
    `onRequestComposerFocus?.()`.
- **`apps/web/components/task/chat/background-work/background-work-summary.tsx`**:
  - Convert from a full-width inline `<section data-background-summary="">` to a
    clean surface body reusable inside both `PopoverContent` and `DrawerContent`
    (`data-testid="background-work-summary-list"` preserved).
  - Header shows `Background activity` (`task:backgroundActivity`) on the left,
    `View all` (`data-testid="background-work-view-all-button"`) on the right,
    and optional `Close` (`data-testid="background-work-summary-close"`) only
    when `showClose` is true (phone/touch drawer).
  - Rows retain `GridSpinner`, `Monitor` pill for `kind === "monitor"`,
    truncated title with full tooltip and accessible action/kind/title, tabular
    elapsed duration from one shared clock, and a subtle trailing chevron
    (revealed on hover on desktop, always visible on touch).
- **`apps/web/components/task/chat/chat-status-bar.tsx`**:
  - Remove `has-[[data-background-summary]]:contents` and the short-screen
    `has-[[data-background-summary]]` height overrides since the summary floats
    in a portal.

### Mobile Design Contract

- **Desktop outcome and mobile entry point:** Inspect running background jobs
  or jump to the overview from the `background-work-chip` in `ChatStatusBar`.
- **Nearest shipped mobile exemplar:** `TaskDependencyChip` (`ChipDrawer`) and
  `AgentGoalChip` (`AgentGoalDrawer`) in the same `ChatStatusBar` row, plus
  `BackgroundWorkMobileSurface` for full-height inspection.
- **Mobile hierarchy and primary action:** Fixed drawer header (`Background
  activity`, `View all`, `×`), scrollable list of running jobs; primary tap on a
  job row opens its full-height detail view.
- **Presentation choice and rationale:** Inset bottom `Drawer` on `< 768px` or
  coarse pointers. Choosing a running job is a short temporary selection where
  an anchored popover above the composer risks colliding with the on-screen
  keyboard or narrow viewport edges; the bottom drawer gives 44px thumb targets
  and matches sibling chips.
- **Scroll, viewport, safe area, touch targets:** Single internal scroll region
  (`max-h-[min(16rem,45dvh)] overflow-y-auto overscroll-contain`), bottom
  safe-area padding (`pb-[env(safe-area-inset-bottom)]`), 44px minimum hitboxes
  on chip, `View all`, `Close`, and every job row, and zero document horizontal
  overflow.
- **Shared logic vs presentation:** `useBackgroundWork`, running-only filtering,
  `workloadDisplayLabel`, shared elapsed clock, and inspection routing are
  shared; only the overlay container (`Popover` vs `Drawer`) and close button
  branch by viewport/pointer.
- **Mobile Playwright scenario:** `mobile-background-work-viewer.spec.ts` plus
  mobile OpenCode / process-end suites prove tapping the chip opens the bottom
  drawer, 44px touch targets stay inside the viewport, tapping a row transitions
  to full-height detail without stacking drawers, `Back` returns cleanly, and
  zero-running dismisses and restores focus.

## ASCII UI preview

### UI-01: Desktop composer popover (Before vs. After)

```text
Current (inline tray replaces chip & shifts transcript upward):
  [Plan] [PR!]                         [Nav] [Graph]
  +------------------------------------------------+
  | Background activity               View all   x |
  | :: Task for PR #6251: rebase onto...       14s |
  +------------------------------------------------+
  [ Queue instructions to the agent...             ]

Proposed (floating popover anchored side="top" align="start" above chip):
           +--------------------------------------+
           | Background activity       View all ↗ |  <- fixed header (no ×)
           +--------------------------------------+
           | :: Task for PR #6251: re...  2m 14s ›|  <- scroll body (max-h-56)
           | :: [Monitor] CI check watch...  48s  |     hover reveals chevron
           | :: pnpm test:e2e (60s limit)    19s  |
           +--------------------------------------+
  [Plan] [PR!] [~ 3 background]        [Nav] [Graph] <- chip stays mounted
  [ Queue instructions to the agent...             ]    (active muted fill)
```

Structural requirements (AC-AGENTS-BACKGROUND-WORK-005.1, 005.2, 005.7, 005.8):
- Chip stays mounted at identical width across Resting / Hover / Open; clicking
  it toggles the popover without shifting the status row or transcript.
- Popover floats above the chip (`w-96`, clamped to `calc(100vw - 1rem)`),
  scrolls internally when tall, and dismisses on chip click, Escape, outside
  click, job activation, `View all`, or running count reaching zero.
- Desktop header omits `×`; row hover styling and spacing are illustrative and
  use `@kandev/ui/popover` and theme tokens.

### UI-02: Phone / coarse-pointer inset bottom drawer

```text
Resting phone composer:
  [Plan] [PR!] [~ 3 background]                      <- 44px touch hitbox
  [ Queue instructions to the agent...        (↑) ]

Tapped -> Inset bottom Drawer (chat dimmed behind):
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

Structural requirements (AC-AGENTS-BACKGROUND-WORK-005.1, 005.3, 005.4, 005.7,
005.8):
- Chip stays in the status row with a 44px hitbox; tapping opens the inset
  bottom `Drawer` instead of replacing the status row.
- Tapping a job row closes the summary drawer and opens full-height
  `BackgroundWorkMobileSurface`; `Back` reopens the summary drawer if the job is
  still running (or overview Active/History if it stopped), while `×` closes to
  chat.

## Tests

- `AC-AGENTS-BACKGROUND-WORK-005.1`, `005.5`, `005.7`, `005.8`:
  `apps/web/components/task/chat/background-work/background-work.test.tsx`
  covering chip toggle open/close in place, popover rendering with no desktop
  Close button, active chip styling, Escape/outside dismissal, Monitor badge,
  run-scoped elapsed time, session-scoped open state, and zero-running focus
  restoration.
- `AC-AGENTS-BACKGROUND-WORK-005.3`, `005.4`:
  `background-work.test.tsx` phone/coarse-pointer branch asserting inset drawer
  rendering, single-drawer transition to `InspectionDrawer`, `Back` return
  behavior, and `background-work-clear-window.test.tsx` clear/detail survival.
- `apps/web/components/task/chat/background-work/presentation.test.ts` for
  timeout-label and blank-title localization.

## E2E tests

- Chromium (`apps/web/e2e/tests/task/background-work-viewer.spec.ts`): chip
  stays visible and toggles popover open/closed with zero transcript/status-bar
  shift, running-only membership, Monitor label, `View all`, Escape dismissal,
  and Dockview tab opening (`005.1`–`005.3`, `005.7`, `005.8`).
- Chromium (`apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts`):
  narrow viewport containment and localization (`005.4`, `005.5`, `005.7`).
- Mobile Chrome (`apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts`):
  chip opens inset bottom drawer, 44px touch targets and viewport containment,
  draft preservation, transition to full-height detail and `Back` return,
  `View all`, and zero-running focus restoration (`005.1`–`005.5`, `005.7`,
  `005.8`).
- Chromium + Mobile Chrome (`claude-monitor-lifecycle.spec.ts`,
  `omp-background-work.spec.ts`, `opencode-background-work.spec.ts`,
  `mobile-opencode-background-work.spec.ts`,
  `background-work-process-end.spec.ts`,
  `mobile-background-work-process-end.spec.ts`): regression coverage for
  helpers interacting with the summary popover/drawer.

## Work orders

- [x] [Task 01: Toggleable background work popover and mobile drawer](task-01-toggleable-background-work-popover.md)

## Verification results

- Vitest (`background-work.test.tsx`, `presentation.test.ts`, `background-work-clear-window.test.tsx`, `chat-status-bar.test.tsx`): 4/4 files, 59/59 passed.
- Oxlint (`--deny-warnings` on all 9 touched frontend/E2E files): 0 warnings, 0 errors.
- Typecheck (`pnpm run typecheck`, including `rich-output:check` and `tsrs --noEmit --fast`): passed.
- Web build (`make build-web`): succeeded.
- Playwright E2E (Chromium): `background-work-viewer.spec.ts` + `background-work-narrow-toolbar.spec.ts` (13/13 passed); `claude-monitor-lifecycle.spec.ts` + `omp-background-work.spec.ts` (3/3 passed).
- Playwright E2E (Mobile Chrome): `mobile-background-work-viewer.spec.ts` (6/6 passed); `mobile-claude-monitor-lifecycle.spec.ts` + `mobile-omp-background-work.spec.ts` (2/2 passed).
- Live desktop (1280px), narrow (320px), and phone (390px) E2E captures visually inspected against `UI-01` and `UI-02`.

## Risks

- Portaled Radix `Popover` and Vaul `Drawer` render outside `chat-status-bar`;
  existing E2E assertions scoped under `chat-status-bar` must be updated to
  assert the chip stays in `chat-status-bar` while the portaled
  `background-work-summary-list` floats above it.
- Switching directly from the phone summary `Drawer` to full-height
  `InspectionDrawer` can leave a Vaul body lock or focus glitch if both drawers
  stay open concurrently; closing the summary drawer before/while mounting
  `InspectionDrawer` avoids stacked drawers.
- Clicking the chip to close an open Radix `Popover` must rely on native
  `PopoverTrigger` toggle (avoiding double-toggle from outside-pointer handlers).
