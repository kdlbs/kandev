---
status: current
system: costs
requirements:
  - REQ-COSTS-USAGE-EXPLORE-001
  - REQ-COSTS-USAGE-EXPLORE-002
  - REQ-COSTS-USAGE-EXPLORE-003
  - REQ-COSTS-USAGE-EXPLORE-004
---

# Token Usage Exploration System Design

## Purpose and boundaries

This design adds an agent dimension to the existing usage report and rebuilds the
Token usage page on it. Measurement selection, projection, retention and rates stay as
described in [token usage](token-usage.md) and [retained usage](usage-history.md).
It adds no table, column, migration, endpoint, chart library or feature toggle:
`agent_client` is already stored in contributions, daily summaries and lifetime summaries.

## Requirement mapping

| Requirement                 | Design sections                               |
| --------------------------- | --------------------------------------------- |
| REQ-COSTS-USAGE-EXPLORE-001 | Page data, Chart                              |
| REQ-COSTS-USAGE-EXPLORE-002 | Agent identity, Report contract, Report query |
| REQ-COSTS-USAGE-EXPLORE-003 | Report contract, Page data, Details           |
| REQ-COSTS-USAGE-EXPLORE-004 | Phone composition, Accessibility              |

## Agent identity

Native usage stores the agent type ID, such as `codex-acp` or `codex-app-server`.
Collectors store a bare name, such as `codex`. The canonical agent ID removes one
connection suffix, `-app-server` or `-acp`, from the stored value. An empty value is unknown.

One Go definition owns the suffix list. It produces the SQL expression used for
grouping and the raw values used for filtering, so both always agree. Filtering uses
`agent_client IN (<id>, <id>-acp, <id>-app-server)`, and unknown uses an empty value.
Stored rows keep their raw value, which details continue to show.

The web client resolves a display name from the agents already in the store, by canonical
ID, then by ID with a suffix. It falls back to the ID. A removed agent therefore stays readable.

## Report contract

`GET /api/v1/workspaces/:id/stats/token-usage` gains these optional inputs:

| Input         | Meaning                                                               |
| ------------- | --------------------------------------------------------------------- |
| `group=agent` | One entity for each canonical agent                                   |
| `agent`       | Canonical agent ID, or `unknown`; combines with every existing filter |
| `split`       | `model`, `agent` or `none`; the second dimension of each row          |

Without `split`, rows keep today's model and provider dimension, so existing clients are
unaffected. An unknown `group` or `split` returns 400. Rows gain three fields:

- `agent`: the canonical ID, empty for unknown, and `mixed` when a row covers several.
- `model_count`: the distinct model and provider pairs in the row.
- `task_title`: the current title, only when `task_available` is true.

`task_title` extends the row lookup in `usageReportAvailability`, which already limits the
task to the selected workspace and its recorded incarnation. Titles are not stored in accounting.

## Report query

`usageReportGrouped` resolves currencies at the selected row dimensions. An omitted `split`
keeps the existing model, provider, period and calendar scope. `split=none` uses entity,
period and calendar; `split=agent` adds the canonical agent to those dimensions. Tokens
therefore join their cost currency only within the row that will be returned, and summary
and fact paths continue to agree. Final grouping changes with `split`:

| Split   | Final grouping besides entity and currency |
| ------- | ------------------------------------------ |
| absent  | model, provider, calendar, calendar basis  |
| `model` | model, provider                            |
| `agent` | canonical agent                            |
| `none`  | none                                       |

With an explicit split, a row without currency joins the only known currency within the
selected entity, split, period and calendar scope. With several currencies, token amounts
remain in one unpriced row while each cost currency stays separate. Different calendars are
combined; `calendar` then reads `mixed`. The row key covers the chosen grouping, so pagination
stays stable.

`reportScopePredicate` applies the agent filter once for contributions and both summary
tables. The UTC-month and all-time summary paths reuse that predicate in their safety checks,
so an agent filter cannot select a faster path that the facts contradict. Coverage,
provider options and totals use the same predicate. The provider option cache has no agent
dimension and is bypassed while an agent filter is active.

`agent_client` is not indexed on its own. The filter narrows rows that the scope and period
already selected. The existing scan tests gain agent cases to hold that bound.

## Page data

| Need                  | Request                                                                |
| --------------------- | ---------------------------------------------------------------------- |
| Table and totals      | `group=<view>`, `split=none` (`model` for Models), filters, sort, page |
| Chart and busiest day | `group=day`, `split=model` or `agent`, filters, all pages              |
| Agent choices         | `group=agent`, `split=none`, without the provider or agent filter      |
| Details               | At most two requests, described below                                  |

On the Agents view without an agent filter, the choices and the table are one request.
Requests keep the workspace, range, timezone and retry identity of `useTokenUsage`.

View, metric, unit, filters and selection are page state. Workspace and range stay in the
route. `token-usage-page-client.tsx` is near its size limit, so state moves to a hook and
chart, table, totals and details become separate files.

## Chart

The client fills every period between the range start and end in the report's timezone. For
All time it uses the first and last dated row. A pure function builds columns from rows:
it merges rows by date label, metric and entry, adds known amounts, and marks a column
incomplete when one is unknown. Exact decimal amounts keep the existing integer helpers.
With several currencies the cost chart offers one currency at a time. The busiest day has the
highest cost, or the most tokens when costs have no single currency.

The installed `recharts` draws the stacked columns. Zero and missing amounts draw nothing.
Colors come from `usage-colors.ts`. Each entry takes the next free color on first display for
the workspace and range and keeps it, so a filter never recolors what remains. Initial
order is cost, highest first.

## Details

The panel sits in a second grid column from the full desktop breakpoint and spans chart and
table. When the remaining table is narrower than 32rem, it hides share of cost and share read
from cache; the details show the shares and token categories of the selected entry. Below that breakpoint the same content opens in the
existing bottom `Drawer`.

The entry's own values come from its table row and appear at once. Lists load afterwards:

- Model: `group=task`, `split=none`, filtered by that model and provider, first five.
- Agent: the same task list, and `group=model` for that agent.
- Task or session: `group=model` for that task or session.
- Day or month: both lists with that period as `start` and `end`.

A new selection aborts the previous requests. The Partial data control opens the same
surface with its list of limitations. `UsageDetails` supplies sources and coverage.

## Phone composition

Order is totals in two columns, Partial data, metric and unit, legend, chart, view tabs,
filters with sort, and rows. The view tabs scroll inside their own strip. Each row shows name,
tokens, cache share, cost and share of cost. The page body owns vertical scrolling and the
sheet scrolls independently within the dynamic viewport and safe area.

## Accessibility

Rows are buttons with a name that includes the entry and cost, and expose their selected
state. Arrow keys move between chart columns; focus shows the same values as pointing.
A visually hidden table carries the chart's dates and totals. The existing 44px coarse-pointer
classes apply. Every string uses i18next in all supported locales.

## Failure behavior

Existing preparing, busy, denied, stale and empty states keep their rules. A failed chart or
agent list does not hide the table. A selected agent stays listed when its usage is zero, so
the filter can always be cleared.

## Alternatives considered

- **Client-side agent grouping:** wrong totals and order across pages.
- **A stored canonical agent column:** needs a rebuild of retained history for a value that
  one expression derives.
- **An agent option cache:** the grouped request already returns the choices.

## Implementation plans

- [Statistics pages redesign](../../../plans/stats-redesign/plan.md)
