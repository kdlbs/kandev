---
created: 2026-12-18
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-STATS-001
system_design:
  - ../../specs/integrations/system-design/github-pr-statistics.md
legacy_specs: []
---

# Apply Stats date filters to GitHub

## Overview

Use one work order for the [requirement](../../specs/integrations/requirements/github-pr-statistics.md)
and [design](../../specs/integrations/system-design/github-pr-statistics.md).
Prove the missing filter first. Add range support to the server before connecting the Stats control.

## Scope

### In scope

Filter all GitHub cards and PRs by Day on Stats. Protect against late responses.
Keep all three date labels visible on phones. Preserve the unfiltered Settings panel and existing date queries.

### Out of scope

New controls, other layout changes, metric definitions, GitHub sync, WebSocket changes and other Stats sections.

## Decisions

**2026-12-19. Phone header.** The user requested a fix for the clipped All Time label
found during verification. For AC-INTEGRATIONS-GITHUB-PR-STATS-001.1 and .3 in
`github-range-journey`, a successful tap alone was insufficient. The browser could
scroll the target into view. Include the Stats overview header in scope and check
that all three choices fit before any tap. Repeat the phone and desktop journeys,
including navigation, loading and recovery. Preserve the earlier captures.
The same overflow hides Copy Stats when the sidebar appears at 768 px.
Use the same arrangement up to the full desktop breakpoint. Check 768 and 820 px.

## Root cause and reproduction

Open Stats for a workspace with pull requests from two and 14 days ago.
Switch from Last Month to Last Week. Inspect the GitHub request and PRs Created.

The source trace shows why both records remain. In `apps/web/app/stats/stats-page-client.tsx`,
`StatsPageClient` gives the range to `useStatsSections`, but `StatsContent` gives
`PRStatsPanel` only the workspace. In `components/github/pr-stats.tsx`, the effect depends
only on the workspace. It makes no new request when the range changes.
The initial request has no date bounds. The GitHub controller accepts only date strings at midnight.
The existing page test replaces the entire panel with static text.

## Technical approach

1. Extract the UTC calculation in `apps/backend/internal/analytics/handlers/stats_handlers.go`
   into `internal/analytics/stats_range.go`. Reuse it in `internal/github/controller.go` at
   `httpGetStats`. Keep the existing explicit date path and pass the rolling start to the existing store.
   A date-only start can include extra hours on the first day.
2. Extend `apps/web/lib/api/domains/github-api.ts` with an optional `StatsRange` parameter in the
   `fetchGitHubStats` query object. Pass the current key to the panel and its hook.
   Reset only this panel on workspace or range change. Preserve cleanup and the Settings default.
3. From the phone menu, open Stats. Keep Copy Stats in the shared top bar.
   Use the Office task toolbar's inset button style. Keep frequent date comparisons
   inline with 44 px targets. Let tabs and ranges wrap below the title as needed.
   Share the same range state and handlers across widths. The app shell still
   handles viewport and safe areas. Only the results body scrolls.

## ASCII UI preview

**UI-01. Stats overview, desktop and phone.** The header controls the scrolling GitHub section.
The sample uses one recent record and one older record. On phones, the section tabs and ranges sit below the title and wrap as groups.
The labels below abbreviate existing localized text. The brackets mark the active choice.

```text
Desktop                                  Phone
                                         Statistics              Copy Stats
                                         Overview   Token Usage
[Last Week] Last Month All Time           [Last Week] Last Month All Time
GitHub                                   GitHub
Created 1    Reviewed 1    Comments 2     Created 1     Reviewed 1
CI 100%      Approval 100% Merge 3h       Comments 2    CI 100%
PRs by Day                               Approval 100% Merge 3h
  one day                                PRs by Day
                                           one day
```

Before the fix, Last Week retains both records. After selection, the spinner replaces
the previous cards and chart until one record appears. Failure shows the existing message.
Zero matches remove the chart and show zero counts. Preserve both grids and the single scroll body.
See the [work order](task-01-filter-github.md#ascii-ui-preview) for the rendered checks.

## Tests

All criteria below use the prefix `AC-INTEGRATIONS-GITHUB-PR-STATS-001`.

- **.1, .2, .4** — `internal/github/controller_stats_test.go`, `TestController_GetStats_Range`,
  checks the HTTP path against SQLite. Retain `TestController_GetStats_RejectsMalformedDates`
  and `internal/analytics/handlers/stats_handlers_test.go` coverage in `TestParseStatsRange`.
- **.1, .3** — `app/stats/stats-page-client.test.tsx`, “shows only the current GitHub range”,
  exercises the real panel with controlled responses across selections and workspaces.
- **.4** — `components/github/pr-stats.test.tsx`, “omits the range for Settings”,
  checks a panel without a range through the real API client.

## E2E tests

**.1 to .3, UI-01** — Run `e2e/tests/layout/stats-github-range.spec.ts` in Chromium
and `mobile-stats-github-range.spec.ts` in mobile-chrome. Use the same response fixtures
to check actual clicks, taps, reload, empty results and recovery. The Go test proves filtering.

## Work orders

- [x] [Task 01. Filter GitHub statistics](task-01-filter-github.md)

## Verification results

The [verification commands](task-01-filter-github.md#verification) ran on the local working tree.

- The frozen dependency install succeeded. Both Go packages passed the targeted tests.
  The week cutoff included the exact start and excluded the preceding second.
- Six web tests passed. Type checking, Go lint, web lint and formatting passed.
- Desktop Chromium and mobile Chrome each passed the range and navigation tests.
  The browser tests used simulated GitHub responses. The initial phone run showed
  only 74% of the date control. After the layout fix, all three choices and Copy Stats
  fit at 320, 360, 390, 768, 820 and 1024 px in touch emulation. The French date labels
  wrapped within the control at 320 px. The shared title truncates at that width in French.
  The full desktop layout retained one row.
- The documentation catalog, specification lint, documentation coverage and diff checks passed.
- The mobile session recovery test failed when the retry inherited the simulated startup delay.
  The test now waits for the delayed load before clearing the delay for the retry.
  All three repetitions passed with retries disabled. This change only affects the test fixture.

## Risks

A late response can restore totals from another period. A default in the shared panel can restrict Settings.
Use distinct records across both cutoffs and check the request without a range separately.
