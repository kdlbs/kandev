---
id: "01-select-postgres-tests"
specification_version: 1
title: "Select PostgreSQL tests"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-POSTGRES-TEST-SELECTION-001
acceptance_criteria:
  - AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1
  - AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.2
  - AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.3
system_design:
  - ../../specs/platform/system-design/ci-postgres-test-selection.md
---

# Task 01: Select PostgreSQL tests

## Summary

In full run 53078457858 the PostgreSQL 16 jobs used 109 runner minutes, and much
of their test time went to tests that never open PostgreSQL.

## In scope

- Add `cmd/pgtestselect` and use it in the four PostgreSQL 16 cohorts.
- Add the `postgres-selection` backstop and require it in the backend verdict.

## Out of scope

- The package list, PostgreSQL 18, sidebar resource modes and test code.

## Acceptance

1. AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1 to .3 hold.
2. A hosted full run records the PostgreSQL job durations.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/pgtestselect/main.go","apps/backend/cmd/pgtestselect/main_test.go",".github/scripts/repository-test-shard.py",".github/scripts/postgres-selection-check.py",".github/workflows/backend-tests.yml",".github/workflows/lint-action-pinning.yml",".github/scripts/full-ci-gate.py","apps/backend/go.mod","Makefile","docs/public/testing.md"],"scenarios":[{"id":"selection","ac":["AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1"],"owner":"01-select-postgres-tests","setup":"fixture packages reaching the variable directly and indirectly","action":"select tests","expected":"every reaching test and no unrelated test","check":"cd apps/backend && go test ./cmd/pgtestselect","surfaces":[]},{"id":"backstop","ac":["AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.2","AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.3"],"owner":"01-select-postgres-tests","setup":"fixture results and selections","action":"run the backstop and repository selection","expected":"unselected skips, empty evidence and drift fail","check":"python3 .github/scripts/postgres-selection-check_test.py && python3 .github/scripts/repository-test-shard_test.py","surfaces":[]},{"id":"recorded-run","ac":["AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1","AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.2"],"owner":"01-select-postgres-tests","setup":"results of run 53078457858","action":"compare the selection with tests that passed only with PostgreSQL","expected":"no repository test missed and no PostgreSQL skip unselected","check":"compare hosted result artifacts","surfaces":[]},{"id":"hosted-run","ac":["AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.1","AC-PLATFORM-CI-POSTGRES-TEST-SELECTION-001.2"],"owner":"01-select-postgres-tests","setup":"a full CI run of the pull request","action":"record PostgreSQL job durations and run the backstop on its results","expected":"all PostgreSQL jobs pass and no skip is unselected","check":"inspect the hosted run","surfaces":[]}]}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test ./cmd/pgtestselect)
python3 .github/scripts/postgres-selection-check_test.py
python3 .github/scripts/repository-test-shard_test.py
python3 .github/scripts/backend-tests-workflow-contract_test.py
python3 .github/scripts/ci-gates_test.py
python3 .github/scripts/full-ci-gate_test.py
```

## Files likely touched

- `apps/backend/cmd/pgtestselect/` and `apps/backend/go.mod`.
- `.github/workflows/backend-tests.yml` and `.github/scripts/`.

## Results

Replay of run 53078457858 results:

| Scope | Selected tests | Test time kept |
|---|---|---|
| Task repository | 785 of 2868 | 2184 of 3444 s |
| Other listed packages | 647 of 10248 | 1433 of 2482 s |

Every task repository test that passed only with PostgreSQL was selected (740).
The other packages were compared by name only, which left one apparent miss,
`TestPublicGitHubBaseURLRejectsUnsafeOrigins`, a resolver test with no database.
All PostgreSQL skips in listed packages belonged to selected tests. The savings
are estimates from test time until a hosted run measures the jobs.

Hosted full run 53138724204 passed all four PostgreSQL 16 jobs in 74.9 minutes
in total, against 99.9 for the unchanged jobs in run 53140586239 the same day.
The backstop, run by hand because an unrelated backend shard failed, accepted
all 2012 PostgreSQL skips. The selection step took about 3 minutes per job.
