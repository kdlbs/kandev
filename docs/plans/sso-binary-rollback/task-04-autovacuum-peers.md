---
id: "04-autovacuum-peers"
specification_version: 1
title: "Autovacuum is not a recovery peer"
status: done
wave: 4
depends_on: ["02-prepare"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLLBACK-002
acceptance_criteria:
  - AC-AUTH-ROLLBACK-002.1
system_design:
  - ../../specs/auth/system-design/sso-binary-rollback.md
---

# Task 04: Autovacuum is not a recovery peer

## Summary

PostgreSQL connection exclusion refused preparation and offline recovery while an autovacuum worker was connected to the target.

## In scope

The three peer queries in `launcher/maintenance_auth_recovery_run.go` and `launcher/maintenance_sso_postgres.go`, a PostgreSQL regression and its recovery selector.

## Out of scope

The `NOWAIT` table locks. A table that autovacuum is processing can still refuse the operation without changing it.

## Acceptance criteria

1. Every peer check accepts a target whose only other backend is an autovacuum worker.
2. Every other backend, including one with an unknown type, still refuses the operation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/launcher/maintenance_sso_postgres.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_autovacuum_test.go",
    ".github/scripts/sso-test-results.py"
  ],
  "scenarios": [
    {
      "id": "autovacuum-peer",
      "ac": [
        "AC-AUTH-ROLLBACK-002.1"
      ],
      "setup": "Disposable PostgreSQL target with an autovacuum worker held on it.",
      "action": "Run the peer checks of preparation and offline recovery.",
      "expected": "Every check accepts the worker and the worker stays connected.",
      "check": "TestOfflineRecoveryPostgresFence/autovacuum-worker",
      "owner": "04-autovacuum-peers",
      "surfaces": []
    }
  ]
}
```

## Verification

`TestOfflineRecoveryPostgresFence/autovacuum-worker` forces a worker onto the target.

## Results

On PostgreSQL 19 the regression failed before the change with `target database still has backend activity` and passed after it. The full recovery selector passed. The `interruption` case failed 7 of 2000 runs before the change and 0 of 2000 after it.
