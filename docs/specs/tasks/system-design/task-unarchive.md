---
status: current
system: tasks
created: 2027-01-01
owners:
  - kandev
requirements:
  - REQ-TASKS-UNARCHIVE-001
  - REQ-TASKS-UNARCHIVE-002
  - REQ-TASKS-UNARCHIVE-003
  - REQ-TASKS-UNARCHIVE-004
---

# Task Unarchive System Design

## Purpose and boundaries

The task system owns archive state, so it owns the unarchive result and its
feedback. This design reuses the durable cleanup jobs, the worktree manager's
branch probes, and the workspace quarantine restore. It adds no table, no
background job, and no network call.

Session resume, branch compaction, and the phone action menu component keep
their existing owners.

## Requirement mapping

| Requirement               | Design section                                         |
| ------------------------- | ------------------------------------------------------ |
| `REQ-TASKS-UNARCHIVE-001` | [Cleanup wait](#cleanup-wait), [Outcome](#outcome)     |
| `REQ-TASKS-UNARCHIVE-002` | [Branch status](#branch-status), [Feedback](#feedback) |
| `REQ-TASKS-UNARCHIVE-003` | [Branch identity](#branch-identity)                    |
| `REQ-TASKS-UNARCHIVE-004` | [Entry points](#entry-points)                          |

## Components and responsibilities

- `HandoffService` cancels or waits for cleanup, and restores tasks and
  workspace memberships.
- `Service.RecoverTaskBranches` reports one result for each task branch.
- `worktree.Manager` probes local refs and classifies the result.
- `TaskHandlers.httpUnarchiveTask` turns the outcome into the web response.
- `useUnarchiveTask` in the web app sends the request, tracks pending state,
  shows the feedback, and refreshes the caller.

## Control flow

### Cleanup wait

`cancelProjectArchiveResourceCleanup` already retries every 100 ms while a
cleanup job is running. Ordinary unarchive uses the same loop, and it is renamed
to `waitAndCancelArchiveCleanup` because it is no longer project-only.

- One deadline of 20 seconds covers everything before the first task is
  restored: authorization, the cascade lock, and the cleanup wait for every
  member of a cascade. It is created once in `unarchiveTaskTree` and passed down.
- The restore itself does not use that deadline. Task rows, workspace
  memberships, and workspace groups use the existing operation deadline, which
  starts with the request and ignores a client disconnect. A large cascade
  therefore does not stop partway because the cleanup wait used its budget.
- Agent project restores use the operation deadline for both parts, as before.
- On expiry, operations that were already cancelled are restored through the
  existing `restoreCancelledCleanupOperations`. No task row has changed yet.
- The result is `ErrArchiveCleanupStillRunning`. It wraps the last
  `ErrCleanupCancellationRace`. `ErrArchiveCleanupInProgress`, which the restore
  transaction returns when a new job appears, maps to the same result when no
  task was restored.

The archive cascade lock stays held during the wait. An archive or delete of the
same task therefore waits for the decision, as it does for agent projects.

The handler extends the response write deadline to cover the operation, the
30-second recovery budget, and the existing grace period. Without this, the
30-second default server timeout can close the connection before the response.
The external handler does the same.

### Outcome

`unarchiveManualRoot` returns a typed `ErrTaskNotArchived`. After the service
returns, the web handler reads the requested task again:

| Service result                  | Requested task | Response                                                             |
| ------------------------------- | -------------- | -------------------------------------------------------------------- |
| No error                        | Active         | 200, `success: true`                                                 |
| `ErrTaskNotArchived`            | Active         | 200, `success: true`, `already_active: true`, empty `unarchived_ids` |
| `ErrArchiveCleanupStillRunning` | Archived       | 409, `error_code: "archive_cleanup_in_progress"`                     |
| Error after a restore           | Active         | 200, `success: true`, `follow_up_incomplete: true`                   |
| Branch records cannot be read   | Active         | 200, `success: true`, `follow_up_incomplete: true`                   |
| Error after a restore           | Archived       | 503, `error_code: "unarchive_not_restored"`                          |
| Error after a restore           | Cannot be read | 503, `error_code: "unarchive_not_restored"`                          |

`unarchived_ids` lists only tasks that are active on that read, because
`preserveCascadeAfterMembershipFailure` can archive a restored task again.
Branch and workspace recovery run only for those tasks. Every error after a
restore is logged with the task ID.

If that read returns an error, the handler tries it again, at most three times in
total, within the 30-second recovery budget. A task that is not found is a result,
not an error, and is not tried again.

Recovery never runs when this request restored no task. This covers
`ErrTaskNotArchived` and `ErrArchiveCleanupStillRunning`, also when the requested
task is active on the read.

The external API keeps its statuses. `ErrArchiveCleanupStillRunning` uses its
documented 503 response, and the other rows keep their current mapping.

### Branch status

One worktree manager method, `RecoverBranchStatus`, returns the status. The
separate call to `BranchRecoveryStatus` before it is removed, because its result
was always overwritten.

| Status    | Meaning                                                                         |
| --------- | ------------------------------------------------------------------------------- |
| `local`   | The local branch exists, or was restored from its recorded head                 |
| `remote`  | Only the last fetched remote-tracking ref exists                                |
| `missing` | Both refs were checked and neither exists                                       |
| `changed` | The local branch exists, but its head differs from the recorded compaction head |
| `unknown` | A Git check failed or timed out                                                 |

`changed` uses the same comparison as worktree recreation, which refuses such a
branch. An error from any required check gives `unknown`, never `missing`.
Unarchive does not fetch. Worktree recreation still makes the authoritative
remote check.

### Branch identity

Archive cleanup marks each removed worktree record as deleted, but keeps its
branch and recovery head. Recovery therefore reads the task's worktree history,
including deleted records, through a dedicated `ListBranchHistoryByTaskID`
query. A nonempty `worktree_id` is the complete criterion for a worktree record.
Records with only a branch can describe an SSH clone on another host or a live
branch tracked by a local executor, so the query excludes them. It does not
filter by executor type: that value is the environment's current executor, and a
task on a local executor can have adopted worktrees. `GetWorktreesByTaskID`
continues to exclude deleted records, because cleanup, deletion, and the archive
details depend on that.

Recovery uses only records of repositories that are still attached to the task,
and ignores records with status `detached`. It groups them as follows, and never
derives a slug from the branch name:

- A repository with one attachment has one branch identity. All its records form
  one group, because a record with another slug is an earlier assignment.
- A repository with several attachments has one group for each recorded branch
  slug. An empty slug is a group of its own.

In each group, recovery prefers a record that is not deleted, then the newest. Results
are ordered by repository name, then branch.

`checkout_branch` is written back only for `local` or `remote`, and only when the
repository has one attachment. Repositories with several attachments are
reported but not changed.

If the worktree history or the task's attachments cannot be read, recovery
cannot tell which branches belong to the task. `RecoverTaskBranches` then returns
an error and no branch results for that task. It probes nothing, restores no
branch, and writes no `checkout_branch`. An empty result without an error means
only that the task has no branch to report.

The other restored tasks and workspace recovery continue. The web response sets
`follow_up_incomplete`. The external API logs the error and keeps its current
status and fields.

### Starting from a recovered branch

A `checkout_branch` normally names a branch that the user selected, so worktree
preparation requires its remote ref. A recovered branch is different: Kandev
created it, and it can be unpushed, or deleted from the remote after a merge.
The [local-first rules](../../workspaces/requirements/worktree-base-refresh.md)
apply to it instead.

The worktree manager treats a requested checkout branch as recovered only when
all of these are true:

- The branch history of the same task and repository has a record with that
  exact branch and the owner `kandev`.
- `refs/heads/<branch>` exists.
- The request has no pull request, qualified PR base, or remote contribution.

For a recovered branch:

| Remote-tracking ref | Behavior                                                                                |
| ------------------- | --------------------------------------------------------------------------------------- |
| Absent              | Start from the local branch, without a fetch or a warning                               |
| Present             | Fetch. If that fails, start from the local branch and show the existing refresh warning |

The rule covers creation, creation after a provider refresh, and recreation. The
new worktree record keeps the owner `kandev`. Otherwise, the next archive and
unarchive would treat the branch as user-selected and fail. Any other checkout
branch, and a failed history read, keep the strict behavior.

`branchRecoveryBaseBranches` looks up the base branch by repository ID and the
sanitized slug of the attachment's checkout branch. A repository with one
attachment falls back to that attachment. With several attachments and no match,
the base branch is empty, and the existing recovery text omits it.

## Data and contracts

`POST /api/v1/tasks/:id/unarchive` adds optional fields:

```json
{
  "success": true,
  "already_active": false,
  "follow_up_incomplete": false,
  "unarchived_ids": ["task-1", "task-2"],
  "recovery": [
    {
      "task_id": "task-1",
      "repository_id": "repo-1",
      "repository_name": "web",
      "branch": "feature/login",
      "status": "missing"
    }
  ],
  "workspace_recovery": [{ "task_id": "task-1", "status": "restored" }]
}
```

`workspace_recovery` is already sent; the web type gains it. Its `message` can
contain host paths, so the web shows localized text and never the raw message.

The external schema types `status` as an open string, so it also carries
`changed` and `unknown`. Its fields do not change. `repository_name` stays in
the web response only.

## Feedback

`unarchiveToastPayload` stays the single builder. It returns one toast:

- Title: **Task unarchived**. With restored subtasks, it states their count.
- No warnings: the existing success sentence.
- Warnings: one short line per kind, in this order: related data not restored,
  files not restored, changed, missing, not checked. Each branch line lists its
  branches. A branch is shown as `repository: branch` when the response covers
  more than one repository.
- A line names at most three branches and then states how many more there are.

For a failure, the client maps `archive_cleanup_in_progress` and
`unarchive_not_restored` to localized text. Other errors keep the current
message.

## Entry points

`useUnarchiveTask({ onSettled })` replaces the two separate handlers in the
detail button and the Tasks page. `onSettled` always runs and receives whether
the task is now active. Detail views clear `archived_at` only when it is. Lists
refetch in every case.

| Surface                            | Change                                                 |
| ---------------------------------- | ------------------------------------------------------ |
| Detail top bar, desktop and phone  | Uses the hook; appearance is unchanged                 |
| Tasks page, desktop                | Uses the hook; appearance is unchanged                 |
| Sidebar row menu                   | Adds Unarchive before Delete for archived rows         |
| Archived task menu on detail       | Adds Unarchive before Delete                           |
| Phone Tasks page and task switcher | Adds Unarchive before Delete in the row's action sheet |

The sidebar and both phone lists share the row menu. `onUnarchiveTask` passes
through `TaskSwitcher`, and `getContextMenuProps` keeps it only for archived
rows, the reverse of `archiveAware`. The phone keeps its current action sheet,
scroll owner, and safe-area handling. A successful list action also refreshes
an open detail page for the same task so it drops archived-only UI.

Pending state is held by task ID in the hook, so a row stays disabled when its
menu closes and opens again. Existing task events move the row between the
active and archived caches. The refetch covers a missed event.

## Failure and recovery

- A client that disconnects does not stop a restore that has started.
- If the response is lost, a retry returns `already_active` and changes nothing.
- If every read of the restored tasks fails, the response is
  `unarchive_not_restored` and recovery does not run. A later request finds the
  task active, so it does not run recovery either.
- A failed branch check, or a failed read of the branch records, never blocks the
  restore.
- If the operation deadline expires during a cascade restore, restored tasks stay
  active. The requested task is restored last, so it stays archived and the
  response is the retryable `unarchive_not_restored`.
- If some subtasks stay archived, the requested task still decides success.
  Those subtasks keep their cascade stamp and can be unarchived separately.

## Persistence

No schema change. Existing worktree, attachment, and cleanup job rows are used.

## Security

Unarchive keeps its task authorization. Branch and workspace recovery run only
for restored tasks. Raw Git errors and host paths are logged, not returned to
the web client as new fields.

## Observability

The handler logs the wait duration when it exceeds one second, the timeout, and
each error after a restore, with the task ID. No metric is added.
