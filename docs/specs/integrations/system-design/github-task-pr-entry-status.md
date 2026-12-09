---
status: current
system: integrations
created: 2026-12-03
updated: 2026-12-03
requirements:
  - REQ-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001
---

# GitHub PR status on task entry

## Context

Integrations owns this contract because the indicators represent GitHub
association and CI state. The sidebar derives its initial icon from
`TaskStatusSummary.pull_request` through `taskPRInfoFromSummary`.
`PRTopbarButton` and `PRStatusChip` currently wait for `useTaskPR` to return
full associations. A cold task can display the sidebar icon for the entire
duration of the shared `github.task_pr.sync` request.

The bounded task summary supplies the initial status. The shared PR sync
supplies the detail records. [Bounded task summary](../../platform/system-design/bounded-task-status-delivery.md)
and [shared PR sync](github-task-pr-sync-coordination.md)

## Requirement mapping

The suffixes refer to `AC-INTEGRATIONS-GITHUB-TASK-PR-ENTRY-001`.

| Criteria | Design                                       |
| -------- | -------------------------------------------- |
| .1, .2   | Summary selection and indicator presentation |
| .3       | Indicator presentation and detail handoff    |
| .4       | Summary selection and detail handoff         |

## Summary selection

Use the task ID from the rendered task. Pass the top bar's task ID from
`AttentionStatusGroup` into `PRTopbarButton`. The chat and passthrough
composers already pass an explicit task ID to `PRStatusChip`.

Share a selector for both consumers. Read the selected task from
`taskOverview.byId`, merge its summary with the independently retained
`taskOverview.statusSummariesById` projection by revision, and require that the
task's workspace matches the active workspace. The overview store resets its
scope on workspace context and authentication changes. Its revision comparison
applies to both sidebar snapshots and live `task.status_summary.updated`
events. Embedded tasks with a separate `ScopedTaskPRProvider` use the scoped
detail result.

The initial indicator uses the current overview summary when `useTaskPR`
has an empty list and `loaded` is false. Use `taskPRInfoFromSummary` to
interpret a positive PR number and the available display fields. Treat a
missing count as one when the summary has a valid PR number. Require the
same workspace and generation when consulting
`taskPRs.deletedAssociationIdsByTaskId`. A deletion for this task suppresses
the initial indicator while its full list is empty. This covers the gap
between unlink and the corresponding summary update.

## Indicator presentation

Use the same status color mapping, `PRStatusGlyph`, and compact accessible
status labels as the sidebar. An initial indicator conveys status as
read-only text and graphics. The top bar shows the single PR number or
the linked PR count in its current PR position.

The initial composer chip uses the existing chip position and identifies a
single PR in its accessible name. For multiple PRs, it also shows the count,
including terminal siblings. For a single PR, the composer uses the
terminal notice for a merged or closed state. An open or draft state, or an
explicit positive open count when the state is missing, qualifies for the
PR chip. The compact CI state supplies the badge when available. Full
records determine detailed check results, merge readiness, and action
permission.

On phones, the task picker is the entry point and the chip stays above the
composer. `PRStatusChipDrawer` is the disclosure exemplar and supplies the
current tap target and inset bottom drawer after the details arrive.
The drawer content has its own vertical scroll region.

## Detail handoff

Both surfaces keep their existing `useTaskPR` subscriptions. The sync
resource coalesces the read for their shared task and workspace context.
Current full records take priority as soon as the store receives them.
They supply review identity, detailed check data, and the existing action
handlers. Only those records can enable the PR panel, menu, or drawer.

A newer overview revision can remove the initial status during the read.
A settled load with an empty list also removes it. A retry can retain the
status while the existing resource reports a pending load. The existing
request generation prevents a response for a task or workspace that the
user left from supplying the current status.

## Verification

Hold the selected task's PR sync response while the normal navigation runs.
Observe the colored indicators before release, then observe the full
controls. Exercise the phone drawer after release. Cover empty results,
unlink, and a task or workspace switch while the details are pending.

- [Implementation plan](../../../plans/github-task-pr-entry-status/plan.md)
- [Task summary delivery ADR](../../../decisions/2026-08-01-separate-task-summary-session-stream-traffic.md)
