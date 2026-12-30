---
status: draft
system: costs
requirements:
  - REQ-COSTS-STEP-USAGE-001
  - REQ-COSTS-STEP-USAGE-002
  - REQ-COSTS-STEP-USAGE-003
  - REQ-COSTS-STEP-USAGE-004
---

# Workflow Step Usage System Design

## Purpose and boundaries

One calculator turns recorded evidence into visits and measurements. The task
breakdown and Stats both use it, so they cannot define a metric differently.
Usage acceptance, pricing and corrections stay in
[conversation usage](conversation-usage.md). The original implementation reads live task ledgers. The planned
[workflow usage consistency extension](workflow-usage-consistency.md) replaces
enabled display amounts and their reconciliation with selected retained
contributions, while preserving native ledger integrity and time/turn evidence.
The native-only read and reconciliation sections below describe the disabled
fallback; the extension is authoritative for enabled monetary/token reads.

## Requirement mapping

| Requirement | Sections |
| --- | --- |
| REQ-COSTS-STEP-USAGE-001 | Existing evidence, Evidence additions |
| REQ-COSTS-STEP-USAGE-002 | Calculator |
| REQ-COSTS-STEP-USAGE-003 | Task read, Task interface |
| REQ-COSTS-STEP-USAGE-004 | Stats read, Stats interface, Performance |

## Existing evidence

| Need | Source | Gap |
| --- | --- | --- |
| Visit start and end | `task_step_transitions` | No name after a step is removed |
| Turn ownership | `workflow_step_id_at_start`, `workflow_step_transition_id_at_start` in turn metadata | A failed step read creates an unstamped turn |
| Usage ownership | `task_usage_events.turn_id` | Turns cascade on session deletion while usage survives |
| Correction ownership | `task_usage_corrections.payload` turn IDs | No step evidence, so attribution is lost with the destination turn |
| Turn interval | `task_session_turns.started_at`, `completed_at` | Abandoned turns end at their start time |
| Child interval | `task_session_subagents.observed_at`, `settled_at` | None for settled children |
| Closing time | `tasks.archived_at` | `tasks.state` changes have no timestamp |

## Evidence additions

All additions are additive and written in the transaction that owns the fact.
Existing rows are not backfilled.

- **Usage attribution.** Add nullable `workflow_step_id` and
  `workflow_transition_id` to `task_usage_events`. `AcceptTaskUsageEvent` copies
  them from the owning turn's stamps. Events without a turn or stamp store NULL.
- **Correction attribution.** Add nullable `step_stamps` to `task_usage_corrections`.
  It is a JSON array parallel to `payload`, holding the destination turn's step and
  transition for each add and move. `Apply` writes it in the receipt transaction. It
  stays outside `payload`, so reviewed digests, inverse digests and undo are unchanged.
- **Names and provenance.** Add nullable `to_workspace_id`, `to_workflow_name` and
  `to_workflow_step_name` to `task_step_transitions`. `recordStepTransition` reads all
  three from the destination workflow and step in its transaction. They are never
  updated, including by task transfer. A set `to_workspace_id` also marks a visit
  recorded with full time evidence.
- **Closing and reopening.** Add `task_closure_events` with `id`, `task_id`,
  `kind` (`completed`, `cancelled`, `archived`, `reopened`) and `occurred_at`.
  Index `(task_id, id)` and `(kind, occurred_at)`. Every `tasks.state` or
  `archived_at` mutator calls one helper when the closed status changes. A source
  scan test pins the mutators, as `TestStepTransitionWritersArePinned` does for steps.
- **Pauses.** Add `task_turn_pauses` with `turn_id`, `task_id`, `session_id`,
  `kind` (`user_input`, `permission`), `pending_id`, `started_at` and `ended_at`,
  unique on `(turn_id, kind, pending_id)`. Creating a permission or clarification
  request opens a row. Its resolution or the end of its turn closes it. Database
  triggers on both dialects maintain the rows, so every message writer is covered.
- **Deleted sessions.** Add `task_deleted_session_intervals` with `task_id`,
  `session_id`, `turn_id`, `kind` (`turn`, `child`), `agent_profile_id`, step and
  transition stamps, `started_at`, `ended_at` and `end_unknown`. Session deletion copies
  counted turns and child intervals into it before the cascade, in the same
  transaction. It stores no message content.
- **Unknown turn ends.** `AbandonTurn` adds `turn_end_unknown: true` to turn
  metadata. Older closed turns with equal start and end are also treated as unknown.

The three new tables cascade with their task, not with a session, and join the task
transfer and workspace deletion registries.

## Calculator

New package `internal/task/stepusage`. It is pure: rows and a clock in, report out.

1. **Visits.** Each transition with a destination step starts a visit. The next
   transition ends it. Closure events cut closed periods out of it. A task with no
   ledger rows has no visits. Unknown closures follow the rules below.
2. **Turns.** Use the turn history filters from `ListSessionTurnTimings`, so
   lifecycle-only turns and private reservations are excluded. Add retained turns from
   deleted sessions. Count distinct turn IDs.
3. **Ownership.** Use the event's stamp, then its surviving turn's stamp. A
   transition ID resolves a visit. A step ID alone gives an unresolved visit.
   Neither gives Unattributed. Corrections follow the rules below.
4. **Agent time.** Take turn and child intervals. Subtract a turn's pauses from its own
   interval only, because its child agents keep running. Merge
   overlaps across the task, then intersect with each visit. An open turn runs to now
   only while its session is starting or running. When the session waits for input, the
   turn ends at its open pause. With no open pause its end is unknown.
5. **Unknown ends.** A turn with an unknown end adds no time and marks agent time partial
   in every visit it can overlap. That is from its start until its session's next turn
   starts, or until the report time when there is no next turn.
6. **Activity.** The task is `running` when a turn or child interval is open at the
   report time and not paused. Otherwise it is `waiting_for_user` when the task is open
   and a session waits for input. Otherwise it has no activity.
7. **Usage.** Sum integer tokens and subcents. Apply the active correction overlay
   used by `GetTaskUsageTotals`. Split `native_scope` child usage. Track estimated,
   unpriced and gap counts per row.

The task read checks, inside its snapshot, that the task still belongs to the
workspace that authorized it, and reports not found otherwise. A step row returns work
that no visit can be named for as `unresolved`, separate from its visits.

### Unknown time

- A task that is closed now but has no closing event has an unknown end. If only
  `archived_at` closes it, that is its end. Otherwise an open turn in its last visit has
  an unknown end, and the visit reports no end. A visit that the task's recorded closing
  ended reports that time as `closed_at`.
- A change between closed statuses, such as completed to cancelled, records a new
  closure event. Only a completion that no later closure event replaced counts in the
  completed cohort.
- A visit without `to_workspace_id` predates pause, closure and deletion evidence. Its
  agent time is marked partial.
- Usage whose turn has neither a live nor a retained row marks agent time partial in its
  visit. For an unresolved visit, this applies to every visit to that step.
- Step, task and workspace sums add known values and are marked partial when any are
  missing. A sum with no known value is unknown. Percentiles skip visits with partial
  agent time or none, and the sample size excludes them.

### Corrections

Replay active corrections per event in applied order. A move takes the event out of its
current owner and places it at the correction's destination. An add creates a
contribution there. An adjustment keeps the current owner. The destination is the saved
stamp, then the surviving destination turn's stamp, then Unattributed. It is never the
source event's stamp. Undone corrections are not replayed, so reversal restores the
original owner.

### Reconciliation

Two checks run in the read snapshot:

- Tokens, cost and event counts must equal `GetTaskUsageTotals`.
- Turns must equal a separate distinct count of filtered live and retained turns.
  `GetTaskUsageTotals` has no turn count, and its event count cannot replace one.

If a check fails, return an error and log both values. Never adjust a row to match. Workspace statistics leave out a task that fails
a check, report the number as `unreconciled_tasks` and count it in the mismatch
metric, so one task cannot make the whole report unavailable.

## Task read

`GET /api/v1/tasks/:id/usage/workflow` uses the authorization in
`GetTaskUsageTotals`. It returns:

- `as_of`, `activity`, workflow name, session count and `closed_at`.
- `totals`, `steps[]` and `unattributed`. Each measurement has `agent_time`, turns,
  tokens, cost, coverage and cost sources.
- `steps[].visits[]` with entry, exit, sessions, profiles, models, token categories and
  child subtotals.

No response of this capability has elapsed, waiting or interval fields.

Amounts that can exceed JavaScript precision are decimal strings. Unknown values
are absent, never zero. Totals always cover every visit. The response holds the newest
200 visits, each step's full visit count and a `next_before` cursor. The same endpoint
with `before=<cursor>` returns the next older page. Both task views show how many
visits are hidden and a Load earlier visits control.

Steps follow current workflow order. Removed steps and steps from previous
workflows follow in first-entry order. Names resolve in this order:

1. The live step, if its workflow belongs to the authorized workspace.
2. The snapshot, if `to_workspace_id` equals the authorized workspace.
3. A removed-step label, if the live workflow belongs to the authorized workspace.
4. Otherwise one combined row with a generic label and the key `other`.

The `other` row keeps the task's amounts and exposes no foreign IDs or names. Unknown
provenance is never treated as local. Both reports, the filter options and the
drill-down use this one resolver.

The WebSocket gateway sends `task.usage_updated`, with only the task ID, to
`task.subscribe` subscribers. It derives it from the existing turn, session usage,
session removal and permission or clarification message events. `task.updated` and
`task.state_changed` cover step, state and closure changes. Clients coalesce these
for one second and refetch. They also refetch after a reconnect. Each request has a
number, and only the latest one for the current task can change the view. A failed
refresh keeps the last values and offers Retry. While `activity` is `running`, agent time
ticks in the browser from `as_of` in the current visit, its step and the total. In every
other state it stands still. No timer writes occur.

Token amounts carry `reasoning_included`, the reasoning output already counted in output
tokens.

## Task interface

`ConversationUsageDisplay` keeps its trigger and gates, and also shows once the
task has a visit. `UsageDisclosure` gains Conversation and Workflow tabs. New
components live in `components/task/usage/`. The `use-workflow-usage` hook is keyed
by task only.

One shared set of controls builds every view: metric tiles that act as a radio group, a
split bar and a step row. Tiles replace the separate totals and metric selector. The
popover, the drawer, the panel and Stats all use them.

Step colors come from one fixed categorical list, assigned by the step's place in the
report and kept when the metric changes. Steps after the eighth and rows without a step
use a neutral color. A name and value next to each color carry the same information.
Every bar is one tab stop. Arrow keys move between its parts, and hover, focus or tap shows
a part's name, value and share.

The popover header stays pinned and covers the full width and top edge of its scroll
container, so scrolled content never shows around it.

The popover header holds the tabs, the activity and Close in one row. Its accessible name
stays Usage. The Conversation tab requests up to 12 turns from the existing turns
endpoint for its chart. The last-turn details stay behind a disclosure.

Full breakdown opens a `workflow-usage` dock panel through the same placement
helper as other singleton panels. Its path shows the loaded visits with agent work in
order, sized by agent time, so pauses take no space. Dates are in the visit label. Phones
open one full-height page without tabs. `linkToTask` accepts `panel: "workflow-usage"`
for Stats links.

## Stats read

- `GET /api/v1/workspaces/:id/stats/workflows` returns summary, step rows, cost by
  model, completion trend and filter options.
- `GET /api/v1/workspaces/:id/stats/workflows/steps/:stepId/tasks` returns a page of
  contributing tasks. `other` and `unattributed` are valid step keys.

Both accept the range, workflow, repository, profile and model filters and use the
existing Stats workspace authorizer and admission budget. The task population matches
Stats Overview: no ephemeral or automation tasks.

Filters apply to the summary, step rows and contributing tasks. The values of all
contributing-task pages sum to the step row. Filters stop there: the task breakdown is
always unfiltered and covers the task's lifetime.

A task is selected when any of these is true:

- It has a usage event or correction contribution in the range.
- It has a turn or child interval that overlaps the range.
- It has a transition or closure event in the range.

A task that only waited through the range is not selected.

The repository reads selected tasks in task order, 200 at a time, with the same reader
as the task breakdown and in one read snapshot. It loads each task's full history
without the 200-visit cap, so earlier visits are available for return detection.
Values are clipped to the range after calculation. The calculator processes one task at
a time and folds the result into step accumulators. P90 uses the nearest-rank method.
The median is the mean of the two middle samples. Both use agent time that matches the
profile and model filters.

On SQLite, rows are read on a context that cannot be cancelled, because the driver
otherwise hands each row across goroutines. The read budget is checked between batches. PostgreSQL reads keep the
request context, so a blocked query ends with its request.

A workflow filter keeps the step rows of that workflow and leaves out Unattributed and
the combined unverified row. Under a filter, the completion cohort holds only tasks
with matching work.

Coverage is the share of turns in the row with usage, a price and known timing.
A return is counted within one workflow. The completion cohort uses the last
`completed` event with no later reopening.

## Stats interface

Workflows is a third item in `StatsNavigation`, independent of
`features.usageHistory`. Filters live in the URL. One card joins the step chart and the
table. Its bars split by model for cost and use one color for the other metrics, because
only cost is recorded by model in the report. Cost per completed task with its trend and
Rework are two cards below it. Each says in words when it has nothing to show. Model colors are assigned once from
unfiltered totals. Models after the first five fold into Other. Phones keep the
workflow filter visible and put the others in a drawer. Contributing tasks are labelled
as matching the filters. Their link reads Open whole-task breakdown, and the panel header
reads Whole task, all time.

## Performance

The reference dataset has 5,000 tasks, 30,000 visits, 150,000 turns and 600,000
usage events over one year, with 500 active tasks in the 30-day range and
1,000 more that only wait through it and must not be read. Record latency, rows
read, query plans, memory and added storage on SQLite and PostgreSQL.

Direct reads avoid a second source of truth and its invalidation work. If a bound in
AC-COSTS-STEP-USAGE-004.9 is missed after indexing, stop and add a rebuildable
per-visit daily projection to this design. Do not ship an unmeasured cache.

## Failure and recovery

Attribution lookup failure stores NULL and never rejects usage. A correction stamp lookup failure stores NULL and does not block
the repair. A failed interval copy rolls back the session deletion. A pause write
runs in the message write's transaction, so a trigger failure fails that write on
SQLite. PostgreSQL triggers catch the error and keep the message. A
closure write failure rolls back
its state change, matching the transition ledger. Report failures show a retry and
retain the last values.

## Security

Clients receive no provider thread IDs, account IDs or prompts. Unknown and forbidden
tasks return the same not-found response. Step tasks are filtered by the authorized
workspace in SQL.

## Observability

Count usage events accepted without a step stamp, unresolved visits and
reconciliation failures. Use bounded reason labels without task IDs.

## Related decisions

- [Accepted usage](../../../decisions/2026-12-19-accepted-usage.md)
- [Core session usage projections](../../../decisions/2026-09-13-core-session-usage-projections.md)
- [Database upgrade safety](../../../decisions/0008-db-upgrade-safety.md)
