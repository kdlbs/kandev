---
id: "01-compact-count"
title: "Fit the count into the task glyph"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.23
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.24
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.25
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.26
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.27
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
---

# Task 01: Fit the count into the task glyph

## Scope and acceptance

In apps/web/components/github/ extend pr-task-icon.ci-bubble.test.tsx
with "keeps the multi-PR count inside the task glyph". First demonstrate
that the count currently sits outside it. In pr-task-icon-disclosure.tsx
remove the trailing count and gap and forward displayCount through
pr-status-glyph.tsx to pr-status-corner.tsx. Reuse its two marker decisions.
Check pr-task-icon.tsx and pr-task-icon-aria.ts for exact totals before
and after hydration. Reuse existing localized plural labels. Leave the
top bar, provider data and interaction handlers unchanged.

## ASCII UI preview

[Compact task row, desktop and phone](plan.md#ascii-ui-preview), AC .26 and .27

```text
Idle     [PR 2]
Running  [PR *]
         [   2]
```

## Verification

Extend the desktop and phone specs below. For .26 and .27 compare the
trigger box at counts 1, 2 and 10 before and after hydration. Expect 21px,
a stationary branch and timestamp, and no content overflow. Verify the
digit aligns with the spinner and clears its halo. For .23 through .25
combine progress with conflict and automation dots. Check no overlap,
both marks remain visible, and hover, focus and phone tap expose the
full count without navigating. Check the existing top-bar label separately.

```bash
(cd apps/web && pnpm exec vitest run --retry=0 components/github/pr-task-icon.ci-bubble.test.tsx components/github/pr-status-glyph.test.tsx components/github/pr-task-icon.compact-ci.test.tsx)
(cd apps/web && pnpm e2e:run --host --project chromium tests/pr/pr-ci-bubble.spec.ts tests/pr/pr-multi-popover.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts -- --retries=0)
```

## Results

The compact projection failed to expose two and ten PRs before the change.
After the change, 96 component tests, 20 Chromium tests and five mobile
Chrome tests passed. Desktop coverage measured 21px at counts 1, 2 and 10
and checked alignment with the spinner. Phone coverage measured 21px at
count 2 and verified the drawer title after tapping. The full suites reused
the managed build from the targeted desktop run. Web type checking, changed
file lint and both specification checks passed.
