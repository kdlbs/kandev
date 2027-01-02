---
status: active
system: ui
created: 2027-01-01
owners:
  - kandev
---

# Statistics Overview Requirements

## Overview

The Statistics pages share one header and number format, and Overview summarizes a
workspace's work without repeating the same facts in several sections.
UI owns this composition. Other systems own the figures:
[completions](../../tasks/requirements/completion-statistics.md),
[activity](../../tasks/requirements/daily-activity-statistics.md),
[usage](../../costs/requirements/token-usage-exploration.md),
[workflow usage](../../costs/requirements/workflow-step-usage.md) and
[pull requests](../../integrations/requirements/github-pr-statistics.md).

## Requirements

### REQ-UI-STATS-OVERVIEW-001: Shared header and numbers

**Intent:** A user finds the same controls in the same place on every Statistics page.

#### Acceptance criteria

- **AC-UI-STATS-OVERVIEW-001.1:** Overview, Token usage and Workflows shall follow the page title in a fixed place that does not move with the page's content. The period and Copy shall be at the end of the header. All three pages shall use the same content width.
- **AC-UI-STATS-OVERVIEW-001.2:** The periods shall read 7 days, 30 days and All time. Existing links and the default period shall keep their meaning.
- **AC-UI-STATS-OVERVIEW-001.3:** On phones, the header shall show the active period. Opening it shall show all three periods together. Copy shall be in an actions menu. Nothing shall cause horizontal page scrolling at 360px.
- **AC-UI-STATS-OVERVIEW-001.4:** Large counts shall be shortened, and money shall use two decimals. A nonzero amount that would round to zero shall say that it is smaller. The exact value shall be available by pointing, by focus and to assistive technology, and copied text shall use exact values.
- **AC-UI-STATS-OVERVIEW-001.5:** Dates, weekdays, numbers and all labels shall follow the selected language.
- **AC-UI-STATS-OVERVIEW-001.6:** Workflows shall keep its filters, metrics, rows, drill-down and states.

### REQ-UI-STATS-OVERVIEW-002: Overview content

**Intent:** A user sees results, effort and cost for the period on one screen.

#### Acceptance criteria

- **AC-UI-STATS-OVERVIEW-002.1:** One totals strip shall show completed tasks of all tasks, agent time, cost, code changes and sessions. With usage history off, cost shall be absent and the other totals shall remain.
- **AC-UI-STATS-OVERVIEW-002.2:** The completed-tasks chart shall show every day, week or month of the period. A period without completions shall have no bar.
- **AC-UI-STATS-OVERVIEW-002.3:** The activity grid shall show the last 16 weeks for every selected period and shall say so. It shall also name the weekday with the most completed tasks in the selected period, when there is one.
- **AC-UI-STATS-OVERVIEW-002.4:** One Repositories table shall show completed of all tasks, agent time and lines changed for each repository. It shall replace the separate repository cards, ranking and leaders, and its columns shall be sortable.
- **AC-UI-STATS-OVERVIEW-002.5:** Tasks by time shall switch between the longest and the quickest tasks with agent time.
- **AC-UI-STATS-OVERVIEW-002.6:** Pull request statistics shall follow these sections. Model rankings shall be offered by Token usage instead of Overview.
- **AC-UI-STATS-OVERVIEW-002.7:** Each section shall load, fail and retry on its own. A failed cost read shall not hide another total. Loading and failure shall not look like zero.
- **AC-UI-STATS-OVERVIEW-002.8:** Phones shall show every section in one column with every repository value available. Chart and grid values shall be available by touch and keyboard.

## Out of scope

- New Overview figures, custom periods and dashboards that users arrange.
- Changes to how tasks, sessions, commits or pull requests are counted.

## Implementation plans

- [Statistics pages redesign](../../../plans/stats-redesign/plan.md)
