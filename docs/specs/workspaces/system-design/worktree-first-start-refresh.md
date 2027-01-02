---
status: current
system: workspaces
created: 2027-01-01
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002
owners:
  - kandev
---

# Worktree first-start refresh

## Purpose and boundaries

This design extends the [base-refresh design](worktree-base-refresh.md), which is near its size limit.
It covers one case: an agent starts for the first time in a host worktree that an earlier workspace preparation created.
Opening a task still prepares its workspace, so files, terminal, and editor stay available before the agent starts.

## Requirement mapping

| Criteria under REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002 | Design section |
| --- | --- |
| .1, .6 | Start sequence |
| .2, .3 | Eligibility |
| .4, .5 | Safety and failure |

## Start sequence

The executor decides in `launchPreparedSession`, only when `StartAgent` is set and the launch reuses a ready worktree.
It does this after launch admission and before lifecycle preparation.
Workspace-only preparation, resume, and additional sessions in a used environment do not enter this path.
A task can start through a new session in an environment that another session prepared, so the decision belongs to the environment and not to the session.

For each repository, the executor asks a proposed `worktree.Manager` operation to advance the recorded worktree.
That operation uses the existing base refresh with `pullBaseBranchWithPolicy`, its credentials, lock retries, and timeouts.
It then runs `git merge --ff-only --no-overwrite-ignore` in the worktree with the resolved ref.
Later reuse checks stay attach-only, as [additional-session reuse](../../tasks/system-design/additional-session-workspace-reuse.md) requires.

## Eligibility

The executor verifies these facts from stored state:

- `PullBeforeWorktree` is enabled for the repository.
- The requesting task owns the environment.
- Kandev created the worktree. An adopted worktree belongs to its creator and is never advanced.
- No session bound to the environment has a turn or a live agent execution, except that this dispatch's newly created initial turn is allowed. A turn adopted from an earlier attempt makes the environment ineligible.
- The request has no checkout branch, pull request number, comparison target, or remote contribution.

The worktree manager verifies these facts while it holds the repository lock:

- The recorded worktree is active, and its path, origin, and branch pass the normal reuse checks.
- `git status --porcelain` reports no changed, staged, or untracked files. Ignored files do not count.
- No merge, rebase, or similar Git operation is in progress.
- `HEAD` is an ancestor of the refreshed base. A local commit or a rewritten base makes this false.

An unknown answer counts as ineligible. An ineligible worktree is skipped without a warning, because keeping it is the intended result.
The log records the failed condition. Every non-ancestor `HEAD` takes this path, since Git cannot tell a local commit from a rewritten base.

## Safety and failure

The repository lock serializes two first starts. The second one finds an up-to-date worktree and changes nothing.
The executor checks for live agents again after it gets the lock, so files never move below a running agent.

A failed fetch, or a fast-forward that Git refuses after all conditions passed, is a warning in the existing preparation progress. The agent starts on the old base.
Cancellation stops the launch before the merge.
Git itself refuses a fast-forward that would overwrite a changed or untracked file, which covers an edit made after the status check.
By default Git replaces an ignored file, such as a local `.env`, when the new base tracks that path. `--no-overwrite-ignore` makes Git refuse that too.

Repository setup scripts are not run again. They ran when the worktree was created, and repeating them could undo work that the user did outside Git.
The preparation step reports how many commits the worktree advanced, so a stale dependency install is easy to recognize.

## Verification

Worktree manager tests use real temporary repositories for each eligibility fact, a failed fetch, and an ignored file that the new base tracks.
Executor tests cover turn evidence, sibling sessions, and the order of refresh and prompt delivery.
