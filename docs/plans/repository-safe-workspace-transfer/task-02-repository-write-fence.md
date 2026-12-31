---
id: 02-repository-write-fence
title: Prove quiescence and fence stale source writers
status: done
wave: 2
depends_on:
  - 01-repository-transfer-guard
plan: plan.md
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-001
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-005
acceptance_criteria:
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9
system_design:
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-repository-bindings.md
---

# Task 02: Prove quiescence and fence stale source writers

## Summary

Gate repository-backed transfer on existing admissions and independently
usable storage. Prove that a writer admitted first prevents the move, and that
one holding a stale source snapshot cannot acquire authority after the move.

## In scope

- Inspect all task sessions and owned environments, including recovered and
  workspace-only executors. Classify live/unknown execution, active or pending
  preparation/cleanup/relocation, unsettled delivery, and provider mutation.
  Guard even a move that has unmaterialized attachments: a racer could start
  materializing them while transfer validates. No absence-of-runtime test
  derives from task status alone.
- Reuse physical read-only checkout checks; no post-commit marker rewrite.
  Support a checkout only if it is valid unchanged in the destination and an
  existing admission can protect the proof to commit. Otherwise refuse it.
- Fence task attachments, worktree registration and reactivation, normal and
  passive runtime admission, credential brokerage, and late delivery/watch
  writes. On old-workspace mismatch fail without reparenting a stale request.

## Out of scope

Host process supervision, provider recovery or settlement, source-root
handoffs, resume protocol changes, launch/recovery UI and queue or primary
session changes. Do not invent a writer lifecycle to make a case transferable.

## Acceptance

1. `TestTransferTaskRepositoryQuiescence` and its `TestPostgres` counterpart
   both reject busy and unknown ownership, missing authority proof, live or
   unconfirmed provider actions, and unsupported root ownership without
   mutating state. Include a dirty source-marked root; prove its marker and files
   remain intact. An eligible local checkout must pass after removal of the
   source registration in the fixture, preserving branch and dirtiness.
   On both dialects reject an otherwise eligible task with a deleted,
   uncompacted slot retaining branch state in a source-only managed clone:
   terminal `repository_context_unsupported`, a `failed` audit row, and no
   placement or binding change.
   Repeat with the branch ref removed and no recovery head, but retained
   source clone/common-directory metadata. The same terminal refusal applies.
   On both dialects test a deleted legacy slot with neither backing column
   populated, no checkout directory, and a branch in the source registration's
   managed clone. Expect the same terminal refusal with no mutation. With
   verified shared local backing and all other guards satisfied, accept it.
2. Race each covered writer in both orders with deterministic barriers:
   attach, worktree upsert against a previously unused source key,
   launch/reconstruction before first effect, and delivery/watch refresh.
   If transfer wins, no source write, executor or usable credential persists;
   if the writer wins, transfer never commits over active source authority.
   On both dialects let an admission invalidate preflight without changing
   the request's source placement or generation. Assert
   `repository_runtime_busy` with a `conflict`, not `failed`, audit row.
   Once the admission settles and the original predicates still match, the
   same key can commit.
3. For an eligible stopped host conversation, the first normal resume loads
   the same handle with destination context. Exercise the real credential
   authorization boundary: old issue/redeem/reissue can no longer authorize
   the moved task, and an eligible destination request can. Keep repository-free
   running-session transfer coverage unchanged.

## Verification

```sh
: "${KANDEV_TEST_POSTGRES_DSN:?Set a disposable PostgreSQL test DSN}"
(cd apps/backend && go test -race -tags fts5 ./internal/task/repository/sqlite ./internal/task/service ./internal/worktree ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/github ./internal/gitlab ./internal/delivery -run 'Transfer.*(Repositor|Quiescen|Fence|Watch|Resume|Credential)|CreateWorktree.*(Placement|ReboundEnvironment)|Authorize.*Repository' -count=1)
```

Use `Transfer...Fence`/`Transfer...Resume`/`Transfer...Credential` names for the
new regressions so the filter discovers them; record the actual cases and both
dialects. A skipped database suite is not evidence.

## Files likely touched

Under `apps/backend/internal`:

- `task/repository/sqlite/task_transfer*.go` and `task_environment*.go`,
  `task/service/service_transfer.go` and attachment writes.
- `worktree/store.go` and the existing retained checkout verifier in `worktree`.
- Start/resume and workspace-only executor admission in `orchestrator/executor`
  and `agent/runtime/lifecycle`; `backendapp/git_credentials.go`.
- `github/poller.go`, `github/store.go`, `gitlab/poller.go`, `gitlab/store.go`
  and task delivery repository upserts where they persist workspace bindings.

## Dependencies and risks

After 01. Proof of actual stopped resume and supported storage is an eligibility
condition, not inferred from an empty execution registry or a synthetic view.
Keep active work excluded if the existing admission lacks reliable evidence;
never remove the guard to get the success fixture green.

## Results

Implemented on `feature/implement-repository-oax`, on upstream main `e78f216d2c`.

- **Quiescence:** `task_transfer_repository_quiescence.go` reads every persisted
  admission under the transfer reservation: sessions, executors, turns, change
  sets, deliveries, recovery claims, operations and blocks, review and
  background runs, and queued messages with their claims. Any live, pending or
  unknown row reports `repository_runtime_busy`; a recovery claim reports
  `cleanup_active`. A failed executor row counts as unconfirmed.
- **Storage:** `service_transfer_storage.go` checks retained checkouts and slots
  read-only. The proof carries one of three verdicts. Proved source-owned
  storage is terminal `repository_context_unsupported`; a failed probe is
  retryable `repository_runtime_busy`. This replaces the internal attestation
  from 01. An environment without a recorded executor type is the default host
  executor.
- **Fence:** `internal/task/repositoryfence` compares workspaces under the task
  row lock. Task attachments, environment slots, sessions, review findings,
  worktrees, delivery rows and GitHub/GitLab watch and PR/MR writes use it. A
  foreign registration passes only while the task still has it attached, so
  tasks already split by issue #5729 stay usable. A new execution prepared for
  another workspace is refused on a repository-backed task only.
- **Known limits:** tasks already split by the issue are not repaired.

- **Independent review, round 1:** an Astra review of the published head found defects
  that these results had not covered. They are fixed with a failing test each:
  work recorded outside the guarded tables (background workloads, prompts of
  unknown outcome, unfinished turn content); provider records that lose their
  path or host; provider connections changed after preflight; managed
  contribution destinations; empty attachment replacement and compensation
  after a move; automation, claim, poll and watch-resume writes prepared for the
  source; new executions of detached repositories; symbolic links around
  storage ownership; credentials redeemed during a move; and runtimes created
  before any visible reservation.
- **Independent review, round 2:** a second Astra review found more, also fixed
  with failing tests: watches and provider refreshes that mix a source
  workspace with a rebound repository, resume that prepared repositories before
  the reservation, removal of one repository and failed task creation racing a
  move, resume state of another profile, checkouts named after the registration
  ID, self-hosted projects known only by remote URL, and two PostgreSQL lock
  orders that the round 1 fences had introduced.
- **Independent review, round 3:** twelve backend findings, fixed with tests.
  Work authorized in the source workspace continued after a move: failed
  creation, fresh branches, repository attachment, provider refreshes, unlinking
  and branch updates. Reservations now renew, a refused launch leaves the session
  as it was, suspended provider connections are refused, and results for
  workspace-group members lock both tasks first.
- **Independent review, round 4:** nine findings, fixed with tests. Repository
  changes and automation edits now apply only in the workspace their caller was
  authorized for and reserve the task before preparation. Dispatch reserves it
  before it persists a dynamic route. Losing a reservation cancels the work. A
  waiting conversation needs the resume token of its last execution, and a
  self-hosted repository needs a usable connection even without a pull request.
- **Independent review, round 5:** nine findings, eight fixed with tests. Every
  session start now holds the task from its first read, route actions hold it
  until their successor is admitted, repository replacement holds it for the
  whole update, and a registration deleted with its workspace is refused.
  Destination registrations that share a checkout name leave the task unmapped.
  Not changed: a stored provider repository ID stays authoritative over its
  name, as it is for new tasks, so that renamed
  repositories still match.
- **Independent review, round 6:** six findings, five fixed with tests. Two were
  regressions of round 5: a fresh branch left its request canceled, and a failed
  launch skipped the release of its environment claim. Automatic route recovery
  now holds the task, checkout names are compared as the runtime derives them,
  and an unknown registration is refused once the workspace has known ones. Not
  changed: a session without a repository, read before a move, may continue. It
  has read nothing from the source and uses the destination's attachments.
- **Independent review, round 7:** five findings, all addressed with tests. A
  task with several workspace entries now moves only to registrations with equal
  names, which replaces the derivation of checkout names from rounds 5 and 6.
  Tasks owned by an issue or review watch are refused, because the watch deletes
  its tasks by ID. Merge request links check the workspace they were resolved
  in.
- **Independent review, round 8:** four findings, all fixed with tests. Tasks
  are also refused through the creator named in their metadata, which covers a
  watch that has not recorded its task yet, and so are per-pull-request
  automation tasks and hidden automation runs. A resume holds its task before
  ceiling admission can defer it.
- **Independent review, round 9:** four findings, all fixed with tests. A
  full-row task write from a snapshot read before a move is refused under the
  task lock, whatever path it takes. A task whose first start an automation still
  owns is busy. Starting a session for a workflow step holds its task before
  admission. A failed GitLab watch or automation creation deletes its task only
  in the workspace it was created in.
- **Independent review, round 10:** nine findings, six fixed with tests. Two
  were regressions of rounds 8 and 9: the marker of an automation start could
  keep a task busy after its run had ended, and a resume could end with the
  request that asked for it. An automation holds the task it continues, a start
  refuses a step of another workflow, and a task is held while its creation
  stores its repositories or still owes it a start. Not changed, because a task
  without repositories has the same races without this change: Office project,
  assignee and runner writes, lifecycle markers of queued moves, and a workflow
  that is deleted while a task switches to it.
- **Independent review, round 11:** seven findings, all P2, six fixed with
  tests. One was a regression: the first prompt of a recovered workflow start
  was admitted with the ended hold of that start. A start names a step that can
  be read, a deferred launch holds its task before it claims the record, a
  runtime no longer holds a task without repositories, unlinking a pull request
  or merge request holds the task for both of its writes, and a GitLab poll
  deletes only the watch it read. Not changed: a task creation that lost its
  hold continues. That needs a database outage longer than the reservation
  between two inserts, and stopping would leave an incomplete
  task too.
- **Independent review, round 12:** seven findings, all fixed with tests. One
  needed no race: a task with on-demand or sparse checkout could move to a
  workspace whose Git credentials Kandev does not manage, and could not start
  there. Session preparation and the replacement of a linked change request hold
  the task for all of their steps, a resume compares the repository it read
  first, a changed base branch follows a rebound pull request, a merge request
  link that lost its task is reported as missing, and the
  reservation lifetime is capped.
- **Independent review, round 13:** ten findings, six fixed. One was a regression
  for tasks that never move: the launch owner of a continued or fresh
  conversation ended with the hold of its resume, before the new generation was
  committed. The background launch of a prepared session holds its task, a stop
  during a resume is reported as a stop, a restored pull request that a move has
  rebound is an error, and a merge request and its watch are written under one
  hold. Not changed: a destination without a GitHub connection, with
  conflicting repository secrets, without a profile input, or with a default
  executor that cannot use folders. Creating the task there is possible too; the next start reports the
  setting, and correcting it is enough.
- **Independent review, round 14:** six findings, all fixed. Automation of a
  pull request that names no repository now also blocks a move of a
  repository-backed task. The Git credential mode of the destination is part of
  the proof, launch recovery holds the task from its branch lookup to the
  relaunch, a session preparation that cannot read its task fails instead of
  crashing its background launch, a restored pull request is read before its
  transaction ends, and linking to a moved task is reported as missing.
- **Maintainer review:** a task that used a Kandev-created Worktree folder cannot
  move yet; the message, the docs and a test say so. Automation settings and
  recovery records that stay after they are turned off or finished have their own
  reason, `repository_records_retained`, instead of being reported as running
  work. A test over the full schema of both databases fails when a table with
  repository references has no transfer rule.
- **Rounds 15 and 16:** provider automation, including lifecycle prompts, holds
  the task and reads its options again under that hold, because unlinking removes
  the rows that would otherwise keep the task in place. A pull request that is no
  longer listed has no automation switches, instead of those of its siblings.
  Linking a change request without a repository checks the workspace also when
  the association exists. A status read in another workspace is discarded before
  the connection of the current one is used. A review task whose automatic start
  is refused gets its one-shot claim back and shows the failed start.
- **Rounds 17 and 18:** a launch, session recovery or launch recovery reads the
  task, checks access and then holds the task for the whole request, so a move
  during the check refuses it before it has changed anything. A workspace opened
  for files or a shell checks access again under its reservation. Sessions follow
  a comparison target in the transaction that stores it. An active provider record
  without a repository must stay reachable through the destination connection.
  Provider events carry the workspace they were read in, and automation drops the
  ones of another. Branch recovery after an unarchive holds the task. A creation
  that cannot reserve its task still finds the one that won the same identity.
- **Round 19:** an automatic launch retry stops when its session was rebound. The
  repeated access check also covers a terminal reconnect, and a caller that joined
  a refused creation tries again with its own identity. A GitLab lifecycle sync
  updates only an association that still exists and publishes only in the
  workspace that read it. Declined: a launch or recovery whose reservation could
  not be renewed through a long database outage continues, as a task creation
  does.
- **Round 20:** registering a worktree locks the task before its session, which
  the reset of session bases made necessary. Automation state counts only while
  its pull request or merge request is linked, because a late write can leave a
  row that nobody could remove. A terminal that finds an execution checks access
  to it.
- **Round 21:** a silent restore keeps the context from before the hold for its
  notice. A terminal restarts the execution it checked. Automation switches are
  saved only for a linked change request, and always keep a task in place.
- **Rounds 22 to 26:** work continues when its reservation cannot be stored,
  because the reservation only makes a move wait: a moved task is still refused
  when its rows are written or its execution is registered. Provider automation
  needs the reservation, because a merge cannot be undone.
- **Round 26:** a worktree snapshot carries the workspace of its execution, so a
  snapshot that waited while the task moved changes nothing.
- **Maintainer review, follow-up:** only automation that is on or unsettled keeps a
  task in place. Settings that are off, settled repair state and finished recovery
  operations are remapped with the task (`task_transfer_repository_settled.go`).
  Approval claims belong to the workspace and stay there. The full-schema test also
  fails when a rule no longer fits its table. Recovery artifacts still refuse the
  move: they name files of a Worktree folder, which cannot move yet either.
- **Round 29:** a move ends the pending copy of task-wide GitHub switches, which the
  next start would have applied to another pull request, and records an
  interrupted merge as failed so that it can be retried.
- **Rounds 30 and 31:** the transfer event makes clients drop the cached automation
  of the task, whichever workspace they show, and open controls load it again. The
  move advances the settings version, so that late answers and pushes lose.
- **Accepted limit:** a request other than a launch or a recovery that passes its
  access check an instant before a move may complete in the destination, as it
  already does for tasks without repositories.

Verification (SQLite plus disposable PostgreSQL 18, DSN set):

- RED on both dialects: the gate, fence and unsupported-storage cases committed
  or wrote source rows before the change. The blank executor type was found by
  the browser test and reproduced in `TestTransferTaskRepositoryStorage`.
- GREEN: the verification command passed with `-race`: 236 passed, 0 skipped,
  11 top-level PostgreSQL tests. The filter matches no test in
  `internal/delivery`, whose fence is covered from the store tests.
- `TestTransferResumeLaunchesWithDestinationContext` commits a real transfer,
  then calls `ResumeSession` and checks that the launch keeps the conversation
  handle, environment and worktree and names the destination workspace and
  registration. The agent process is mocked.
- `git_credentials_transfer_test.go` uses the real broker: source issue, redeem
  and reissue stop working after the move, and a destination request works.
- `cmd/sqlguard` passed. On an earlier base, the full `github`, `gitlab`,
  `delivery`, `worktree`, `orchestrator/executor` and `task/repository/sqlite`
  packages passed on SQLite.
- `go vet ./...` and `scripts/lint-go-changed` reported no issues. On an earlier
  base, `internal/persistence/storeconformance` passed with `-race` on both
  dialects (645).
- On unchanged upstream `e78f216d2c`, the resume test fails: the move commits
  and the launch still names the source registration.
