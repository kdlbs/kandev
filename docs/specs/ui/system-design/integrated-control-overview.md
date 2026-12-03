---
status: draft
system: ui
requirements:
  - REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001
created: 2026-12-03
owners:
  - kandev
---

# Integrated Control Overview System Design

## Purpose and boundaries

Browser views on top of the control reads of
`docs/specs/office/system-design/control-wait-reasons.md` plus one new read-only
history projection. Existing workspace routes own authorization; nothing is
written.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001` | Components, data and contracts, failure handling |

## Components and responsibilities

- `apps/backend/internal/office/repository/sqlite/control_history.go`: `ReadControlHistory` reads six sources (tasks, step transitions, session starts, session finishes, `office_activity_log`, automation runs) one query each, capped per source, merged and sorted in Go.
- `apps/backend/internal/office/dashboard/control_history.go`: serves `view=control` on the existing `GET /workspaces/:wsId/activity` handler.
- `apps/backend/internal/office/repository/sqlite/control_tasks.go`: the control task row also carries `workspace_id`, `step_name`, the primary `session_id`, and `running_sessions` for display.
- `apps/web/lib/control-ui/native-control.ts`: strict validators for the history and task list payloads; a payload that fails is reported as an unsupported read.
- `apps/web/components/integrated-control/use-control-signals.ts`: one hook that reads dashboard, task rows and history per visible workspace and derives figures, task signals, repeated moves and attention rows.
- `control-overview.tsx`, `control-task-board.tsx`, `control-history.tsx`: the overview, activity and history sections mounted by `integrated-control-dashboards.tsx` when Office is enabled.

## Data and contracts

- Task signal: `running` when any session runs; otherwise the server `wait_reason` maps to `failed`, `held` (hold, approval, blocked), `queued` (wip_queue, queued_messages) or `waiting` (waiting_input); otherwise `noSession` or `other`. A repeat (10 moves in 60 minutes in the history) ranks first on unfinished work.
- Task rows are read with `filter=all&limit=500`; `truncated` is shown.

## Failure handling

- Each workspace read fails on its own; the views keep other workspaces and the last values of a failed one with its read time.
- A history source that fails reports `unavailable` with `source_read_failed`; a cancelled request fails the read.
