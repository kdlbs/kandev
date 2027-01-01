---
id: "03-pinned-merge-action"
title: "Pinned merge action in PR disclosure"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.1
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.4
  - AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.6
system_design:
  - ../../specs/integrations/system-design/github-pr-status-disclosure.md
---

# Task 03: Pinned merge action in PR disclosure

## Acceptance

- `PRCIPopover` (`apps/web/components/github/pr-ci-popover.tsx`) renders
  `PRMergeButton` in a `shrink-0` row between the scroll body and the footer.
  It is not inside `pr-popover-scroll-body`. The row renders nothing when the
  button returns null.
- When the merge action appears during an opening, the outer frame and Open PR
  position do not move (`AC-INTEGRATIONS-GITHUB-PR-DISCLOSURE-001.1`). The
  details body shrinks and stays scrollable.
- The desktop opening-height measurement includes the action row.
- The phone drawer shows the same fixed row with a 44px target.
- No new copy or i18n keys.

```text
| Automation        None enabled    v  |   <- scroll body ends
|--------------------------------------|
| [======= Squash and merge =======]   |   <- fixed action row
|                updated just now      |   <- fixed footer
```

## Regression test (fails before the fix)

Extend `e2e/tests/pr/pr-status-popover-stability.spec.ts`: open the disclosure
with checks red, then publish a green, clean `github.task_pr.updated`. Assert
that the merge button's bounding box lies fully inside the popover and outside
the scroll body, and that the Open PR box did not move. Add the phone variant in
`e2e/tests/pr/mobile-pr-ci-chip.spec.ts`.

## Verification

```bash
cd apps && pnpm --filter @kandev/web exec playwright test e2e/tests/pr/pr-status-popover-stability.spec.ts e2e/tests/pr/mobile-pr-ci-chip.spec.ts
cd apps/web && pnpm run typecheck && pnpm run lint
```

## Completion report

- Layout: `PRMergeButton` now renders in a `shrink-0` action row between the
  scroll body and the refresh footer. The row is `empty:hidden`, so it adds no
  gap when the button returns null, and the desktop opening measurement covers
  it because it measures the whole frame.
- Behavior: the frame and Open PR position stay fixed when the action appears,
  and the details body shrinks and remains the only scroll region. The compact
  action and alternative method buttons get a 44px coarse-pointer target.
- Tests: passed — desktop `pr-status-popover-stability.spec.ts` (9 tests,
  including the new appearing-merge-action case) and mobile
  `mobile-pr-ci-chip.spec.ts` (12 tests, including the phone fixed-row case).
- Typecheck and lint: passed.
- No copy or i18n changes.

## Files likely touched

- `apps/web/components/github/pr-ci-popover.tsx`
- The opening-height measurement helper it uses, if the action row is not
  inside the measured frame.
- The two E2E specs above.

## Dependencies

None.
