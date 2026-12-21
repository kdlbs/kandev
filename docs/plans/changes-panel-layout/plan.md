---
created: 2026-12-20
status: implemented
requirements:
  - REQ-UI-CHANGES-ROOTS-001
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
legacy_specs: []
---

# Changes panel layout

## Overview

Correct the shared virtual timeline in one pass. UI owns this hierarchy
across local and provider data. The requested scrolling behavior replaces
the pinned heading in the original repository sections design. Users can
scroll back to the heading to identify a long group.

## Scope

Cover commit hover, heading movement and adjacent heading spacing.
Leave Git operations, selection, expansion defaults and toolbar layout intact.

## Technical approach

The screenshots show overlapping commits and touching collapsed bands.
A minimal Chromium layout with the same sizing rules grew from 24 to 26px
when a padded 14px icon entered a 16px line. After scrolling 45px a 28px
sticky band stayed at zero while the commit started at 11px.

- In commit-row.tsx reserve the action line height in CommitRow and prevent
  wrapping of relative time. Preserve subject truncation and touch controls.
- At narrow dock widths, place the commit identity on its own full-width line
  and reserve a second line for metadata and actions. Use the row's container
  width so a desktop workbench adapts when the Changes dock is resized.
- In changes-timeline-model.ts remove the repository sticky flag. In
  changes-timeline-viewport.tsx remove header retention and position headings
  like other virtual rows. Preserve focus retention and parent offsets.
- Collapsing skips children including the final history gap. Apply measured
  padding only between consecutive repository rows using paddingBlockEndPx.
  Include it in estimateChangesTimelineRowSize in changes-timeline-working-tree.tsx.

## ASCII UI preview

### UI-01 Changes in the task workbench

```text
Before scrolling defect     Desktop after scrolling     Narrow desktop dock
[v repo A over commit]        abc123 Fix... 5d [open]      abc1234 Investigate...
[> repo B]                  [> repo B]                      +1 -0 [open][edit][revert][reset]
[> repo C]                  [> repo C]

Phone Changes
abc123 Fix... [open]
+8 -2
[> repo B]
[> repo C]
```

The toolbar stays outside the scrolling list. Heading A has left the view.
The hover line replaces stats with time and eligible actions without moving B.
The narrow dock keeps the identity on one line and reserves its metadata/action
line before hover or keyboard focus. Labels and spacing are illustrative. Check
scrolling, hover and separation against criteria 5 through 7 in the rendered
journeys below. Phone keeps
the full-height MobileChangesPanel for deep lists, one safe-area-aware
scroll region and 44px targets for expanding and opening commits.

## Tests

Add changes-timeline-repository-spacing.test.ts with “spaces only consecutive
repository headings” for AC-UI-CHANGES-ROOTS-001.7. Browser geometry owns the
other assertions.

## E2E tests

Extend exerciseRepositoryChanges in apps/web/e2e/tests/git/changes-panel-roots.ts
and add narrow-dock geometry checks in
apps/web/e2e/tests/git/changes-panel-narrow-dock.ts.
Run git/changes-panel-multi-repo-indent.spec.ts in chromium for AC-UI-CHANGES-ROOTS-001.5, AC-UI-CHANGES-ROOTS-001.6, AC-UI-CHANGES-ROOTS-001.7
and task/mobile-changes-panel.spec.ts in mobile-chrome for AC-UI-CHANGES-ROOTS-001.5 and AC-UI-CHANGES-ROOTS-001.7.

## Work orders

- [x] [Task 01 – Stabilize timeline layout](task-01-layout.md)

## Verification results

The current-base desktop Chromium run passed five focused navigation, fork-target, and PR-only provider cases; the mobile Chrome fork-target run passed both cases after integrating main at `d4b5cbd0dc40d7a0743fee77a269d69a62885b32`. Delivery CI also exposed a stale bubblewrap denial-message assertion in an unchanged container E2E test. The test-only wording correction passed the managed container spec locally with retries disabled. It does not change product behavior or the Changes panel contract; current-head hosted checks and review are evaluated from the live PR state.

## Risks

A focused row retained beyond the visible range can mask positioning errors.
Check both directions with keyboard focus and a pointer outside the list.
