---
id: "02-progress-rings"
title: "Combine CI progress and status symbols"
status: done
wave: 2
depends_on:
  - "01-workflow-status"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.2
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.10
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.16
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.23
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.24
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.25
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
---

# Combine CI progress and status symbols

## Summary

Make running checks easy to see in the task list and top bar. Preserve
button height and leave enough space for the label and adjacent controls.

## In scope

- Extend the event and rebuild fixtures and web classification tests first.
  Derive progress for the selected conflict or workflow from its own open
  PR and head. Project `corner_has_progress` through the compact summary,
  preserve explicit clears and use the same winner for accessible details.
- Restore the previous open spinner. Center one stationary symbol inside
  the combined arc. Keep motion-safe rotation, static reduced motion and
  theme contrast. Use existing status translations and retain lower-priority
  conditions in the disclosure.
- Extend `expectPRCornerGeometry`, `expectTopbarPRCornerGeometry`,
  `expectCenteredPRCross` and `expectPRProgressRing` for the open arc
  and stationary symbols. Verify a long title in a narrow sidebar.

## Out of scope

Workflow state changes, provider behavior, other corner symbol sizes,
the inline composer mark and global toolbar sizing.

## Acceptance

1. The 8px standalone spinner becomes a 12px arc around one centered
   symbol only for concurrent conditions on the same PR and head. The
   14px and 16px base glyphs retain their widths. Compact and full views
   agree after reload, individual clears and changes in priority.
2. The halo fits inside all clipping ancestors and clears each button edge
   and label by at least 2px in single and multiple PR top bars, without
   overlapping the arrow, task count, title or automation indicators.
3. Phone and desktop transitions preserve meaning across light, dark,
   animated and reduced-motion views. The drawer still opens by tapping
   the existing control and returns focus on dismissal.

## ASCII UI preview

[UI-02. Running checks](plan.md#ascii-ui-preview), bubble 001.22–25.

```text
Before            PR o        PR (x)     6px closed ring
Sidebar           PR C        PR (X)     PR (!)     PR (lock)
Top bar         [ PR C  #5830 ]    [ PR (!)  2 PRs  v ]
Phone picker      PR (lock) -> existing drawer -> Running + awaiting approval
```

C is the earlier 8px open amber spinner. Parentheses represent a 12px
open arc around one fixed symbol in the same upper-right corner. Use a
red triangle for conflicts, a red cross for failure, an amber lock for
approval and an amber triangle for other workflow attention. Only the
arc rotates. Keep all other reasons in the existing disclosure. Preserve
button height, touch targets, scrolling and focus return. Spacing is
illustrative. Covers bubble 001.22–25 in the desktop and phone cases.

## Verification

Cover running plus conflict, approval, failure and generic attention.
Add a concurrent conflict and approval, then clear the conflict to expose
the lock. Finish CI to leave the static lock. Reverse the order to leave
progress alone. Check unrelated active siblings and wrong-head updates,
the multi-PR trigger, reload before hover and phone picker. Check the nonrotating halo bounds and computed ring width.
Inspect rendered screenshots for clipping and occluded branch strokes.
Record measured clearances for both top-bar states and both glyph sizes.

```bash
go test -C apps/backend -trimpath ./internal/task/statussummary -run 'CIState|WorkflowApproval|PullRequestAggregateState|Display'
pnpm --dir apps/web exec vitest run --retry=0 lib/task-pr-info.test.ts components/github/pr-ci-state.test.ts components/github/pr-topbar-button.ci-state.test.tsx components/github/pr-task-icon.compact-ci.test.tsx components/github/pr-task-workflow-projection.test.ts components/github/pr-task-status-summary.test.ts components/github/pr-status-glyph.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx components/github/pr-status-chip.ci-state.test.tsx
pnpm --dir apps/web e2e:run --host --project chromium tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-multi-popover.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts -- --retries=0
git diff --check
```

## Files likely touched

Under `apps/backend/internal/task/statussummary/`, update `model.go`,
`projector_pr.go` and `projector_ci_state_test.go`. Under `apps/web/`,
update `lib/task-pr-info.ts`, `lib/types/task-status-summary.ts`,
`components/github/pr-ci-state.ts`, `components/github/pr-task-workflow-projection.ts`,
`components/github/pr-task-icon.tsx` and the associated tests. Thread the
selected activity through all shared glyph consumers including
`components/task/task-subtask-row.tsx` and `components/task/task-contribution-icons.tsx`.
For layout change `components/github/pr-status-glyph.tsx`,
`components/github/pr-topbar-button.tsx`, `components/github/pr-task-icon-disclosure.tsx`,
`e2e/helpers/pr-badge-geometry.ts` and the Playwright files above.

## Dependencies

Run sequentially after 01-workflow-status with workspace dependencies installed.

## Inputs and risks

Use the CI bubble design sections on shared presentation and phone composition.
The 7px combined halo overhang needs a 9px label gap. Adjust GitHub
leading spacing locally. A spinning square's bounding box changes with
rotation even when its visible circle does not.

## Results

Completed on 2026-12-13.

- Added the optional `corner_has_progress` compact field. It comes from the
  selected conflict representative's own current-head activity, or from the
  chosen failed, approval, or attention CI PR; it never borrows a sibling's
  progress and never treats workflow attention alone as running checks.
- `PRStatusGlyph` restores the 8px open spinner for progress alone and uses a
  12px open arc around a stationary 7px center symbol for combined states.
  Only the arc rotates; reduced motion keeps it static and open.
- Compact, hydrated, reloaded, top-bar, picker, subtask, chip, and draft
  consumers share the winner. Top-bar and row spacing reserve the halo
  overhang; the base 14px and 16px glyph sizes are unchanged.
- The rendered geometry helper now distinguishes static, progress-only, and
  combined badges, measures the rotating ring by computed size, and checks the
  combined halo against the PR glyph's right branch plus stroke. The combined
  placement sits 5px beyond the top-bar glyph and 6px beyond the task glyph,
  with matching 14px top-bar and 15px row/chip gaps.

Verification passed: focused Go event/rebuild tests; 298 affected Vitest tests;
20 Chromium tests including the multi-PR count and arrow clearance; 9
mobile-chrome tests including combined approval progress and drawer
explanations; typecheck, lint, and `git diff --check`.
