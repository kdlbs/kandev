---
id: "01-normalize-archived-inherit-children"
title: "Normalize archived inherited children"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-DELETE-ARCHIVED-INHERIT-CHILDREN-001
acceptance_criteria:
  - AC-TASKS-DELETE-ARCHIVED-INHERIT-CHILDREN-001.1
  - AC-TASKS-DELETE-ARCHIVED-INHERIT-CHILDREN-001.2
  - AC-TASKS-DELETE-ARCHIVED-INHERIT-CHILDREN-001.3
system_design:
  - ../../specs/tasks/system-design/delete-archived-inherit-children.md
---

# Task 01: Normalize archived inherited children

## Summary

Normalize archived inherited children during a non-cascade delete and report a
lost guard as a typed conflict.

## In scope

- `normalizeNoCascadeChildren` guard without `RequireTaskNotArchived`.
- `TaskDeleteChildWorkspaceConflictError` and its reason classification.
- `handleNotFound` and `wsDeleteTask` conflict mapping.
- Error text without the repeated cause, and delete log fields.
- Conditional restoration of child state changed by this delete.
- Explicit null parent fields on detached-child events.

## Out of scope

- Cascade delete, preflight, and stamping paths.

## Acceptance

- An archived inherited child, with or without a marker, ends up a root task in
  `shared_group` with no marker keys and stays archived; the delete succeeds.
- A lost guard returns the typed conflict naming the child and reason, and the
  error text names the cause once.
- REST maps the conflict to `409` with `error_code`, `child_task_id`, and
  `reason`.
- WebSocket maps the same conflict to `CONFLICT` with the same details.
- A conflict restores only child changes that succeeded in this delete. It
  preserves competing child edits.
- A child moved to another parent during the operation stays there, and an
  attached child prevents deletion of its root.
- A detached child event includes `parent_id: null`.

## Verification

```bash
# From apps/backend:
go test -trimpath -tags fts5 -p=1 ./internal/task/service -run '^TestDeleteTaskTree' -count=1
go test -race -trimpath -tags fts5 -p=1 ./internal/task/service -run 'TestDeleteTaskTree_NoCascade|TestRestoreNoCascadeChild|TestTaskDeleteChildConflictHasCompensationErrors' -count=1
go test -trimpath -tags fts5 -p=1 ./internal/task/handlers -run 'TestHandleNotFound_TaskDeleteChildConflictHidesCompensationError|TestWSDeleteTaskJoinedChildConflictKeepsDetails|TestErrorsAreClassifiable' -count=1
go test -race -trimpath -tags fts5 -p=1 ./internal/task/repository/sqlite -run 'TestTaskHierarchyAdmissionDeletionCompensation' -count=1
# From the repository root:
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/service/handoff_cascade.go`
- `apps/backend/internal/task/service/handoff_service.go`
- `apps/backend/internal/task/service/handoff_workspace_orphan.go`
- `apps/backend/internal/task/service/task_delete_errors.go`
- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/models/workspace_orphan.go`
- `apps/backend/internal/task/service/service_events.go`
- `apps/backend/internal/task/handlers/errors.go`
- `apps/backend/internal/task/handlers/task_ws_handlers.go`
- `apps/backend/internal/task/service/handoff_cascade_no_cascade_regression_test.go`
- `apps/backend/internal/task/service/handoff_cascade_test.go`
- `apps/backend/internal/task/service/handoff_workspace_test.go`
- `apps/backend/internal/task/handlers/task_delete_child_conflict_test.go`
- `apps/backend/internal/task/handlers/task_lifecycle_postcommit_test.go`
- `apps/backend/internal/task/handlers/task_ws_handlers_test.go`

## Dependencies

- None.

## Risks

- See the plan.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/tasks/requirements/delete-archived-inherit-children.md)
- [System design](../../specs/tasks/system-design/delete-archived-inherit-children.md)
- [Guarded write design](../../specs/tasks/system-design/orphaned-workspace-guarded-metadata-write.md)

## Original source results

The following results belong to the original integrated source and are retained
as history. They do not claim verification of this independent upstream port.


- RED at base `e29a5b364` with the fix reverted to
  `guard.RequireTaskNotArchived = true` in a scratch worktree (new tests copied
  in unchanged): both subtests of
  `TestDeleteTaskTree_NoCascadeNormalizesArchivedInheritParentChild` failed with
  `normalize workspace mode for child delete-archived-child before delete:
  workspace metadata changed concurrently (child_workspace_changed)`. The
  lost-guard and handler tests passed, as controls.
- GREEN from `apps/backend`:
  `go test -trimpath -tags fts5 -p=1 ./internal/task/service -run 'TestDeleteTaskTree_NoCascade' -count=1`
  passed (9 tests, including both archived-child subtests and the typed-conflict
  test, `ok ... 0.820s`).
  `go test -trimpath -tags fts5 -p=1 ./internal/task/handlers -run 'TestHandleNotFound_TaskDeleteChildConflictIsConflict|TestErrorsAreClassifiable' -count=1`
  passed (`ok ... 0.088s`), so the variadic `handleNotFound` signature keeps
  every existing call site and classification working.
- `gofmt -l` on the touched files: no output.
  `bash scripts/lint-go-changed <files>`: 0 issues.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.

## Upstream port validation

The independent port reproduced both archived-child failures by restoring only
the original unarchived guard in a disposable overlay (service 0.457s). The
candidate passed the same real SQLite cases with race detection, together with
the typed lost-guard case and existing no-cascade, compensation and reparenting
controls (service 1.718s). The HTTP joined-error conflict mapping and existing
error classification checks passed in the same selected run (handlers 1.176s).

The existing documentation coverage evaluator returned covered with no errors.
The WebSocket mapping was reviewed against the same typed error/details helper.
At that point the port added no permanent test or collection rule; its explicit
temporary overlays were removed after delivery. Original source results above
remain history.

## Review follow-up: compensation error priority

A vanished child can add a not-found error during compensation to its typed
child-deleted conflict. HTTP and WebSocket classification must retain the typed
conflict and child details instead of reporting the existing parent missing.
The change moves that classification before generic not-found while preserving
authorization, consent, and plain missing-root behavior. Product comments state
the invariant; the detailed cause remains in this work order.

The disposable baseline reproduced HTTP 404 and WebSocket NOT_FOUND for the
joined typed conflict (0.085s); plain missing-root controls passed. The candidate
returned HTTP 409 and WebSocket CONFLICT with the child ID, reason and error
code. Those four cases and existing classification, delete-authorization and
client-disconnect controls passed together with race detection (1.142s).
This was the state before the current review follow-up added permanent tests.

## Current review follow-up: guarded compensation and event state

The delete service now tracks each successful child normalization and the IDs
returned by the parent reparent update. It restores only those writes. The
repository checks the expected parent and each workspace field written by this
delete in one transaction. It restores each field that still has the expected
value. It preserves any field with a newer value and can still restore the
other fields. A conflict response uses the typed message and details. Joined
compensation errors stay in server logs. The detached-child update event sends
`parent_id: null`; an event for a child moved to another parent includes the
current parent.

Permanent tests cover archived inherited children with and without markers,
compensation after a competing writer, detached-child event payloads, and joined
HTTP and WebSocket conflict errors.

### Verification results

From `apps/backend`:

- `go test -trimpath -tags fts5 -p=1 ./internal/task/service -run '^TestDeleteTaskTree' -count=1` passed (`0.407s`).
- The race-enabled service regressions passed (`1.797s`).
- The race-enabled SQLite hierarchy compensation control passed (`1.286s`).
- The HTTP, WebSocket, and error-classification handler tests passed (`0.041s`).
- `bash scripts/lint-go-changed <changed-go-files>` reported 0 issues.

From the repository root:

- `python3 scripts/list-docs.py validate` validated 461 decisions and 2,093 specifications.
- `python3 scripts/lint-spec-files.test.py` passed all 36 tests.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.
