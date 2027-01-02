---
id: "06-ssh-branch-identity"
specification_version: 1
title: "Correct verified SSH workspace records"
status: done
wave: 6
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
acceptance_criteria:
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.5
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.6
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
---





# Task 06: Correct verified SSH workspace records

## Summary

An SSH workspace can be recorded under its base branch while the checkout uses the feature branch. New sessions on that card are refused ([#5210](https://github.com/kdlbs/kandev/issues/5210)).

## In scope

Follow [clone-based SSH branch identity](../../specs/tasks/system-design/additional-session-workspace-reuse.md#clone-based-ssh-branch-identity).
Add the read-only SSH checkout inspection, the compare-and-set update for SQLite and PostgreSQL, and the fallback in inventory validation.

## Out of scope

The manual repair action, multi-repository tasks, other remote executors, and any change to remote files or refs.

## Acceptance

- A matching remote checkout lets a new review session start on the same card, and the record then names the checkout branch.
- Any mismatch, ambiguity, or probe failure leaves the record unchanged and refuses with the failed check.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_checkout_identity.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_checkout_identity_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go",
    "apps/backend/internal/orchestrator/executor/executor_clone_url_reuse_identity.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_reuse.go",
    "apps/backend/internal/orchestrator/executor/executor_mocks_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_ssh_branch_identity.go",
    "apps/backend/internal/orchestrator/executor/executor_ssh_branch_identity_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/ssh_clone_branch_identity.go",
    "apps/backend/internal/task/repository/sqlite/ssh_clone_branch_identity_test.go",
    "apps/backend/internal/task/repository/sqlite/workspace_inventory_recovery.go"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.5"
      ],
      "owner": "executor, lifecycle, and repository tests",
      "setup": "An SSH environment row with the base slug and a remote checkout on the feature branch",
      "action": "Start a second session, then resume the first",
      "expected": "Both attach, the row has the checkout slug, and the probe ran only read commands",
      "check": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1)\n(cd apps/backend && go test ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.6"
      ],
      "owner": "executor and lifecycle tests",
      "setup": "One case each: wrong origin, wrong path, wrong branch, detached HEAD, two rows, a foreign environment, and a lost connection",
      "action": "Start a session",
      "expected": "ErrWorkspaceReuseUnsafe names the check and the row is unchanged",
      "check": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S3",
      "ac": [
        "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.5"
      ],
      "owner": "repository and executor tests",
      "setup": "Two sessions that start at the same time on one stale row",
      "action": "Correct the row from both",
      "expected": "One update succeeds, the other accepts the corrected row, and both sessions attach",
      "check": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1)
(cd apps/backend && go test ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_ssh_branch_identity.go`
- `apps/backend/internal/orchestrator/executor/executor_ssh_branch_identity_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_checkout_identity.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_checkout_identity_test.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/workspace_inventory_recovery.go`

## Dependencies

None.

## Risks

A wrong correction would attach a session to the wrong checkout, so all three remote facts must match. Windows SSH hosts need the PowerShell form of the probe.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

The [clone URL resume fix](../clone-url-resume-checkout-identity/plan.md) and the existing SSH checkout probes.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "e581d97fa9459daf4197d303dbfabdee55cf65f9dcdd4b983cbed2371862475e",
    "observed": "The SSH checkout identity probe verified path, origin, and branch with read-only commands; the environment row was corrected and resume attached.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "e581d97fa9459daf4197d303dbfabdee55cf65f9dcdd4b983cbed2371862475e",
    "observed": "Wrong origin/path/branch, detached HEAD, ambiguous rows, foreign environments, and lost connections refused reuse without changing the row.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "e581d97fa9459daf4197d303dbfabdee55cf65f9dcdd4b983cbed2371862475e",
    "observed": "Concurrent correction attempts both attached after one compare-and-set update and the loser observed the corrected row.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "b7cfccc1e34aeebb4ce7264c9921bca2c25587d3f7d9f40a7086b696767539de",
    "observed": "The SSH checkout identity probe verified path, origin, and branch with read-only commands; the environment row was corrected and resume attached.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S2",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "b7cfccc1e34aeebb4ce7264c9921bca2c25587d3f7d9f40a7086b696767539de",
    "observed": "Wrong origin/path/branch, detached HEAD, ambiguous rows, foreign environments, and lost connections refused reuse without changing the row.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S3",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "b7cfccc1e34aeebb4ce7264c9921bca2c25587d3f7d9f40a7086b696767539de",
    "observed": "Concurrent correction attempts both attached after one compare-and-set update and the loser observed the corrected row.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-06-ssh-branch-identity.log": "ca4db2e8a324bc01d61484abbd3a649116efb01a92bca3342776cb8e5dc33b2b"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S1",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1)\n(cd apps/backend && go test ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4eb29ab43db6a86e67b8a3cf86dced2559494e11e657c6efbc753642ee9d499a",
    "observed": "Executor SSH branch identity, environment inventory and resume checkout tests passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4eb29ab43db6a86e67b8a3cf86dced2559494e11e657c6efbc753642ee9d499a",
    "observed": "Lifecycle SSH clone checkout identity probe test passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1)\n(cd apps/backend && go test ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4eb29ab43db6a86e67b8a3cf86dced2559494e11e657c6efbc753642ee9d499a",
    "observed": "SQLite compare-and-set SSH clone branch identity test passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  }
]
```
