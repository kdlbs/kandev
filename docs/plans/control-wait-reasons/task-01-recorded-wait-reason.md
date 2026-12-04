---
id: control-wait-reasons-task-01
title: Recorded wait reason and WIP waiting count
status: in-progress
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-CONTROL-WAIT-001
acceptance_criteria:
  - AC-OFFICE-CONTROL-WAIT-001.1
  - AC-OFFICE-CONTROL-WAIT-001.2
  - AC-OFFICE-CONTROL-WAIT-001.3
  - AC-OFFICE-CONTROL-WAIT-001.4
  - AC-OFFICE-CONTROL-WAIT-001.5
system_design:
  - ../../specs/office/system-design/control-wait-reasons.md
legacy_specs: []
---

# Task 01: Recorded wait reason and WIP waiting count

## Scope

- `control_metrics.go`: add `wip_waiting_tasks` to the `dashboard?view=control` response.
- `control_tasks.go` (repository): `ListControlTasks` with one derived `wait_reason` per row.
- `control_tasks.go` (dashboard): opt-in `view=control` on the existing workspace task list route.

## Boundaries

- No schema, write, flag, timer, or browser change.
- Reasons come from recorded fields only; task and step names are never read.
- Queue auto-run policy splits and shared capacity waiters stay out.

## Verification

- `go test ./internal/office/dashboard ./internal/office/repository/sqlite`.
- `python3 scripts/lint-spec-files.py --all`.
