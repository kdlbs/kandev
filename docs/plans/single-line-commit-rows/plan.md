---
created: 2026-12-24
status: implemented
requirements:
  - REQ-UI-COMMIT-FILE-NAV-001
system_design:
  - ../../specs/ui/system-design/commit-file-navigation.md
legacy_specs: []
---

# Implementation Plan: Single-line commit rows

## Overview

Keep Changes commit summaries compact as the dock narrows. Cover the existing
two-line switch with rendered assertions before changing the shared layout.

## Scope

Local and provider commit summaries on desktop and phone. No repository headers,
file rows, detail views, data loading or action eligibility changes.

## Technical approach

In `apps/web/components/task/commit-row.tsx`, keep `CommitRowToggle` and
`CommitRowTools` in flow and remove the coordinated stacking rules from the
wrapper, toggle and `CommitRowMetadata`. Use CSS sizing, not new resize state.
Preserve the separate expansion and detail actions.

## ASCII UI preview

UI-01: Changes > Commits, narrow desktop and phone, AC-UI-COMMIT-FILE-NAV-001.14.

```text
Before   o 81aa8d6 feat(plugins): expose...
         +123 -20                       [>]
After    o 81aa8d6 feat(plug... +123 -20 [>]
Hover    o 81aa8d6 feat... 2h ago [>] [actions]
```

One line is required; spacing and symbols are illustrative. The body toggles
files below; `[>]` opens details. Keep the phone Changes list as the scroll
owner with 44px targets and the existing full-height detail sheet. At minimum
width actions take priority over time, not over Open commit.

## Tests

AC-UI-COMMIT-FILE-NAV-001.14 needs real browser geometry, not class snapshots.
Retain the `CommitRow` interaction tests in `components/task/commit-row.test.tsx`.

## E2E tests

For .14 extend `tests/git/commit-file-navigation.spec.ts` and the narrow dock
helpers used by `changes-panel-multi-repo-indent.spec.ts` and the PR-only case
in `git-changes-panel.spec.ts` (chromium). Check touch geometry and expansion
in `mobile-commit-file-navigation.spec.ts` (mobile-chrome).

## Work orders

- [x] [Task 01: Keep commit summaries inline](task-01-inline.md)

## Verification results

The [work order](task-01-inline.md#results) records the 299px regression,
9 passing component tests, 4 Chromium scenarios and 1 mobile-chrome scenario.

## Risks

Invisible local controls can consume the entire subject at minimum width.
Check the actual text area and hit targets, not just row height.
