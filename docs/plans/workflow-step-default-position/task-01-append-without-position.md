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
      "action": "Append a step after another create moved the end position that the append had observed.",
      "expected": "The append stores the position after the current last step, so no two steps share a position.",
      "check": "TestAppendStepsThatReadTheSameEndPosition and TestPostgresAppendStepReadsPositionAfterWorkflowLock.",
      "surfaces": []
    }
  ]
}
```

## Verification

`DSN` is a disposable PostgreSQL database.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/workflow/...)
(cd apps/backend && go test -trimpath -count=1 ./internal/mcp/handlers -run '^TestHandleCreateWorkflowStep')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/handlers -run '^TestExternalManagement')
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$DSN" go test -trimpath -race -count=1 ./internal/workflow/repository -run '^TestPostgresAppendStep')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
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
    "revision": "66f27d9f4 + working tree",
    "digest": "b24e468795032f691277ac02a3987221d2019b94b20672be06ffe4023d8403df",
    "proof_kind": "local",
    "observed": "Without the change the MCP test stored position 0 instead of 3 and 5, and the session-target request failed with 'session_target must reference an earlier step'. With the change the tests pass. On a server built from 66f27d9f4, before the helper extraction, MCP and REST creates without a position went to the end and an explicit 0 stayed 0.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/handlers.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log": "cfd0fbe5139a3bb92496d023861848444288891a409613676926f36eb6661cde",
      "~/.cache/kdev-control/runs/workflow-step-default-position/handlers.log": "90820deb1eabdcee62458bfe39d1b925238cb2a9deecd4d2ff6a695bee6988f8",
      "~/.cache/kdev-control/runs/workflow-step-default-position/live-mcp.log": "8227b5225e341570c4c71c8e1a6ac702782ace83118055fccae7a40789052217"
    },
    "verdict": "pass"
  },
  {
    "id": "append-concurrent",
    "attempt": 1,
    "revision": "66f27d9f4 + working tree",
    "digest": "b24e468795032f691277ac02a3987221d2019b94b20672be06ffe4023d8403df",
    "proof_kind": "local",
    "observed": "On SQLite, two creates that both read end position 1 stored 1 and 2. On PostgreSQL 17, an append blocked on the workflow row stored position 8 after the blocking transaction moved the last step to 7. Each test fails when the position is read before the lock or taken from the caller.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log",
      "~/.cache/kdev-control/runs/workflow-step-default-position/postgres.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-step-default-position/workflow.log": "cfd0fbe5139a3bb92496d023861848444288891a409613676926f36eb6661cde",
      "~/.cache/kdev-control/runs/workflow-step-default-position/postgres.log": "261172ce7f02b2e56e39639b4be904754ab2e998a33e38c6aba55c996898f7ca"
    },
    "verdict": "pass"
  }
]
```
