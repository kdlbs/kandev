---
title: "Workflow Step Usage"
description: "See the time and estimated cost a task and a workspace spend in each workflow step, and what each number counts."
---

# Workflow Step Usage

This page is for people who run tasks through workflows. It defines the time and cost that Kandev reports for each workflow step, and the limits of those numbers.

Costs are estimates based on list prices or on what the provider reported. They are not invoices.
The views work without a plugin. With Usage History enabled, they use published saved usage when available. With it disabled, they show agent-reported usage.

## Where to look

| Question | View |
| --- | --- |
| Where is this task spending? | **Usage > Workflow** on the task |
| What happened on each visit? | **Full breakdown** from that tab, or **+ > Workflow usage** in the desktop task workbench |
| Where does the workspace spend? | **Stats > Workflows** |

On a phone, **Usage** is in the task's navigation sheet. The full breakdown opens as a full-height view.

The task views always cover the whole task, across all of its sessions, for its whole life.

## Read the task views

The top row says whether an agent is **Running** or the task is **Waiting for you**. Agent time counts up only while an agent runs.

Choose **Est. cost**, **Agent time**, **Tokens** or **Turns** to change what the step bar and the rows show. A task without a cost opens on agent time.

Each step has its own color. Point at a part of a bar, tap it, or move to it with the arrow keys to see its name, value and share. Open a step to list its visits.

The full breakdown adds the **Path of the task**. It shows the visits in order, sized by agent time, so pauses take no space.

The **Conversation** tab covers the current chat session: its cost, its mix of tokens, and the tokens of up to 12 recent turns.

## Visits and returns

A **visit** is one stay of a task in a step, from the move into the step until the next move.
A **return** is a second or later visit to the same step.

## Metrics

| Metric | What it counts |
| --- | --- |
| Agent time | Time in which at least one agent was running. Parallel agents count once. Time in which the task waits for you, sits idle or is closed does not count. |
| Turns | Agent turns that started in the step. |
| Tokens | Accepted input, cache and output tokens. Reasoning tokens that a provider counts inside output are marked as included. |
| Estimated cost | The cost of accepted usage, including usage corrections. |
| Share | The step's part of the metric you chose. |

A turn belongs to the step where it started. If the task moves while the turn runs, the turn's tokens and cost stay with the first step, and the agent time is split at the move.

Usage saved by a plugin, such as Session Cost, is usually a daily amount for one session. It belongs to a step when every turn of that session on that day ran in the same step. If the session worked in more than one step on that day, the amount appears under **Unattributed**. A plugin can also save a lifetime total with no date, which always stays **Unattributed**. The task total includes it in all cases.

## When an agent and a plugin report the same work

Kandev uses one source for each amount and never adds the two:

- If the agent reported tokens and cost for every finished turn, Kandev uses the agent's amounts.
- If the agent reported complete tokens but no cost, and at least as many tokens as the plugin, Kandev uses the agent's tokens. It uses the plugin's cost when that cost has a better basis than the agent's.
- If the agent reported zero, nothing, only some of the turns, or fewer tokens without a reported cost, Kandev uses the plugin's amounts.

## Workspace statistics

**Stats > Workflows** adds up the same numbers across the tasks of the selected workspace. Ephemeral and automation tasks are not included.

Filter by range, workflow, repository, agent and model. The filters are part of the page address, so you can share a view.

- Usage counts by the time it happened, turns by the time they started. Agent time is clipped to the range. A daily plugin amount that starts before the range and overlaps it counts in full and is marked as incomplete.
- A task that only waited during the range is not counted.
- **Typical visit** is the median agent time of visits that ended in the range. **Slow visit** is the time that 9 out of 10 of them stayed under. Open visits and visits without agent work are left out.
- **Finished visits measured** is the number of visits those two values use.
- **Coverage** is the share of turns that have usage, a price and known timing.
- **Per task** divides a row's value by the number of different tasks in that step.
- **Cost per completed task** is the lifetime cost of the tasks whose latest completion falls in the range, divided by their number.
- **Rework** is the cost of return visits. It also shows how many tasks entered a step again.

With an agent or model filter, every value covers only the matching work. That includes typical and slow visit.

Open a step to list the tasks behind it. Their amounts follow the current filters and add up to the row.
Open a task to leave the filters behind and see its full history.

## Unknown and partial values

Kandev does not replace a missing value with zero.

- **Unavailable** means there is no recorded cost or token value. **Unknown** means a time or other detail could not be determined.
- A value followed by **+** is partial: it adds what is known and omits something.
- **Unattributed** holds work that Kandev cannot place in any step.
- **Removed step** is a deleted step with no recorded name.
- **Other steps** combines steps that cannot be confirmed as part of this workspace, such as those of a task moved from another one.

### Older tasks

Kandev does not rebuild history from chat messages. For work recorded before this feature:

- Agent time is partial, and those visits are left out of typical and slow visit.
- Completed tasks without a recorded completion time are left out of **Cost per completed task**. The page shows how many.
- A task whose breakdown does not match its recorded usage is left out of the statistics. The page shows how many.
- Usage without a recorded step appears under **Unattributed**.

## Related

- [Tasks and workflows](tasks-and-workflows.md)
- [Token usage and retained costs](usage-history.md)
