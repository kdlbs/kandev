---
id: "01-count-read"
title: "Read running counts for accessible workspaces"
status: "done"
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.2
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Read running counts for accessible workspaces

Status: done. Dependencies: none. [Requirements](../../specs/tasks/requirements/workspace-overview-counts.md) and [system design](../../specs/tasks/system-design/workspace-overview-counts.md). Covers AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1, .2 and .4.

Extend the task service and repository beside internal/task/{repository/sqlite,service}/workspace_overview_counts.go, and register the read in internal/task/handlers/workspace_handlers.go and internal/backendapp/helpers.go. Share bounded batching and scope resolution with the overview. Preserve the existing waiting-input query and feature gate.

Start with TestWorkspaceRunningCounts in workspace_overview_counts_test.go. Seed two readable workspaces, an inaccessible workspace, a primary waiting alongside a running secondary, two running sessions on one task, and a stopped task. Assert distinct tasks, verified zero, no inaccessible row and unavailable counts on read failure. Exercise browser authorization and both Integrated Control configurations at the route. Run from apps/backend:

```sh
go test ./internal/task/repository/sqlite ./internal/task/service ./internal/task/handlers ./internal/backendapp -run 'Workspace(Running|Overview)'
```

Accept when SQLite and PostgreSQL use the same semantics, the browser route is accessible in both configurations and scoped reads fail closed. Results: the repository groups tasks by accessible workspace with an `EXISTS` running-session predicate; the service shares bounded batching and the no-store route reuses browser authorization outside the Integrated Control gate. Focused SQLite/service/route tests pass, PostgreSQL coverage is present and skips without `KANDEV_TEST_POSTGRES_DSN`, and the changed backend files pass `scripts/lint-go-changed`.
