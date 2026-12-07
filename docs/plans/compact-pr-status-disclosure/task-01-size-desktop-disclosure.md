---
id: "01-size-desktop-disclosure"
title: "Size the desktop disclosure at opening"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.1
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.4
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.6
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.7
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.8
system_design:
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
---

# Task 01. Size the desktop disclosure at opening

## Summary

Choose a desktop PR hover's height from its initial content. Hold the size
while status updates arrive, with Open PR above the scrolling details.

## In scope

- A GitHub-specific desktop sizing path shared by chat and topbar, with or
  without a PR selector.
- Browser verification of a compact cached opening, delayed loading,
  Automation expansion, and reopening with more content.

## Out of scope

- Shared provider primitives, status fetch timing, and mobile drawer redesign.

## Acceptance

1. A sparse cached opening fits its initial rows with the footer directly
   below them. Dense cached content uses the available height up to the
   current cap and scrolls inside the status body.
2. The frame and Open PR target are stable within one CSS pixel after the
   opening motion. This includes delayed status, refresh, PR selection, and
   Automation expansion. The link still responds at its original coordinates.
3. The touch drawer retains a stable header and footer, an internal details
   scroller, and a 44px minimum Open PR target at the phone viewport.

## UI preview

| View | Order and interaction |
| --- | --- |
| UI-01 Desktop topbar or chat status chip | Optional PR tabs, fixed PR identity and Open PR, then checks and reviews with collapsed Automation. The fixed footer follows sparse details or sits at the bottom of a capped scrolling body. |
| UI-02 Phone and coarse pointer | Tap the PR chip. The drawer places Close and Open PR above the scrolling status body, with the refresh footer above the bottom safe area. |

See [the full preview](plan.md#ui-preview) for the loading and dense examples.
UI-01 maps to AC 001.1, 001.4, 001.7, and 001.8. UI-02 maps to AC 001.4 and
001.6.

## Implementation sequence

1. Extend `pr-status-popover-stability.spec.ts`. Use its held feedback route to
   measure the compact opening, release a long workflow list, scroll, and
   click the original link position. Dismiss and reopen in a roomy viewport
   with the cached results for the larger view. Add a sparse cached case that
   compares the footer with the last detail row and expands Automation inside
   the body. Under reduced motion, check the first visible frame for a flash
   of the fallback size. Keep the existing opening-motion checks.
2. Share sizing only among the desktop GitHub `PopoverContent` call sites.
   Measure the initial details and chrome in the mounted portal, then apply
   the height before the first visible frame. Use the existing viewport caps
   and preserve the header, scroll body, and footer layout. Check that the
   sizing treats a loaded empty checks list as available feedback.
3. Run the exact checks below and review the rendered compact and capped
   frames. The criteria and opening-height section are now part of the
   current specifications.

## Verification

Each command starts from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/github e2e/tests/pr/pr-status-popover-stability.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium e2e/tests/pr/pr-status-popover-stability.spec.ts e2e/tests/pr/pr-topbar-popover.spec.ts e2e/tests/pr/pr-multi-popover.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome e2e/tests/pr/mobile-pr-ci-chip.spec.ts -- --retries=0)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/github/pr-ci-popover.tsx`
- `apps/web/components/github/pr-status-chip.tsx`
- `apps/web/components/github/pr-topbar-button.tsx`
- `apps/web/components/github/multi-pr-ci-popover.tsx`
- `apps/web/e2e/tests/pr/pr-status-popover-stability.spec.ts`

## Dependencies

The current GitHub PR status disclosure and Playwright fixtures.

## Risks

- Measuring the flex-filling scroll body includes the very space this change
  removes. Use its intrinsic child content and account for selector height.
- Radix placement depends on height for chat popovers. Check the first
  visible placement with reduced motion and keep later data out of sizing.

## Parallelism

Sequential.

## Inputs

- [Acceptance criteria](../../specs/integrations/requirements/github-pr-status-disclosure.md#acceptance-criteria)
- [Desktop height at opening](../../specs/integrations/system-design/github-pr-status-disclosure.md#desktop-height-at-opening)
- [Existing stability tests](../../../apps/web/e2e/tests/pr/pr-status-popover-stability.spec.ts)

## Results

Completed on 2026-12-07.

- Added a shared desktop opening-height wrapper around the four GitHub
  `PopoverContent` call sites. It measures the untransformed content once
  before the first visible frame, pins that height for the opening, and sizes
  again on the next open. Radix's floating-ui ref churn is ignored so updates
  do not remeasure the pinned frame.
- Cold openings reserve 9rem for the details region only while selecting the
  opening height. A loaded empty checks list counts as available feedback and
  releases the reserve. The scroll body itself stays shrinkable, so short
  drawers and a cold tab selected inside a sparse pinned frame cannot push the
  footer out of view.
- Cached sparse openings fit their rows with the footer after the standard
  section gap. Dense cached openings use the 28rem, dynamic viewport, and
  Radix available-height caps and scroll inside the existing body.
- Extended `pr-status-popover-stability.spec.ts` with a compact cold opening
  that reopens at the cached cap, first-frame height recording under reduced
  motion, a sparse opening that checks the footer gap and expands Automation
  inside the fixed frame, and a cold tab selected inside a sparse pinned card.
  Extended the mobile drawer case with footer containment at 320x240 while
  feedback is still held. Added a component probe that changes the mocked
  natural height after opening and proves the original height stays pinned.
- Verification: targeted Oxlint passed without warnings; `pnpm run typecheck`
  passed; 829 Vitest tests across 86 GitHub component files passed; 25 desktop
  Chromium tests passed; 11 mobile Chromium tests passed; specification
  validation, specification lint, and `git diff --check` passed.
