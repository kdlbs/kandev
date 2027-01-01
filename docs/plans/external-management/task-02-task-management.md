---
id: external-management-02
title: Task management
status: done
wave: 2
depends_on:
  - external-management-01
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-002
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.2
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Task management

## Summary

Expose task edits and lifecycle operations for the tasks grant. Use the
native Kanban and Office lifecycle, including archive and delete cleanup.

## In scope

- Add management routes and shapes for archive selection, editing, movement,
  transfer, archive, and restore. Verify the effective grant at every
  affected workspace and resource.
- Share the existing task delete preflight, preview binding, tree checks,
  and commit path. Apply the external credential and native cleanup
  confirmations using the same options at both calls. Require the separate
  `delete` grant for both calls.
- Project stable conflict, precondition, and cleanup outcomes and update the
  generated contract. Record mutation outcomes using grant attribution.

## Out of scope

- New cleanup modes, background cleanup workers, or bulk mutation APIs.
- Changes to the task create external ID protocol.

## Acceptance

1. The task manager can edit, move, transfer, archive, and restore through
   the production HTTP routes. The standard event and resource paths see
   each accepted mutation.
2. A client with `tasks` and `delete` can delete with a fresh preview and
   observe the outcome. Stale, foreign, or reused previews fail before a
   second effect, and the worktree protection applies to external calls.
3. Lower grants, resources in other workspaces, and transfers without
   destination scope produce the same denials as the shared boundary.

## Verification

Test the task and Office tree paths in `external_management_tasks_test.go`.
Assert the affected task IDs and lifecycle events. Use one alternate
credential for the same account and one inaccessible destination. Verify
that a tasks grant with `delete` off can archive and restore. Verify it gets
403 on preview and deletion with no tickets consumed and no cleanup started.

| Lifecycle case | Evidence |
| --- | --- |
| Stale or repeated delete | `TestExternalManagementTaskDelete` previews, moves or edits a target, and checks that a race or replay cannot delete a replacement. |
| Caller disconnect during accepted cleanup | `TestExternalManagementTaskDelete` proves that accepted work reaches the native cleanup outcome under the same identity. |
| Archive and restore | `TestExternalManagementTaskLifecycle` checks the archive list, restore, and one lifecycle effect for the admitted action. |
| Restart | Reuse the native cleanup recovery contract. Assert that the external result identifies the same persisted job or cleanup outcome where the native service supports it. |

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^(TestExternalManagementTask.*|TestExternalManagementAuthorization|TestExternalAgentAPIMatchesOpenAPI)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers ./internal/task/service -run 'Test.*(TaskDeletePreflight|TaskDeleteConfirmation|ArchiveTask|TransferTask)' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/task/handlers/`, especially lifecycle, transfer,
  preflight, and external management handlers.
- `apps/backend/internal/task/service/{task_delete_confirmation.go,task_delete_preflight.go,service_transfer.go}`
- `apps/backend/internal/backendapp/external_management_tasks_test.go`
- `apps/backend/internal/externalagent/apiv1/`

## Dependencies and risks

Requires [grant issuance](task-01-grants-and-discovery.md). Bind preview
validity to the same external principal and keep the identity in
`context.WithoutCancel` during accepted cleanup. Avoid declaring access
from the route's workspace ID alone.

## Inputs

- [Task management design](../../specs/integrations/system-design/external-management.md#task-management)
- [Task delete recovery](../../specs/tasks/requirements/task-delete-recovery.md)
- `Service.TaskDeletePreflightWithOptions`,
  `HandoffService.DeleteTaskTreeWithOptions` in `handoff_cascade.go`, and
  `Service.TransferTask`

## Results

Focused task handler, service, and SQLite repository tests passed for
canonical ownership, locked update admission, and credential-bound delete
previews. The combined `TestExternal(Agent|ManagementTask)` production
route run passed, including edits, moves, transfers, archive and restore,
delete previews, cleanup status, and replay checks. OpenAPI generation
matched the checked-in contract.

Review regressions passed for exact transfer replay after a task moved and
for a cascade whose child moved outside the token's reach. The stale-source
transfer path only reads a receipt. The cascade test verifies that neither
task is archived and that cleanup does not start.
