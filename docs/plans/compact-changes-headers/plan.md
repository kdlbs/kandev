---
created: 2026-12-21
status: implemented
requirements:
  - REQ-UI-CHANGES-ROOTS-001
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
legacy_specs: []
---

# Compact Changes headers

## Overview

Apply the aligned inline-link design to [repository sections](../../specs/ui/requirements/changes-repository-sections.md).
Keep each repository identifiable when many PRs share the same branch.

## Scope

Change assigned PR presentation and adjacent heading spacing only.
Preserve existing link order, root matching, disclosure state, file actions,
history spacing and unassigned PRs. Publication is deferred to the assigned PR step.

## Technical approach

Follow [responsive rendering](../../specs/ui/system-design/changes-repository-sections.md#responsive-rendering).
Remove addAdjacentRepositorySpacing and the repository-only padding field
in changes-timeline-model.ts. Keep the existing virtual list. In
changes-root-header.tsx adjust ChangesPanelGroupHeader locally, align to
the section marker and text columns, and reuse the responsive dropdown.
Pass optional pr_title through RootPullRequest for menu labels when available.
Measure the mounted row and complete controls to choose the visible prefix.
Localize accessible labels in all supported locales.

## ASCII UI preview

UI-01, Task > Changes, scrolling under the fixed toolbar. Geometry and links
scenarios cover AC-UI-CHANGES-ROOTS-001.5, AC-UI-CHANGES-ROOTS-001.7 and
AC-UI-CHANGES-ROOTS-001.8. Numbers and names are examples.

```text
Before                       After, wide
 v master   #15380 Open      v master     P #15380  P #15381  M #15378
#15381 Open #15378 Merged    * UNSTAGED
-------------------------    * COMMITS
* UNSTAGED                   > kandev
                             > plugin

After, narrow dock or phone    +2 menu
v long-repo...  P #15380 +2    P #15381   Fix spacing
* STAGED                       M #15378   Update tree
* COMMITS
```

P and M represent linked PR and merge icons. Keep the two columns aligned
and rows flush. Hide the link area when empty. Use a phone bottom sheet
with independent touch targets and a desktop anchored menu.

## Tests

For criterion 7 replace “spaces only consecutive repository headings” in
changes-timeline-repository-spacing.test.ts with a no-padding check.
For 5 and 8 extend changes-timeline-working-tree.test.tsx with “opens PRs
without toggling the repository” covering link names, URLs and focus.

## E2E tests

Run geometry and links for all three criteria in chromium
tests/git/changes-panel-multi-repo-indent.spec.ts and mobile-chrome
tests/task/mobile-changes-panel.spec.ts. See the work order for assertions.

## Work orders

- [x] [Task 01: Align headers and fit PR links](task-01-align-headers.md)

## Verification results

Passed 62 focused tests, changed-file lint, web type checking and the desktop and phone repository journeys. See the work order for captures and retry details.

## Risks

A stale width can hide a link or push the overflow trigger off screen.
Check the cutoff in both resize directions with long names and large counts.
