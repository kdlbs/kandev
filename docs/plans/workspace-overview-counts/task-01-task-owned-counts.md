---
id: "01-task-owned-counts"
title: "Expose batched counts in the task service"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.3
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 01: Expose batched counts in the task service

## Summary

Add the core read path and its tests. Reuse the workspace access resolver and
the task repository's read pool.

## Scope

- Mount the route through the core workspace HTTP registration.
- Verify local, authenticated, and organization access. Cover an agent caller, a foreign workspace, and a failed access lookup.
- Count recorded primary-session input waits. Test zero, partial, cancellation, and more than one batch.

## Related work

Task 02 owns the #4628 scope cleanup. The task-level attention read stays in #5636.

## Acceptance

1. With Office disabled and Integrated Control enabled, the core route returns the authorized rows. Disabling Integrated Control hides the route.
2. Successful rows preserve zero counts. A failed batch has unavailable rows and successful batches retain their values.
3. The request bounds concurrent queries and ends on cancellation or deadline.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run '^TestWorkspaceOverviewCounts' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/task/service -run '^TestWorkspaceOverviewCounts' -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp -run '^TestWorkspaceOverviewRoutes' -count=1)
```

Add the named tests with the implementation. Use the backend's existing SQLite
and PostgreSQL fixtures for the grouped query. Run the changed-file Go lint with
the final changed files from the repository root.

## Likely files

- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/task/handlers/workspace_handlers.go`
- `apps/backend/internal/task/service` and `apps/backend/internal/task/repository/sqlite`
- `apps/backend/internal/backendapp/startup_mcp_order_test.go` as the route-test fixture reference

## Dependencies and risks

Start with this work order. Preserve the existing resolver's access policy when
adding the error-reporting path. The endpoint's response must describe failures
only for IDs from the authorized set.

## Results

- The targeted task repository and service tests passed. The repository fixture
  passed on SQLite and PostgreSQL 18.6.
- `TestWorkspaceOverviewRoutes` passed with local and authenticated requests.
  The tests cover the feature gate, workspace scope, rejected agent credentials,
  and the generic HTTP 503 for a failed lookup.
- `go run ./cmd/sqlguard ./internal` passed.
- The service fixture joins the cleanup worker before replacing its task
  repository. The focused service tests passed 20 runs with `-race`.
- The full task-service package passed with `-race -timeout=15m` and coverage
  on a local merge with `main` at `407f0ad88d92`.
