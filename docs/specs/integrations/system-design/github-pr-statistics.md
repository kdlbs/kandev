---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-STATS-001
---

# GitHub pull request statistics system design

## Purpose and boundaries

Integrations owns the GitHub aggregates. Analytics supplies the rolling window used by Stats.
The GitHub panel remains independent of the seven sections that control
[Stats recovery and copying](../../platform/system-design/interactive-read-availability.md).

## Requirement mapping

| Requirement                            | Design sections                                    |
| -------------------------------------- | -------------------------------------------------- |
| `REQ-INTEGRATIONS-GITHUB-PR-STATS-001` | Selection and rendering, HTTP filters, Aggregation |

## Selection and rendering

In `apps/web/app/stats/stats-page-client.tsx`, use the validated `range` from
`StatsPageClient`. Pass it through `StatsContent` to `PRStatsPanel` alongside the workspace ID.
Keep the translated label for display only. Use the existing `StatsRange` type from
`lib/api/domains/stats-api.ts` for the optional panel and client parameter.
The Settings caller in `components/github/github-settings.tsx` omits it.

Key the Stats panel by workspace and range. This resets its reducer to loading before paint
without resetting the Stats page or scroll container. Include both inputs in the
`usePRStats` effect. Retain its cleanup guard for late successes and failures.
Send both values through `fetchGitHubStats` with the existing no-store option.
A current failure renders the existing localized fallback. A selection change or remount starts a fresh read.

Keep one date control above the scrolling body. The [shared shell](../../ui/system-design/stats-overview.md#shared-shell)
owns its place and its phone menu.
The grid retains three columns at large widths and two on phones. A successful empty response
renders the existing cards. `PRsByDayChart` already omits an empty series.

## HTTP filters

Add the optional `range` query parameter to `GET /api/v1/github/stats`.
Extract the rolling range calculation from `analytics/handlers.parseStatsRange` into
`internal/analytics` for both HTTP handlers. Compute the inclusive start from one UTC instant
per request. Subtract seven or 30 days without rounding. Keep the analytics default and
its separate 365-day heatmap limit intact. GitHub never uses that display limit.

In `github.Controller.httpGetStats`, keep the workspace and legacy date parsing.
With explicit dates, preserve the existing bounds and malformed-date errors.
Otherwise, apply the shared calculation to `week`, `month` or `all` and set
`PRStatsRequest.StartDate` only for a bounded range. An omitted or unrecognized raw GitHub
range keeps the existing unbounded behavior. Stats normalizes an invalid page link to
`month` before calling this endpoint. Leave `github.stats` WebSocket requests unchanged.

## Aggregation

`Service.GetPRStats` forwards the bounds to `Store.GetPRStats`.
`newPRStatsQuery` already filters by task workspace and compares `gtp.created_at >= ?`.
`runPRStatsQueries` uses that predicate for all six aggregates and the ordered daily series.
Rates keep their existing denominators. A later review or comment cannot admit an older record.
No changes to storage, permissions, GitHub synchronization, logging or the response shape are necessary.

## Implementation plans

- [GitHub date filters on Stats](../../../plans/stats-github-range/plan.md)
