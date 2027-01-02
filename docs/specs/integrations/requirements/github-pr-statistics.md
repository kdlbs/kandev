---
status: active
system: integrations
created: 2026-12-18
owners:
  - kandev
---

# GitHub pull request statistics requirements

## Overview

The GitHub section of Stats lets a workspace member compare pull request activity across periods.
Integrations owns which GitHub pull requests contribute to these figures.
The same figures also appear in GitHub Settings.

## Terminology

A **pull request record** represents a GitHub pull request linked to a task in the selected workspace.
Its creation time determines eligibility for every measure, including reviews, comments and merges.

## Requirements

### REQ-INTEGRATIONS-GITHUB-PR-STATS-001: Date range on Stats

**Intent:** A user can compare periods with one date control on desktop or phone.

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-PR-STATS-001.1:** On entry and after each selection, GitHub shall use the active Stats range.
  On phones, the active choice shall be visible and all three shall open together without horizontal scrolling.
  7 days includes records created since seven days ago. 30 days includes records created since 30 days ago.
  Each cutoff includes the exact starting instant. All time removes the cutoff.
  A valid range in the page link shall apply on reload. A missing or invalid range defaults to 30 days.
- **AC-INTEGRATIONS-GITHUB-PR-STATS-001.2:** The six cards and PRs by Day shall use only eligible records in the selected workspace.
  The cards show pull requests created and reviewed, comments, CI pass rate, approval rate and average time to merge.
  With no matches, the panel shall show zero counts and no daily chart.
- **AC-INTEGRATIONS-GITHUB-PR-STATS-001.3:** While a new selection loads, GitHub shall show its loading indicator.
  A late response from a previous workspace or period shall never replace the current result.
  A failed read shall show the existing unavailable message. A successful selection or reload shall restore current results.
- **AC-INTEGRATIONS-GITHUB-PR-STATS-001.4:** GitHub Settings shall continue to show all periods for its workspace, independent of the Stats selection.

## Out of scope

Separate event dates for reviews, comments or merges, changes to metric formulas, new filters, and changes to Copy Stats.

## Implementation plans

- [GitHub date filters on Stats](../../../plans/stats-github-range/plan.md)
- [Statistics pages redesign](../../../plans/stats-redesign/plan.md)
