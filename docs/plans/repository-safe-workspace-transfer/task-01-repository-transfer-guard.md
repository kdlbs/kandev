---
id: 01-repository-transfer-guard
title: Resolve and atomically remap repository bindings
status: pending
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-001
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-005
acceptance_criteria:
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.2
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.3
system_design:
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-repository-bindings.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-web-recovery.md
---

# Task 01: Resolve and atomically remap repository bindings

## Summary

Add the atomic repository remap to the existing shared transfer command.
Use a real SQLite/Web transaction for RED: two task repositories, a session
and environment slots still resolve to the source after the old transfer.

## In scope

- Enumerate destination candidates with existing identity normalization; build
  and revalidate the reference catalog under the transfer reservation. Cover
  task, session, environment, ledger, supported provider observations and live
  review anchors. Keep history and stable identities.
- Map repository failures to the existing Web result/replay boundary without
  changing MCP errors or authorization.

## Out of scope

Storage handoff, runtime quiescence proof (02), provider-action migration,
and UI copy (03). Do not expose a successful path without 02's eligibility gate.

## Acceptance

1. `TestTransferTaskRepositoryBindings` and `TestPostgresTransferTaskRepositoryBindings`
   prove a real remap and receipt replay. IDs, branches, history, and observation
   identity remain stable; every operational reference resolves to the
   destination. Include an active and a deleted slot on verified shared local
   backing. After the move, `CreateWorktree` reactivates the deleted slug in
   place in the destination with the same common directory and branch head.
   Once quiescent, the task can move back with no duplicate slot or collision.
2. Reject an unknown in-scope reference, stale mapping, source drift, ambiguous
   match and slot collision, with no placement or binding change. An unknown
   row for an unrelated task does not block the transfer.
3. Authorized HTTP distinguishes mapping/runtime busy (retryable) from unsupported
   context (terminal); exact check and receipt precedence still hold. MCP remains
   non-disclosing. An infrastructure read failure is not a terminal rejection.
   On both dialects, change a destination candidate or registration revision
   between preflight and reservation without changing the request's source
   predicate. Verify a retryable 409 and a `conflict`, not `failed`, audit row.
   The same key can commit once the mapping is provable and then replay.

## Verification

```sh
: "${KANDEV_TEST_POSTGRES_DSN:?Set a disposable PostgreSQL test DSN}"
(cd apps/backend && go test -race -tags fts5 ./internal/task/repository/sqlite ./internal/task/service ./internal/task/handlers ./internal/mcp/handlers -run 'Transfer|ProviderIdentity|ResolveRepoInput' -count=1)
```

## Files likely touched

- `apps/backend/internal/task/service/service_tasks.go`, `service_transfer.go`
  and `internal/task/repository/sqlite/repository_entity.go` for identity lookup.
- `internal/task/repository/sqlite/task_transfer.go`, `task_transfer_relations.go`,
  `task_transfer_projection_catalog.go` and transfer store tests.
- `internal/task/repository/repoerrors/task_transfer.go`, durable rejection,
  human HTTP transfer adapter and its tests.

## Dependencies and risks

None. Integrate with 02 before shipping. The same candidate set and live
reference classification must drive reservation, validation and remap.

## Results

Pending.
