---
status: draft
system: tasks
created: 2026-12-02
owners:
  - kandev
---

# Workspace overview task wait reasons requirements

## Overview

The [Workspace overview count read](workspace-overview-counts.md) reports
recorded input waits per workspace. The task read supplies the records that
explain individual waits. The count read also reports tasks queued for work in
progress (WIP) admission.

## Requirements

### REQ-OFFICE-CONTROL-WAIT-001: Recorded per-task wait reason and WIP waiting count

**Intent:** Workspace overview can read individual task wait reasons and WIP queue counts through the task API.

**User story:** As an operator, I want each waiting task's recorded reason and the WIP queue size, so that I know what to unblock first.

#### Acceptance criteria

- **AC-OFFICE-CONTROL-WAIT-001.1:** Each ready workspace row in `GET /api/v1/workspaces/overview/counts` shall include `wip_waiting_tasks`. The count shall include visible, unarchived, unfinished, non config-mode tasks that are queued for their current step and have no WIP admission.
- **AC-OFFICE-CONTROL-WAIT-001.2:** `GET /api/v1/workspaces/:id/overview/tasks` shall return visible, unarchived, non config-mode tasks for the requested workspace. The response shall include the newest tasks first, with `total`, `truncated`, and `generated_at` for the same read.
- **AC-OFFICE-CONTROL-WAIT-001.3:** An unfinished task with no running session shall include the first recorded reason that applies in this order. The reasons are `failed` (primary session failed), `hold` (hold stage or unreleased tree hold), `approval` (approval stage), `blocked` (task state), `wip_queue` (queued for WIP admission), `waiting_input` (primary session waits for input), and `queued_messages` (queued messages exist). Terminal tasks and tasks without a recorded reason shall omit `wait_reason`.
- **AC-OFFICE-CONTROL-WAIT-001.4:** `filter=waiting` shall return only rows with a wait reason; `filter` accepts `all` (default) or `waiting`, and `limit` accepts 1 to 500 (default 50). Other values shall answer HTTP 400.
- **AC-OFFICE-CONTROL-WAIT-001.5:** Both reads shall use core workspace access and browser authentication. They shall be available with Office enabled or disabled when Integrated Control is enabled. A task-list read failure shall return HTTP 503. The count read shall use its existing unavailable status for failed workspace counts.

## Out of scope

- Browser rendering of per-task wait reasons.
- Queue auto-run policy splits, shared capacity waiters, and provider limits.
- Any action that releases a hold, admits a WIP task, or retries a failed session.
