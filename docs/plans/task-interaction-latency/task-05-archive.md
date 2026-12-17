---
id: "05-archive"
title: "Reduce archive capture latency"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-004
acceptance_criteria:
  - AC-TASKS-INTERACTION-LATENCY-004.1
  - AC-TASKS-INTERACTION-LATENCY-004.2
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
---

# Task 05 · Reduce archive capture latency

## Summary

Avoid serial waits on independent Git observations inside archive capture. Preserve each session's evidence even on shared checkouts.

## In scope

Add timing for log, diff, status and persistence to the isolated capture
fixture. Add BenchmarkTaskArchiveCapture with two active sessions and
controlled equal delays for diff and status. Compare one session, two
sessions sharing an environment with distinct bases, and distinct checkouts.
Confirm concurrent reads are safe at the runtime boundary before overlapping
them. Test ordering with channel gates, without timing assertions in unit
tests. Preserve the no-agent early return, legacy base resolution, ready
status check, per-session save and ordered archive continuation.

Exercise partial Git failure, incompatible head, dirty files, timeout,
context cancellation, request disconnect, membership transfer and cleanup
restart. Assert every started read ends before cancellation of archive runs
or mutation. Cover card and sidebar archive through existing entry points.

## Out of scope

No cross-session snapshot reuse, detached work, relaxed authorization, alternate cleanup order, new errors or changes to the archive response.

## Acceptance

- For the eligible delayed pair, both independent reads can start before either completes and median archive duration improves. Report serial fallback, single-session results and total Git calls.
- Snapshots retain their own session, base, head, repository and file evidence. Failed diff writes nothing. Unavailable status retains the existing best-effort outcome.
- The original deadline bounds work. Failure or disconnect cannot leak a read, stop a replacement, double-archive or race worktree removal. Preserve desktop and phone navigation.

## Verification

Use the [measurement protocol](plan.md#measurement-protocol) and run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/service ./internal/orchestrator -run 'Archive|CaptureArchive' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^$' -bench '^BenchmarkTaskArchiveCapture$' -benchtime=1x -count=5)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/kanban/card-menu-delete-archive.spec.ts tests/task/sidebar-immediate-archive.spec.ts tests/task/archive-freezes-task-state.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/kanban/mobile-card-archive-confirmation.spec.ts tests/task/mobile-sidebar-immediate-archive.spec.ts)
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/task_operations_archive_test.go`
- `apps/backend/internal/task/service/handoff_cascade.go`
- `apps/backend/internal/task/service/handoff_cascade_cancellation_test.go`
- `apps/backend/internal/task/service/handoff_cascade_test.go`

## Dependencies

None.

## Risks

A checkout may change between observations. Preserve sequential reads for unsupported runtimes or ambiguous identities. If Git log dominates and overlap does not help, leave the performance result open.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Use TestArchiveGitStatusMetadataPreservesStatusSummary and TestArchiveTaskTree_TransfersSharedEnvironmentFromDepartingOwner. Record lifecycle evidence for concurrent capture and cleanup.

## Results

Completed 2026-12-13, corrected after review. `captureArchiveDiff` now asks the
agent manager for an observation pinned to one execution and one acquired
agentctl client. The pin verifies the execution's task-environment identity
against the environment resolved for the session. Both reads use that one
client; a replacement after the pin cannot change the checkout observed by the
second read. If verification fails, capture skips the snapshot. A fresh lookup
by session ID could return a replacement checkout. Only legacy managers without
the pinning capability retain the diff-only fallback. Equal commit SHAs cannot
establish that two checkouts have the same uncommitted changes.

The diff remains required: a failed or unsuccessful diff cancels and joins the
status read without writing a snapshot. On success, status metadata is attached
only when it is successful, ready, and compatible with the pinned diff's head
and repository evidence. A live merge-base can differ from the stored archive
base after a rebase or base-branch merge; that is not a checkout change and no
longer discards valid status. Tests cover overlap, diff failure, status
failure, incompatible evidence, cancellation, replacement before and after the
pin, shared-environment session separation, and the legacy diff-only fallback.

`BenchmarkTaskArchiveCapture` uses equal 2 ms delays for diff and status and a
serial observer for the baseline:

| Scenario | Median |
| --- | ---: |
| One session, overlapped | 2.52 ms |
| Two sessions sharing an environment, overlapped | 5.00 ms |
| Two sessions sharing an environment, serial | 9.48 ms |

The bench reports four Git calls for the two-session scenarios. Channel-gated
tests prove both pinned reads can be in flight before either completes. The
replacement test changes the live checkout to a second one with identical
commits and different dirty files after the pin; only the first checkout's file
and status metadata are persisted.

```bash
cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/service ./internal/orchestrator -run 'Archive|CaptureArchive' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^$' -bench '^BenchmarkTaskArchiveCapture$' -benchmem -benchtime=1x -count=3
```

All passed. The archive Chromium E2E group (card menu delete/archive, sidebar
immediate archive, archive freezes task state) passed 11 cases; the mobile
archive cases passed inside the 15-case mobile group. Gaps: the benchmark
exercises `captureArchiveDiff` directly rather than the full card/sidebar
archive request, so commit-log and persistence time are not in the table.
Dirty files, request disconnect, membership transfer and cleanup restart are
covered by existing archive/handoff suites rather than new cases.

On 2026-12-14, `TestCaptureArchiveDiffRejectsReplacementBeforePin` reproduced
an unverified read and snapshot write after a rejected pin. After the fix,
the archive tests passed under the race detector, including rejection before
the pin, replacement after the pin and the legacy fallback (AC-TASKS-INTERACTION-LATENCY-004.2).

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -p 1 ./internal/orchestrator ./internal/task/service ./internal/backendapp -run 'Archive|CaptureArchive' -count=1)
```
