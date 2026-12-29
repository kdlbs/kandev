---
created: 2026-12-28
status: draft
requirements:
  - REQ-COSTS-STEP-USAGE-001
  - REQ-COSTS-STEP-USAGE-002
  - REQ-COSTS-STEP-USAGE-003
  - REQ-COSTS-STEP-USAGE-004
system_design:
  - ../../specs/costs/system-design/workflow-step-usage.md
legacy_specs: []
---

# Implementation Plan: Workflow step usage

## Overview

Show time, turns, tokens and cost by workflow step in task details and Stats, as
requested in [issue 6029](https://github.com/kdlbs/kandev/issues/6029). Evidence comes
first because it cannot be recovered later. The task view follows, then Stats on the
same calculator. The accounting dependency, issue 6007, is closed.

The [follow-up plan](../workflow-step-usage-refresh/plan.md) replaces elapsed and waiting
time with agent time and redesigns these views. Its previews replace UI-01 to UI-07 below.

## Scope

### In scope

- Missing evidence for ownership, provenance, closure, waiting and deleted sessions.
- One calculator with task and workspace reads.
- Usage > Workflow, the full breakdown and Stats > Workflows on desktop and phone.
- Metric documentation. Publication is deferred to the assigned PR step.

### Out of scope

- Backfilling or inferring historical ownership.
- Budgets, alerts, invoices and cross-workspace reports.
- A cached projection, unless measurements require a design change.

## Technical approach

- **Evidence (01, 02).** Extend `AcceptTaskUsageEvent`, `recordStepTransition` and
  correction receipts. Add closure, pause and deleted-session interval tables in
  `internal/task/repository/sqlite`.
- **Calculator (03, 06).** `internal/task/stepusage` is pure and shared. It replaces two
  dialect-specific SQL implementations of interval merging.
- **Task view (04, 05).** Extend `ConversationUsageDisplay`, then add a dock panel.
- **Stats (06, 07).** Extend the analytics handlers and `StatsNavigation`.

This is the simplest sufficient approach: it adds no service, worker, cache or feature flag.

## ASCII UI preview

Order, grouping, labels and states are required. Spacing and numbers are illustrative.
The popover body, drawer body and panel each have one vertical scroll owner.

```text
UI-01: Usage > Workflow (desktop popover, task running)
+--------------------------------------------+
| Usage                                  [x] |
| [ Conversation ]  [ WORKFLOW ]             |
| Feature2              Whole task, 3 sess.  |
| Elapsed  Active  Turns  Tokens  Est. cost  |
| 2h 34m   1h 30m  63     13.2M   $8.42      |
| [ COST ] [ Tokens ] [ Turns ] [ Time ]     |
| > Analysis                          $1.82  |
|   ##########                          22%  |
| v Implement  (2 visits)             $3.42  |
|   ###################                 41%  |
|   | Visit 1  09:26-10:04            $2.46  |
|   | 33m active, 5m waiting, 21 turns       |
|   | Visit 2  Return                 $0.96  |
| > Review & QA  (2 visits)           $2.84  |
| > Delivery  [Now]                   $0.16  |
| i Costs are list-price estimates           |
| [         View full breakdown            ] |
+--------------------------------------------+
```

```text
UI-02: Phone drawer (same data, one metric per row)
+------------------------------+
| Usage                    [x] |
| [Conversation][ WORKFLOW ]   |
| Elapsed Active Turns Tok Cost|
| [COST][Tokens][Turns][Time]  |  44px targets
| > Implement (2 visits) $3.42 |  drawer body scrolls
|   ##############         41% |
| [   View full breakdown    ] |
+------------------------------+
```

```text
UI-03: Full breakdown (desktop dock panel)
+--------------------------------------------------------------------+
| Chat | Changes | WORKFLOW USAGE x                                  |
| Feature2 - Whole task, all time                                    |
|                          Elapsed  Active  Turns  Tokens  Est. cost |
| Visit timeline                             # Active  / Waiting     |
| Analysis     ####/###                                              |
| Implement            #####/####/##              ###/##             |
| Review & QA                        ##/////#////#      #////#       |
|              09:02      09:40      10:19      10:57      11:36     |
| Step          Elapsed Active Waiting Turns Tokens Est. cost Share  |
| v Implement   56m     47m    9m      32    8.40M  $3.42     40.6%  |
|     Visit 1   38m     33m    5m      21    5.90M  $2.46     29.2%  |
|       agent, model, token categories, child cost, waiting reasons  |
|     Visit 2 Return ...                                             |
| 40 earlier visits not shown  [Load earlier visits]                 |
| Unattributed (only when present)                                   |
| Task total    2h 34m  1h 30m 1h 04m  63    13.2M  $8.42     100%   |
+--------------------------------------------------------------------+
```

```text
UI-04: Full breakdown (phone, full height)
+------------------------------+
| <- Workflow usage            |
| Whole task, all time         |
| Elapsed Active Turns Tok Cost|
| [ Steps ] [ TIMELINE ]       |
| Delivery [Now]         $0.16 |
| #/#/                         |
| 11:28-now, 4m active, 4m wait|
| Review & QA  Return    $0.89 |
| #////#                       |
+------------------------------+
```

```text
UI-05: Stats > Workflows (desktop)
+--------------------------------------------------------------------+
| Statistics   Overview  Token Usage  WORKFLOWS  [week|MONTH|all]    |
| [Workflow v] [Repository v] [Agent v] [Model v]                    |
| Cost in range | Per completed task | Repeat spend | Return | Wait  |
| Cost by step and model          | Active and waiting by step       |
| Cost per completed task over time (cohort size per point)          |
| Steps                                        [ TOTALS | Per task ] |
| Step  Tasks Visits Turns Tokens Cost Share Active Waiting Med P90 Cov |
| v Review & QA  39  63  702  128.4M  $112.30  31.6%  ...            |
|     Tasks matching filters                                         |
|     Migrate session tokens  $8.12     Open whole-task breakdown    |
| Unattributed ...                                                   |
| Total ...                                                          |
+--------------------------------------------------------------------+
```

```text
UI-06: Stats > Workflows (phone)
+------------------------------+
| Statistics      [Copy Stats] |
| Overview  Token  WORKFLOWS   |
| [week] [MONTH] [all]         |
| [Workflow Feature2 v][Filter]|  other filters open a drawer
| Cost $355.00 | Per task $7.96|
| [Cost][Tokens][Turns][TIME]  |
| Review & QA       74h 00m  > |  opens contributing tasks
| ##///////////                |
+------------------------------+
```

```text
UI-07: States
Empty:    "No workflow usage yet"  This task has been in Analysis for 3m.
Partial:  Implement    $2.46+   11 of 32 turns have no price
Unknown:  Review & QA  Unknown  No price for this model
No turns: Manual check $0.00    25m waiting, no turns
Failed:   last values stay visible, with [Retry]
Legacy:   Implement    Elapsed unknown  Closing time was not recorded
Long:     40 earlier visits not shown  [Load earlier visits]
```

UI-01 to UI-04 and UI-07 cover requirement 003. UI-05 and UI-06 cover requirement 004.

The phone drawer reuses `MobilePickerSheet`, because Usage is a short, temporary check.
The full breakdown is dense, so it uses a full-height surface.

## Tests

Criteria are abbreviated from `AC-COSTS-STEP-USAGE-*`.

| Criteria | Task | Evidence |
| --- | --- | --- |
| 001.1, 001.2, 001.5, 001.6 | 01 | TestUsageStepAttribution; TestUsageStepAttributionSurvivesDeletion; TestCorrectionStepStamps; TestStepTransitionNames |
| 001.2, 001.3, 001.4, 001.6 | 02 | TestTaskClosureWritersArePinned and TestTaskClosureEvents; TestTaskTurnPauses; TestDeletedSessionIntervals |
| 001.2, 001.3, 001.4, 002.1, 002.2, 002.3, 002.4, 002.5, 002.6, 002.7, 002.8, 003.3, 004.8, 004.9 | 03 | TestStepUsageReport; TestStepUsageReportUnknownTime; TestStepUsageRead* for deleted sessions, corrections and provenance; TestTaskWorkflowUsage; TestTaskWorkflowUsagePages; BenchmarkTaskStepUsage |
| 003.1, 003.2, 003.3, 003.5, 003.6, 003.7, 003.8 | 04 | use-workflow-usage.test.ts; conversation-usage-display.test.tsx; workflow-usage.spec.ts in chromium; mobile-workflow-usage.spec.ts in mobile-chrome |
| 003.3, 003.4, 003.5, 003.7, 003.8 | 05 | workflow-usage-panel.spec.ts in chromium; mobile-workflow-usage-panel.spec.ts in mobile-chrome |
| 004.1, 004.2, 004.3, 004.4, 004.5, 004.6, 004.7, 004.8, 004.9 | 06 | BenchmarkWorkflowUsage; TestWorkflowUsageAggregate; TestWorkflowUsageRangeSelection; TestWorkflowUsageStats |
| 004.1, 004.2, 004.4, 004.5, 004.6, 004.7, 004.10 | 07 | stats-workflows.spec.ts in chromium and mobile-stats-workflows.spec.ts in mobile-chrome |

## E2E tests

| Flow | File | Project |
| --- | --- | --- |
| Workflow tab | `tests/chat/workflow-usage.spec.ts` | chromium |
| Workflow tab on phone | `tests/chat/mobile-workflow-usage.spec.ts` | mobile-chrome |
| Full breakdown | `tests/chat/workflow-usage-panel.spec.ts` | chromium |
| Full breakdown on phone | `tests/chat/mobile-workflow-usage-panel.spec.ts` | mobile-chrome |
| Stats to task | `tests/layout/stats-workflows.spec.ts` | chromium |
| Stats to task on phone | `tests/layout/mobile-stats-workflows.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Keep step ownership on accepted usage](task-01-usage-attribution.md)
- [x] [Task 02: Record closures, pauses and unknown turn ends](task-02-time-evidence.md)
- [x] [Task 03: Calculate and serve the task breakdown](task-03-task-report.md)
- [x] [Task 04: Add the Workflow tab to Usage](task-04-usage-tab.md)
- [x] [Task 05: Add the full breakdown panel](task-05-full-breakdown.md)
- [x] [Task 06: Calculate workspace step statistics](task-06-stats-report.md)
- [x] [Task 07: Add Stats Workflows and document the metrics](task-07-stats-view.md)

Tasks 01 to 05 deliver the complete task view. Tasks 06 and 07 add Stats.

## Decisions

- Pause rows are kept by database triggers instead of service writes, because about
  twenty code paths write messages. A trigger failure therefore fails the message write on SQLite.
  PostgreSQL triggers catch it.
- `task.usage_updated` is derived in the WebSocket gateway from existing events
  instead of being published by each writer.
- The task response adds `active_segments` for timeline positions and
  `reasoning_included` for token details.
- One batched evidence reader serves the task breakdown and Stats. A per-task read
  would not meet the 2 second bound for the reference range.
- The analytics repository receives that reader by injection, which avoids a test
  import cycle between the two repositories.
- Stats reads rows without context cancellation on SQLite (4.2 s to 1.1 s P95 on the
  reference dataset). No daily projection was needed.
- Model bars use a categorical palette. The theme chart colors are shades of one hue.

## Verification results

All seven work orders passed their checks on SQLite and PostgreSQL, with desktop and
phone browser tests. Commands and evidence are in each work order. A second session
reviewed the change; its five blocking findings were fixed and re-checked. A third session
reported six static findings, which are also fixed with regression tests.

These tests fail the same way on the untouched base and are not part of this change:
five `internal/backendapp` PostgreSQL and usage-history tests and three
`internal/office/routines` PostgreSQL tests. Two concurrency tests failed once under
load and passed when repeated alone.

## Risks

- Tasks from before this change have partial or unknown timing, and some usage may be Unattributed.
- Task state has many writers. A missed one would let elapsed time grow after completion.
- Large workspaces may miss the Stats bound. Task 06 measures this first.

## Follow-up contract amendment (2026-12-29)

[Workflow usage consistency](../workflow-usage-consistency/plan.md) owns the
new plus-menu entry, production/collection defaults, eligible hover persistence
and selected task/workflow totals. Its work orders and fresh integrated proof
supersede this package only for those changed boundaries. Existing results and
unrelated pending work retain their original scope; they do not prove the new
behavior. Reconcile overlapping edits before implementation.
