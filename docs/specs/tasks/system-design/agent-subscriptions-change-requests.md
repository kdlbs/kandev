---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-003
---

# Agent Subscriptions System Design, Part 3: Change Requests

Delivery status: not shipped. Task 03 owns GitHub and Task 09 owns GitLab.

## Purpose and boundaries

This part turns GitHub pull request and GitLab merge request observations into
subscription events. Admission, delivery and ending rules are in
[agent subscriptions](agent-subscriptions.md); responses and wake text are in
the [MCP contract](agent-subscriptions-mcp-contract.md).

## Requirement mapping

| Requirement                         | Section                                                                                                    |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `REQ-TASKS-AGENT-SUBSCRIPTIONS-003` | [CI settlement](#ci-settlement), [New feedback](#new-feedback), [Terminal and detach](#terminal-and-detach), [Provider candidate hooks](#provider-candidate-hooks) |

## Inputs

The evaluator subscribes to `github.task_pr.updated` and
`gitlab.task_mr.updated`. It loads active `change_request` rows by
`target_key`, updates `last_observed_at`, and compares against `occurrences`.

## CI settlement

A `checks_finished` subscription produces two events: `checks_finished` when
every reported check is done, and `checks_stalled` when CI stops making
progress first. The system does not decide why CI stalled. It reports what it
sees and the agent investigates.

Each check of the current head is put in one class:

| Class      | GitHub                                                                                  | GitLab pipeline job                         |
| ---------- | --------------------------------------------------------------------------------------- | ------------------------------------------- |
| Running    | Check run `in_progress`                                                                 | `running`                                   |
| Unfinished | Any other incomplete check run, `action_required`, or a commit status that is `pending` | Any other status that is not finished, including `manual` and `scheduled` |
| Finished   | Completed check run; commit status `success`, `failure` or `error`                      | `success`, `failed`, `canceled`, `skipped`  |

- **Finished:** at least one check, all finished, and a second observation at
  least one minute later shows the same check set. The delay stops a wake
  while later checks are still registering. The result is `failed` when any
  check failed, `skipped` when all were skipped, otherwise `passed`. Only
  `success` counts as passed; `skipped` and `neutral` count as skipped. Any
  other conclusion, such as `cancelled` or `startup_failure`, counts as failed
  and its name carries the conclusion.
- **Stalled:** not finished, nothing running, and the check set unchanged for
  ten minutes. This covers a missing label, approval, manual start or runner,
  and a head on which no check was ever reported.
- **Once per state:** each event fires once for a check set. The subscription
  then stays active and silent until the set changes, so adding a label or
  re-running a job on the same head leads to a new event.
- **Key:** digest of the head SHA and the sorted check set: name, source, run
  ID, status and conclusion. Timestamps, URLs and descriptions stay out.
- **GitLab jobs:** each job of the latest pipeline for the head is one check,
  with its job ID, so a retried job that fails again is a new set. A job with
  `allow_failure` that is `manual` is left out, and one that failed counts as
  skipped. Blocking manual jobs come first among unfinished checks, with the
  description `manual job`. The pipeline itself is added as a
  check named `GitLab pipeline` when its jobs do not explain its status: no
  counted jobs, all jobs finished while the pipeline is not, or a failed or
  canceled pipeline without a failed job, as with a downstream pipeline.
- **Accepted noise:** an external build that only reports `pending` for more
  than ten minutes produces one stall, then its real result.
- **Limit:** a required check that was never reported is not detected when all
  reported checks are finished. Wake text says "reported checks".

**Evidence.** `CheckSummary` keeps only counters, so it cannot separate these
classes. `check_settlement.go` computes a head-scoped `Settlement`, stored
inside `CheckSummary` JSON without a schema migration: class counts, passed,
failed and skipped counts, `set_digest`, `unchanged_since`, `observed_at`, at
most five failed names, and at most three unfinished checks with descriptions
of at most 100 characters. Descriptions come from the check's existing
`Output`. Status contexts are classified by `Source`, because the client maps
a pending one to `in_progress`. Only a complete selected read produces a
settlement. `unchanged_since` survives while head and `set_digest` match.
`Display` and its consumers do not change.

**Timing.** `github.task_pr.updated` is not published for unchanged evidence,
so elapsed time cannot rely on it. The existing one-minute subscription recheck
also evaluates active `change_request` rows. Elapsed time is `observed_at`
minus `unchanged_since`, never the wall clock, so a stopped poller does not
look like stalled CI. `observed_at` must be persisted on every complete read
without publishing an event, and an older read never replaces a newer
settlement. An evaluation without a newer observation writes nothing. Both
windows are constants, not settings.

**Merge request pipelines.** GitLab settlement prefers the MR's `head_pipeline`
if it ran on the head commit, or on a merge request ref whose commit has the
head as a parent. Otherwise it uses the branch pipeline for the head. Fork
pipelines in another project are not read.

**Read rotation.** The GitHub pass orders targets by the later of their last
observation and last attempt, so failing reads cannot hold the per-tick limit.

**Stale snapshots.** Provider events and the periodic recheck can evaluate the
same subscription concurrently. Every evaluation carries the `updated_at` of
the persisted pull or merge request row it read, as the version of the whole
snapshot. The occurrence JSON stores the newest evaluated version as
`source_updated_at`, including when no event is due. The transaction that
applies an evaluation rejects an older version for checks and feedback alike:
no baseline change, wake or pending replacement. An equal version is allowed,
because occurrence keys already make it idempotent. Versions compare at
microsecond precision, which is what PostgreSQL keeps. The admission baseline
stores its version too. `observed_at` only times the quiet windows and the
last-checked label. Rows without a stored version accept the next evaluation.

**Selected reads.** The batched GraphQL poll and the inbox pass return only
rollup counts, so they never produce a settlement. After them, each
one-minute poller tick runs a separate pass over open pull requests with an
active `checks_finished` subscription, watched or not. It calls the selected
REST status read and persists it through `SyncTaskPR`. A pull request is due:

| Stored settlement                          | Due                |
| ------------------------------------------ | ------------------ |
| Missing, or for another head               | Now                |
| Nothing running, event window not elapsed  | Every tick         |
| At least one check running                 | Every two minutes  |
| Event window elapsed                       | Every five minutes |

One tick reads at most ten pull requests, oldest observation first, one read
per provider target. The pass uses the workspace automation client and obeys
its rate admission, retry deadline and open credential circuit. Without an
eligible subscription it makes no provider call.

## New feedback

- Fingerprint = GitHub `(ReviewCount, CommentCount,
UnresolvedReviewThreads, ReviewState)` or GitLab `(ApprovalCount,
ApprovalState, UnresolvedDiscussions)`.
- Fire when a count increases or a state changes compared with the previous
  observation. Key = fingerprint. A fingerprint may recur: resolving one
  thread and receiving another is new feedback, so earlier fingerprints do not
  suppress it.
- `ReviewCount` counts approvals. `CommentCount` is the total of conversation
  comments from the batched query. A review with only a summary comment is not
  detected.
- A decrease updates the baseline without a wake.
- GitLab `UnresolvedDiscussions` is only fetched by
  `GetMRAutomationSnapshot`. `handleTaskMRCIAutomation` calls it only when
  auto-fix or auto-merge is on, and `GetMRStatus` leaves it at 0. For an MR
  with an active `new_feedback` subscription and neither switch on, the
  change-request evaluator calls `GetMRAutomationSnapshot` through the
  existing `gitlabMRAutomation` dependency on each `gitlab.task_mr.updated`.
  It persists the count with `Store.UpdateTaskMRUnresolvedDiscussions`
  before computing the fingerprint. When a switch is on, it reuses the count
  the automation pass already stored. Admission reads the same snapshot and
  stores its count first, so discussions that already exist are part of the
  baseline and do not wake the subscriber.

## Terminal and detach

- **Merged or closed:** End the row with `merged` or `closed` and deliver the
  terminal notice.
- **Unlinked:** The delete events published by
  `github/service_task_pr_detach.go` (`TaskPRDeletedEvent`) and
  `gitlab/service_task_mr_link.go` (`TaskMRDeletedEvent`) carry only
  `{WorkspaceID, TaskID, AssociationID}`, and GitLab deletes its row first.
  The evaluator therefore reconciles by task: it loads the task's active
  `change_request` rows and compares them with the task's current
  non-detached `github_task_prs` and `gitlab_task_mrs` rows. Rows with no
  match end with `unlinked`, without a wake. The same per-task
  reconciliation runs at startup (see [Failure and recovery](agent-subscriptions.md#failure-and-recovery)).

## Provider candidate hooks

- **GitLab:** `Poller.runMRLifecycleSync` iterates
  `ListAutomationSubscribedTaskMRs`. The poller gains an injected
  `SubscribedMRProvider` that returns MR identities with active
  subscriptions, merged into the candidate list. The resulting
  `gitlab.task_mr.updated` events drive the discussion fetch above.
- **GitHub:** The selected-read pass above owns check evidence. Review, thread
  and lifecycle evidence comes from the batched poll. For URL-only pull
  requests, `syncInboxUnwatchedTargets` gains an injected
  `SubscribedPRProvider`: subscribed rows go to `refreshInboxAssociations`
  ahead of the 20-row inbox cursor and within the same per-tick budget. The
  lifecycle-only `syncUnwatchedTaskPRs` sweep is not used.
