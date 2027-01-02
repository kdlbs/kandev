---
id: "04-token-usage-page"
specification_version: 1
title: "Rebuild the Token usage page"
status: done
wave: 2
depends_on:
  - "01-agent-usage-report"
  - "02-stats-shell"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-EXPLORE-001
  - REQ-COSTS-USAGE-EXPLORE-003
  - REQ-COSTS-TOKEN-USAGE-004
acceptance_criteria:
  - AC-COSTS-USAGE-EXPLORE-001.1
  - AC-COSTS-USAGE-EXPLORE-001.2
  - AC-COSTS-USAGE-EXPLORE-001.3
  - AC-COSTS-USAGE-EXPLORE-001.4
  - AC-COSTS-USAGE-EXPLORE-001.5
  - AC-COSTS-USAGE-EXPLORE-001.6
  - AC-COSTS-USAGE-EXPLORE-001.7
  - AC-COSTS-USAGE-EXPLORE-003.6
  - AC-COSTS-TOKEN-USAGE-004.13
system_design:
  - ../../specs/costs/system-design/token-usage-exploration.md
  - ../../specs/costs/system-design/token-usage.md
---

# Task 04: Rebuild the Token usage page

## Summary

Show one totals strip, one Partial data control, a stacked chart with one column per date, and one-line table rows.

## In scope

- Totals, Partial data, chart and table for Models, Tasks, Sessions, Days and Months.
- New `token-usage-series.ts` for columns, empty periods, Other and currencies.
- New `usage-entry-colors.ts` for stable colors.
- Task titles, unsplit rows and the empty filter state.

## Out of scope

- The Agents view, agent filter and details panel, which Task 05 adds. Until then a row keeps its current details disclosure.

## Acceptance

- Dec 31 from three calendars is one column with the exact sum.
- Changing a filter, metric or unit never changes an entry's color.
- With a limitation, exactly one warning control is visible. Without one, none is.

## UI mocks

UI-02 and UI-07, as described in [the plan](plan.md#ui-mocks).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/globals.css",
    "apps/web/app/stats/token-usage-page-client.tsx",
    "apps/web/app/stats/token-usage-page-client.test.tsx",
    "apps/web/app/stats/token-usage-sections.tsx",
    "apps/web/app/stats/token-usage-sections.test.tsx",
    "apps/web/app/stats/token-usage-table.tsx",
    "apps/web/app/stats/token-usage-details.tsx",
    "apps/web/app/stats/token-usage-states.tsx",
    "apps/web/app/stats/token-usage-utils.ts",
    "apps/web/app/stats/token-usage-utils.test.ts",
    "apps/web/app/stats/token-usage-data.ts",
    "apps/web/app/stats/token-usage-data.test.tsx",
    "apps/web/app/stats/token-usage-copy.ts",
    "apps/web/app/stats/token-usage-history.test.tsx",
    "apps/web/app/stats/token-usage-sort-requests.test.tsx",
    "apps/web/app/stats/token-usage.test-helpers.ts",
    "apps/web/app/stats/token-usage-series.ts",
    "apps/web/app/stats/token-usage-series.test.ts",
    "apps/web/app/stats/token-usage-limitations.test.ts",
    "apps/web/app/stats/token-usage-chart.tsx",
    "apps/web/app/stats/token-usage-page-requests.ts",
    "apps/web/app/stats/token-usage-page-view.tsx",
    "apps/web/app/stats/token-usage-limitations.ts",
    "apps/web/app/stats/usage-entry-colors.ts",
    "apps/web/app/stats/usage-entry-colors.test.ts",
    "apps/web/components/task/usage/usage-colors.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts",
    "apps/web/src/locales/en/stats.json",
    "apps/web/src/locales/fr/stats.json",
    "apps/web/src/locales/ja/stats.json",
    "apps/web/src/locales/ko/stats.json",
    "apps/web/src/locales/pseudo/stats.json",
    "apps/web/src/locales/pt-pt/stats.json",
    "apps/web/src/locales/zh-cn/stats.json",
    "apps/web/src/locales/zh-hk/stats.json",
    "apps/web/src/locales/zh-tw/stats.json",
    "apps/web/app/stats/stats-section.tsx",
    "apps/web/app/stats/token-usage-axis.ts",
    "apps/web/app/stats/token-usage-axis.test.ts",
    "apps/web/app/stats/token-usage-chart-text.tsx",
    "apps/web/app/stats/token-usage-summary.tsx",
    "apps/web/app/stats/token-usage-sort.tsx",
    "apps/web/app/stats/token-usage-render.test-helpers.tsx"
  ],
  "scenarios": [
    {
      "id": "usage-series",
      "ac": [
        "AC-COSTS-USAGE-EXPLORE-001.3",
        "AC-COSTS-USAGE-EXPLORE-001.4",
        "AC-COSTS-USAGE-EXPLORE-001.5",
        "AC-COSTS-USAGE-EXPLORE-001.6",
        "AC-COSTS-TOKEN-USAGE-004.13"
      ],
      "owner": "04-token-usage-page",
      "setup": "Rows in any order, equal dates in three calendars, unknown and zero amounts, two currencies, ten models, a daylight-saving change and exact decimals",
      "action": "Build day, week and month columns; change filters and order",
      "expected": "One column per date with exact sums, incomplete marks, separate currencies, Other after eight entries and unchanged colors",
      "check": "Vitest token-usage-series and usage-entry-colors tests",
      "surfaces": []
    },
    {
      "id": "usage-page-journey",
      "ac": [
        "AC-COSTS-USAGE-EXPLORE-001.1",
        "AC-COSTS-USAGE-EXPLORE-001.2",
        "AC-COSTS-USAGE-EXPLORE-001.3",
        "AC-COSTS-USAGE-EXPLORE-001.4",
        "AC-COSTS-USAGE-EXPLORE-001.7",
        "AC-COSTS-USAGE-EXPLORE-003.6",
        "AC-COSTS-TOKEN-USAGE-004.13"
      ],
      "owner": "04-token-usage-page",
      "setup": "Two result pages, three calendars for one date, empty days, undated usage; then complete data; then filters without results",
      "action": "Read columns by pointer, keyboard and touch; change metric, unit, view, sort and provider; open Partial data; clear filters",
      "expected": "Chart, table and totals agree, empty days draw nothing, all limitations are listed once, the empty state recovers",
      "check": "Managed Playwright usage history specs on desktop and phone",
      "surfaces": [
        "desktop/models",
        "desktop/partial-data",
        "desktop/filter-empty",
        "phone/models"
      ]
    }
  ]
}
```

## Verification

The most likely failure is an incomplete amount that is drawn or added as zero. The series test must cover unknown, zero and exact decimal amounts in one column.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/stats)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/layout/stats-usage-history.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/layout/mobile-stats-usage-history.spec.ts)
```

## Files likely touched

- The scenario inputs above, and the new files named in scope.

## Dependencies

[Task 01](task-01-agent-usage-report.md), [Task 02](task-02-stats-shell.md).

## Risks

- Existing tests require separate columns for calendars. Change them with the amended criterion.
- `token-usage-page-client.tsx` is near 600 lines. Extract state first.

## Parallelism

`sequential`

## Inputs

- Page data and Chart in the [Exploration design](../../specs/costs/system-design/token-usage-exploration.md).
- `aggregateTokenTrendRows` and `sumTokenMetrics`: merging to change and exact sums to keep.
- `useTokenUsagePageRequests` and `fetchUsage`: requests and paging.
- `TokenUsageCoverageNotice`, `TokenUsageProjectionNotice` and `coverageSummary`: the notes to combine.
- `token-usage-states.tsx`: states that must keep working.

## Results

```json
[
  {
    "id": "usage-series",
    "observed": "The final statistics Vitest suite passed for date-column aggregation, exact decimals, unknown versus zero amounts, currency separation, Other grouping and stable entry colors.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log"
    ],
    "attempt": 1,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "f2e56082d4d5cddde38eb13ca7425f796b880139a0582f19abbc082304204ba1",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/web-stats.log": "b8f0f065bd201cfb5f89a843bd0335161518d6c5304e30d2b6d448a7a339ff36"
    }
  },
  {
    "id": "usage-page-journey",
    "observed": "Desktop and phone integrated usage journeys passed; focused desktop filter/rate and phone-model journeys also passed after the current test update. UI-02 and UI-07 were compared: the model details rate reads Unavailable when cost coverage is incomplete, as required by the acceptance criteria. The header remains fully in view after opening a usage row.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-filter-and-rates-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-rate-topbar-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-mobile-models-e2e.log"
    ],
    "review": {
      "desktop/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-rates-details-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Models table and its right-side details panel are readable together; the incomplete rate is withheld.",
        "visual_verdict": "pass",
        "visual": "The chart, table and details remain aligned on desktop with the selected model clearly marked."
      },
      "desktop/partial-data": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-partial-data-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial data is surfaced once with its explanation in the details panel.",
        "visual_verdict": "pass",
        "visual": "The warning and details panel fit without obscuring the chart or table."
      },
      "desktop/filter-empty": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-filter-empty-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "An empty filter result includes a direct Clear filters action.",
        "visual_verdict": "pass",
        "visual": "The empty state keeps the breakdown structure and does not introduce horizontal overflow."
      },
      "phone/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-models-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The totals, chart controls and model breakdown remain reachable in a vertical phone layout.",
        "visual_verdict": "pass",
        "visual": "The phone screenshot shows the stacked totals and chart controls without clipping at the viewport edge."
      }
    },
    "attempt": 1,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "f2e56082d4d5cddde38eb13ca7425f796b880139a0582f19abbc082304204ba1",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log": "e527ae2b5ee31e2c83770fd6229551acf58cee2f35af35d00d6b3a10f4cfbb8a",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log": "284f4117b522fb356f0efed2848c57bcb6fd40ca60e54890b3dffede5335e276",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-filter-and-rates-e2e.log": "37a9e3f99be8ea802c1b119675821fa4e1b20ec1a1c60846faf87c6442058e5c",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-rate-topbar-e2e.log": "c5978a46290607ddf0a027ff3ab8da4ed86c8f390fd78a07f7f734d980b4bce5",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-mobile-models-e2e.log": "95e71cca5013bb1999e8eaf90da114548d664cd7b254753abed9d908928fc837",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-rates-details-desktop.png": "a6e431551c0fcde4b8813e7c9578998877e9fabe8908c0f503f2ac2d42f65fb2",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-partial-data-desktop.png": "cc77dbaff029bc45e8f1700a9bbe92f769213ef2223991cb097de8070413d5fa",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-filter-empty-desktop.png": "393565ddde4c11c4321f8165808209b9934db5002cbbfd0d9e37a8ef1e83bc31",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-models-phone.png": "9d8c8a321072b79e354b0e2df5ad94b36da41175c40ffe41919c195a0e0c1fce"
    }
  },
  {
    "id": "usage-series",
    "attempt": 2,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "4778b19c08fde8f11c90d17e9f9868a41bff699935021144ec2d066bd4141687",
    "observed": "Ran the focused token usage series and entry-color tests after formatting and after all current input changes. Both test files passed, 9 tests total.",
    "resolution": "Refreshed the passing implementation receipt against the amended approved plan and current work-order inputs; retained the prior attempts and used fresh or verified current evidence as stated above.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/task-04/refresh/usage-series.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/task-04/refresh/usage-series.log": "643cd02cf5595ee099444500580bf2149b108cf4b8af95fe2c259ab679a62182"
    },
    "verdict": "pass"
  },
  {
    "id": "usage-page-journey",
    "attempt": 2,
    "revision": "0c3eb256d09a3369638f355a46be19d5e02aeb51 + working tree",
    "digest": "4778b19c08fde8f11c90d17e9f9868a41bff699935021144ec2d066bd4141687",
    "observed": "Reused the final desktop and phone E2E logs from 05:30Z and focused rate/filter and mobile model logs from 05:31Z; they postdate the current usage-history test and helper inputs. Desktop passed 20 tests, phone passed 14, and the focused journeys passed. UI-02 and UI-07 captures show Unavailable for incomplete rate coverage and the empty-filter state; the header stayed fully visible after opening a usage row.",
    "resolution": "Refreshed the passing implementation receipt against the amended approved plan and current work-order inputs; retained the prior attempts and used fresh or verified current evidence as stated above.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-filter-and-rates-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-rate-topbar-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-mobile-models-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-rates-details-desktop.png",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-partial-data-desktop.png",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-filter-empty-desktop.png",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-models-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/desktop-e2e.log": "e527ae2b5ee31e2c83770fd6229551acf58cee2f35af35d00d6b3a10f4cfbb8a",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/mobile-e2e.log": "284f4117b522fb356f0efed2848c57bcb6fd40ca60e54890b3dffede5335e276",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-filter-and-rates-e2e.log": "37a9e3f99be8ea802c1b119675821fa4e1b20ec1a1c60846faf87c6442058e5c",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-rate-topbar-e2e.log": "c5978a46290607ddf0a027ff3ab8da4ed86c8f390fd78a07f7f734d980b4bce5",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/usage-mobile-models-e2e.log": "95e71cca5013bb1999e8eaf90da114548d664cd7b254753abed9d908928fc837",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-rates-details-desktop.png": "a6e431551c0fcde4b8813e7c9578998877e9fabe8908c0f503f2ac2d42f65fb2",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-partial-data-desktop.png": "cc77dbaff029bc45e8f1700a9bbe92f769213ef2223991cb097de8070413d5fa",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-filter-empty-desktop.png": "393565ddde4c11c4321f8165808209b9934db5002cbbfd0d9e37a8ef1e83bc31",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-models-phone.png": "9d8c8a321072b79e354b0e2df5ad94b36da41175c40ffe41919c195a0e0c1fce"
    },
    "verdict": "pass",
    "review": {
      "desktop/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-rates-details-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Models table and its right-side details panel are readable together; the incomplete rate is withheld.",
        "visual_verdict": "pass",
        "visual": "The chart, table and details remain aligned on desktop with the selected model clearly marked."
      },
      "desktop/partial-data": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-partial-data-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Partial data is surfaced once with its explanation in the details panel.",
        "visual_verdict": "pass",
        "visual": "The warning and details panel fit without obscuring the chart or table."
      },
      "desktop/filter-empty": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-filter-empty-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "An empty filter result includes a direct Clear filters action.",
        "visual_verdict": "pass",
        "visual": "The empty state keeps the breakdown structure and does not introduce horizontal overflow."
      },
      "phone/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-implement-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/final/captures/token-usage-models-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The totals, chart controls and model breakdown remain reachable in a vertical phone layout.",
        "visual_verdict": "pass",
        "visual": "The phone screenshot shows the stacked totals and chart controls without clipping at the viewport edge."
      }
    }
  },
  {
    "id": "usage-series",
    "attempt": 3,
    "revision": "86d5c79086a2aef7c57e9b2e02617b1e3de74dec + working tree",
    "digest": "a9ae636aefad15400e23c8bcdd3625f32f9ff85f8f3dea7af75707ed5244839b",
    "observed": "The statistics Vitest run passed 183 tests, including date columns, axis ticks and entry colors.",
    "resolution": "Quality review after implementation changed the inputs, so this receipt uses fresh runs.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/web-vitest.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/web-vitest.log": "d550a36ee08e4bb129398baec67281bb90afec871eae0fb0401f82aee691fc8b"
    },
    "verdict": "pass"
  },
  {
    "id": "usage-page-journey",
    "attempt": 3,
    "revision": "86d5c79086a2aef7c57e9b2e02617b1e3de74dec + working tree",
    "digest": "a9ae636aefad15400e23c8bcdd3625f32f9ff85f8f3dea7af75707ed5244839b",
    "observed": "Desktop statistics E2E passed 18 tests plus 3 retention journeys, and phone E2E passed 14. Views were compared with UI-02, UI-04 and UI-07.",
    "resolution": "Quality review after implementation changed the inputs, so this receipt uses fresh runs.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/mobile-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-retention-e2e.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/s-empty-filter.png": "688b2232a5f010dfaf436ff304adc3bb5f5f59dac2ae807b822bd32f79e4a338",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-models-sel.png": "323bef6c0be7b2ded81f8592665734d87e7a9a9a95fc9c7bf7d5c604c39b9c50",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-p.png": "fbb04aa76abb96093776e0c1c565796127c6bcf2f13005f26012f1cc814d5b35",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-partial.png": "d3fce9f29121e9c90d7c1b50da315ed35033b7dc0fb8f805d8fd5e49ff996fa2",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-e2e.log": "d9ec0afd631e591c82ee2cadc0853a5e29210be8c39fe055ab073737dcbad0b5",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/desktop-retention-e2e.log": "79f6a92652c49964024ec62537e666d03af148b4352ee74b182f64d40781f2da",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/mobile-e2e.log": "29babc513232f627d9ca42fbe324ea46f21d816afbf9b2d2acc7e7c08d1f64ed"
    },
    "verdict": "pass",
    "review": {
      "desktop/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-models-sel.png",
        "simplicity_verdict": "pass",
        "simplicity": "Totals, chart, table and details read in that order.",
        "visual_verdict": "pass",
        "visual": "Colors match in chart, table and details, as in UI-02."
      },
      "desktop/partial-data": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-partial.png",
        "simplicity_verdict": "pass",
        "simplicity": "One control lists every limitation in plain words.",
        "visual_verdict": "pass",
        "visual": "The panel matches UI-07."
      },
      "desktop/filter-empty": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/s-empty-filter.png",
        "simplicity_verdict": "pass",
        "simplicity": "The page names the filter and offers to clear it.",
        "visual_verdict": "pass",
        "visual": "The contradicting empty chart is gone."
      },
      "phone/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/qa-planner/final/captures/tu-p.png",
        "simplicity_verdict": "pass",
        "simplicity": "Chart, tabs, filters, sort and rows follow in one column.",
        "visual_verdict": "pass",
        "visual": "The page matches UI-04 without sideways scrolling."
      }
    }
  },
  {
    "id": "usage-series",
    "attempt": 4,
    "revision": "33103e57c6105b7da0eb0124c77ca78e27af7302 + working tree",
    "digest": "90309a8e75c1dc8d2ae510dfd7032ecb62487ded3c3e11fcb21243cda8eb72e8",
    "observed": "The Statistics Vitest suite passed 181 tests, including date-column aggregation, exact decimals, incomplete and zero amounts, currency separation, Other grouping and stable colors.",
    "resolution": "Appended a current passing receipt after the latest code and formatting changes, retaining earlier attempts.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/web-stats.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/web-stats.log": "0842e52938934c1a2322bb380c599c7d4804144ebbd1806299ada9725ccb76a5"
    }
  },
  {
    "id": "usage-page-journey",
    "attempt": 4,
    "revision": "33103e57c6105b7da0eb0124c77ca78e27af7302 + working tree",
    "digest": "90309a8e75c1dc8d2ae510dfd7032ecb62487ded3c3e11fcb21243cda8eb72e8",
    "observed": "Current desktop and phone stats journeys passed (22 desktop, 15 phone). Usage history rows, rates, filter-empty recovery, chart totals, and phone model navigation passed. The optional Session Cost startup case on each device skipped because the package was not configured; both native startup journeys passed. Current Models, Partial data, empty-filter and phone model captures were reviewed against UI-02, UI-04 and UI-07.",
    "resolution": "Reran the full desktop and phone usage journeys and refreshed current selected-Model, partial-data and empty-filter captures; prior attempts remain.",
    "evidence": [
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/mobile-e2e.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-usage-captures.log",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-usage-details.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-models.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Models view shows the totals, chart and rows in one hierarchy.",
        "visual_verdict": "pass",
        "visual": "The selected model table and chart follow UI-02."
      },
      "desktop/partial-data": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-partial-data.png",
        "simplicity_verdict": "pass",
        "simplicity": "One Partial data control groups the limitations.",
        "visual_verdict": "pass",
        "visual": "The explanatory panel follows UI-07."
      },
      "desktop/filter-empty": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-filter-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "A filter with no matches names the filter and offers a clear action.",
        "visual_verdict": "pass",
        "visual": "The empty chart does not conflict with the filter state."
      },
      "phone/models": {
        "capture": "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/mobile-test-results/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-token-usage-models.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Models view remains readable in one phone column.",
        "visual_verdict": "pass",
        "visual": "The page fits UI-04 and keeps its top bar visible."
      }
    },
    "sha256": {
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-e2e.log": "4785e893a5a054c2158f17e6c686cb355037ad41c504760c3bcc8fae1f4a25fb",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-filter-empty.png": "b766f5f7b841439311b186c4b4557d81fd4054661dff1baea84a3a7a6b6a84f1",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-models.png": "5977f71c63fa7627e920fd20a2e698a6aa9f0c9c383e41170f40792eaef6414d",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-test-results/layout-stats-usage-history-837f5-vider-filter-has-no-matches-chromium/desktop-token-usage-partial-data.png": "dc87af06d7dd4296586b19f0aca42c496bb2e75b2213f08e65aa73ef02f30cf8",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-usage-captures.log": "ea6b64ead7fab34a17fcf195a82fd38570af1bf729c78b81453ac11c5f8771c0",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/desktop-usage-details.log": "1ed7622fe1983972f8823456a40b1538f12e62813fe82eddb40592666b103869",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/mobile-e2e.log": "c7a36f332bbc1930c67b6a3f6e63da2f804a2e43cf1255f99a6d7e70c054dbad",
      "/home/worker/.kandev/tasks/help-me-improve-the_5kky1shp/.kandev-artifacts/runs/stats-redesign-delivery-e97f087b-d62a-4f5a-b470-d2944bc3ae5e/mobile-test-results/layout-mobile-stats-usage--1af46-ges-metrics-and-table-views-mobile-chrome/phone-token-usage-models.png": "99f16aea3b21a2c6a666fdceca4aeb41d0fe5a239257285da74153d1d687a7f1"
    }
  }
]
```
