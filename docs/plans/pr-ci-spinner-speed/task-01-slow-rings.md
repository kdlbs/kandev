---
id: "01-slow-rings"
title: "Slow the shared CI progress rings"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22
---

# Slow the shared CI progress rings

## Summary

Reduce rotation speed by about 28% on desktop and phone.

## In scope

Set a local 1.39s animation duration and cover it in the existing browser checks.

## Out of scope

Other loaders, CI polling, badge geometry and state selection.

## Acceptance

1. Amber and red progress rings rotate linearly every 1.39 seconds with motion enabled (.22).
2. Reduced motion keeps the open ring stationary. Adjacent icons stay still (.22).

## ASCII UI preview

### UI-01 Desktop and phone PR status

```text
[PR o]  Running           amber
[PR o]  Failed + running  red
```

The open arc at the upper right completes one turn every 1.39 seconds. With reduced motion it stays still. Labels describe existing states. Geometry and colors stay fixed under AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.22.

## Verification

Add a computed duration assertion to the animated branch of `expectPRProgressRing`. Confirm it fails at 1s before changing the component. Exercise both motion preferences on desktop and phone.

```sh
(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-status-glyph.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/pr/pr-ci-bubble.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts)
```

## Files changed

- `apps/web/components/github/pr-status-corner.tsx`
- `apps/web/e2e/helpers/pr-badge-geometry.ts`
- `apps/web/e2e/tests/pr/mobile-pr-ci-bubble.spec.ts`

## Dependencies

None.

## Risks

Check that the compiled animation shorthand respects the local duration.

## Parallelism

One sequential work order.

## Inputs

[Plan](plan.md), [requirement](../../specs/integrations/requirements/github-pr-ci-bubble.md) and [design](../../specs/integrations/system-design/github-pr-ci-bubble.md).

## Resume

Implementation and browser verification are complete.

## Results

The browser assertion detected 1s on the original glyph. The updated build passed the 1.39s check for amber and red rings, with reduced motion still stationary. All 34 focused unit tests, 8 desktop tests and 4 phone tests passed. Web type checking, Prettier and Oxlint passed.
