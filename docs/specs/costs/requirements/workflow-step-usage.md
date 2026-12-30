---
status: draft
system: costs
created: 2026-12-28
owners:
  - kandev
---

# Workflow Step Usage Requirements

## Overview

Developers and teams can see the time, turns, tokens and cost that each workflow
step consumed, for one task and across a workspace. The costs system owns this
contract because it owns accounting semantics and cost projections. The
[transition ledger](../../tasks/requirements/workflow-task-step-transition-ledger.md)
supplies step boundaries. [Conversation usage](conversation-usage.md) keeps the
rules for accepting and pricing usage.

Source request: [issue 6029](https://github.com/kdlbs/kandev/issues/6029).

## Terminology

- **Visit:** One accepted entry into a workflow step.
- **Return:** A visit to a step that the same task has visited before.
- **Agent time:** The time in which at least one agent of the task was running. Agents that run at the same time count once. It is the only duration this capability reports.
- **Typical visit:** The median agent time of finished visits.
- **Slow visit:** The 90th percentile of the same values.
- **Rework:** Spend on returns.
- **Closed task:** A completed, cancelled or archived task. A failed task stays open because it can be retried.
- **Unattributed:** Accepted usage or turns with no reliable step evidence.
- **Unresolved visit:** Work with a known step and an unknown visit.

## Requirements

### REQ-COSTS-STEP-USAGE-001: Durable step evidence

**Intent:** New tasks keep the evidence that step reporting needs.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-001.1:** Usage shall belong to the visit in which its turn started, including when it arrives after a step change or restart. This shall hold for fresh, resumed, queued, automated, manual and child execution.
- **AC-COSTS-STEP-USAGE-001.2:** Session deletion shall not change the step attribution of usage and corrections, the turn counts or the times recorded after this capability is active.
- **AC-COSTS-STEP-USAGE-001.3:** Closing or reopening a task shall record when it happened. A closed task's agent time shall not grow. Reopening without a step change shall continue the same visit.
- **AC-COSTS-STEP-USAGE-001.4:** Agent time shall not grow while no agent runs. This includes a task that waits for the user, a recorded approval or question inside an open turn, a queued task and an external wait. It shall grow when another agent of the task is running.
- **AC-COSTS-STEP-USAGE-001.5:** A visit recorded after activation shall keep a readable step and workflow name after that step or workflow is renamed or removed.
- **AC-COSTS-STEP-USAGE-001.6:** Duplicate notifications and repeated imports shall not duplicate step totals. Native accounting shall remain independent of history settings; enabled selected reporting and coverage shall follow [saved usage consistency](workflow-usage-consistency.md).

### REQ-COSTS-STEP-USAGE-002: Consistent measurements

**Intent:** Both views report the same numbers from one set of definitions.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-002.1:** Step rows plus Unattributed shall equal the task's accepted tokens and cost, including applied and reversed corrections. Their turns shall equal the task's distinct counted turns.
- **AC-COSTS-STEP-USAGE-002.2:** Overlapping executions shall contribute their combined span once to agent time.
- **AC-COSTS-STEP-USAGE-002.3:** Execution intervals shall be split at visit boundaries. Tokens and cost shall never be divided by duration.
- **AC-COSTS-STEP-USAGE-002.4:** A turn shall count once, including a turn without usage. Child usage shall be included once and shown separately. Separately tracked tasks shall not be merged.
- **AC-COSTS-STEP-USAGE-002.5:** Missing prices shall read as unknown and measured zero as zero. A subtotal that omits unpriced usage shall be marked partial.
- **AC-COSTS-STEP-USAGE-002.6:** When timing evidence is incomplete, agent time shall be marked partial. Totals that include such a value shall be marked partial. Typical and slow visit shall leave such visits out.
- **AC-COSTS-STEP-USAGE-002.7:** Historical ownership shall use only recorded step or visit evidence. Work with a known step shall keep its step total as an unresolved visit. All other work shall be Unattributed.
- **AC-COSTS-STEP-USAGE-002.8:** No view, copied text or response of this capability shall report elapsed or waiting time.

### REQ-COSTS-STEP-USAGE-003: Task breakdown

**Intent:** A developer can find what a task's time and budget went to.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-003.1:** The Usage control shall offer Conversation, selected by default, and Workflow in one compact row with the running state and Close. Switching chat sessions shall leave the Workflow view unchanged.
- **AC-COSTS-STEP-USAGE-003.2:** Workflow shall show the workflow name and the task's estimated cost, agent time, tokens and turns. Selecting one of the four shall choose what the step bar and rows show. The bar shall split the total by step. Each step shall have a readable name, value and share, and one color in every task view. The first selection shall be cost, or agent time when the task has no cost above zero.
- **AC-COSTS-STEP-USAGE-003.3:** Expanding a step shall list its visits in time order with start, agent time, turns, tokens, cost, sessions, agent profiles and models. Returns shall be marked without stating a cause. Both task views shall say when older visits are not shown and load them on request.
- **AC-COSTS-STEP-USAGE-003.4:** Full breakdown shall open a task panel with the four metrics, the split by step, the task's visits in order sized by agent time, token categories, child contributions and cost sources. Included token categories shall be marked as included.
- **AC-COSTS-STEP-USAGE-003.5:** The current step shall be marked. The view shall say whether an agent is running or the task waits for the user. Values shall update while the task runs, without a page reload, including after a reconnect. A late response shall not replace newer values.
- **AC-COSTS-STEP-USAGE-003.6:** Before the first turn an empty state shall explain what will appear. A visited step without agent work shall be listed as such. Loading and failed reads shall not appear as zero, and a failed refresh shall keep known values and offer a retry.
- **AC-COSTS-STEP-USAGE-003.7:** Phones shall offer the same information through a drawer and a full-height view, with one metric per row, targets of at least 44px and no horizontal page scrolling.
- **AC-COSTS-STEP-USAGE-003.8:** All controls shall work with a keyboard. Pointing at, focusing or tapping any part of a bar shall show its name, value and share. Bars and charts shall have text equivalents, and color shall never be the only way to identify a step or model. Copy shall be localized.
- **AC-COSTS-STEP-USAGE-003.9:** Conversation shall show the session's cost, tokens and share of input read from cache, the mix of token categories, and the tokens of up to 12 recent turns with the last one marked. Last turn details, coverage, price source and subscription notes shall stay available. A value that was not recorded shall not appear as zero.

### REQ-COSTS-STEP-USAGE-004: Workspace statistics

**Intent:** A team can see where time and spend concentrate and compare workflows.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-004.1:** Stats shall offer Workflows with range, workflow, repository, agent profile and model filters in the current workspace. It shall work with no plugin and with usage history on or off.
- **AC-COSTS-STEP-USAGE-004.2:** The view shall show estimated cost, agent time, tokens and turns, and selecting one shall choose what the step rows compare. Each step row shall show a bar, the value, its share, the amount per task, typical visit, slow visit and tasks. Expanding a row shall add the other metrics, visits, sample size and coverage. Amounts per task shall divide by distinct tasks in that step.
- **AC-COSTS-STEP-USAGE-004.3:** Usage shall count by its effective time and turns by their start. Agent time shall be clipped to the range. A visit shall count when it was entered in the range or has work in it. Typical and slow visit shall use the full agent time of visits that ended in the range and had agent work, and exclude open visits.
- **AC-COSTS-STEP-USAGE-004.4:** Cost per completed task shall use the lifetime cost of tasks whose latest completion falls in the range, with its trend and cohort size. With no completed task it shall say so. Tasks completed before completion times were recorded shall be excluded and disclosed.
- **AC-COSTS-STEP-USAGE-004.5:** The view shall show cost by step and model, the share of tasks with a return, and rework with its share of cost.
- **AC-COSTS-STEP-USAGE-004.6:** With an agent or model filter, every value shall cover matching work only, including typical and slow visit.
- **AC-COSTS-STEP-USAGE-004.7:** Selecting a step shall list contributing tasks in pages. Their values under the current filters shall sum to its row. Opening a task shall show its unfiltered lifetime breakdown, labelled as the whole task.
- **AC-COSTS-STEP-USAGE-004.8:** Reads shall reveal nothing from workspaces the user cannot access. A step from an inaccessible workspace shall keep the task's own amounts under a generic label, also after its workflow is deleted. A step whose workspace cannot be verified shall use the same label.
- **AC-COSTS-STEP-USAGE-004.9:** On the reference dataset, a 30-day report shall load in at most 2 seconds and a task breakdown in at most 300 milliseconds at P95, on SQLite and PostgreSQL.
- **AC-COSTS-STEP-USAGE-004.10:** Phones shall offer the same filters, metrics and drill-down without horizontal page scrolling.

## Out of scope

- Reconstructing past transitions, completions or ownership from chat text.
- Explaining why a task returned to a step.
- Reporting how long a task waited or stayed in a step.
- Invoices, budgets, alerts and cross-workspace reports.
- Changes to native usage acceptance, pricing or repair. Selected display contributions are extended by [saved usage consistency](workflow-usage-consistency.md).

## Implementation plans

- [Workflow step usage](../../../plans/workflow-step-usage/plan.md)
- [Workflow step usage: agent time and refreshed views](../../../plans/workflow-step-usage-refresh/plan.md)

- [Workflow usage consistency](../../../plans/workflow-usage-consistency/plan.md)
