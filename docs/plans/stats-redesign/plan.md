---
created: 2027-01-01
status: implemented
requirements:
  - REQ-COSTS-USAGE-EXPLORE-002
  - REQ-COSTS-USAGE-EXPLORE-003
  - REQ-UI-STATS-OVERVIEW-001
  - REQ-INTEGRATIONS-GITHUB-PR-STATS-001
  - REQ-UI-STATS-OVERVIEW-002
  - REQ-TASKS-DAILY-ACTIVITY-001
  - REQ-TASKS-COMPLETION-STATS-001
  - REQ-UI-STATS-CALENDAR-LABELS-001
  - REQ-COSTS-USAGE-EXPLORE-001
  - REQ-COSTS-TOKEN-USAGE-004
  - REQ-COSTS-USAGE-EXPLORE-004
system_design:
  - ../../specs/costs/system-design/token-usage-exploration.md
  - ../../specs/ui/system-design/stats-overview.md
  - ../../specs/integrations/system-design/github-pr-statistics.md
  - ../../specs/tasks/system-design/daily-activity-statistics.md
  - ../../specs/tasks/system-design/completion-statistics.md
  - ../../specs/ui/system-design/stats-calendar-labels.md
  - ../../specs/costs/system-design/token-usage.md
legacy_specs: []
---

# Implementation Plan: Statistics pages redesign

## Overview

Make the Statistics pages easier to read and let users explore usage by model, agent,
task, session and date. The user chose a tidy dashboard with a details panel, one color
per model, and an agent dimension. Each work order leaves all three pages working.

## Scope

### In scope

- One header, width and number format for Overview, Token usage and Workflows.
- A shorter Overview with one repositories table and a 16-week activity grid.
- A Token usage page with a stacked chart, one Partial data control, agents and details.
- Report support for agents, splits and task titles, and a horizon for daily activity.

### Out of scope

- Changes to how usage is collected, priced or retained.
- New Workflows content, custom periods and period comparison.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Report (01).** Extend the existing token usage endpoint. `agent_client` is already
  stored in facts and summaries, so there is no migration or history rebuild.
- **Shell (02).** Extract one shell and one number format from the three pages.
- **Overview (03).** Reuse the existing section loading and endpoints.
- **Token usage (04, 05).** Build columns with a pure function, draw them with the
  installed `recharts`, and load details only after a selection.

This is the simplest sufficient approach: it adds no endpoint, table, dependency or toggle.

Amended criteria: token usage 004.1 and 004.13, daily activity 001.4 and 001.5, completion
statistics 001.7, calendar labels 001.5, and GitHub statistics 001.1.

## UI mocks

Images are in `mocks/stats-redesign/` in the task artifacts folder, outside the repository. The mock
source stays there too, because the user keeps mocks out of pull requests. Before views are
redrawn from the user's current screenshots, and the phone from source. Numbers are samples.

| View  | Shows                                                    | Criteria                                              |
| ----- | -------------------------------------------------------- | ----------------------------------------------------- |
| UI-01 | Overview on desktop, before and after                    | AC-UI-STATS-OVERVIEW-001.1, 002.1 to 002.6            |
| UI-02 | Token usage, Models, with details, before and after      | AC-COSTS-USAGE-EXPLORE-001.1 to 001.7, 003.1 to 003.4 |
| UI-03 | Token usage, Agents, with details                        | AC-COSTS-USAGE-EXPLORE-002.1 to 002.3, 003.3, 003.4   |
| UI-04 | Token usage on a phone, before and after, with the sheet | AC-COSTS-USAGE-EXPLORE-004.1                          |
| UI-05 | Overview, period menu and Workflows on a phone           | AC-UI-STATS-OVERVIEW-001.3, 002.8                     |
| UI-06 | Workflows on desktop                                     | AC-UI-STATS-OVERVIEW-001.1, 001.6                     |
| UI-07 | Partial data, no result for filters, failed details      | AC-COSTS-USAGE-EXPLORE-001.2, 003.5, 003.6            |

Required structure:

- Header: title, tabs, then period and Copy at the end. On phones the first row has the
  title, period menu and actions, and the second row has the tabs.
- Overview: totals; completed tasks beside activity; repositories beside tasks by time; pull requests.
- Token usage: totals; Partial data; chart above table. Details stand to the right of both
  and never cover them. The page has one vertical scroll area.
- Table order is Models, Agents, Tasks, Sessions, Days, Months. Filters are at the end of that row.
- Phone details open from the bottom with their own scroll area and a close button.

Other spacing and sample content are illustrative.

## Tests

| Criteria                           | Evidence                                                                  |
| ---------------------------------- | ------------------------------------------------------------------------- |
| EXPLORE-002.2, 002.4, 002.5, 003.2 | `usage_report_agent_test.go`, extended scan, handler and PostgreSQL tests |
| EXPLORE-001.3 to 001.6             | `token-usage-series.test.ts`, `usage-entry-colors.test.ts`                |
| EXPLORE-003.4, 003.5, 003.7        | `token-usage-panel.test.tsx`                                              |
| OVERVIEW-001.4, 001.5              | `stats-format.test.ts`                                                    |
| OVERVIEW-002.2, 002.3              | `overview-series.test.ts`                                                 |
| DAILY-ACTIVITY-001.4, 001.5        | `stats_handlers_test.go`, `stats_daily_activity_integration_test.go`      |

## E2E tests

Existing navigation, GitHub range, workflows, calendar label, read recovery and usage history
specs are adapted in the order that changes their page. New `stats-overview`,
`stats-usage-agents` and their `mobile-` pairs cover the new journeys. The agents journey
uses real usage and the real backend. CI runs the remaining suites.

## Work orders

- [x] [Task 01: Report usage by agent](task-01-agent-usage-report.md)
- [x] [Task 02: Share one Statistics header and number format](task-02-stats-shell.md)
- [x] [Task 03: Rebuild Overview](task-03-overview.md)
- [x] [Task 04: Rebuild the Token usage page](task-04-token-usage-page.md)
- [x] [Task 05: Add agents and the details panel](task-05-agents-and-details.md)

Tasks 01 and 02 are independent. Task 03 follows 02. Task 04 follows 01 and 02. Task 05 follows 04.

## Verification results

All five work orders have current passing receipts from the delivery refresh. Statistics Vitest passed
21 files and 181 tests. Web typecheck, lint, i18n checks and parity passed. The current stats E2E run
passed 22 desktop and 15 phone tests; each project skipped its optional Session Cost startup case
because no package was configured. The native usage-history restart journeys passed on both devices.
Desktop calendar labels passed in Los Angeles, UTC and Tokyo, and the phone bucket-tap attribution passed.
The E2E web build succeeded. SQLite report, scan-budget and handler tests passed. PostgreSQL was not run
locally, so CI covers that cohort. Specification and public documentation validation passed. Phone evidence
uses Playwright phone emulation. Physical-device validation was unavailable and remains a follow-up
closure gate for device-specific touch behavior.

## Risks

- **Totals that disagree.** Summary and fact paths must group agents and currencies equally.
  Task 01 proves this before any page depends on it.
- **Busy reports.** Token usage makes one more request per page, and details add up to two.
  Analytics reads share a small number of slots. Details load last and can be cancelled.
- **Removed Overview figures.** Files changed, messages, tool-call share, best month and best
  year are no longer shown. Model ranking moves, so it is absent from Overview when usage history is off.
- **Changed test labels.** Period and tab names change, which affects several browser tests.

## Open questions

None.
