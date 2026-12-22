---
created: 2026-12-19
status: in_progress
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
  - REQ-UI-COMPACT-ACTIVITY-002
  - REQ-UI-COMPACT-ACTIVITY-003
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Implementation plan for compact chat activity

## Overview

Keep the latest explanation legible while tools run. First prove identity and grouping in isolation. Then integrate the projection and inspection behavior together so compact rows never ship with the old automatic expansion or competing scroll writes.

## Scope

Apply the [requirements](../../specs/ui/requirements/compact-chat-activity.md) to native task and Quick Chat on desktop and phone. Preserve existing permission, output, navigation and subagent contracts. Exclude backend work, new settings, permanent expansion history and coordinator chips.

## Decisions

Use one row per consecutive foreground run plus each independent job. Keep visible conversation boundaries. Explicit inspection pauses following when it creates a gap. Existing intentional navigation wins over late layout. Preserve disabled offsets on append. Do not copy the mockup's stray spinner beside a completed check.

## Technical approach

Use the [projection matrix and scroll ownership rules](../../specs/ui/system-design/compact-chat-activity.md). Extract the current groupActivityMessages logic as a pure helper with a compact native option, preserving existing consumers until integration. Wire useProcessedMessages, TurnGroupMessage and subagent and output disclosures to TranscriptInspectionContext and TranscriptReadingAnchorBoundary. Share the existing session and native scroll root across all detail levels. No new transport or schema.

## ASCII UI preview

UI-01. Task Chat or Quick Chat, desktop and phone. Current running group from the supplied screenshot, then proposed live, inspected and settled states. Covers AC-UI-COMPACT-ACTIVITY-001.1 through .5 and AC-UI-COMPACT-ACTIVITY-002.1 through .4 in the activity browser cases.

```text
Before
  I found two guides that mention the toolbar.
  v [7] kandev: edit_task_plan_kandev ...
    | Editing files
    | rg ... [multiple lines]
    | cwd: ...
    | > Output
    | ...

Live (first call -> seventh in the same slot)
  I found two guides that mention the toolbar.
  > [1] Searching toolbar references ...

  I found two guides that mention the toolbar.
  > [7] Updating task plan ...
  > [>] Running toolbar tests ...
  > [@] Docs reviewer / Reading quick-chat.md ...

Inspect one entry
  > [7] Updating task plan ...
  > [>] Running toolbar tests ...
  v [@] Docs reviewer / Reading quick-chat.md ...
    | > Read toolbar.md
    |   Reading quick-chat.md ...

Inspect a command
  v [3] Updating task plan ...
    | v Searched toolbar references
    |   rg -n toolbar docs/public
    |   cwd: /kdlbs-kandev
    |   > Output (1.9 KB)
    | > Read quick-chat.md
    | > Updating task plan ...
                          [Jump to latest]
  [Composer                              Send]

Waiting / recovery
  > [7] Waiting for approval
  Allow edits to quick-chat.md?  [Deny] [Allow]
  > [>] Toolbar tests failed
  v Output unavailable                 [Retry]

Settled
  > [8] Read 5 files, edited 2 files  34s  OK
  I updated both guides and the task plan.

Phone, inspecting with newer content below
  > [7] Updating task plan ...
  v [@] Docs reviewer ...
    | > Read toolbar.md
    | > Reading quick-chat.md ...
                 [Jump to latest]
  [Message                  Send]
```

Preserve the chevron, badge or icon, muted action, trailing grid spinner while running and independent hierarchy. Text, sample data and spacing illustrate states. Waiting, failure and retry are separate examples. The transcript scrolls above the fixed composer. Jump stays outside scrolling content. Reuse full-height phone Chat with safe areas, a 44px minimum tap target, truncated secondary labels and no sideways page scroll. Output may scroll within its bounds.

## Tests

Use the scenario IDs below as test titles or describe blocks under apps/web. Reuse existing cases when they cover these effects.

- AC-UI-COMPACT-ACTIVITY-001.1, .2 and .4 use hooks/chat-activity.test.ts (projection) and hooks/use-processed-messages.test.ts (boundaries).
- AC-UI-COMPACT-ACTIVITY-001.2 through .5 use components/task/chat/messages/turn-group-message.test.tsx and tool-subagent-message.test.tsx (live, parallel, attention). Use tool-execute-message.test.tsx for inspection and retry.
- AC-UI-COMPACT-ACTIVITY-002.1 through .4 use components/task/chat/use-chat-scroll-motion.test.tsx (interrupt), message-list-native-scroll.test.ts (reading) and message-list-native.test.tsx (restore). Exercise the write-only append guard and both native resize notification orders.

## E2E tests

Under apps/web/e2e/tests/chat use compact-activity.spec.ts on chromium and mobile-compact-activity.spec.ts on mobile-chrome. Share the same scenarios and reading-stability-helpers.ts. The [integrated scenario matrix](task-02-render-and-anchor.md#scenarios) maps each test to criteria, surfaces and proof. Include existing scroll, subagent, permission and shell suites in the managed runs.

## Work orders

- [x] [Task 01 · Project stable activity rows](task-01-project-activity.md)
- [ ] [Task 02 · Render compact activity and preserve reading position](task-02-render-and-anchor.md)
- [x] [Task 03 · Keep failures in expanded operation details](task-03-keep-failures-in-details.md)

## Verification results

Pending implementation. Run each order's Verification block from the repository root.

## Risks

A regroup on prepend can lose an open child. A queued resize can pull a reader to latest a frame after expansion. A duplicate nested approval can submit twice. Capture the transient frames, request counts and stable message IDs in the second order.
