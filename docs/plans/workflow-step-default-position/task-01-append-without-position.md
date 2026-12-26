---
id: "01-append-without-position"
specification_version: 1
title: "Append steps without a position"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-STEP-ORDERING-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-STEP-ORDERING-002.1
  - AC-TASKS-WORKFLOW-STEP-ORDERING-002.2
  - AC-TASKS-WORKFLOW-STEP-ORDERING-002.3
system_design:
  - ../../specs/tasks/system-design/workflow-step-ordering.md
---

# Task 01: Append steps without a position

## Scope and acceptance

- A create request without a position puts the step at the end, through MCP,
  REST and the external management API.
- An explicit position, including zero, is stored unchanged.
- Concurrent creates without a position do not share a position.

## Out of scope

- Shifting existing steps when an explicit position is taken.
- Settings UI changes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers_test.go",
    "apps/backend/internal/task/handlers/external_management_resources.go",
    "apps/backend/internal/task/handlers/external_management_workflow_steps_test.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/create_step_position_test.go",
    "apps/backend/internal/workflow/repository/append_step_postgres_test.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/workflow/service/service.go"
  ],
  "scenarios": [
    {
      "id": "append-omitted",
      "owner": "01-append-without-position",
      "ac": [
        "AC-TASKS-WORKFLOW-STEP-ORDERING-002.1",
        "AC-TASKS-WORKFLOW-STEP-ORDERING-002.2"
      ],
      "setup": "A workflow with steps, including one with a position gap, and an empty workflow.",
      "action": "Create steps through MCP, REST and the external management API with and without a position.",
      "expected": "An omitted position goes to the end, an explicit zero is stored as zero, and an earlier session target is accepted.",
      "check": "TestHandleCreateWorkflowStep_Position, TestCreateStepWithoutPositionAcceptsEarlierSessionTarget, TestExternalManagementWorkflowStepAppendsAfterPositionGap and a live MCP and REST run.",
      "surfaces": []
    },
    {
      "id": "append-concurrent",
      "owner": "01-append-without-position",
      "ac": [
        "AC-TASKS-WORKFLOW-STEP-ORDERING-002.3"
      ],
      "setup": "A workflow on SQLite and on PostgreSQL.",
      "action": "Create eight steps at once without a position.",
      "expected": "Every step has a distinct consecutive position.",
      "check": "TestCreateStepWithoutPositionConcurrently and TestPostgresAppendStepConcurrently.",
      "surfaces": []
    }
  ]
}
```

## Verification

`DSN` is a disposable PostgreSQL database.

```bash
(cd apps/backend && go test -race -count=1 ./internal/workflow/...)
(cd apps/backend && go test -count=1 ./internal/mcp/handlers -run '^TestHandleCreateWorkflowStep')
(cd apps/backend && go test -count=1 ./internal/task/handlers -run '^TestExternalManagement')
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$DSN" go test -race -count=1 ./internal/workflow/repository -run '^TestPostgresAppendStep')
(cd apps/backend && go run ./cmd/sqlguard ./internal)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "append-omitted",
    "attempt": 1,
    "revision": "295305842 + working tree",
    "digest": "c8edb55448ad40b0236d60774bf438aeee8a3904884bf4b3f19e1b1820c7f81b",
    "proof_kind": "local",
    "observed": "Without the change the MCP test stored position 0 instead of 3 and 5, and the session-target request failed with 'session_target must reference an earlier step'. With the change the tests pass. On a running server, MCP and REST creates without a position went to the end and an explicit 0 stayed 0.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/handlers.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log": "1fe2843df4e52b7450decfc905094cdc94a2357562d0da75722146e774973a0e",
      "~/.cache/kdev-control/runs/workflow-step-default-position/handlers.log": "b99e06239d1379bac6869ce3464b033a7f2cb88200c7e4f09ebe73b30e291ec3",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log": "8227b5225e341570c4c71c8e1a6ac702782ace83118055fccae7a40789052217"
    },
    "verdict": "pass"
  },
  {
    "id": "append-concurrent",
    "attempt": 1,
    "revision": "295305842 + working tree",
    "digest": "c8edb55448ad40b0236d60774bf438aeee8a3904884bf4b3f19e1b1820c7f81b",
    "proof_kind": "local",
    "observed": "Eight concurrent creates received distinct consecutive positions on SQLite and on PostgreSQL 17, with the race detector on. Six parallel MCP calls to a running server did the same.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/postgres.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log": "1fe2843df4e52b7450decfc905094cdc94a2357562d0da75722146e774973a0e",
      "~/.cache/kdev-control/runs/workflow-step-default-position/postgres.log": "ca963a2981f97ba15dcf55fa3f10a135a5ef87c8083c46b8af3fa2a259e6743a",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log": "8227b5225e341570c4c71c8e1a6ac702782ace83118055fccae7a40789052217"
    },
    "verdict": "pass"
  }
]
```
