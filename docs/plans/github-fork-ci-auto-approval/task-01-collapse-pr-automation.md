---
id: 01-collapse-pr-automation
title: Collapse PR automation controls
status: completed
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003.1
  - AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003.2
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
---

# Task 01. Collapse PR automation controls

## Summary

Make the PR status easy to scan and keep the five existing controls reachable
after one disclosure action.

## In scope

- Add one localized disclosure button to `PRCIAutomationControls`. Show an
  enabled count or an error summary. Show the five switches, help, scoped
  text, and edit action within it. Keep Review follow-up as a group heading.
- Preserve the shared `PRCIPopover` desktop body and phone drawer. Keep
  actionable PR status before the controls. Apply existing control sizing
  rules to the new button and moved actions.
- Update existing tests that operate controls through the PR popover. Ensure
  keyboard users can enter and leave the disclosure and operate its controls.

## Out of scope

- New approval policy data, provider writes, and changes to existing switches.
- GitLab MR controls and the compact sidebar status summary.

## Acceptance

1. Initial desktop and phone disclosures show PR status and one Automation
   row. Activate the row to reach the original scoped controls and errors.
2. The section resets on reopen or PR switch. Keyboard focus and touch
   controls work within the existing scroll region on each surface.

## ASCII UI preview

UI-01 and UI-02 from the [plan](plan.md#ascii-ui-preview). This order delivers
the disclosure with the current controls. Task 02 supplies the policy row.

```text
Desktop PR popover
  PR title [Open PR]
  CI / review / comments / mergeability
  [ Automation             1 enabled  > ]

Phone PR drawer
  PR title [Open PR]            (fixed)
  CI / review / conflicts      (scroll)
  [ Automation      1 enabled  > ]
  Tap to expand controls in the same body.
```

## Files likely touched

- `apps/web/components/github/pr-ci-automation-controls.tsx` and
  `pr-ci-automation-rows.tsx` for disclosure, options, and recovery.
- `apps/web/components/github/pr-ci-popover.tsx` and `pr-status-chip.tsx` for
  the consuming surfaces and focus or scroll adjustments where needed.
- Existing component tests, GitHub locale catalogs, and PR Playwright specs.

## Dependencies and risks

No earlier work order. The collapsing state must follow PR identity. Expansion
must keep pointer and keyboard focus within the anchored popover or drawer.

## Verification

Extend the existing CI automation option tests for toggle, scope, and error
behavior. Use the existing phone specs for tap, bounding box, and contained
scroll. Cover PR switch or reopen and a phone-width viewport with a fine pointer.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web test components/github/pr-ci-automation-controls.test.tsx components/github/pr-ci-automation-rows.test.tsx components/github/pr-ci-popover.automation.test.tsx components/github/pr-status-chip.test.tsx)
(cd apps && pnpm --filter @kandev/web e2e:run --project chromium tests/pr/ci-automation-options.spec.ts tests/pr/pr-multi-popover.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --project mobile-chrome tests/pr/mobile-ci-automation-options.spec.ts tests/pr/mobile-pr-ci-chip.spec.ts)
git diff --check
```

## Results

Implemented the single collapsed **Automation** disclosure in
`pr-ci-automation-controls.tsx`. The row summarizes the enabled count, a
localized busy state, or **Needs attention**, and resets when the selected PR
changes. The existing switches, scoped prompt edit, help, queue status, and
error recovery now live inside the same disclosure on desktop and inside the
phone drawer scroll body.

```bash
(cd apps && pnpm --filter @kandev/web test components/github/pr-ci-automation-controls.test.tsx components/github/pr-ci-automation-rows.test.tsx components/github/pr-ci-popover.automation.test.tsx components/github/pr-status-chip.test.tsx components/github/pr-status-chip.auto-fix-rounds.test.tsx)
```

Passed. `pnpm install --frozen-lockfile` reported the lockfile up to date and
the five Vitest files passed (70 tests). The Chromium CI automation and
multi-popover specs passed (17 tests), the mobile CI automation and chip specs
passed (17 tests), and `git diff --check` is clean.
