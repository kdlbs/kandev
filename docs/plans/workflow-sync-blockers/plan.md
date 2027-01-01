---
created: 2026-12-14
status: implemented
requirements:
  - REQ-TASKS-SYNC-BLOCKERS-001
system_design:
  - ../../specs/tasks/system-design/workflow-sync-blockers.md
legacy_specs: []
---

# Implementation Plan: Resolve Workflow Sync blockers

## Overview

[Issue #5870](https://github.com/kdlbs/kandev/issues/5870) extends the
[task contract](../../specs/tasks/requirements/workflow-sync-blockers.md).
First expose the blockers, then prove idle entry, then connect both to settings.

## Scope

Include per-task links, Move, Archive and next-sync cleanup. Exclude bulk
operations, removed steps, automatic resync and changes to unrelated menus.

## Technical approach

Read-only reproduction: sync old/build.yml with workflow Build and two tasks.
Replace it with new/build.yml defining Build. The source path changes syncKey,
so deleteVanishedWorkflows checks the old ID. CountTasksByWorkflow returns only
a number. The retained workflow test asserts a warning string. RecordSyncStatus
stores strings and WarningsAlert renders list text, losing the ID needed to
distinguish the two. Change workflow currently submits no idle option.

Follow the [design](../../specs/tasks/system-design/workflow-sync-blockers.md).
Reuse the config read, task actions and one-shot move mechanism. Live lookup
avoids storing stale titles. A successful action does not itself delete a workflow.

| Provider | Config and sync transport | Identity | Evidence |
| --- | --- | --- | --- |
| GitHub | GET config, POST sync and polling | host, owner, repo | desktop flow |
| GitLab | GET config, POST sync and polling | project path | phone flow |

Both return the same groups. Older responses retain text warnings.

## ASCII UI preview

UI-01, Workflows settings after sync, criteria 1 through 4. Today the warning
only gives a name and count. The proposed warning scrolls with the page.

```text
Desktop
Build | old/build.yml | #a13f
[Review logs]                  [Move] [Archive]
[Check release]                [Move] [Archive]

Phone
Build | old/build.yml | #a13f
[Review logs]
[Move] [Archive]

Move form on both
Workflow [Build | new/build.yml v]
Step     [Review                v]
[x] Move without starting the agent
[Cancel]             [Change workflow]

Pending   [Review logs] [Moving...] [Archive disabled]
Error     Could not refresh tasks. [Retry]
Resolved  No blocking tasks left.  [Sync now]
```

Keep identity, linked titles, action order and a reachable submit button.
Paths and IDs are illustrative. Wrap long titles, use distinct ID prefixes,
stack controls on phones and reuse the full-height phone form. Verify keyboard
navigation, touch targets and focus return in the rendered scenarios below.

## Tests

For REQ-TASKS-SYNC-BLOCKERS-001, use the exact test files and cases in each
linked work order. Task 01 covers AC-TASKS-SYNC-BLOCKERS-001.1 and the deletion
guard, task 02 covers AC-TASKS-SYNC-BLOCKERS-001.3, and task 03 covers
AC-TASKS-SYNC-BLOCKERS-001.1 through AC-TASKS-SYNC-BLOCKERS-001.4 together.

## E2E tests

Under apps/web/e2e/tests/workflow, implement UI-01 for criteria 1 through 4.

- chromium, workflow-sync-blockers.spec.ts, "resolves a replaced workflow":
  force sync, reload, follow a title, cancel archive, then archive one task.
  Move another to the same-name replacement with auto-start enabled. Assert
  placement and zero new sessions or runs after entry processing. Sync again
  and verify only the old workflow and its warning disappear.
- mobile-chrome, mobile-workflow-sync-blockers.spec.ts, "resolves blockers on phone":
  load a polled warning, verify long titles and reachable actions, exercise a
  failed action and retry, move idle, archive the remainder and resync.

## Work orders

- [x] [Task 01: Return live blockers with sync status](task-01-blocker-status.md)
- [x] [Task 02: Guarantee idle cross-workflow entry](task-02-idle-entry.md)
- [x] [Task 03: Resolve blockers from Workflows settings](task-03-settings-actions.md)

## Verification results

- `go build ./...` (apps/backend): passed.
- `go test ./internal/workflowsync ./internal/workflow/service ./internal/task/service`:
  passed. New cases include `TestBlockedWorkflowStatus`,
  `TestWorkflowSyncBlockers`, `TestWorkflowChangeIdleEntry` and the store
  upgrade round trip.
- `go test ./internal/orchestrator -run TestIdleWorkflowChangeBeforeDeferredLaunch`:
  passed.
- `go test ./internal/persistence/storeconformance`: passed.
- `go run ./cmd/sqlguard ./internal`: passed.
- Targeted Vitest suites for the status banner, lifetime hook, blocker refresh,
  config fencing, change-workflow submit and change-workflow hook: 71 passed.
- `pnpm run typecheck` and targeted Oxlint: passed.
- `pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-sync-blockers.spec.ts`:
  passed.
- `pnpm e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-sync-blockers.spec.ts`:
  passed.

### PostgreSQL CI follow-up

The organization-secret cancellation test now verifies that the canceled
transaction releases its pool slot before measuring subsequent reads. This
changes only test synchronization. With an isolated PostgreSQL 16 test DSN,
the following command passed all 20 runs from `apps/backend`:

```bash
go test -trimpath -tags fts5 ./internal/backendapp -run '^TestOrgSecretPostgresSingleConnectionCancellationReleasesTransaction$' -count=20 -v
```

### Archive review follow-up

With `KANDEV_TEST_POSTGRES_DSN` pointing to PostgreSQL 16, the following
command passed from `apps/backend`, including both SQLite and PostgreSQL
guard tests. A concurrent root move left the entire tree active.

```bash
go test -trimpath -tags fts5 ./internal/task/handlers ./internal/task/service -run 'Archive|Cascade' -count=1 -v
```

`bash scripts/pr-state.test.sh` passed. The compact snapshot for PR #5883
exposed the [review blocker](https://github.com/kdlbs/kandev/pull/5883#issuecomment-7711935567)
even though the review thread list was empty.

## Risks

Preserve warning indexes when combining sources. Never launch deferred work
before checking idle intent. Discard stale workspace responses.
