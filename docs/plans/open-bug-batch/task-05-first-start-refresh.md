---
id: "05-first-start-refresh"
specification_version: 1
title: "Start the first agent from the current base"
status: done
wave: 5
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002
acceptance_criteria:
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.1
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.2
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.3
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.4
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.5
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.6
system_design:
  - ../../specs/workspaces/system-design/worktree-first-start-refresh.md
---





# Task 05: Start the first agent from the current base

## Summary

Opening a task creates its worktree. An agent that starts days later works from that old base. Fast-forward an unused worktree at the first start ([#4582](https://github.com/kdlbs/kandev/issues/4582)).

## In scope

Follow the [first-start design](../../specs/workspaces/system-design/worktree-first-start-refresh.md).
Add the worktree manager operation that checks and advances one worktree under the repository lock.
Call it from `launchPreparedSession` for eligible environments, before lifecycle preparation.
Report the result through the existing preparation progress. Update the worktree section of the public Git operations page.

## Out of scope

When a worktree is created, remote checkouts, setup script reruns, and worktrees that any agent has used.

## Acceptance

- An unused worktree contains the current base before the first prompt is delivered.
- A worktree with files, commits, turns, a live agent, or an explicit target stays unchanged, and the agent still starts.
- A refresh failure shows a warning and does not stop the agent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/repository_progress.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_reuse.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_first_start_refresh.go",
    "apps/backend/internal/orchestrator/executor/executor_first_start_refresh_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/session_first_start_refresh_integration_test.go",
    "apps/backend/internal/worktree/first_start_refresh.go",
    "apps/backend/internal/worktree/first_start_refresh_test.go",
    "apps/backend/internal/worktree/manager_git.go",
    "apps/backend/internal/worktree/manager_lifecycle.go",
    "apps/backend/internal/worktree/refresh_lock_retry.go",
    "apps/backend/internal/worktree/worktree.go",
    "docs/public/git-operations.md",
    "docs/specs/workspaces/system-design/worktree-base-refresh.md",
    "docs/specs/workspaces/system-design/worktree-first-start-refresh.md"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.1",
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.6"
      ],
      "owner": "worktree and executor tests",
      "setup": "A prepared session and a new session started in a prepared environment, each with a remote base that gained a commit after preparation",
      "action": "Start through `Service.StartCreatedSession` and `Service.StartTask` using a real turn service and worktree manager",
      "expected": "Both service paths create the initial turn, refresh the worktree, and `LaunchAgent` observes the new remote commit before the prompt is delivered",
      "check": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator/executor -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator -run 'ServiceFirstStartRefreshesPreparedEnvironment' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.2",
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.3",
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.4"
      ],
      "owner": "worktree and executor tests",
      "setup": "One case each: changed file, untracked file, local commit, rewritten base, earlier turn in the launch session, turn in a sibling session, live sibling agent, checkout branch, pull request, and inherited environment",
      "action": "Start the first agent in each environment",
      "expected": "HEAD and files are unchanged, no warning is returned, and the agent starts",
      "check": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator/executor -run 'FirstStart' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S3",
      "ac": [
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.4",
        "AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.5"
      ],
      "owner": "worktree tests",
      "setup": "An unused worktree with a failed fetch, then an ignored local file that the new base tracks, then a cancelled context",
      "action": "Advance the worktree",
      "expected": "The first two keep HEAD and the local file, and return a warning. Cancellation returns an error and keeps HEAD",
      "check": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)
(cd apps/backend && go test ./internal/orchestrator/executor -run 'FirstStart' -count=1)
(cd apps/backend && go test ./internal/orchestrator -run 'ServiceFirstStartRefreshesPreparedEnvironment' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_first_start_refresh.go`
- `apps/backend/internal/orchestrator/executor/executor_first_start_refresh_test.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/session_first_start_refresh_integration_test.go`
- `apps/backend/internal/worktree/first_start_refresh.go`
- `apps/backend/internal/worktree/first_start_refresh_test.go`
- `docs/public/git-operations.md`

## Dependencies

None.

## Risks

Moving files that a user or agent is using is the main hazard. Every unknown result must leave the worktree unchanged. Dependencies installed by an earlier setup script can be older than the new base.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

`pullBaseBranchWithPolicy`, `getRepoLock`, and the reuse checks in `internal/worktree`.
Launch admission can now relocate a moved adopted worktree (`reconcileMovedWorktreesForAdmission`). Read worktree paths after admission.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "cab141e17e8f3df3611a8881de32f7f92c6bee8d26c3e1b6b419df798aa00a15",
    "observed": "Both prepared-session launch paths refreshed every eligible repository before LaunchAgent received the initial prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "cab141e17e8f3df3611a8881de32f7f92c6bee8d26c3e1b6b419df798aa00a15",
    "observed": "Changed, untracked, committed, rewritten, already-used, explicit-checkout, and borrowed environments remained unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "cab141e17e8f3df3611a8881de32f7f92c6bee8d26c3e1b6b419df798aa00a15",
    "observed": "Fetch failure and ignored-file conflicts preserved the worktree and returned warnings; cancellation returned an error without moving HEAD.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e8217a922425699ad0e4f26da824bc478d45ad1aa7ad09b3e72bdda8ac0d80bb",
    "observed": "Both prepared-session launch paths refreshed every eligible repository before LaunchAgent received the initial prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S2",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e8217a922425699ad0e4f26da824bc478d45ad1aa7ad09b3e72bdda8ac0d80bb",
    "observed": "Changed, untracked, committed, rewritten, already-used, explicit-checkout, and borrowed environments remained unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S3",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "e8217a922425699ad0e4f26da824bc478d45ad1aa7ad09b3e72bdda8ac0d80bb",
    "observed": "Fetch failure and ignored-file conflicts preserved the worktree and returned warnings; cancellation returned an error without moving HEAD.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "S1",
    "attempt": 3,
    "revision": "Current implementation checkout rebased on origin/main; Task 05 focused tests passed.",
    "digest": "317a51691daa67ca7a9d6d594cbb63ee950ea72d2cc3a9829fbe31bcca2684d9",
    "observed": "Both prepared-session launch paths refreshed every eligible repository before LaunchAgent received the initial prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the implementation receipt after replaying the work order on current origin/main."
  },
  {
    "id": "S2",
    "attempt": 3,
    "revision": "Current implementation checkout rebased on origin/main; Task 05 focused tests passed.",
    "digest": "317a51691daa67ca7a9d6d594cbb63ee950ea72d2cc3a9829fbe31bcca2684d9",
    "observed": "Changed, untracked, committed, rewritten, already-used, explicit-checkout, and borrowed environments remained unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the implementation receipt after replaying the work order on current origin/main."
  },
  {
    "id": "S3",
    "attempt": 3,
    "revision": "Current implementation checkout rebased on origin/main; Task 05 focused tests passed.",
    "digest": "317a51691daa67ca7a9d6d594cbb63ee950ea72d2cc3a9829fbe31bcca2684d9",
    "observed": "Fetch failure and ignored-file conflicts preserved the worktree and returned warnings; cancellation returned an error without moving HEAD.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf"
    },
    "verdict": "pass",
    "resolution": "Refresh the implementation receipt after replaying the work order on current origin/main."
  },
  {
    "id": "S1",
    "attempt": 4,
    "revision": "Implementation checkout at 6af8c2cd56 with the runtime seam adapter and all declared inputs present.",
    "digest": "5e462cac7964aa55ef2962abcf1f4435522096346f57d03c15c1e42e2c842dc6",
    "observed": "Both prepared-session launch paths refreshed every eligible repository before LaunchAgent received the initial prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log": "41a864954bff2cfdf8e3f02d886011351017f86a441fa259e3563e3f80f48ebb",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log": "d5da6d8b0a4dcd34b82c8cb3845246d14f48ef9240479b1518ba3ed8e7f3c406"
    },
    "verdict": "pass",
    "resolution": "Revalidated first-start refresh after routing preparation progress through the public runtime seam."
  },
  {
    "id": "S2",
    "attempt": 4,
    "revision": "Implementation checkout at 6af8c2cd56 with the runtime seam adapter and all declared inputs present.",
    "digest": "5e462cac7964aa55ef2962abcf1f4435522096346f57d03c15c1e42e2c842dc6",
    "observed": "Changed, untracked, committed, rewritten, already-used, explicit-checkout, and borrowed environments remained unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log": "41a864954bff2cfdf8e3f02d886011351017f86a441fa259e3563e3f80f48ebb",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log": "d5da6d8b0a4dcd34b82c8cb3845246d14f48ef9240479b1518ba3ed8e7f3c406"
    },
    "verdict": "pass",
    "resolution": "Revalidated first-start refresh after routing preparation progress through the public runtime seam."
  },
  {
    "id": "S3",
    "attempt": 4,
    "revision": "Implementation checkout at 6af8c2cd56 with the runtime seam adapter and all declared inputs present.",
    "digest": "5e462cac7964aa55ef2962abcf1f4435522096346f57d03c15c1e42e2c842dc6",
    "observed": "Fetch failure and ignored-file conflicts preserved the worktree and returned warnings; cancellation returned an error without moving HEAD.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-first-start-refresh.log": "748f2ac7565e6e147f2d303e250af4d4be68e919c25f793ea3e3e477149292bf",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-worktree.log": "41a864954bff2cfdf8e3f02d886011351017f86a441fa259e3563e3f80f48ebb",
      "docs/plans/open-bug-batch/evidence/task-05-runtime-seam-executor.log": "d5da6d8b0a4dcd34b82c8cb3845246d14f48ef9240479b1518ba3ed8e7f3c406"
    },
    "verdict": "pass",
    "resolution": "Revalidated first-start refresh after routing preparation progress through the public runtime seam."
  },
  {
    "id": "S1",
    "attempt": 5,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Prepared and new session first-start checks passed after the final worktree refresh edits.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S2",
    "attempt": 5,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "The local-commit and rewritten-base cases kept HEAD and files unchanged without a user warning; the executor first-start checks passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S3",
    "attempt": 5,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Fetch failure and ignored-file conflicts preserved HEAD and the local ignored file with a warning; cancellation returned an error before merge.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S1",
    "attempt": 6,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Prepared and new session first-start checks passed after the final worktree refresh edits.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S2",
    "attempt": 6,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "The local-commit and rewritten-base cases kept HEAD and files unchanged without a user warning; the executor first-start checks passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S3",
    "attempt": 6,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Fetch failure and ignored-file conflicts preserved HEAD and the local ignored file with a warning; cancellation returned an error before merge.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S1",
    "attempt": 7,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Prepared and new session first-start checks passed after the final worktree refresh edits.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S2",
    "attempt": 7,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "The local-commit and rewritten-base cases kept HEAD and files unchanged without a user warning; the executor first-start checks passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S3",
    "attempt": 7,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Fetch failure and ignored-file conflicts preserved HEAD and the local ignored file with a warning; cancellation returned an error before merge.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S1",
    "attempt": 8,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Prepared and new session first-start checks passed after the final worktree refresh edits.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S2",
    "attempt": 8,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "The local-commit and rewritten-base cases kept HEAD and files unchanged without a user warning; the executor first-start checks passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S3",
    "attempt": 8,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "fd697854a163a063ee08ac5e9dda6419592771967134fca99ad88b8fe76bfeee",
    "observed": "Fetch failure and ignored-file conflicts preserved HEAD and the local ignored file with a warning; cancellation returned an error before merge.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "c7f19270c3cfec7cf297d2af73c6de15dab91b6917307129440cde0bf17e5bb2"
    },
    "verdict": "pass",
    "resolution": "The earlier attempts became stale after the ancestry diagnostic and rewritten-base regression were added. Re-ran the worktree and executor FirstStart checks on the current inputs."
  },
  {
    "id": "S1",
    "attempt": 9,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the ancestry diagnostic and unchanged-file assertions present.",
    "digest": "733fcfda6dec8b9491e20574fcb53984b1dcc5b953ba80c7ae1469c221748cfa",
    "observed": "Prepared and new session first-start checks passed on the current code and fixture inputs.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "3044d0980c21461a187ee21af8fc74720595227f1bb4afdf660b5910ad0ecefd"
    },
    "verdict": "pass",
    "resolution": "The rewritten-base regression now also asserts unchanged worktree content. Re-ran the worktree and executor FirstStart checks on the latest inputs."
  },
  {
    "id": "S2",
    "attempt": 9,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the ancestry diagnostic and unchanged-file assertions present.",
    "digest": "733fcfda6dec8b9491e20574fcb53984b1dcc5b953ba80c7ae1469c221748cfa",
    "observed": "The local-commit and rewritten-base cases kept HEAD and README contents unchanged without a user warning; the executor first-start checks passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "3044d0980c21461a187ee21af8fc74720595227f1bb4afdf660b5910ad0ecefd"
    },
    "verdict": "pass",
    "resolution": "The rewritten-base regression now also asserts unchanged worktree content. Re-ran the worktree and executor FirstStart checks on the latest inputs."
  },
  {
    "id": "S3",
    "attempt": 9,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the ancestry diagnostic and unchanged-file assertions present.",
    "digest": "733fcfda6dec8b9491e20574fcb53984b1dcc5b953ba80c7ae1469c221748cfa",
    "observed": "Fetch failure and ignored-file conflicts preserved HEAD and the local ignored file with a warning; cancellation returned an error before merge.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-05-final-2027-01-02.log": "3044d0980c21461a187ee21af8fc74720595227f1bb4afdf660b5910ad0ecefd"
    },
    "verdict": "pass",
    "resolution": "The rewritten-base regression now also asserts unchanged worktree content. Re-ran the worktree and executor FirstStart checks on the latest inputs."
  },
  {
    "id": "S1",
    "attempt": 10,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator/executor -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator -run 'ServiceFirstStartRefreshesPreparedEnvironment' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "cab9d01353bdb916740e8a48d834c6887c9b636c822c5622b8e999a25911c99a",
    "observed": "Worktree, executor and service integration tests passed; both service launch paths observe the post-preparation remote commit in LaunchAgent.",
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
    "attempt": 10,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)\n(cd apps/backend && go test ./internal/orchestrator/executor -run 'FirstStart' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "cab9d01353bdb916740e8a48d834c6887c9b636c822c5622b8e999a25911c99a",
    "observed": "First-start skip tests passed for local commits, rewritten bases, prior turns and sibling turns; worktree state remains unchanged and launch proceeds.",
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
    "attempt": 10,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/worktree -run 'FirstStart' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "cab9d01353bdb916740e8a48d834c6887c9b636c822c5622b8e999a25911c99a",
    "observed": "Fetch failure, ignored-file collision and cancellation tests passed. The ignored file is kept. An overlay baseline at baacaca6 failed both service cases at the stale-HEAD assertion; the current code passes both.",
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
