---
title: "Workflow Step Usage"
description: "See the time and estimated cost a task and a workspace spend in each workflow step, and what each number counts."
---

# Workflow Step Usage

This page is for people who run tasks through workflows. It defines the time and cost that Kandev reports for each workflow step, and the limits of those numbers.

Costs are estimates based on list prices or on what the provider reported. They are not invoices.
The views work without any plugin and do not depend on the usage history feature toggle.

## Where to look

| Question | View |
| --- | --- |
| Where is this task spending? | **Usage > Workflow** on the task |
| What happened on each visit? | **View full breakdown** from that tab |
| Where does the workspace spend? | **Stats > Workflows** |

On a phone, **Usage** is in the task's navigation sheet. The full breakdown opens as a full-height view with **Steps** and **Timeline** tabs.

The task views always cover the whole task, across all of its sessions, for its whole life.

## Visits and returns

A **visit** is one stay of a task in a step, from the move into the step until the next move.
A **return** is a second or later visit to the same step.
Time that the task spent completed, cancelled or archived is not part of any visit.

## Metrics

| Metric | What it counts |
| --- | --- |
| Elapsed | Time in the step while the task was open. |
| Active | Time in which at least one agent was working. Parallel agents count once. |
| Waiting | Elapsed minus active. Permission requests, questions for you and external workflow waits are named when recorded. |
| Turns | Agent turns that started in the step. |
| Tokens | Accepted input, cache and output tokens. Reasoning tokens that a provider counts inside output are marked as included. |
| Estimated cost | The cost of accepted usage, including usage corrections. |
| Share | The step's part of the cost. |

A turn belongs to the step where it started. If the task moves while the turn runs, the turn's tokens and cost stay with the first step, and the time is split at the move.

## Workspace statistics

**Stats > Workflows** adds up the same numbers across the tasks of the selected workspace. Ephemeral and automation tasks are not included.

Filter by range, workflow, repository, agent and model. The filters are part of the page address, so you can share a view.

- Usage counts by the time it happened, turns by the time they started. Time is clipped to the range.
- A task that only waited during the range still counts its waiting time.
- **Median** and **P90** use the full elapsed time of visits that ended in the range. Open visits are left out. **Sample** is the number of visits they use.
- **Coverage** is the share of turns that have usage, a price and known timing.
- **Per task** divides a row's amounts by the number of different tasks in that step.
- **Per completed task** is the lifetime cost of the tasks whose latest completion falls in the range, divided by their number.
- **Repeat spend** is the cost of return visits.
- **Return share** is the share of tasks that entered a step again.

With an agent or model filter, usage, turns and active time cover only the matching work. Elapsed, waiting, median and P90 are unavailable, because time in a step does not belong to one agent or model.

Open a step to list the tasks behind it. Their amounts follow the current filters and add up to the row.
**Open whole-task breakdown** leaves the filters behind and shows the task's full history.

## Unknown and partial values

Kandev does not replace a missing value with zero.

- **Unknown** means there is no recorded value, for example cost for a model with no known price.
- A value followed by **+** is partial: it adds what is known and omits something.
- **Unattributed** holds work that Kandev cannot place in any step.
- **Removed step** is a deleted step with no recorded name.
- **Other steps** combines steps that cannot be confirmed as part of this workspace, such as those of a task moved from another one.

### Older tasks

Kandev does not rebuild history from chat messages. For work recorded before this feature:

- Elapsed and active time are partial, and waiting is unavailable.
- A task that was closed without a recorded closing time has no elapsed time for its last step.
- Completed tasks without a recorded completion time are left out of **Per completed task**. The page shows how many.
- A task whose breakdown does not match its recorded usage is left out of the statistics. The page shows how many.
- Usage without a recorded step appears under **Unattributed**.

## Related

- [Tasks and workflows](tasks-and-workflows.md)
- [Token usage and retained costs](usage-history.md)
