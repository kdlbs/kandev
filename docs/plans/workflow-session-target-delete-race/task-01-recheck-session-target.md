---
id: "01-recheck-session-target"
specification_version: 1
title: "Recheck session targets in the write transaction"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
system_design:
  - ../../specs/tasks/system-design/workflow-session-target-integrity.md
---

# Task 01: Recheck session targets in the write transaction

## Scope and acceptance

- Create and update refuse a target that was deleted after validation.
- Delete refuses a step that became a target after validation, and then leaves
  every other step unchanged.
- Import and sync keep writing steps in document order.

## Out of scope

- Other concurrent edits of a targeted step.
- Repair of existing invalid targets.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/session_target_race_test.go",
    "apps/backend/internal/workflow/repository/session_target_guard.go",
    "apps/backend/internal/workflow/repository/session_target_guard_test.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/workflow/service/service.go"
  ],
  "scenarios": [
    {
      "id": "target-deleted",
      "owner": "01-recheck-session-target",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14"
      ],
      "setup": "A step that another request is about to target.",
      "action": "Delete the step after the create or update was validated and before it is written.",
      "expected": "The create or update is refused with a missing-step error and stores nothing.",
      "check": "TestCreateStepRefusesSessionTargetDeletedAfterValidation, TestUpdateStepRefusesSessionTargetDeletedAfterValidation and TestPostgresCreateStepRefusesConcurrentlyDeletedSessionTarget.",
      "surfaces": []
    },
    {
      "id": "dependent-added",
      "owner": "01-recheck-session-target",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14"
      ],
      "setup": "A step that another request is about to delete.",
      "action": "Add a step that targets it after the delete was validated and before it is written.",
      "expected": "The delete is refused, and the step and all references to it remain.",
      "check": "TestDeleteStepRefusesSessionTargetCreatedAfterValidation and TestPostgresDeleteStepRefusesConcurrentlyAddedDependent.",
      "surfaces": []
    }
  ]
}
```

## Verification

`DSN` is a disposable PostgreSQL database.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/workflow/...)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$DSN" go test -trimpath -race -count=1 ./internal/workflow/repository -run '^TestPostgres(CreateStep|DeleteStep|ReorderSteps)')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "target-deleted",
    "attempt": 1,
    "revision": "a259c5fe3 + working tree",
    "digest": "d24ad40df408a4daa304762137ddb0fd6301604500acbfdf450e0a2065683d6a",
    "proof_kind": "local",
    "observed": "Without the change, create and update succeeded and stored a target to the deleted step. With the change both return the missing-step error and store nothing. On PostgreSQL 17, a create that waited for the deleting transaction was refused.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/workflow.log",
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/postgres.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/workflow.log": "54f6e3304d80c162e0755bede479f857f610236a26a933bfc291f1e590f09246",
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/postgres.log": "d20ed44fb410112fd46df71cdd05027644cc70c0dbdf4a7fe5d72ca17cdf1da4"
    },
    "verdict": "pass"
  },
  {
    "id": "dependent-added",
    "attempt": 1,
    "revision": "a259c5fe3 + working tree",
    "digest": "d24ad40df408a4daa304762137ddb0fd6301604500acbfdf450e0a2065683d6a",
    "proof_kind": "local",
    "observed": "Without the change, the delete succeeded and left the new step with a target to the deleted step. With the change it is refused and the pull and transition references remain. On PostgreSQL 17, a delete that waited for the transaction adding the target was refused.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/workflow.log",
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/postgres.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/workflow.log": "54f6e3304d80c162e0755bede479f857f610236a26a933bfc291f1e590f09246",
      "~/.cache/kdev-control/runs/workflow-session-target-delete-race/postgres.log": "d20ed44fb410112fd46df71cdd05027644cc70c0dbdf4a7fe5d72ca17cdf1da4"
    },
    "verdict": "pass"
  }
]
```
