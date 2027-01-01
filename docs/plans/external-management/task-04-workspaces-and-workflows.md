---
id: external-management-04
title: Workspaces and workflows
status: done
wave: 4
depends_on:
  - external-management-03
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-004
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.3
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Workspaces and workflows

## Summary

Expose workspace administration and workflow editing under the workspace
grant. Keep workflow definitions, step ordering, and automation attached
to the native configuration paths.

## In scope

- Add workspace detail, create, update, and name-confirmed delete
  operations. Check dynamic reach on creation and preserve native
  workspace placement and cleanup. Use `delete` for workspace deletion.
- Add workflow and step list, create, read, edit, reorder, and delete
  operations. Share validation of workflow type, protected steps,
  configuration references, and supported automation fields. Follow the
  task service's workflow authorization and explicitly check
  `workspace.manage` in the external adapter for workflow step writes.
  Gate execution policy changes on `configure_execution` and permanent
  workflow or step deletion on `delete`.
- Map optional `expected_updated_at` on workspace and workflow PATCH
  to the corresponding service request fields. Map native version
  conflicts to 409. Update generated routes and operation discovery.

## Out of scope

- New workflow engines, workflow types, or automation actions.
- Direct writes to installation defaults or other organizations.

## Acceptance

1. A manager with all-workspace reach can create a workspace and discover
   it. A manager can edit a workspace in its reach. A manager with
   `delete` can invoke name-confirmed deletion for a workspace in its
   selected set or all-workspaces reach.
2. A manager can create a plain workflow and steps. With
   `configure_execution`, it can reorder steps and edit automation or
   agent selection. Native configuration and notifications reflect the
   changes.
3. An out-of-scope reference, denied execution setting, and stale
   workspace or workflow PATCH version fail before mutation.

## Verification

Use the production route fixture for a Kanban workspace and an Office
workspace with a system-managed workflow. Exercise a selected-grant
create denial, a selected-grant deletion with both grant outcomes,
and rejection of a stale workspace name. Test stale PATCH timestamps
for both workspaces and workflows through their native version fences.
Check the stored workflow and step ownership and deny a step edit
after loss of `workspace.manage`. Verify execution-setting writes
require `configure_execution` and preserve fields when the grant is
absent. Race a basic step edit with a granted execution change and
check the execution fields survive. Check the persisted step order
after competing valid reorders under native last-writer-wins behavior.
Check the same native cleanup
outcome after a lost delete response. Keep restart coverage at the
owning workspace lifecycle tests.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^(TestExternalManagementWorkspaces.*|TestExternalManagementWorkflows.*|TestExternalAgentAPIMatchesOpenAPI)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service ./internal/task/handlers ./internal/workflow/handlers -run 'Test.*(CreateWorkspace|DeleteWorkspace|Workflow|ReorderSteps)' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/task/handlers/{workspace_handlers.go,workflow_handlers.go}`
- `apps/backend/internal/task/service/{service_access.go,service_resources.go}`
- `apps/backend/internal/workflow/handlers/`
- `apps/backend/internal/backendapp/external_management_workspaces_test.go`
  and the external HTTP composition.
- `apps/backend/internal/externalagent/apiv1/`

## Dependencies and risks

Follows session and question operations to keep schema changes serial.
Workspace deletion and workflow changes can affect running work. Use
the native admission, cleanup, and event paths and keep the original
actor context.

## Inputs

- [Workspace and workflow design](../../specs/integrations/system-design/external-management.md#workspace-and-workflow-configuration)
- [Workflow step deletion](../../specs/tasks/requirements/workflow-delete-steps.md)
- `Service.CreateWorkspace`, `DeleteWorkspaceWithConfirmName`, and the
  workflow configuration handlers.

## Results

Focused handlers, task service, and workflow tests passed for workspace reach,
scope and opt-in checks, stored resource ownership, workspace and workflow
version conflicts, and partial step edits. The combined production-route
suite and OpenAPI generation passed. Discovery reports task, session, and
workspace operations on a single token with all three grants.
