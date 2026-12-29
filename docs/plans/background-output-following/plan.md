---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-OUTPUT-001
system_design:
  - ../../specs/agents/system-design/background-work-output-view.md
legacy_specs: []
---


# Implementation Plan: Background output following

## Overview

Fix [issue 6439](https://github.com/kdlbs/kandev/issues/6439): show the newest
job output after returning to its tab. One work order changes the desktop view.

## Root cause

`useOutputFollowing` in `background-work-panel.tsx` calls `scrollIntoView` only
when the displayed text or auto-scroll changes. Dockview keeps inactive panels
mounted (`defaultRenderer="always"`) without a size, so that call has no effect
while the tab is hidden. Nothing scrolls again when it is shown. A finished job
writes no more output, so it stays behind.

The scroll is also smooth, so steady output keeps moving the target ahead of it.

The issue's two tests fail on `f05cdd1e91`: the scroll is smooth, and no scroll
follows when the panel gets its size back. The reporter measured 1,600 px behind
after returning and up to 152 px behind while visible.

## Scope

### In scope

- Instant following, and one catch-up scroll when missed output becomes visible.
- Removing the cancel-on-pause code that only served the smooth scroll.

### Out of scope

- The phone drawer, output retention and transport.
- Pausing automatically when the user scrolls.
- Publication is deferred to the assigned PR step.

## Technical approach

Move `useOutputFollowing` to `use-output-following.ts` and change it as described
in the [system design](../../specs/agents/system-design/background-work-output-view.md#following-output).

The issue's patch has the right direction. This plan changes three points:

| Point | Issue patch | This plan |
|---|---|---|
| Return without new output | Jumps to the end and loses the reading position | Keeps the position |
| Existing browser test | `pauseDuringSmoothScroll` needs a running animation and would fail | Replaced |
| `background-work-panel.tsx` (590 lines, limit 600) | Grows past the limit | Shrinks to about 566 |

A prototype of this plan passed the component folder's tests, including the
issue's cases and a return without new output. It was reverted. No browser test
has run with it.

## ASCII UI preview

UI-01: Desktop job tab after returning from chat, auto-scroll on, job finished
(AC-AGENTS-BACKGROUND-OUTPUT-001.2).

```text
Before                             After
+-----------------------------+    +-----------------------------+
| Search | Auto-scroll: on |  |    | Search | Auto-scroll: on |  |
|-----------------------------|    |-----------------------------|
| line 0101                   |    | line 0199                   |
| line 0102  <- old position  |    | line 0200  <- newest line   |
+-----------------------------+    +-----------------------------+
```

The toolbar is fixed and the output scrolls. No control changes. The phone
drawer is unchanged.

## Tests

| Criterion | Evidence in `background-work-clear-window.test.tsx` |
|---|---|
| 001.1 | `jumps to new output instead of animating` |
| 001.2, 001.3 | `catches up when the hidden panel is shown again, unless auto-scroll is off`, extended with a return without new output |

## E2E tests

`background-work-viewer.spec.ts`, `chromium` project: a new case
`shows the newest job output after returning to its tab`, and the updated
`keeps paused job output in place while the window rolls`.

## Work orders

- [x] [Task 01: Follow output across tab switches](task-01-follow-output.md)

## Verification results

- The background-work component suite passed, including the new instant-follow
  and hidden-panel catch-up cases.
- The `chromium` cases for the new tab-return behavior and the updated paused
  output regression passed.
- Localization checks, typecheck, lint and documentation validation passed.

## Risks

- jsdom reports no height, so component tests must set it explicitly. The browser
  case is the real proof.
