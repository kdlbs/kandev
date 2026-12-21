---
id: "01-local-checkouts"
specification_version: 1
title: "Validate and reconcile Local checkouts"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003
acceptance_criteria:
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.1
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.2
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.3
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.4
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
---

# Task 01: Validate and reconcile Local checkouts

## Scope and acceptance

Use the same checkout identity for Local launch and workspace reconstruction.
No changes to explicit placement, Worktree selection, inventory or the UI.

- `validateLocalSecondaryCheckout` accepts a registered sibling without
  requiring a pre-existing link. A missing source identifies the repository
  and path; a regular file is not a retryable checkout.
- Reject conflicting entries without redirecting user links. Recheck shared
  links under the batch locks. Roll back only this batch's creations that
  still match the identity captured before publication.
- Resume and both cold execution entry points retain the root. For a mixed
  scratch workspace, repoint only direct links under the expected canonical
  root with matching workspace, task, task directory and scratch layout.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_source_layout.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_sources_reconcile.go",
    "apps/backend/internal/agent/runtime/lifecycle/local_multi_repository_workspace_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_sources_reconcile_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer_local_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session_test.go",
    "apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go",
    "apps/backend/internal/worktree/directory_link.go",
    "apps/backend/internal/worktree/directory_link_publish_darwin.go",
    "apps/backend/internal/worktree/directory_link_publish_linux.go",
    "apps/backend/internal/worktree/directory_link_publish_other.go",
    "apps/backend/internal/worktree/directory_link_windows.go",
    "apps/backend/internal/worktree/directory_link_test.go",
    "apps/backend/internal/worktree/target_path_lock.go",
    "apps/backend/internal/worktree/manager_cleanup_taskdir.go",
    "apps/backend/internal/worktree/workspace_exclusion_test.go"
  ],
  "scenarios": [
    {
      "id": "siblings",
      "owner": "01-local-checkouts",
      "ac": ["AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.2", "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.3", "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.4"],
      "setup": "Two sibling Git checkouts, then a tracked conflicting link or an unavailable source.",
      "action": "Validate and reconcile Local entries without explicit placement.",
      "expected": "Read the secondary through its link or reject without changing existing entries or leaving partial links.",
      "check": "TestLocalMultiRepository cases check file content, Git status and rollback during Git validation. TestDirectoryLinkBatch cases interleave competing writers, case variants, publication and rollback and check the surviving entry.",
      "surfaces": []
    },
    {
      "id": "managed-reuse",
      "owner": "01-local-checkouts",
      "ac": ["AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.1", "AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-003.4"],
      "verification_kind": "simulated",
      "setup": "Launch two repositories and a folder, then change the secondary registration or remove its link.",
      "action": "Resume via simulated agentctl or reconstruct by session or environment ID with a new manager.",
      "expected": "Keep the root and old checkout, resolve the registered target and load the prior session on resume. Reject conflicting ownership before creating an instance on cold start.",
      "check": "TestLocalMultiRepositoryManagedRoot cases compare directory identity, ACP actions and executor create counts.",
      "surfaces": []
    }
  ]
}
```

## Verification

From the repository root with Git and Go available:

```bash
cd apps/backend
export TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)/"
go test -trimpath -count=1 -v -run 'TestLocalMultiRepository|TestValidateLaunchWorkspaceAdmission|TestValidateWorkspaceInfoForExecution|TestWorkspaceRepositoryCandidate|TestReconcileWorkspaceRepositories|TestLocalRepositoryFileLaunchRefusesRetry|Test.*DirectoryLink' ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/worktree
```

## Results

```json
[
  {
    "id": "siblings",
    "attempt": 1,
    "revision": "869b56b18bbc25a8ef923832872f44632905374c with only the two delivery documents untracked",
    "digest": "10b34857a43926b381d26df09b853e554b4ae5ec197808ea4478e14c4e165304",
    "observed": "The linked file returned the sibling's contents. The tracked link stayed unchanged, a later conflict left no partial link, and a regular file yielded no retry action.",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-test.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-test.log": "ef7f6ffac164e0d7a0f70f9a90f1aca23fee472ed60b6adfd692d5c35541fe1c"},
    "verdict": "pass"
  },
  {
    "id": "managed-reuse",
    "attempt": 1,
    "revision": "869b56b18bbc25a8ef923832872f44632905374c with only the two delivery documents untracked",
    "digest": "10b34857a43926b381d26df09b853e554b4ae5ec197808ea4478e14c4e165304",
    "observed": "Resume loaded the same ACP session. Both cold paths kept the root and created one instance with the new target. A missing source or conflicting owner left the original link intact with zero creates.",
    "proof_kind": "simulated",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-test.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-test.log": "ef7f6ffac164e0d7a0f70f9a90f1aca23fee472ed60b6adfd692d5c35541fe1c"},
    "verdict": "pass"
  },
  {
    "id": "siblings",
    "attempt": 2,
    "revision": "5b9d4d9664b6061d44fd61f633a692269a5d41ce plus the local link batch fix and regression tests",
    "digest": "35cf7f766474b1a5516a51bd87264775feb4d0a2bbec4e30e6a8445bc7382c8c",
    "resolution": "Rechecked matching links under ordered locks and captured creation identity before exclusive publication.",
    "observed": "A competing matching link was reused. Conflicts and replacements survived, and a waiting batch acquired its link after rollback.",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-link-batches.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-link-batches.log": "9c768d1222a1ca1dacb5dc7be3c17a669beeb85b73df0f3008d8c38434d7ab17"},
    "verdict": "pass"
  },
  {
    "id": "managed-reuse",
    "attempt": 2,
    "revision": "5b9d4d9664b6061d44fd61f633a692269a5d41ce plus the local link batch fix and regression tests",
    "digest": "35cf7f766474b1a5516a51bd87264775feb4d0a2bbec4e30e6a8445bc7382c8c",
    "resolution": "Repeated managed-root checks after routing matching shared links through batch reconciliation.",
    "observed": "Simulated ACP resume and both cold starts kept the managed root and resolved the registered secondary. Ownership conflicts were still rejected.",
    "proof_kind": "simulated",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-link-batches.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-link-batches.log": "9c768d1222a1ca1dacb5dc7be3c17a669beeb85b73df0f3008d8c38434d7ab17"},
    "verdict": "pass"
  },
  {
    "id": "siblings",
    "attempt": 3,
    "revision": "1d7ca653935e198d452ca800b6d3b4b6aaff894c plus the local alias and admission correction",
    "digest": "3b36c2b15b30bc8f9cb15df8a9d3f99ef280614735328495c4afde3d9be0723f",
    "resolution": "Coordinated case variants through one lock and ran Git against the registered source before checking the shared entry.",
    "observed": "The alias waited for rollback. Removing a provisional link during Git validation allowed admission and recreation. Conflicting entries stayed intact.",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-alias-admission.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-alias-admission.log": "bb38e58e18c30d1a245048a8c8492bc048158f86f4a13a9522b240403dbc1c57"},
    "verdict": "pass"
  },
  {
    "id": "managed-reuse",
    "attempt": 3,
    "revision": "1d7ca653935e198d452ca800b6d3b4b6aaff894c plus the local alias and admission correction",
    "digest": "3b36c2b15b30bc8f9cb15df8a9d3f99ef280614735328495c4afde3d9be0723f",
    "resolution": "Repeated resume and both cold paths after changing admission and shared-entry coordination.",
    "observed": "Managed resume and cold starts retained the root and resolved the registered secondary. Invalid ownership still prevented repair.",
    "proof_kind": "simulated",
    "evidence": ["~/.cache/kdev-control/runs/pr-6040-local-siblings/go-alias-admission.log"],
    "sha256": {"~/.cache/kdev-control/runs/pr-6040-local-siblings/go-alias-admission.log": "bb38e58e18c30d1a245048a8c8492bc048158f86f4a13a9522b240403dbc1c57"},
    "verdict": "pass"
  }
]
```
