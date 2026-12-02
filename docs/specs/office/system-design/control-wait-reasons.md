---
status: draft
system: office
requirements:
  - REQ-OFFICE-CONTROL-WAIT-001
created: 2026-12-02
owners:
  - kandev
---

# Office Control Wait Reasons System Design

## Purpose and boundaries

This design adds two read-only projections on top of the control dashboard read
(`docs/specs/office/system-design/workspace-overview.md`). The Office repository
owns the reads. Existing routes own authorization. Nothing is written.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-CONTROL-WAIT-001` | Components, data and contracts, failure handling |

## Components and responsibilities

- `apps/backend/internal/office/repository/sqlite/control_metrics.go` adds `WipWaitingTasks` to `ControlMetrics`. The count uses the queued band already used by the WIP queue (`queued_for_step_id = workflow_step_id AND wip_admitted = 0`) and the shared config-mode exclusion.
- `apps/backend/internal/office/repository/sqlite/control_tasks.go` adds `ListControlTasks`. One SQL `CASE` derives the wait reason from the task row, its workflow step stage type, the deterministic primary session, any running session, unreleased tree-hold membership in the same workspace, the WIP queued band, and queued messages. The count and the page are two reads that share one derived subquery.
- `apps/backend/internal/office/dashboard/control_tasks.go` serves `view=control` on the existing `GET /workspaces/:wsId/tasks` handler after the agent-reader rejection, so the workspace route guard and the agent rule are unchanged.

## Data and contracts

- `ControlTask` row: `task_id`, `title`, `state`, `step_id`, `stage_type`, `session_state`, optional `wait_reason`, `updated_at`.
- `ControlTaskList`: `kind` (`tasks`), `filter`, `total`, `truncated`, `generated_at`, `tasks`.
- `wait_reason` values: `failed`, `hold`, `approval`, `blocked`, `wip_queue`, `waiting_input`, `queued_messages`. An empty derived value is omitted from JSON.

## Failure handling

A read error or the 10-second read timeout answers HTTP 503 `control projection unavailable`. A repository without the reader also answers HTTP 503. Invalid `filter` or `limit` answers HTTP 400.
