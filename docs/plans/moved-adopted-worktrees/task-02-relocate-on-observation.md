---
id: "02-relocate-on-observation"
specification_version: 1
title: "Relocate moved worktrees on observation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.5
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.7
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
---

# Task 02: Relocate moved worktrees on observation

## Summary

When a snapshot shows an adopted worktree at a new path, update its existing attachment in place.
Process each snapshot in the order relocate, retire, adopt.

## In scope

- The relocation operation, its transactional repository method, and the subscriber order.
- Nested exclusion, `task.updated`, and rescan after relocation.

## Out of scope

- Launch and resume (Task 03). Kandev-created roots.

## Acceptance

- A moved worktree keeps its task repository ID, environment row ID, worktree ID, and base branch.
- A path outside the task root, or one the user detached, is not used; the old root retires.
- A failed transaction leaves both rows unchanged.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/repository/sqlite/worktree_origin_test.go","apps/backend/internal/task/service/worktree_observed_subscriber.go","apps/backend/internal/task/service/service_worktree_adoption.go","apps/backend/internal/task/service/service_worktree_adoption_test.go","apps/backend/internal/task/repository/sqlite/detached_worktrees.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/service/service_worktree_relocation.go","apps/backend/internal/task/service/service_worktree_relocation_test.go","apps/backend/internal/task/service/worktree_observed_worker.go"],"scenarios":[{"id":"observed-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.7"],"owner":"02-relocate-on-observation","setup":"adopt a linked worktree with a custom base branch","action":"run git worktree move and deliver one snapshot","expected":"one root at the new path with the same IDs and base branch","check":"Go service test with real Git and SQLite","surfaces":[]},{"id":"ineligible-move","ac":["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.5","AC-TASKS-AGENT-WORKTREE-ADOPTION-003.7"],"owner":"02-relocate-on-observation","setup":"adopt two worktrees and detach one candidate path","action":"move one outside the root and one to the detached path, then deliver a snapshot","expected":"both old roots retire and neither new path is attached","check":"Go service test with real Git and SQLite","surfaces":[]}]}
```

## Verification

Most consequential failure: the move creates a second root or loses the comparison base.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/service -run 'WorktreeObserved|AdoptWorktree|DetachTaskRepository' -count=1)
bash scripts/lint-go-changed apps/backend/internal/task/service/worktree_observed_subscriber.go apps/backend/internal/task/service/service_worktree_adoption.go apps/backend/internal/task/repository/sqlite/detached_worktrees.go
```

## Files likely touched

- `apps/backend/internal/task/service/worktree_observed_subscriber.go`
- `apps/backend/internal/task/service/service_worktree_adoption.go`
- `apps/backend/internal/task/repository/sqlite/detached_worktrees.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/service/service_worktree_adoption_test.go`

## Dependencies

None. Real moves reach this code reliably only after Task 01.

## Risks

- The subscriber loads rows once. Reload them after relocation and retirement, before adoption.
- The task service test package needs about 7 GB to compile. Run nothing heavy beside it.

## Inputs

- [Moved worktrees design](../../specs/tasks/system-design/agent-worktree-adoption.md#moved-worktrees)
- `worktree_observed_subscriber.go`: `processWorkspaceWorktreesObserved`, `retireMissingAdoptedRoots`.
- `service_worktree_adoption.go`: `inspectAdoptableWorktree`, `taskRepositoryForEnvironmentRow`.
- `detached_worktrees.go`: `DetachTaskRepositoryAttachment`, the transaction pattern.
- `TestWorktreeObserved_DetectsThenRetiresMissingRoot`, the test to extend from.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "observed-move",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "4f052f2338958b7dc4bec62369605a627a6ec7b97cbc3b3defd3c2ca51a69aef",
    "observed": "The moved root kept its attachment ID and base branch. A move seen during a recovery claim left the row unchanged and relocated after the claim was released.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log",
      "~/.cache/kdev-control/runs/moved-worktrees-qa/admission.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log": "9be478bf39d6f59262c8acffa2971da674defd0f1eeee244557019288e837844",
      "~/.cache/kdev-control/runs/moved-worktrees-qa/admission.log": "7d07af51e7439f655589bb0e718aa415a377fe2f73998172eef6ff57522e07f8"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-move",
    "attempt": 1,
    "revision": "PR #6593 head fb49f840ee plus the QA fixes committed with this record",
    "digest": "4f052f2338958b7dc4bec62369605a627a6ec7b97cbc3b3defd3c2ca51a69aef",
    "observed": "A move outside the root and a move to a detached path both retired the old root and attached nothing.",
    "evidence": [
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/moved-worktrees-qa/service.log": "9be478bf39d6f59262c8acffa2971da674defd0f1eeee244557019288e837844"
    },
    "verdict": "pass"
  }
]
```

- Added transactional `RelocateTaskRepositoryAttachment` updating the active environment inventory row and matching task attachment in one transaction.
- Added the shared adopted-root relocation operation, observation candidate matching, nested exclusion move, `task.updated` publication, and live-session rescan.
- Subscriber now processes snapshots in relocate, retire, adopt order and reloads environment rows after relocation and retirement.
- `go test -trimpath -tags fts5 ./internal/task/service -run 'WorktreeObserved|AdoptWorktree|DetachTaskRepository|ReconcileMovedWorktrees' -count=1` and the sqlite relocation tests: passed.
- `bash scripts/lint-go-changed` on the changed Go packages: 0 issues.
- Physical-device validation is not applicable: this task changes backend observation and
  persistence only, with no UI layout or touch behavior.
