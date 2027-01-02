---
id: "01-keep-observation-alive"
specification_version: 1
title: "Keep worktree observation alive"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-002
  - REQ-PLATFORM-GIT-CAPTURE-RECOVERY-002
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-002.6
  - AC-PLATFORM-GIT-CAPTURE-RECOVERY-002.1
  - AC-PLATFORM-GIT-CAPTURE-RECOVERY-002.2
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
  - ../../specs/platform/system-design/workspace-git-capture-recovery.md
---

# Task 01: Keep worktree observation alive

## Summary

Stop a deleted upstream from disabling Git polling. Stop a worktree that is still being checked out
from receiving a tracker that never polls.

## In scope

- Treat an unresolvable upstream ref as an empty upstream SHA. Keep other lookup errors as failures.
- Omit entries without an index from the inventory and list again on the next tick.
- Replace an index-less tracker during rescan when the rebuilt tracker has an index.

## Out of scope

- Task service and resume behavior (Tasks 02 and 03). Poll intervals and pause rules.

## Acceptance

- With a pruned upstream, poll ticks publish linked-worktree changes and detect a new commit.
- A worktree without an index is not published; it is published on the next tick after the index exists.
- After a rescan, the scope of an index-less tracker has one live, polling tracker with its subscribers.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/process/workspace_git_poll.go","apps/backend/internal/agentctl/server/process/workspace_git_poll_test.go","apps/backend/internal/agentctl/server/process/workspace_worktree_observer.go","apps/backend/internal/agentctl/server/process/workspace_worktree_observer_test.go","apps/backend/internal/agentctl/server/process/manager_submodules.go","apps/backend/internal/agentctl/server/process/manager_rescan_test.go","apps/backend/internal/agentctl/server/process/manager_rescan_index_test.go"],"scenarios":[{"id":"gone-upstream","ac":["AC-PLATFORM-GIT-CAPTURE-RECOVERY-002.1","AC-PLATFORM-GIT-CAPTURE-RECOVERY-002.2"],"owner":"01-keep-observation-alive","setup":"push a branch with an upstream, then delete its tracking ref","action":"run poll ticks, move a linked worktree, and commit","expected":"the new path and commit are observed; a non-repository error still fails the snapshot","check":"Go test at the tracker boundary","surfaces":[]},{"id":"mid-checkout","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-002.6"],"owner":"01-keep-observation-alive","setup":"register a linked worktree and hold back its index","action":"observe and rescan, restore the index, then observe and rescan again","expected":"the entry is published only after the index exists and its tracker polls","check":"Go test at the tracker and manager boundary","surfaces":[]}]}
```

## Verification

Most consequential failure: polling stays silent for a repository that looks healthy. Each new test
must fail before the correction.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'GitPoll|WorktreeObserver|RescanRepositories|ReconcileRepositories' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/process/workspace_git_poll.go apps/backend/internal/agentctl/server/process/workspace_worktree_observer.go apps/backend/internal/agentctl/server/process/manager_submodules.go
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_git_poll.go`
- `apps/backend/internal/agentctl/server/process/workspace_worktree_observer.go`
- `apps/backend/internal/agentctl/server/process/manager_submodules.go`
- The test files named in the scenarios.

## Dependencies

None.

## Risks

- `TestReadGitPollSnapshot_UpstreamLookupErrorPropagates` encodes the defect. Replace it, and keep a case
  that proves a real lookup error still fails.

## Inputs

- [Worktree observer design](../../specs/tasks/system-design/agent-worktree-adoption.md#worktree-observer-in-agentctl)
- `workspace_git_poll.go`: `getUpstreamSHA`, `readGitPollSnapshot`, `compareToCachedState`.
- `workspace_worktree_observer.go`: `observeWorktreeInventory`, `listWorkspaceWorktrees`.
- `manager_submodules.go`: `reconcileWorkspaceTrackerGraph`; `workspace_tracker.go`: `resolveGitIndexPath`.
- `TestWorktreeObserverPublishesOnlyInRootLinkedWorktrees`, the pattern to follow.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "gone-upstream",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "04705761e5e0880fa97254f6691c1c6e72f33bb64affd7d16cd925c8b7f7fe17",
    "observed": "With the tracking ref deleted, the poll tick observed a moved worktree and a new commit. The lookup-error test still fails the snapshot.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/process.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/process.log": "f8f770f168280aad50e98ddbe9a3e62fd8f1d4af62d798c8178de9b2926c0c02"
    },
    "verdict": "pass"
  },
  {
    "id": "mid-checkout",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "04705761e5e0880fa97254f6691c1c6e72f33bb64affd7d16cd925c8b7f7fe17",
    "observed": "An entry without an index stayed unpublished until the index existed, and rescan replaced the index-less tracker.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/process.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/process.log": "f8f770f168280aad50e98ddbe9a3e62fd8f1d4af62d798c8178de9b2926c0c02"
    },
    "verdict": "pass"
  }
]
```

- Made `getUpstreamSHA` use `rev-parse --verify --quiet @{upstream}` and report exit status 1 as an empty upstream SHA while other errors still propagate.
- Made `listWorkspaceWorktrees` omit entries whose Git index does not exist yet and preserve the previous observer gate stamp so the next tick lists again.
- Made graph reconciliation replace an index-less tracker when the rebuilt tracker for the same scope has an index.
- `go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'GitPoll|WorktreeObserver|RescanRepositories|ReconcileRepositories' -count=1`: passed.
- `bash scripts/lint-go-changed` on the changed Go packages: 0 issues.
