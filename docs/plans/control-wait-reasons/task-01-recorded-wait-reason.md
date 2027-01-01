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
  - ../../specs/tasks/system-design/control-wait-reasons.md
legacy_specs: []
---

# Task 01: Recorded wait reason and WIP waiting count

## Scope

- Add `wip_waiting_tasks` to the existing Workspace overview count response.
- Add the task-owned `GET /api/v1/workspaces/:id/overview/tasks` read.
- Use one database snapshot for the task page and its filtered total.

## Boundaries

- No schema, write, flag, timer, or browser change.
- Derive reasons from recorded state. Names are display fields.
- Queue auto-run policy splits and shared capacity waiters stay out.

## Verification

Run from the repository root.
Set `KANDEV_TEST_POSTGRES_DSN` to an isolated PostgreSQL test database to run
the PostgreSQL cases.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v -run 'TestWorkspaceOverview|TestCompletionGateBatchBounds' ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

- The SQLite and PostgreSQL repository checks passed with the race detector.
- The task service and HTTP checks passed. They cover access, partial counts,
  Office disabled, and repository errors.
- The documentation catalog and specification checks passed.
