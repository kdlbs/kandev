---
id: "01-prospective-task-identity"
specification_version: 1
title: "Preserve prospective task identity during inherited-workspace recovery admission"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKTREE-METADATA-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.2
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11
  - AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2
system_design:
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
  - ../../specs/tasks/system-design/worktree-metadata-recovery.md
---

# Task 01: Preserve prospective task identity during inherited-workspace recovery admission

## Summary

Keep the requesting task identity in a recovery selection snapshot when the
replacement session has no row yet and borrows another task's environment. The
profile switch can then prepare the fresh session in the inherited parent
workspace instead of failing the admission comparison.

## In scope

- Read the expected task ID for an absent prospectively created session.
- Keep using the selected environment row for owner, generation, status, and
  active inventory, and keep persisted sessions bound to their stored task.
- Add the store-level identity regression and the manager-level admission
  regression that reproduces the reported error.

## Out of scope

- Environment inheritance or workflow routing changes.
- Recovery policy or ownership changes.
- Schema or migration changes.

## Acceptance

1. A prospective child-task session borrowing a parent-owned environment is
   admitted against an unchanged materialized or unmaterialized inventory.
2. A prospective session still stops when the environment inventory, owner
   generation, or binding changes.
3. Persisted sessions still use their stored task and environment identities.

## Inputs

- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/worktree/recovery_admission.go`
- `apps/backend/internal/worktree/recovery_selection_inherited_test.go`
- `apps/backend/internal/worktree/missing_checkout_recovery_test.go`

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/worktree/store.go",
    "apps/backend/internal/worktree/recovery_admission.go",
    "apps/backend/internal/worktree/recovery_selection_inherited_test.go",
    "apps/backend/internal/worktree/missing_checkout_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "materialized-inherited-checkout",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.2",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11",
        "AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2"
      ],
      "owner": "01-prospective-task-identity",
      "setup": "Create a parent task with a ready environment and healthy materialized worktree, then add a child task that borrows the parent environment without a persisted child session.",
      "action": "Call Manager.AdmitRecovery with the child's prospective task and session IDs, SessionPersisted false, the parent as environment owner, and the unchanged selection snapshot.",
      "expected": "Admission accepts the healthy inherited checkout, preserves the child request identity and parent environment ownership, and creates no recovery claim.",
      "check": "(cd apps/backend && go test -trimpath ./internal/worktree -run 'TestSQLiteStore_ReadRecoverySelectionSnapshotKeepsProspectiveTaskIdentity|TestManagerAdmitRecoveryAcceptsProspectiveChildInParentEnvironment|TestManagerAdmitRecoveryInspectsProspectiveChildInMaterializedParentEnvironment' -count=1 -v)",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/worktree -run 'TestSQLiteStore_ReadRecoverySelectionSnapshotKeepsProspectiveTaskIdentity|TestManagerAdmitRecoveryAcceptsProspectiveChildInParentEnvironment|TestManagerAdmitRecoveryInspectsProspectiveChildInMaterializedParentEnvironment' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/worktree -run 'TestSQLiteStore_ReadRecoverySelectionSnapshot' -count=1)
bash scripts/lint-go-changed apps/backend/internal/worktree/recovery_selection_inherited_test.go
python3 scripts/lint-spec-files.py --all
git diff --check
python3 scripts/plan.py next docs/plans/inherited-workspace-recovery-identity --json
```

The focused admission scenario covers a healthy materialized checkout. The
snapshot reader suite checks prospective and persisted session identity.

## Files likely touched

- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/worktree/recovery_selection_inherited_test.go` (new)
- `docs/specs/tasks/system-design/worktree-metadata-recovery.md`
- This plan and work order.

## Dependencies

None.

## Risks

The expected task ID is used only when the session row is absent, matching the
existing prospective-session contract. The environment owner remains independently
read from the environment row, so an ownership change still invalidates the
snapshot.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "materialized-inherited-checkout",
    "attempt": 1,
    "revision": "84d3ee2e08286269dea0785faf5cf7ed1fd4d993 (dirty worktree inputs)",
    "digest": "3041bd7ed59e8982d6c8b77693ac7323fdeb18bdfe1b028aa8154ad85fb67e77",
    "observed": "The snapshot and both manager admission regressions passed. The materialized inherited checkout was accepted with no recovery admission or durable recovery claim. The focused snapshot suite, changed Go lint, specification lint, gofmt, diff checks, plan next check, and implementation handoff passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/pr-5979-fixup/admission-tests.txt",
      "~/.cache/kdev-control/runs/pr-5979-fixup/snapshot-tests.txt",
      "~/.cache/kdev-control/runs/pr-5979-fixup/changed-go-lint.txt",
      "~/.cache/kdev-control/runs/pr-5979-fixup/spec-lint.txt",
      "~/.cache/kdev-control/runs/pr-5979-fixup/diff-check.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr-5979-fixup/admission-tests.txt": "1b3821ed76aee7eb001dcc9fbc202563dc9b9b556faaae9dbfad0a61f98986bf",
      "~/.cache/kdev-control/runs/pr-5979-fixup/snapshot-tests.txt": "0a988899dd1d2743eef20c64ed760211b2dd4701d0532634d7220b7b95808631",
      "~/.cache/kdev-control/runs/pr-5979-fixup/changed-go-lint.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/pr-5979-fixup/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/pr-5979-fixup/diff-check.txt": "7e62a729ba7f670676ab0fd8234e42c5a05091d447027abf91854d95b4937a3f"
    },
    "verdict": "pass"
  }
]
```

The first plan preflight found the input list in unsupported frontmatter. I
moved it to the `Inputs` section and reran the preflight.
