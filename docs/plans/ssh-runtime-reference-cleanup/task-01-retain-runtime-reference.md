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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6483.json",
    "apps/backend/internal/task/repository/sqlite/executor.go",
    "apps/backend/internal/task/repository/sqlite/executor_binding.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/runtime_reference_purge_test.go",
    "apps/backend/internal/sshconnections/task_cleanup_runtime_reference_test.go",
    "docs/specs/executors/system-design/ssh-connection-manager.md",
    "apps/backend/internal/sshconnections/runtime.go",
    "apps/backend/internal/sshconnections/recovery.go",
    "docs/plans/ssh-runtime-reference-cleanup/verification.md"
  ],
  "scenarios": [
    {
      "id": "retain-runtime-reference",
      "owner": "01-retain-runtime-reference",
      "ac": [
        "AC-SSH-TASKDIR-RECLAMATION-005.5"
      ],
      "setup": "A task or session with a retained SSH executors_running row and its protected runtime reference, plus a SQLite repository and a real sshconnections.Service sharing the database.",
      "action": "Delete the task rows, delete a task session and then its task, admit the retained route with AdmitRuntime, delete the executors_running row, and also purge rows without a retained executor row.",
      "expected": "Purge keeps the runtime reference while the executor row exists, AdmitRuntime succeeds after task purge and after session delete followed by task delete, deleting the executor row releases the reference, and a purge without a retained row releases immediately.",
      "check": "TestDeleteTaskKeepsRuntimeReferenceWhileExecutorRunningRowExists, TestDeleteTaskReleasesRuntimeReferenceWithoutExecutorRunningRow, TestDeleteTaskSessionKeepsRuntimeReferenceWhileExecutorRunningRowExists, TestTaskDeleteKeepsRetainedSSHRouteAdmissible, and TestSessionDeleteThenTaskDeleteKeepsRetainedSSHRouteAdmissible",
      "surfaces": []
    },
    {
      "id": "conditional-row-deletion",
      "ac": [
        "AC-SSH-TASKDIR-RECLAMATION-005.5"
      ],
      "owner": "implementer",
      "setup": "Create a retained executor row and managed SSH reference, then delete the task.",
      "action": "Attempt deletion with a stale execution ID and timestamp, then with the current identity.",
      "expected": "Each stale attempt returns ErrExecutionRotated without changing the row or reference; admission succeeds. Matching deletion removes both.",
      "check": "From apps/backend: go test -trimpath ./internal/sshconnections -run '^TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible$' -count=1",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'TestDeleteTaskKeepsRuntimeReference|TestDeleteTaskReleasesRuntimeReference|TestDeleteTaskSessionKeepsRuntimeReference' -count=1)
(cd apps/backend && go test -trimpath ./internal/sshconnections -run 'Test(TaskDelete|SessionDeleteThenTaskDelete|ConditionalRuntimeDelete)KeepsRetainedSSHRouteAdmissible' -count=1)
(cd apps/backend && go test -trimpath ./internal/sshconnections -count=1)
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite -run 'TestDeleteTaskKeepsRuntimeReference|TestDeleteTaskReleasesRuntimeReference|TestDeleteTaskSessionKeepsRuntimeReference' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/sshconnections -run 'Test(TaskDelete|SessionDeleteThenTaskDelete|ConditionalRuntimeDelete)KeepsRetainedSSHRouteAdmissible' -count=1)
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
    "digest": "b99cae0ea36922bcbb1464e5e350ea291a95138f5f4a927380682652ac560822",
    "proof_kind": "local",
    "observed": "Without the production change, AdmitRuntime after task row purge fails with ssh_resource_changed. With the change, the SQLite repository tests and the real sshconnections.Service task repository tests pass, including session delete followed by task delete, and deleting the executor row releases the reference.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "docs/plans/ssh-runtime-reference-cleanup/evidence/verification.txt"
    ],
    "sha256": {
      "docs/plans/ssh-runtime-reference-cleanup/evidence/verification.txt": "a68a69dcb3099cbea8d2e7874f455ee6615add5e93880cea8fcbcdd427523128"
    },
    "verdict": "pass"
  },
  {
    "id": "retain-runtime-reference",
    "attempt": 2,
    "revision": "f22e02435a7ac22a0fac7643be695d0ae966ea34 + fixup working tree",
    "digest": "d8e429cc63a9945ee8a5bcc65be4c39533dcd400d7531b6bdb3efe600122bed3",
    "proof_kind": "local",
    "observed": "Focused task/session purge regressions pass with the race detector after integrating contributor f22e024. Retained routes stay admissible until row deletion; no-row purge releases immediately.",
    "evidence": [
      "docs/plans/ssh-runtime-reference-cleanup/verification.md"
    ],
    "sha256": {
      "docs/plans/ssh-runtime-reference-cleanup/verification.md": "b0ae8948d61afd2f508378dd235f6a9e0d05298d561673ecf09442e576a2f963"
    },
    "verdict": "pass",
    "resolution": "Refreshed evidence after adding conditional deletion coverage and integrating the contributor documentation update."
  },
  {
    "id": "conditional-row-deletion",
    "attempt": 1,
    "revision": "f22e02435a7ac22a0fac7643be695d0ae966ea34 + fixup working tree",
    "digest": "d8e429cc63a9945ee8a5bcc65be4c39533dcd400d7531b6bdb3efe600122bed3",
    "proof_kind": "local",
    "observed": "Stale execution ID and timestamp preserve the runtime row, reference and admission. Matching deletion removes both. Focused race check passed after integrating contributor f22e024.",
    "evidence": [
      "docs/plans/ssh-runtime-reference-cleanup/verification.md"
    ],
    "sha256": {
      "docs/plans/ssh-runtime-reference-cleanup/verification.md": "b0ae8948d61afd2f508378dd235f6a9e0d05298d561673ecf09442e576a2f963"
    },
    "verdict": "pass"
  }
]
```
