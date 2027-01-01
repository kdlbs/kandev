---
created: 2026-12-29
status: implemented
requirements:
  - REQ-COSTS-STEP-USAGE-003
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
legacy_specs: []
---

# Keep the Usage header opaque while scrolling

## Problem

Scrolled Usage content shows above the pinned tab header in the desktop
popover, and beside it where rows are wider than the header.

## Root cause

The popover is the scroll container and has `p-3`. The `sticky top-0` header in
`usage-tabs.tsx` sticks at the inner edge of that padding, which leaves a 12px
uncovered strip above it. The header is also only as wide as the padded content,
while step rows extend 6px past it with `-mx-1.5`. The phone drawer body has no
top padding, so it has only the side effect.

A standalone Chromium page with the same box model showed a 12px gap with rows
visible above and beside the header, and neither after the padding moved into
the header.

## Work

- [x] [Task 01: Cover the popover edges with the header](task-01-pinned-header.md)

## References

- [Requirements](../../specs/costs/requirements/workflow-step-usage.md):
  AC-COSTS-STEP-USAGE-003.1, AC-COSTS-STEP-USAGE-003.7
- [System design](../../specs/costs/system-design/workflow-step-usage.md)

## ASCII UI preview

UI-01: Usage popover, Workflow tab, scrolled.

```text
Before                              After
+-------------------------------+   +-------------------------------+
|  [$2.12] [27h] [551M] [51]    |   | Conversation WORKFLOW     [x] |  fixed
| Conversation WORKFLOW     [x] |   | Cost by step       3 sessions |  scrolls
| Cost by step       3 sessions |   | # Analysis      100%   $2.12  |
+-------------------------------+   +-------------------------------+
```

The phone drawer keeps its layout. Its header background reaches both edges of
the drawer body.

## Verification

A browser check in each of the desktop popover and phone drawer. Exact commands
are in the work order.

## Risks

The header's margins must match the padding of its two containers.
