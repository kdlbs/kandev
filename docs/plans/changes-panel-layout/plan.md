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

Cover commit hover, full-width heading alignment, movement and adjacent heading spacing.
Leave Git operations, selection, expansion defaults and toolbar layout intact.

## Decisions

On 2026-12-21 the user selected option A for AC-UI-CHANGES-ROOTS-001.5.
Replace inset rounded headings with full-width bands directly below the toolbar.
Vertically center labels, chevrons, PR numbers and icons. Preserve the file
tree width. Recheck the scroll and gap scenarios on desktop and phone, then
repeat the hover, narrow-dock, provider-commit and row-identity checks.

The superseded capture reviews and hashes remain in revision 62839e96
and in `/root/.cache/kdev-control/runs/changes-panel-layout/header-a/final/prior.md`
(SHA-256 `8ca1f916a8b57d50e5c4e6bbd33a5e7ad6d2f0cfc5297d9435a01b18dbbc324a`).

The full option A captures and hashes remain in revision eec3264b31
and in `/root/.cache/kdev-control/runs/changes-panel-layout/ci-eec3/prior.md`
(SHA-256 `0566d67890ad8f1012b210cd3ed76c82dbfec6444e338cbeb6d4c1e9950d754d`).

## Technical approach

Keep the desktop top gutter outside the scroll owner for ungrouped history.
Omit it when the timeline has repository headings. Use the timeline's grouping
state so scrolling a virtual heading out of view cannot change the gutter.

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

E2E shard 12 failed on eec3264b31 because ungrouped history started 10px below the viewport. The same test failed locally before the fix and passed afterward through refresh, resize and reopening. With retries disabled, all 11 Chromium and four emulated phone tests passed, including both cases that passed on retry in CI. All 45 focused unit tests passed.

Option A passed eight desktop Chromium checks and four emulated mobile Chrome checks with simulated PR data. The original 10px desktop inset failed the new check. The final header meets the panel edges and the measured controls share a centerline. All 45 focused unit tests passed.

The current-base desktop Chromium run passed five focused navigation, fork-target, and PR-only provider cases; the mobile Chrome fork-target run passed both cases after integrating main at `d4b5cbd0dc40d7a0743fee77a269d69a62885b32`. Delivery CI also exposed a stale bubblewrap denial-message assertion in an unchanged container E2E test. The test-only wording correction passed the managed container spec locally with retries disabled. It does not change product behavior or the Changes panel contract; current-head hosted checks and review are evaluated from the live PR state.

## Risks

A focused row retained beyond the visible range can mask positioning errors.
Check both directions with keyboard focus and a pointer outside the list.
