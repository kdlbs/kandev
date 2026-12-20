---
id: 01-office-workspace-aggregate-api
title: Office workspace aggregate API
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-WORKSPACE-OVERVIEW-001
acceptance_criteria:
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.1
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.2
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.3
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.4
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.5
  - AC-OFFICE-WORKSPACE-OVERVIEW-001.6
system_design:
  - ../../specs/office/system-design/workspace-overview.md
legacy_specs: []
---

# Task 01: Office workspace aggregate API

## Scope

- `GET /api/v1/office/workspaces/aggregate` in `office/dashboard/aggregate.go`, registered beside the per-workspace dashboard routes.
- Batched cross-workspace reads in `office/repository/sqlite/aggregate.go`; shared task-state bucketing with `BucketTaskBreakdown`.
- The owner-aggregate route table and guard in `backendapp/office_scope.go`, plus its route-completeness test classification.
- Workspace lister wiring in `backendapp/main.go`.

Out of scope: the standalone `/office/overview` page, Integrated Control UI or navigation, browser UI tests, and workspace-access changes.

## Acceptance

- The endpoint refuses agent tokens in every auth mode; when authentication is enabled it requires a real, non-synthetic user identity and returns only the caller's Office workspaces, sorted by name.
- Each workspace reports the defined task, approval, and agent counts, including zeros for empty workspaces; recent activity contains at most 20 entries, newest first, with resolved labels and each entry's source `workspace_id`.
- The endpoint returns HTTP 503 without a workspace lister and HTTP 500 on any workspace, repository, or agent read failure; reads add no schema and remain below SQLite's parameter limit for any workspace count.

## Verification

- `cd apps/backend && go test ./internal/office/dashboard ./internal/office/repository/sqlite`
- `cd apps/backend && go test ./internal/backendapp -run 'TestOfficeScope|TestOfficeRoute|TestOfficeWorkspaceless'`

## Results

### Current-main reconciliation (2026-10-31)

The normal merge preserves the aggregate API and current main. The one
service-struct conflict keeps both dependencies:
`workspaceLister` supplies identity-scoped aggregate reads; `taskStateWriter`
keeps main's task-owned transactional writes and completion guards. Both setters
and composition-root bindings remain. No read, mutation or authorization policy
is replaced, and no schema, UI projection, feature flag, or control panel is
introduced. Existing aggregate and scope tests verify this composition; current
results and normal hooks are recorded at handoff separately from the historical
checks.
