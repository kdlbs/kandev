---
status: draft
system: office
created: 2026-12-02
owners:
  - kandev
---

# Office Control Wait Reasons Requirements

## Overview

The control dashboard read (`GET /api/v1/office/workspaces/:wsId/dashboard?view=control`,
see `REQ-OFFICE-WORKSPACE-OVERVIEW-001` and `REQ-UI-INTEGRATED-CONTROL-004`) counts
recorded waiting work per workspace but cannot say which task waits or why, and
it does not count tasks held in a WIP-limited step's queue. An operator who uses
WIP limits or tree holds needs both answers from recorded state, without a new
write path or a guess from task or step names.

## Requirements

### REQ-OFFICE-CONTROL-WAIT-001: Recorded per-task wait reason and WIP waiting count

**Intent:** A browser user can see which visible tasks are not executing, the recorded reason for each, and how many tasks wait for WIP admission.

**User story:** As an operator, I want each waiting task's recorded reason and the WIP queue size, so that I know what to unblock first.

#### Acceptance criteria

- **AC-OFFICE-CONTROL-WAIT-001.1:** The control dashboard response shall carry `wip_waiting_tasks`: the number of unarchived, visible, non config-mode tasks in the workspace that are queued for their current step and not yet WIP-admitted.
- **AC-OFFICE-CONTROL-WAIT-001.2:** `GET /api/v1/office/workspaces/:wsId/tasks?view=control` shall return unarchived, visible, non config-mode tasks of that workspace, newest first, with `total`, `truncated`, and `generated_at`. Without `view=control` the existing task list response shall be unchanged.
- **AC-OFFICE-CONTROL-WAIT-001.3:** Each row shall carry `wait_reason` only when a recorded field explains why an unfinished, non-running task is not executing. The first match shall win, in this order: `failed` (primary session failed), `hold` (hold stage or an unreleased tree hold), `approval` (approval stage), `blocked` (task state), `wip_queue` (queued for WIP admission), `waiting_input` (primary session waits for input), `queued_messages` (queued messages exist). A finished, running, or unexplained task shall omit the field rather than report a guessed value.
- **AC-OFFICE-CONTROL-WAIT-001.4:** `filter=waiting` shall return only rows with a wait reason; `filter` accepts `all` (default) or `waiting`, and `limit` accepts 1 to 500 (default 50). Other values shall answer HTTP 400.
- **AC-OFFICE-CONTROL-WAIT-001.5:** Both reads shall use the existing authorized workspace routes and the read pool, add no schema and no write, and answer HTTP 503 rather than a partial result when the read fails.

## Out of scope

- Browser rendering of per-task wait reasons.
- Queue auto-run policy splits, shared capacity waiters, and provider limits.
- Any action that releases a hold, admits a WIP task, or retries a failed session.
