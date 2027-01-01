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

# Implementation Plan: Agent time and refreshed usage views

## Overview

Report only the time in which agents run, and make the step usage views easier to read.
This follows user review of [PR 6387](https://github.com/kdlbs/kandev/pull/6387) and
changes the result of the [first plan](../workflow-step-usage/plan.md) before it merges.
The measurement comes first because every view shows it. The popover then introduces the
shared controls that the breakdown and Stats reuse.

## Scope

### In scope

- Agent time as the only duration, and a running or waiting state.
- Usage popover and drawer, full breakdown and Stats Workflows on desktop and phone.
- Removal of elapsed and waiting time from responses, views and documentation.

### Out of scope

- Reporting how long a task waited or stayed in a step.
- Changes to how usage is accepted, priced or repaired.
- Other Stats pages.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Measurement (01).** Change `internal/task/stepusage` and its reader. Add `agent_time`
  and `activity`, and remove elapsed, waiting and `workflow_waits.ended_at`.
- **Shared controls (02).** Metric tiles, a split bar and one color list in
  `components/task/usage/`. They replace the separate totals and metric selector.
- **Views (02, 03, 04).** Rebuild each view on those controls.

This is the simplest sufficient approach: it adds no endpoint, table, chart library or
feature flag, and it removes evidence that has no reader.

## ASCII UI preview

```text
UI-01: Usage popover, Workflow (desktop)
+------------------------------------------------+
| Conversation  WORKFLOW          (o) Running [x]|
|               ========                         |
| [EST. COST] [Agent time] [Tokens]  [Turns]     |  tiles choose the metric
| [$8.42    ] [1h 30m    ] [13.2M ]  [63   ]     |
| Cost by step               Feature2, 3 sessions|
| [aaaaa|bbbbbbbbbbbb|c|dddddddddd|e]            |  one color per step
| # Analysis                       22%   $1.82 > |
| # Implement  (2 visits)          41%   $3.42 v |
|   | Visit 1  31m agent time            $2.31   |
|   | Visit 2  16m, returned             $1.11   |
| # Draft PR                        2%   $0.18 > |
| # Review & QA  (2 visits)        34%   $2.84 > |
| # Delivery  (o) Now               2%   $0.16 > |
| List-price estimates         Full breakdown -> |
+------------------------------------------------+
```

```text
UI-02: Usage popover, Conversation (desktop)
+------------------------------------------------+
| CONVERSATION  Workflow          (o) Running [x]|
| [Est. cost $3.42] [Tokens 8.40M] [From cache 87%]
| Token mix                         This session |
| [cached input............|input|write|output]  |
| # Cached input 7.10M     # Input        620K   |
| # Cache write  410K      # Output       270K   |
| Tokens per turn                  Last 12 turns |
|       _ #       _                              |
|  _ _ _# # # _ _ # _ _ @                        |
| @ Last turn              412K tokens    $0.21  |
| List-price estimates       Last turn details v |
+------------------------------------------------+
```

```text
UI-03: States
Running:   (o) Running           agent time counts up
Waiting:   || Waiting for you    agent time stands still, step reads "Now, paused"
No cost:   opens on agent time; tiles keep $0.00 and 0
No work:   # Review  Now, paused            No agent work yet
Empty:     No agent work yet. Cost and time appear here after the first turn.
Failed:    last values stay, with [Retry]
```

```text
UI-04: Usage drawer (phone)
+------------------------------+
|             ----             |
| Conversation  WORKFLOW (o) [x]|  44px targets
| [COST ][Time ][Tokens][Turns]|
| Cost by step      3 sessions |
| [aaaa|bbbbbbbbb|c|ddddddd|e] |
| # Implement (2)   41% $3.42 >|  drawer body scrolls
| # Delivery  Now    2% $0.16 >|
| Estimates    Full breakdown->|
+------------------------------+
```

```text
UI-05: Full breakdown (desktop panel)
+--------------------------------------------------------------+
| Feature2  Whole task, 3 sessions                 (o) Running |
| [EST. COST $8.42] [Agent time 1h 30m] [Tokens 13.2M] [Turns 63]
| Cost by step                                                 |
| [aaaaaaa|bbbbbbbbbbbbbbbbb|c|dddddddddddddd|e]               |
| Path of the task                           Agent time only   |
| [aaaaaa|bbbbbbbbbbb|c|dddd|bbbbbb|dd|e]                      |
| Step                  Agent time Turns Tokens Est. cost Share|
| v # Implement (2)     47m        32    8.40M  $3.42     41%  |
|     v Visit 1 7:59 PM 31m        21    5.40M  $2.31     27%  |
|       | agent, model | token categories | own, child, source ||
|     > Visit 2 8:52 PM, returned  11    3.00M  $1.11     13%  |
| 40 earlier visits not shown  [Load earlier visits]           |
+--------------------------------------------------------------+
```

```text
UI-06: Full breakdown (phone, one page, no tabs)
+------------------------------+
| <- Feature2  Whole task  (o) |
| [COST ][Time ][Tokens][Turns]|
| Cost by step                 |
| [aaaa|bbbbbbbbb|c|ddddddd|e] |
| Path of the task             |
| [aaa|bbbbbb|c|dd|bbb|d|e]    |
| # Implement (2)   41% $3.42 v|
|   Visit 1  31m        $2.31 >|
+------------------------------+
```

```text
UI-07: Stats > Workflows (desktop)
+--------------------------------------------------------------------+
| [Workflow v] [Repository v] [Agent v] [Model v] Last month, 41 tasks|
| [EST. COST $198.20] [Agent time 34h] [Tokens 337.7M] [Turns 1,399] |
| Cost by step                         # Model A  # Model B  # Model C|
|   Step                 Est. cost Share Per task Typical Slow  Tasks |
| > Analysis  [bbbbc]    $31.40    16%   $0.77    8m      19m   41    |
| v Implement [aaaaaabb] $96.20    49%   $2.53    21m     58m   38    |
|     other metrics, visits, sample size, coverage                    |
|     Move settings to the sidebar   3 visits, 1h 12m    $9.10  >     |
| Cost per completed task  $5.97 [bars] | Rework  $34.60, 17% of cost |
+--------------------------------------------------------------------+
No data: "No completed tasks yet"       | "No rework"
```

```text
UI-08: Stats > Workflows (phone)
+------------------------------+
| [Workflow Feature2 v][Filter]|
| [EST. COST   ][Agent time   ]|
| [Tokens      ][Turns        ]|
| Cost by step        41 tasks |
| Implement        49% $96.20 >|
| [aaaaaaaaaaaaaaaaaaaaa|bbbb] |
| Cost per completed task $5.97|
| Rework  $34.60, 17% of cost  |
+------------------------------+
```

UI-01 to UI-06 cover requirement 003. UI-07 and UI-08 cover requirement 004.
Control order, equal bar heights within a view, the one-row header, tiles as the metric choice and the absence of waiting
time are required. Sample values and spacing are illustrative.

## Tests

Criteria are abbreviated from `AC-COSTS-STEP-USAGE-*`. Criteria not listed keep the
evidence of the first plan.

| Criteria | Task | Evidence |
| --- | --- | --- |
| 001.3, 001.4, 002.2, 002.3, 002.6, 002.8, 003.5, 004.3, 004.6, 004.9 | 01 | TestStepUsageReport; TestStepUsageReadActivity and TestTaskWorkflowUsage; TestWorkflowUsageAggregate and TestWorkflowUsageRangeSelection; BenchmarkWorkflowUsage and BenchmarkTaskStepUsage; TestTaskWorkflowUsage and TestWorkflowUsageStats |
| 001.4, 003.1, 003.2, 003.3, 003.5, 003.6, 003.7, 003.8, 003.9 | 02 | workflow-usage.spec.ts in chromium; workflow-usage.spec.ts in chromium; use-workflow-usage.test.ts; conversation-usage-display.test.tsx and conversation-usage.spec.ts in chromium; mobile-workflow-usage.spec.ts and mobile-conversation-usage.spec.ts in mobile-chrome |
| 003.3, 003.4, 003.7, 003.8 | 03 | workflow-usage-panel.spec.ts in chromium; mobile-workflow-usage-panel.spec.ts in mobile-chrome |
| 004.1, 004.2, 004.4, 004.5, 004.6, 004.7, 004.10 | 04 | stats-workflows.spec.ts in chromium and mobile-stats-workflows.spec.ts in mobile-chrome; workflow-usage-page-client.test.tsx |

## E2E tests

| Flow | File | Project |
| --- | --- | --- |
| Workflow tab and waiting state | `tests/chat/workflow-usage.spec.ts` | chromium |
| Conversation tab | `tests/chat/conversation-usage.spec.ts` | chromium |
| Both tabs on phone | `tests/chat/mobile-workflow-usage.spec.ts`, `tests/chat/mobile-conversation-usage.spec.ts` | mobile-chrome |
| Full breakdown | `tests/chat/workflow-usage-panel.spec.ts` | chromium |
| Full breakdown on phone | `tests/chat/mobile-workflow-usage-panel.spec.ts` | mobile-chrome |
| Stats to task | `tests/layout/stats-workflows.spec.ts` | chromium |
| Stats to task on phone | `tests/layout/mobile-stats-workflows.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Measure agent time only](task-01-agent-time.md)
- [x] [Task 02: Redesign the Usage popover and drawer](task-02-usage-popover.md)
- [x] [Task 03: Redesign the full breakdown](task-03-full-breakdown.md)
- [x] [Task 04: Redesign Stats Workflows](task-04-stats-view.md)

## Decisions

- The user asked for hover information on every colored part of a bar.
- The user chose the ribbon layout (option A) and agent time as the only duration.
- Agents that run at the same time count once, so agent time never exceeds real time.
- Typical and slow visit leave out visits without agent work. Otherwise steps that a task
  only passes through would pull them to zero.
- Visits from before this feature have partial agent time and are left out of typical and
  slow visit. These read Unknown until newer visits finish.

## Verification results

All four work orders pass on SQLite and PostgreSQL 17, and in desktop and phone browsers.

- Backend: 12 calculator, 16 task repository, 3 handler and 6 analytics tests, none skipped.
- Stats P95 was 0.5 s on SQLite. On PostgreSQL it was 0.5 s without a filter and 1.8 s with a
  model filter, where one of three reads was slow and the mean was 0.4 s. The limit is 2 s.
- The task breakdown P95 was 2 ms on SQLite and 6 ms on PostgreSQL. The limit is 300 ms.
- Browser: 12 desktop and 21 phone tests, including the older usage and composer journeys.
  One desktop test needs an external plugin package and was skipped.
- The first desktop run failed once. The test pressed Escape while a tooltip was closing, so the
  key closed the tooltip and not the popover. The test now waits for the tooltip and passed
  five repeats and the full rerun.

## Risks

- An open turn in a waiting session would keep counting. Task 01 tests this first.
- The PR has open review findings. Rework of the same files can conflict with them.

## Follow-up contract amendment (2026-12-29)

[Workflow usage consistency](../workflow-usage-consistency/plan.md) owns the
new plus-menu entry, production/collection defaults, eligible hover persistence
and selected task/workflow totals. Its work orders and fresh integrated proof
supersede this package only for those changed boundaries. Existing results and
unrelated pending work retain their original scope; they do not prove the new
behavior. Reconcile overlapping edits before implementation.
