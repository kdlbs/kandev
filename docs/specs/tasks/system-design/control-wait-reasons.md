---
status: draft
system: tasks
requirements:
  - REQ-OFFICE-CONTROL-WAIT-001
created: 2026-12-02
owners:
  - kandev
---

# Workspace overview task wait reasons system design

## Purpose and boundaries

The task system owns the reads for Workspace overview. This design extends
the [workspace count read](workspace-overview-counts.md) with a WIP queue count
and adds a per-workspace list of recorded task reasons. The queries use the
read pool and existing records.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-CONTROL-WAIT-001` | Components, data and contracts, failure handling |

## Components and responsibilities

- The task repository counts WIP waits in the existing batched count query. It uses the current step, the queued destination, and the admission field.
- The task repository derives list reasons from the task, selected primary session, running sessions, workflow stage, WIP queue, and queued messages. It checks active tree holds when the Office store exists.
- The task HTTP handler shares the Workspace overview browser guard. The task service checks read access to the requested workspace before it reads tasks.

## Data and contracts

The `GET /api/v1/workspaces/:id/overview/tasks` response includes `kind`
(`tasks`), `filter`, `total`, `truncated`, `generated_at`, and `tasks`.
Each row contains `task_id`, `title`, `state`, `step_id`, `stage_type`,
`session_state`, `updated_at`, and an optional `wait_reason`.

The page and its filtered total come from one SQL statement. A secondary sort
by task ID makes the order deterministic. An empty result has a zero total
and an empty array. Terminal tasks and tasks with running sessions have no
reason. Names appear in the response and have no role in reason selection.

The picker must bound concurrent requests when it consumes this
per-workspace route. The task endpoint caps each result at 500 rows.

## Failure handling

The handler validates `filter` and `limit` before it reads the workspace.
A read error or 10-second timeout returns HTTP 503. An inaccessible workspace
uses the ordinary task workspace read response. The count endpoint omits both
counts on an unavailable row.
