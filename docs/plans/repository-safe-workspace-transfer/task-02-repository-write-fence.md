---
id: 02-repository-write-fence
title: Prove quiescence and fence stale source writers
status: pending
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

Pending.
