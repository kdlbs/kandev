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
- **Elapsed:** Time from entry until exit, terminal state or now, excluding time while the task was closed.
- **Active:** The union of supported execution intervals inside a visit.
- **Agent time:** The sum of those intervals without merging overlaps.
- **Waiting:** Elapsed minus active, when timing coverage is reliable.
- **Closed task:** A completed, cancelled or archived task. A failed task stays open because it can be retried.
- **Unattributed:** Accepted usage or turns with no reliable step evidence.
- **Unresolved visit:** Work with a known step and an unknown visit.

## Requirements

### REQ-COSTS-STEP-USAGE-001: Durable step evidence

**Intent:** New tasks keep the evidence that step reporting needs.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-001.1:** Usage shall belong to the visit in which its turn started, including when it arrives after a step change or restart. This shall hold for fresh, resumed, queued, automated, manual and child execution.
- **AC-COSTS-STEP-USAGE-001.2:** Session deletion shall not change the step attribution of usage and corrections, the turn counts or the times recorded after this capability is active.
- **AC-COSTS-STEP-USAGE-001.3:** Closing or reopening a task shall record when it happened. A closed task's elapsed time shall not grow. Reopening without a step change shall continue the same visit and exclude the closed period. When a closing time was never recorded, elapsed and waiting shall be unavailable for the affected visit instead of running to now.
- **AC-COSTS-STEP-USAGE-001.4:** Time spent on a recorded approval or question shall count as waiting, not active, even while a turn is open. It shall count as active when another execution is running.
- **AC-COSTS-STEP-USAGE-001.5:** A visit recorded after activation shall keep a readable step and workflow name after that step or workflow is renamed or removed.
- **AC-COSTS-STEP-USAGE-001.6:** Duplicate notifications, repeated imports and usage history settings shall not change step totals.

### REQ-COSTS-STEP-USAGE-002: Consistent measurements

**Intent:** Both views report the same numbers from one set of definitions.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-002.1:** Step rows plus Unattributed shall equal the task's accepted tokens and cost, including applied and reversed corrections. Their turns shall equal the task's distinct counted turns.
- **AC-COSTS-STEP-USAGE-002.2:** Overlapping executions shall contribute their combined span once to active time. Agent time shall remain available separately.
- **AC-COSTS-STEP-USAGE-002.3:** Execution intervals shall be split at visit boundaries. Tokens and cost shall never be divided by duration.
- **AC-COSTS-STEP-USAGE-002.4:** A turn shall count once, including a turn without usage. Child usage shall be included once and shown separately. Separately tracked tasks shall not be merged.
- **AC-COSTS-STEP-USAGE-002.5:** Missing prices shall read as unknown and measured zero as zero. A subtotal that omits unpriced usage shall be marked partial.
- **AC-COSTS-STEP-USAGE-002.6:** When timing evidence is incomplete, active time shall be marked partial and waiting shall be unavailable. The missing time shall not be called idle. Totals and statistics that omit an unavailable value shall be marked partial.
- **AC-COSTS-STEP-USAGE-002.7:** Historical ownership shall use only recorded step or visit evidence. Work with a known step shall keep its step total as an unresolved visit. All other work shall be Unattributed.
- **AC-COSTS-STEP-USAGE-002.8:** A waiting reason shall appear only where it was recorded. Remaining waiting time shall be unclassified.

### REQ-COSTS-STEP-USAGE-003: Task breakdown

**Intent:** A developer can find what a task's time and budget went to.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-003.1:** The Usage control shall offer Conversation, selected by default, and Workflow. Switching chat sessions shall leave the Workflow view unchanged.
- **AC-COSTS-STEP-USAGE-003.2:** Workflow shall show the workflow name, elapsed, active, turns, tokens and cost, then steps in workflow order. A selected metric shall show a bar and a readable value per step.
- **AC-COSTS-STEP-USAGE-003.3:** Expanding a step shall list its visits in time order with start, end, active, waiting, turns, tokens, cost, sessions, agent profiles and models. Returns shall be marked without stating a cause. Both task views shall say when older visits are not shown and load them on request.
- **AC-COSTS-STEP-USAGE-003.4:** View full breakdown shall open a task panel with every metric, a visit timeline, token categories, child contributions, waiting reasons and cost sources. Included token categories shall be marked as included.
- **AC-COSTS-STEP-USAGE-003.5:** The current step shall be marked and shall update while the task runs, without a page reload, including after a reconnect. A late response shall not replace newer values.
- **AC-COSTS-STEP-USAGE-003.6:** Before the first turn an empty state shall explain what will appear. Steps with waiting time and no turns shall be listed. Loading and failed reads shall not appear as zero, and a failed refresh shall keep known values and offer a retry.
- **AC-COSTS-STEP-USAGE-003.7:** Phones shall offer the same information through a drawer and a full-height view, with one metric per row, targets of at least 44px and no horizontal page scrolling.
- **AC-COSTS-STEP-USAGE-003.8:** All controls shall work with a keyboard. Bars and timelines shall have text equivalents. Copy shall be localized.

### REQ-COSTS-STEP-USAGE-004: Workspace statistics

**Intent:** A team can see where time and spend concentrate and compare workflows.

#### Acceptance criteria

- **AC-COSTS-STEP-USAGE-004.1:** Stats shall offer Workflows with range, workflow, repository, agent profile and model filters in the current workspace. It shall work with no plugin and with usage history on or off.
- **AC-COSTS-STEP-USAGE-004.2:** Each step row shall show tasks, visits, turns, tokens, cost, share of cost, active, waiting, median, P90, sample size and coverage. A per-task mode shall divide by distinct tasks in that step.
- **AC-COSTS-STEP-USAGE-004.3:** Usage shall count by its effective time and turns by their start. Time shall be clipped to the range. A visit that spans the range with no activity in it shall still count its time. Median and P90 shall use full elapsed durations of visits that ended in the range and exclude open visits.
- **AC-COSTS-STEP-USAGE-004.4:** Cost per completed task shall use the lifetime cost of tasks whose latest completion falls in the range, with its trend and cohort size. Tasks completed before completion times were recorded shall be excluded and disclosed.
- **AC-COSTS-STEP-USAGE-004.5:** The view shall show cost by step and model, the share of tasks with a return, and spend on returns.
- **AC-COSTS-STEP-USAGE-004.6:** With an agent or model filter, usage, turns and active time shall cover matching work. Elapsed, waiting, median and P90 shall be unavailable, with an explanation.
- **AC-COSTS-STEP-USAGE-004.7:** Selecting a step shall list contributing tasks in pages. Their values under the current filters shall sum to its row. Opening a task shall show its unfiltered lifetime breakdown, labelled as the whole task.
- **AC-COSTS-STEP-USAGE-004.8:** Reads shall reveal nothing from workspaces the user cannot access. A step from an inaccessible workspace shall keep the task's own amounts under a generic label, also after its workflow is deleted. A step whose workspace cannot be verified shall use the same label.
- **AC-COSTS-STEP-USAGE-004.9:** On the reference dataset, a 30-day report shall load in at most 2 seconds and a task breakdown in at most 300 milliseconds at P95, on SQLite and PostgreSQL.
- **AC-COSTS-STEP-USAGE-004.10:** Phones shall offer the same filters, metrics and drill-down without horizontal page scrolling.

## Out of scope

- Reconstructing past transitions, completions or ownership from chat text.
- Explaining why a task returned to a step.
- Invoices, budgets, alerts and cross-workspace reports.
- Changes to how usage is accepted, priced or repaired.

## Implementation plans

- [Workflow step usage](../../../plans/workflow-step-usage/plan.md)
