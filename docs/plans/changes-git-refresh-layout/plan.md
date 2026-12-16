---
created: 2026-12-16
status: completed
requirements:
  - REQ-UI-BOUNDED-CHANGES-001
system_design:
  - ../../specs/ui/system-design/bounded-changes-rendering.md
legacy_specs: []
---

# Fix Plan: Changes Panel Git Refresh Layout

## Overview

Stop the open Changes panel from forcing a full page layout on every git
status update while an agent edits files. Keep scroll anchoring, measurement,
and empty states unchanged.

## Root cause

Each `session.git.event` gives the Changes timeline a new rows array and
re-reads git membership (loading, then ready). Three reads ran inside the
WebSocket handler after React had changed the DOM, so each forced style and
layout for the whole page:

- `restoreTimelineAnchor` and `restorePresentationAnchor` in
  `apps/web/components/task/changes-timeline-viewport.tsx` called
  `virtualizer.getOffsetForIndex`, which reads `scrollElement.scrollHeight`,
  even when the anchor row had not moved.
- `recordTimelineAnchor` read `scrollElement.scrollTop` after every commit.
- After a corrective scroll write, the virtualizer's cached offset can remain
  stale until the next scroll event. A second row update in that interval could
  record a different anchor row and shift the viewport.
- `beforeLayoutKey` in `apps/web/components/task/changes-panel-body.tsx`
  included `gitStatus.membershipReady`, so every refresh re-ran the working
  tree's scroll-margin effect, which reads `getBoundingClientRect`.

## Technical approach

- Restore the anchor only when the anchor row's measured start differs from
  the current scroll offset. Track the element's actual offset during scroll
  events and after restoration writes, including browser clamping.
- Record the anchor using that tracked offset so a second update before the
  scroll event keeps the same visible row.
- Keep membership in the layout key only when nothing is listed, the only
  case where it changes what renders above the working tree.

## Scope

### Out of scope

- Chat transcript scroll measurement and other panels.
- Git status refresh frequency and backend events.

## Work orders

- [x] [Task 01: Read no layout on git refresh](task-01-no-layout-on-git-refresh.md)
