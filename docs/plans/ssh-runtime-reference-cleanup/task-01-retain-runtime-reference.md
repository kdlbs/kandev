---
id: "01-retain-runtime-reference"
specification_version: 1
title: "Retain SSH runtime reference until executor row deletion"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SSH-TASKDIR-RECLAMATION-005
acceptance_criteria:
  - AC-SSH-TASKDIR-RECLAMATION-005.5
system_design:
  - ../../specs/executors/system-design/remote-task-directory-reclamation.md
---

# Task 01: Retain SSH runtime reference until executor row deletion

## Scope and acceptance

- Task deletion and session deletion row purge keep a session's protected SSH
  runtime reference while its retained `executors_running` row exists.
- Deleting that row releases the reference in the same transaction; purge still
  releases immediately when no row exists.
- The durable cleanup job can admit the retained route after task row purge and
  after session delete followed by task delete, then release the reference when
  it deletes the row.
- Without the change, `AdmitRuntime` fails with `ssh_resource_changed` after
  task row purge.

## Out of scope

- Retroactive repair of failed cleanup jobs or orphaned remote directories.
- Changing standalone session deletion to retire retained task-owned rows.
- Weakening `admitRuntimeReferenceIn` or ignoring failed runtime stops.

## Verification

```bash
(cd apps/backend && go test ./internal/task/repository/sqlite -run 'TestDeleteTaskKeepsRuntimeReference|TestDeleteTaskReleasesRuntimeReference|TestDeleteTaskSessionKeepsRuntimeReference' -count=1)
(cd apps/backend && go test ./internal/sshconnections -run 'Test(TaskDelete|SessionDeleteThenTaskDelete)KeepsRetainedSSHRouteAdmissible' -count=1)
(cd apps/backend && go test ./internal/sshconnections -count=1)
(cd apps/backend && go test -race ./internal/task/repository/sqlite -run 'TestDeleteTaskKeepsRuntimeReference|TestDeleteTaskReleasesRuntimeReference|TestDeleteTaskSessionKeepsRuntimeReference' -count=1)
(cd apps/backend && go test -race ./internal/sshconnections -run 'Test(TaskDelete|SessionDeleteThenTaskDelete)KeepsRetainedSSHRouteAdmissible' -count=1)
(cd apps/backend && go vet ./internal/task/repository/sqlite ./internal/sshconnections)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "retain-runtime-reference",
    "attempt": 1,
    "revision": "226c7f920 + working tree",
    "proof_kind": "local",
    "observed": "Without the production change, AdmitRuntime after task row purge fails with ssh_resource_changed. With the change, the SQLite repository tests and the real sshconnections.Service task repository tests pass, including session delete followed by task delete, and deleting the executor row releases the reference.",
    "commands": [
      "See Verification."
    ],
    "verdict": "pass"
  }
]
```
