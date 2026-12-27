---
created: 2026-12-24
status: implemented
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Chat command headers

## Overview

One work order covers the shared foreground header. Reproduce the offset
and seconds-only label, correct both at the rendering boundary, then
verify the same disclosure through completion on desktop and phone.

## Scope

UI owns [compact activity](../../specs/ui/requirements/compact-chat-activity.md)
across both chats. Include single and grouped foreground operations.
Exclude grouping rules, command output, background jobs and footer timers.

## Technical approach

In `apps/web/components/task/chat/messages/turn-group-message.tsx` remove
the upward translation on TurnGroupHeader's ActivityIcon. Supply the
existing task duration translations to durationSuffix and reuse
formatPromptDuration from `apps/web/lib/turn-duration.ts` after rounding.
No shared CSS, timestamp source or schema changes.

## ASCII UI preview

### UI-01: Task Chat and Quick Chat activity

Before, the leading symbol sits high and the summary shows 1737s.
After, the scrolling transcript keeps each header on one centered line.

```text
[>_]  1  ::  Running command  cd
  >   1  ::  Running command  cd
  v   1  ::  Running command  cd
[>_]  Ran 2 commands . 28m 57s
  >   Ran 2 commands . 1h 1m 1s
```

Rows illustrate alternate states. Desktop swaps the terminal for a right
chevron on hover or focus. Phone shows the right chevron at rest and
keeps the existing 44px minimum tap target. Opening shows the down
chevron and inline history on both. Symbols, spacing and English units
are illustrative. Preserve the middle dot and spinner. Verify centering
and elapsed time in the browser for AC-UI-COMPACT-ACTIVITY-004.4 and
AC-UI-COMPACT-ACTIVITY-004.5.

## Tests

AC-UI-COMPACT-ACTIVITY-004.5 uses the invalid-date recovery case and a
table of settled spans in turn-group-message.test.tsx. Retain the existing
turn-duration.test.ts formatter coverage.

## E2E tests

For both criteria extend activityCases in compact-activity-helpers.ts
through compact-activity.spec.ts (chromium) and mobile-compact-activity.spec.ts
(mobile-chrome). Measure the painted icon and inspect the settled text.

## Work orders

- [x] [Task 01: Align and format activity headers](task-01-headers.md)

## Verification results

All 38 focused Vitest checks and seven compact activity tests in each browser project passed. The visible icon center offset fell from two CSS pixels to zero. Changed-file lint, web typecheck and formatting passed. See the work order for evidence.

## Risks

Hidden icons share the slot during transitions. A check on the parent
alone could pass while the visible glyph remains displaced.
