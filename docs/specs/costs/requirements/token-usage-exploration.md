---
status: active
system: costs
created: 2027-01-01
owners:
  - kandev
---

# Token Usage Exploration Requirements

## Overview

The Token usage page lets a workspace member see what was spent, when, and on which
model or agent, and then open one entry to find the work behind it.
This document owns the page's presentation and its agent dimension.
[Token usage](token-usage.md) continues to own accounting, coverage, rates and empty states.
[Statistics overview](../../ui/requirements/stats-overview.md) owns the shared header and number format.

## Terminology

- **Agent:** The coding agent that ran the work, such as Claude, Codex or OpenCode.
- **Provider:** The model vendor recorded for the usage, such as anthropic or openai.
- **Split:** The dimension, model or agent, that divides each chart column.

## Requirements

### REQ-COSTS-USAGE-EXPLORE-001: Totals and chart

**Intent:** A user can read the period's spending and its course at a glance.

#### Acceptance criteria

- **AC-COSTS-USAGE-EXPLORE-001.1:** One totals strip shall show cost, total tokens, the share of input read from cache, and the busiest day with its date. The share shall equal cache read tokens divided by input, cache read and cache write tokens. It shall be unavailable when one of these is unknown.
- **AC-COSTS-USAGE-EXPLORE-001.2:** When any coverage, date, currency or price limitation applies, one Partial data control shall replace the separate notes. Opening it shall list every limitation that applies, in plain words. Without a limitation it shall be absent.
- **AC-COSTS-USAGE-EXPLORE-001.3:** The chart shall show one column for each day, week or month of the selected period. A period without usage shall have an empty place and no bar. Zero shall not look like a small amount.
- **AC-COSTS-USAGE-EXPLORE-001.4:** Rows with the same date label shall share one column, also when their calendars differ. A column with an unknown amount shall show the known sum and say that it is incomplete. Different currencies shall never be added together.
- **AC-COSTS-USAGE-EXPLORE-001.5:** Columns shall be split by agent in the Agents view and by model in every other view. A legend shall name each color. Entries beyond the eight colors shall be combined as Other.
- **AC-COSTS-USAGE-EXPLORE-001.6:** A model or agent shall keep its color in the chart, table and details, and when a filter, metric, unit or sort order changes.
- **AC-COSTS-USAGE-EXPLORE-001.7:** Pointing at, focusing or tapping a column shall show its date, total and the amount of each entry. Cost or Tokens, and Day, Week or Month, shall stay selectable. Until the user picks a unit, a period over 92 days shall open in weeks and one over two years in months.

### REQ-COSTS-USAGE-EXPLORE-002: Agents

**Intent:** A user can compare what each coding agent costs.

#### Acceptance criteria

- **AC-COSTS-USAGE-EXPLORE-002.1:** An Agents view shall list one row for each agent with its name, number of models, cost, share of cost, share read from cache and total tokens.
- **AC-COSTS-USAGE-EXPLORE-002.2:** Variants of one agent that differ only in connection type shall form one agent, for live and deleted work. Usage without a recorded agent shall appear as Unknown.
- **AC-COSTS-USAGE-EXPLORE-002.3:** An agent filter shall combine with the provider filter and apply to totals, chart, every view, details and copied text. It shall offer the agents that have usage in the period and keep the selected one.
- **AC-COSTS-USAGE-EXPLORE-002.4:** For the same period and filters, the agent rows, the model rows and the totals shall describe the same usage, also across pages and time zones.
- **AC-COSTS-USAGE-EXPLORE-002.5:** Agent reports shall read only usage of the selected workspace that the user may access, and shall meet the read limits of other usage reports. An unknown grouping or split shall be rejected.

### REQ-COSTS-USAGE-EXPLORE-003: Table and details

**Intent:** A user can find the largest entry and see what caused it.

#### Acceptance criteria

- **AC-COSTS-USAGE-EXPLORE-003.1:** Models, Agents, Tasks, Sessions, Days and Months shall be available as views. Each entry shall use one line with cost, share of cost, share read from cache and total tokens, and the table shall end with the filtered totals.
- **AC-COSTS-USAGE-EXPLORE-003.2:** Each task or session shall appear once per currency, in the order of the complete filtered result. A task that still exists shall show its current title. A deleted task shall show that it was deleted.
- **AC-COSTS-USAGE-EXPLORE-003.3:** Selecting an entry shall open its details beside the chart and table and mark the row. In the Models and Agents views it shall also highlight that entry in the chart. Closing, pressing Escape or selecting the entry again shall restore the page and keep keyboard focus on the row.
- **AC-COSTS-USAGE-EXPLORE-003.4:** Details shall show cost, shares of cost and tokens, cost per million tokens, and each token category including reasoning. They shall list the most expensive tasks for a model, agent, day or month, and the models used for an agent, task, session, day or month. Sources, attribution, calendar and coverage shall stay available on request.
- **AC-COSTS-USAGE-EXPLORE-003.5:** Details shall use the period and filters of the page. A late response for an earlier selection shall not appear. A failed list shall offer a retry without hiding the page or the entry's own values.
- **AC-COSTS-USAGE-EXPLORE-003.6:** When filters match nothing but the period has usage, the page shall say so and offer to clear the filters.
- **AC-COSTS-USAGE-EXPLORE-003.7:** Changing the period, a filter or the view shall close details whose entry is no longer listed.

### REQ-COSTS-USAGE-EXPLORE-004: Phones and accessibility

**Intent:** The same questions can be answered on a phone or with a keyboard.

#### Acceptance criteria

- **AC-COSTS-USAGE-EXPLORE-004.1:** Phones shall offer the same totals, chart, views, filters, sort orders and details without horizontal page scrolling. Details shall open in a bottom sheet that scrolls on its own.
- **AC-COSTS-USAGE-EXPLORE-004.2:** Touch targets shall be at least 44px. All controls, rows and columns shall work with a keyboard and have localized names. Color shall never be the only way to identify an entry, and the chart shall have a text equivalent.

## Out of scope

- Changes to how usage is collected, selected, priced or stored.
- Comparing two periods, budgets, alerts and export files.
- Splitting the chart by task, session or provider.

## Implementation plans

- [Statistics pages redesign](../../../plans/stats-redesign/plan.md)
