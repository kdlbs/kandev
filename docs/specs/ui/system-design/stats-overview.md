---
status: current
system: ui
requirements:
  - REQ-UI-STATS-OVERVIEW-001
  - REQ-UI-STATS-OVERVIEW-002
---

# Statistics Overview System Design

## Purpose and boundaries

UI owns the shared Statistics shell, number formatting and Overview composition in
`apps/web/app/stats`. Data keeps its current owners, endpoints and error rules. The only
backend change, the activity horizon, belongs to
[daily activity](../../tasks/system-design/daily-activity-statistics.md).

## Requirement mapping

| Requirement               | Design sections                |
| ------------------------- | ------------------------------ |
| REQ-UI-STATS-OVERVIEW-001 | Shared shell, Numbers          |
| REQ-UI-STATS-OVERVIEW-002 | Overview data, Overview layout |

## Shared shell

One `StatsShell` component replaces the three page-specific headers. It renders `PageShell`
with the title, `StatsNavigation`, the period control and Copy, and one scrolling body with
the shared maximum width. It removes the changing subtitle, which moved the tabs.

From the full desktop breakpoint the period is the existing toggle group. Below it the
header has two rows: title, period menu and actions, then the tabs. Both controls use the
existing `RangeKey` values, so routes and API calls do not change. Workflows passes its
filters and content through the shell unchanged.

## Numbers

`stats-format.ts` owns compact counts, money and duration. It uses `Intl.NumberFormat`
with the active locale and returns the short text with the exact text. `StatValue`
shows the short text, gives assistive technology the exact text, and discloses it on hover
and focus. Exact strings from usage reports stay integers until formatting.
Copied text uses the exact functions that exist today.

## Overview data

`useStatsSections` keeps its independent sections, retry and cancellation. Changes:

- `models` leaves the page. Its endpoint stays for other clients.
- `daily` always requests 112 days. Its data does not reload when the period changes.
- `usage` is a new section, requested only with `features.usageHistory`. It reads the
  existing usage report with one row and uses its complete totals.

The usage section is optional: its failure shows an unavailable cost and does not disable
Copy. Preparing shows a pending value.

## Overview layout

Desktop uses the totals strip, then completed tasks beside activity at two to one, then
Repositories beside Tasks by time at two to one, then pull requests. Small desktops keep
activity beside completed tasks at equal width and stack the rest. Smaller widths stack all
sections in the same order, and phone totals use two columns.

`recharts` draws completed tasks, as on Token usage. Bucket membership and labels keep the
[calendar label contract](stats-calendar-labels.md). Zero draws no bar; the axis keeps its place.
Long periods open in weeks or months by the same rule as Token usage.

The grid groups days into Monday-start weeks, so 112 days can touch 17 columns. Each cell has
a localized name with date and counts, and arrow keys move between cells. The busiest weekday
uses completed activity of the selected period, with the earlier weekday winning a tie.

Repositories reuse the existing repository response. Default order is agent time, highest
first. On phones a row shows name, completed ratio, lines changed and agent time.

## Alternatives considered

- **Keep the grid on the selected period:** seven days fill one column and say little.
- **A combined Overview endpoint:** one slow section would hold back all others.

## Implementation plans

- [Statistics pages redesign](../../../plans/stats-redesign/plan.md)
