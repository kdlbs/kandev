---
created: 2027-01-01
status: complete
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-002
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
  - REQ-PLATFORM-GIT-CAPTURE-RECOVERY-002
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
  - ../../specs/platform/system-design/workspace-git-capture-recovery.md
legacy_specs: []
---

# Implementation Plan: Follow moved adopted worktrees

## Overview

An agent ran `git worktree move` on an adopted worktree. Kandev kept the old path, and the next resume
failed with "recorded branch is checked out in another worktree". First restore the observer, then
make the task service follow a move, then apply the same operation before a resume.

## Root cause

Three repository trackers could have reported the move. None did:

1. **Deleted upstream.** The primary branch's remote branch was deleted after merge and its tracking
   ref pruned. `readGitPollSnapshot` fails when `@{upstream}` does not resolve, and `gitPollTick`
   returns before `observeWorktreeInventory`. Commit, branch, and index polling stop too.
   `TestReadGitPollSnapshot_UpstreamLookupErrorPropagates` currently requires this behavior.
2. **Tracker built during checkout.** `git worktree add` lists the branch before it writes the index.
   Adoption created a tracker in that gap. Its empty `gitIndexPath` disables polling permanently,
   and `liveRepositoryTrackersByIdentity` reuses it on every rescan.
3. **Moved directory.** The moved worktree's own tracker stops when its directory disappears.

Two further defects remain after observation works:

4. `processWorkspaceWorktreesObserved` adopts before it retires. `rejectAdoptionDuplicate` rejects the
   new path because the old row still holds the branch.
5. Resume cannot observe a move made while no tracker was polling. `inspectMissingCheckoutRegistration`
   treats the moved checkout as a conflict.

Temporary tests reproduced causes 1 and 2. With a pruned upstream, 24 poll ticks gave 0 observer
ticks; with a live upstream the move was published. A tracker built without an index kept the same
instance and no index after a later rescan. A real `git worktree add` of 20,000 files listed the
branch at 6 ms and wrote the index at 994 ms. Causes 4 and 5 come from source and the incident log.

## Scope

### In scope

- Polling with a deleted upstream, and tracking of worktrees observed during checkout.
- Relocating an adopted row after a move, from observation and before launch or resume.

### Out of scope

- Moves of Kandev-created worktrees. Their existing recovery rules stay unchanged.
- A move combined with a branch change. The old root retires and the new path is adopted.
- New UI, copy, or recovery error text.
- Publication is deferred to the assigned PR step.

## Technical approach

- **agentctl** (`internal/agentctl/server/process`): `getUpstreamSHA` returns an empty SHA for exit
  status 1 from `rev-parse --verify --quiet`. `listWorkspaceWorktrees` reports whether it omitted an
  entry without an index, and `observeWorktreeInventory` then keeps the old stamp.
  `reconcileWorkspaceTrackerGraph` does not reuse an index-less tracker when the desired one has an index.
- **Task service** (`internal/task/service`): one relocation operation, used by the subscriber and by an
  exported `ReconcileMovedWorktrees`. One repository method updates both rows in a transaction.
- **Executor** (`internal/orchestrator/executor`): an optional reconciler function, called at the start
  of `admitSelectedWorktreeRecovery`. All six launch and resume callers pass through it.

Retiring and re-adopting would need less code, but would lose the attachment ID and a custom
comparison base. Relocating inside `internal/worktree` would bypass the task service, which owns
these rows. No schema change is needed.

## Tests

| Criterion | Evidence |
| --- | --- |
| `AC-PLATFORM-GIT-CAPTURE-RECOVERY-002.1`, `002.2` | `workspace_git_poll_test.go`: `TestGitPollTick_ContinuesWhenUpstreamRefIsGone`; replaces the test that requires failure |
| `AC-TASKS-AGENT-WORKTREE-ADOPTION-002.6` | `workspace_worktree_observer_test.go`: `TestWorktreeObserverWaitsForCheckoutIndex`; `manager_rescan_index_test.go`: `TestRescanRepositories_ReplacesTrackerBuiltBeforeIndex` |
| `AC-TASKS-AGENT-WORKTREE-ADOPTION-003.7` | `service_worktree_relocation_test.go`: `TestWorktreeObserved_RelocatesMovedRoot`, `TestWorktreeObserved_RetriesMovedRootAfterRecoveryClaim` |
| `AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8` | `service_worktree_relocation_test.go`: `TestReconcileMovedWorktrees`; `executor_worktree_recovery_test.go`: `TestAdmitSelectedWorktreeRecovery_ReconcilesMovedWorktree` |

## E2E tests

`chromium`, `tests/task/agent-worktree-adoption.spec.ts`: move an adopted worktree while the backend is
stopped, restart, and resume. Changes shows one group for the worktree with its pending file. Covers
`AC-TASKS-AGENT-WORKTREE-ADOPTION-003.8`. No layout changes, so the existing mobile adoption scenario
remains the phone evidence.

## Work orders

- [x] [Task 01: Keep worktree observation alive](task-01-keep-observation-alive.md)
- [x] [Task 02: Relocate moved worktrees on observation](task-02-relocate-on-observation.md)
- [x] [Task 03: Relocate moved worktrees before resume](task-03-relocate-before-resume.md)

## Verification results

Implemented all three work orders.

- `go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'GitPoll|WorktreeObserver|RescanRepositories|ReconcileRepositories' -count=1`: passed.
- `go test -trimpath -tags fts5 ./internal/task/service -run 'WorktreeObserved|AdoptWorktree|DetachTaskRepository|ReconcileMovedWorktrees' -count=1`: passed.
- `go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'RelocateTaskRepository|DetachTaskRepositoryAttachment' -count=1`: passed.
- `go test -trimpath -tags fts5 ./internal/orchestrator/executor -run 'AdmitSelectedWorktreeRecovery' -count=1`: passed.
- `go build -trimpath -tags fts5 ./...` and affected-package compile checks: passed.
- `bash scripts/lint-go-changed` on the changed Go packages: 0 issues.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all`: passed.
- Playwright: `pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/agent-worktree-adoption.spec.ts -- --grep 'resumes after an adopted worktree moves'` passed (1 test).

### QA pass

- Fixed: a move observed during a recovery claim dropped the attachment and did not adopt the new path.
- Fixed: a slow or failed Git probe could omit a healthy worktree from the inventory. The index check
  now reads only the filesystem.
- Fixed: a move relocated during launch admission now resynchronizes the prepared request's
  workspace-relative paths before reuse and persistence.
- Focused process, task service, executor, and sqlite tests passed. Four Playwright scenarios passed
  across `agent-worktree-adoption.spec.ts` (chromium) and `mobile-agent-worktree-adoption.spec.ts`
  (mobile-chrome).
- Physical-device validation is not applicable to this task: it changes backend observation,
  relocation, and recovery persistence only, with no UI layout or touch behavior change.

## Risks

- Polling resumes for every task with a deleted upstream. Expect more status events for those tasks.
- A worktree created with `--no-checkout` has no index. The observer lists again on each poll tick
  until one exists, and does not adopt the worktree before then.
- Recovery admission calls the task service, which takes the workspace-sources lock. The lock holders
  in the task service do not call launch, resume, or model switch, so the lock is not re-entered.
- A root moved to the recorded path of another adopted root in the same snapshot is not relocated,
  because that path still exists on disk.
