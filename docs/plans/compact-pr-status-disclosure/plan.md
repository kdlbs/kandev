---
created: 2026-12-06
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
legacy_specs: []
---

# Compact PR status disclosure plan

## Overview

Give sparse desktop PR hovers a shorter card while keeping Open PR at a
fixed position through the opening. Integrations owns this change because
it governs the detailed GitHub status and actions for a selected PR.

Both examples in the request use the same fixed height. The chat card opens
above its trigger, so changing its height during loading can move its header
and Open PR link. `PR_CI_DESKTOP_POPOVER_CLASS` reserves 28rem even when the
only details are a passing check rollup, a review row, and Automation.

## Scope

### In scope

- Desktop chat and topbar disclosures with one or several GitHub PRs.
- Opening height for available status and first loading, plus internal scrolling
  when the detail grows during the same opening.
- Rendered regression checks for the existing touch drawer and desktop actions.

### Out of scope

- Informational sidebar summaries, provider requests and policies, and hover timing.
- Touch drawer redesign, GitLab and plugin providers, and automation settings.

## Technical approach

Apply the [opening-height design](../../specs/integrations/system-design/github-pr-status-disclosure.md#desktop-height-at-opening)
to all four desktop uses of the fixed-height class. Measure the contents that
already render, then hold the measured height under the existing caps. This
lets the opening respond to the actual visible rows and localized text, which
can occupy different heights with the same number of checks.

Use a compact loading budget when feedback is still unavailable. If many
details arrive after opening, the existing scroll region gives access to
them. The next opening uses the available details to select a new height.
Automation starts collapsed, with the existing enabled count and disclosure.

The public [sessions and review guide](../../public/sessions-and-review.md)
already describes the fixed Open PR action and scrolling details. The current
copy and documented actions cover the sizing.

## UI preview

### UI-01 Desktop topbar or chat status chip

| Region | Sparse status available at opening | Dense status available at opening |
| --- | --- | --- |
| Fixed header | PR title, author, Open PR | PR title, author, Open PR |
| Details | All checks passed, awaiting review, collapsed Automation | Workflow notice, checks and failures, review, comments, merge status, and Automation inside one scroller |
| Fixed footer | Refresh status directly below the last detail | Refresh status at the bottom of the capped card |

On a cold open, use the same header and footer with loading rows in a compact
body. Loaded rows take their place inside that body. When there are multiple
PRs, the tab selector precedes the header. Region order and scroll ownership
apply to both opening heights. Contents in the example are illustrative.
See AC 001.1 and 001.7 through 001.8.

### UI-02 Phone and coarse pointer

Tap the existing status chip to open the touch drawer. Use the shipped
`PRStatusChipDrawer` and `PRStatusChipMultiDrawer` composition for temporary
status inspection. See AC 001.4 and 001.6.

| Region | Content and interaction |
| --- | --- |
| Fixed header | Close, PR title and author, and Open PR with a 44px minimum touch target. Linked PR tabs sit above the PR identity when present. |
| Details | The same checks, review, comments, and Automation in the drawer's internal status scroller. The selector scrolls within its separate bound when needed. |
| Fixed footer | Refresh status above the bottom safe area. The existing dynamic viewport limits apply to the drawer. |

Both views use the same status, refresh, and action handlers. The phone
drawer keeps the full-height fallback on short viewports.

## Tests

The regression concerns rendered geometry. The existing component cases
cover the content, footer, and actions. Use the browser to prove sizing and
reachability with the current fixtures.

## E2E tests

- `pr-status-popover-stability.spec.ts` in Chromium covers AC 001.1 through
  001.5, 001.7, and 001.8. Extend its delayed-feedback cases to demonstrate a
  stable compact opening and a larger opening when dense details are cached
  and the viewport has room.
  Add a sparse cached case for the gap above the footer and manual Automation
  expansion. Wait for the underlying response before opening from cache.
- `pr-topbar-popover.spec.ts` and `pr-multi-popover.spec.ts` in Chromium cover
  auth recovery, viewport bounds, pointer transfer, and tab interactions.
- `mobile-pr-ci-chip.spec.ts` in mobile Chromium covers AC 001.4 and 001.6.
  Its existing cases measure drawer stability, safe-area containment, touch
  target size, and the details scroll region.

## Work orders

- [x] [Task 01. Size the desktop disclosure at opening](task-01-size-desktop-disclosure.md)

## Verification results

Design validation on 2026-12-06:

- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed. The PR documentation preflight resolved the
  requirements and design references for the component change.

Implementation completed on 2026-12-07:

- Targeted Oxlint passed without warnings.
- `pnpm run typecheck` passed.
- The GitHub component Vitest suites passed: 829 tests across 86 files,
  including the new opening-height pinning probe.
- Desktop Chromium E2E passed: 25 tests across the stability, topbar, and
  multi-PR suites. The stability suite includes the existing five opening
  cases and three compact/cached cases, including a cold tab selected inside
  a sparse desktop card.
- Mobile Chromium E2E passed: 11 tests in the existing touch drawer suite,
  including footer containment at 320x240 while feedback is still held.
- Specification validation, specification lint, and `git diff --check` passed.

## Risks

- A cold opening with many late checks needs scrolling until the next opening.
- Sizing must finish before the first visible frame. A paint at the fallback
  height could move the click target when the chat card opens above its trigger.
