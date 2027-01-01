---
id: "01-step-policy"
specification_version: 1
title: "Store the step policy"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-EARLY-STOP-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.1
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.2
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.3
  - AC-TASKS-WORKFLOW-EARLY-STOP-001.4
system_design:
  - ../../specs/tasks/system-design/workflow-early-stop.md
---

# Task 01: Store the step policy

## Summary

Add the nullable `early_stop` policy to workflow steps and carry it through every
backend contract. It has no runtime effect yet.

## In scope

- Model, validation, storage, migration, API, export, import, sync, clone, transfer,
  templates and configuration tools.

## Out of scope

- Runtime behavior and web settings.

## Acceptance

- A valid policy survives every listed path. A missing policy stays off.
- An invalid limit or recipient fails with the field name and changes nothing.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/go.mod",
    "apps/backend/internal/externalagent/apiv1/early_stop_nullable_test.go",
    "apps/backend/internal/externalagent/apiv1/oapi-codegen.yaml",
    "apps/backend/internal/mcp/handlers/settings_handlers_test.go",
    "apps/backend/internal/workflow/models/early_stop.go",
    "apps/backend/internal/workflow/models/early_stop_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/workflow/repository/sqlite_test.go",
    "apps/backend/internal/workflow/repository/workflow_early_stop_test.go",
    "apps/backend/internal/workflow/repository/workspace_clone.go",
    "apps/backend/internal/workflow/repository/workspace_clone_test.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_apply_test.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/workflow_conditions_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/workflow/stepevents/stepevents_test.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/converters.go",
    "apps/backend/internal/task/dto/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/defaults.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_template_early_stop_test.go",
    "apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/handlers/external_management_http.go",
    "apps/backend/internal/task/handlers/external_management_resources.go",
    "apps/backend/internal/task/handlers/workflow_conditions_test.go",
    "apps/backend/internal/externalagent/apiv1/openapi.yaml",
    "apps/backend/internal/externalagent/apiv1/contract.gen.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_step_parity_test.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/internal/settingscatalog/defaults_test.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/plugins_workspace_admin.go",
    "apps/backend/internal/backendapp/plugins_workspace_admin_test.go",
    "apps/backend/config/workflows/loader.go",
    "apps/backend/config/workflows/loader_test.go",
    "apps/backend/config/prompts/config-context.md",
    "apps/web/lib/settings-discovery/contract.generated.json"
  ],
  "scenarios": [
    {
      "id": "policy-round-trip",
      "ac": [
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.1",
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.2",
        "AC-TASKS-WORKFLOW-EARLY-STOP-001.4"
      ],
      "owner": "01-step-policy",
      "setup": "Steps with no policy, a full policy, and rows from the previous schema",
      "action": "Create, update, export, import, sync, duplicate, transfer and read each step",
      "expected": "The policy is identical after each path, and missing input stays null",
      "check": "Go model, repository, service and parity tests",
      "surfaces": []
    },
    {
      "id": "policy-invalid",
      "ac": ["AC-TASKS-WORKFLOW-EARLY-STOP-001.3"],
      "owner": "01-step-policy",
      "setup": "Limits 0 and 21, an unknown recipient and an unknown field",
      "action": "Save each through the API, import and MCP",
      "expected": "Each fails with the field name, and the stored step is unchanged",
      "check": "Go validation and handler tests",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is one path that drops the field. The parity test must fail
when a path omits it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/workflow/... ./internal/task/dto ./internal/settingscatalog ./config/workflows)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/mcp/handlers ./internal/mcp/server -run 'WorkflowStep|ConfigWorkflow')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/task/repository/sqlite -run 'Workflow|Transfer|Migration')
git diff --check
```

## Files likely touched

- The scenario inputs. Regenerate generated files with their existing generators.

## Dependencies

None.

## Risks

- PostgreSQL and SQLite migrations must both add the column.

## Parallelism

`sequential`

## Inputs

- `workflow/models/completion_conditions.go`: the strict JSON pattern to follow.
- `task/repository/sqlite/base_migrations.go`: the `workflow_steps.completion_conditions` migration.
- `settingscatalog/defaults.go`: `completion_conditions` is an exception there. Make
  `early_stop` writable instead.
- To find every path: `grep -rl completion_conditions apps/backend`.

## Results

```json
[
  {
    "id": "policy-round-trip",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "55032c3b5650b611cbbdd694d0ecdabd30a5d7c7aac511aa2f3d8a461e735ba8",
    "observed": "Workflow policy, controller, repository, export/import, sync, clone, task DTO and transfer checks passed; workflow creation from a template persisted the policy on SQLite readback.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/01-policy-round-trip.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/01-policy-round-trip.txt": "09272112a043ff41d0d36658385c970f20708930f4b5179077bdcb478779cd57"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-round-trip",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "98c7f01013247485146d0b34ad043d2e998601517ebf8b603739e36e419940fc",
    "observed": "The current-tree workflow, DTO, settings catalog, template, MCP and SQLite checks all passed, including policy persistence through the covered round-trip paths.",
    "resolution": "Refreshed the policy checks after later work updated shared workflow and task API inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/01-refresh-current-tree.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/01-refresh-current-tree.txt": "07e0ec1e37fa727e8f7b036b77014911f75b83a46bd602b9a5f9a471988e8712"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-invalid",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty worktree)",
    "digest": "55032c3b5650b611cbbdd694d0ecdabd30a5d7c7aac511aa2f3d8a461e735ba8",
    "observed": "Invalid limits, recipients and fields were rejected; controller updates preserved the stored policy after rejection, and MCP parity checks passed.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/01-policy-invalid.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/01-policy-invalid.txt": "7730170441eb709c7aabefff8d9948d1f768f61a944d5918900ee38990c81e92"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-invalid",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf (dirty worktree)",
    "digest": "98c7f01013247485146d0b34ad043d2e998601517ebf8b603739e36e419940fc",
    "observed": "Current-tree validation, handler, MCP parity and SQLite checks passed for invalid policy values and preservation of the stored value after rejection.",
    "resolution": "Refreshed the invalid-policy checks after later work updated shared workflow and task API inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/01-refresh-current-tree.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/01-refresh-current-tree.txt": "07e0ec1e37fa727e8f7b036b77014911f75b83a46bd602b9a5f9a471988e8712"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-round-trip",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "6051156c5c317db3a8e9a68b02807f65c86065214c7cfa1a9eecf3fad8bafa7b",
    "observed": "Full workflow, task storage, DTO, export, sync, clone and MCP checks passed on the reviewed tree.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-invalid",
    "attempt": 3,
    "revision": "e43b69216cdf63404d865680ca625c67030ef376 (dirty worktree)",
    "digest": "6051156c5c317db3a8e9a68b02807f65c86065214c7cfa1a9eecf3fad8bafa7b",
    "observed": "Invalid limits, recipients, null and unknown fields were rejected with the field name and the stored value was kept.",
    "resolution": "Reran after the review fixes changed shared inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt"
    ],
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/04-review-qa.txt": "ed74106746f7c5d9046c1407bec6f3e6ed0f9ee7664e93936c5cfdfe0ec6ccc2"
    },
    "verdict": "pass"
  },
  {
    "id": "policy-round-trip",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "75ae40c5c68e72302aaf9ef27f362423df7799bf85a6c73a936bdbc050ef4859",
    "observed": "Workflow policy, model, repository, DTO, settings catalog, template, MCP, SQLite, and generated settings snapshot checks passed.",
    "resolution": "Reran both policy scenarios after the generated contract snapshot and external client omission test changed their recorded inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-01.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-01.txt": "f581d9f41f771fc7397ea5ba39b735d1e7c202cf7537e4162ee0c1cb9b7e6b08"
    }
  },
  {
    "id": "policy-invalid",
    "attempt": 4,
    "revision": "f2565e2d31c8d6e8a652c9b1dd71ef0cf827d182 (dirty worktree)",
    "digest": "75ae40c5c68e72302aaf9ef27f362423df7799bf85a6c73a936bdbc050ef4859",
    "observed": "Invalid policy validation, handler, MCP parity, SQLite, and generated settings snapshot checks passed.",
    "resolution": "Reran both policy scenarios after the generated contract snapshot and external client omission test changed their recorded inputs.",
    "evidence": [
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-01.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "docs/plans/workflow-early-stop-continuation/evidence/05-implementation-task-01.txt": "f581d9f41f771fc7397ea5ba39b735d1e7c202cf7537e4162ee0c1cb9b7e6b08"
    }
  }
]
```
