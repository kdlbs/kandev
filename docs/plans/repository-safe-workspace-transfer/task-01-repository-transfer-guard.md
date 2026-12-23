---
id: 01-repository-transfer-guard
title: Resolve and atomically remap repository bindings
status: done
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

Implemented on `feature/implement-repository-oax`, rebased on upstream main
`472190ae32`. The counts below predate the rebase; the last entry has the
result after it.

- The store reads one reference catalog for preflight, reservation, and remap
  (`task_transfer_repositories.go`): task repositories, session bindings, every
  slot of owned and session environments regardless of status, delivery ledger,
  GitHub/GitLab PR and MR observations, and review-finding anchors. Discovery
  fails closed on any other `repository_id` column or foreign key to
  `repositories` reachable through task, owner task, session, environment or
  change set. Rows of unrelated tasks are ignored.
- Environment recovery operations and artifacts, provider mutation claims and
  automation state, plugin instances, and turn-history cleanup intents report
  `repository_runtime_busy`. Settled turn provenance, the immutable inventory
  recovery fence, and the unread legacy `task_environments.repository_id`
  column of migrated databases are left unchanged.
- Under the reservation, these cases report `repository_context_unsupported`:
  drift, a shared or foreign environment, a bound branch policy, an
  unclassified reference, or a provider identity mismatch. Changed
  registrations or candidates, and a missing, ambiguous or shared target,
  report `repository_mapping_required`. A changed inventory or environment
  generation, a missing proof or authority rows report
  `repository_runtime_busy`. For a repository-backed move, PostgreSQL also reserves `repositories`,
  `task_environment_repos`, and catalog relations with the existing `NOWAIT`
  lock.
- The remap rewrites live IDs in place after the placement update. It verifies
  that every reference names a destination registration before the census and
  receipt.
- Service preflight and the reservation share
  `models.CompareTaskTransferProviderIdentity`. An explicit provider scope
  bounds its identity: when either side is scoped, only two scoped
  registrations that both carry an ID compare conclusively, and anything less
  is unproved. Unscoped bare IDs compare within their normalized provider host
  (an empty host means the public GitHub or GitLab origin). Unequal IDs never
  fall back to a name match. Only an unscoped side without an ID falls back to
  the verified host, owner, and name. A confirmed different provider resource
  on a PR/MR observation is `repository_context_unsupported`; an unprovable
  one is `repository_mapping_required`.
- Registration kind comes from `SourceType`; a legacy row without one is local
  only when it records a path. Provider registrations match by identity and a
  verified destination GitHub/GitLab origin, whatever managed cache path either
  side records. A local registration matches only a local registration with the
  same Git common directory. A mapping is not proof of reusable storage.
  Work order 02 supplies the storage and quiescence gate that admits a move.
- `repository_mapping_required` and `repository_runtime_busy` are non-terminal
  for durable Web attempts. The HTTP adapter allowlists all three codes; MCP is
  unchanged.
- The shared `seedTaskTransferFixture` is now repository-free, because its
  source attachment is a repository-backed task under this contract.
- A source attachment carrying `remote_contribution` metadata is refused as
  `repository_context_unsupported` under the reservation and stays in place.
  Any non-null value counts, valid or malformed, as does unreadable metadata.
  The binding is never interpreted or copied. Ordinary attachment metadata
  stays eligible. Runtime credential leases and brokerage remain with 02.

Verification (SQLite plus disposable PostgreSQL 18, DSN set, no skips):

- RED at the base: `TestTransferTaskRepositoryBindings` and its PostgreSQL
  counterpart moved placement but left all nine references on source
  registrations. Every rejection case committed instead of rejecting.
  `TestHTTPTransferConflictCodeDistinguishesRepositoryReasons` returned
  `transfer_unsupported`. Before the preflight existed, the ambiguous-mapping
  service test got `repository_runtime_busy` and the mapping table had no proof.
- GREEN: the verification command passed with
  `go test -race -tags fts5 … -run 'Transfer|ProviderIdentity|ResolveRepoInput'`.
  `sqlite`, `service`, `handlers`, and `mcp/handlers` all passed: 325 passed,
  0 skipped, and 17 PostgreSQL tests executed.
- Remote contribution follow-up: before the guard, a durable transfer with a
  valid or malformed persisted binding committed on both dialects. After it,
  `TestTransferTaskRepositoryRemoteContributionIsUnsupported` and its
  PostgreSQL counterpart pass. Each asserts a terminal `failed` audit row with
  no change to placement, bindings or the binding metadata.
- Provider identity follow-up: before the shared comparison, the service
  mapped bare GitHub IDs `1` and `2` by owner and name. A destination-only ID
  backfill also made the PR watch a terminal refusal on both dialects. After
  it, the bare-mismatch and one-sided preflight cases pass.
  `TestTransferTaskRepositoryOneSidedProviderIDStaysRetryable` and its
  PostgreSQL counterpart get `repository_runtime_busy` with one `conflict` row
  and no `failed` barrier while unattested. The same key then commits and
  remaps the watch with the internal attestation. Two different IDs stay
  `repository_context_unsupported`.
- Round-2 follow-up: before the fix, scoped-against-unscoped comparisons
  matched or mismatched by name. Provider registrations with a recorded cache
  path on either side or both did not map, and a scoped destination mapped to
  an unscoped source. After it, `TestCompareTaskTransferProviderIdentity` in
  `internal/task/models` passes: scoped against no ID or a bare same ID is
  unproved; scoped equal and different IDs; bare IDs on equivalent and on
  different hosts; and the default GitLab origin. The cache-path and
  scoped-against-unscoped preflight cases also pass.
- `golangci-lint run` passed on the touched packages.
- Two defects found while implementing 02, both corrected there. A
  repository-free move on PostgreSQL also reserved `repositories`,
  `task_environment_repos` and the recovery tables, so unrelated repository
  work could refuse it; those relations are now reserved only for a
  repository-backed move. Two catalog readers built SQL that `cmd/sqlguard`
  rejects; they now use the shared `internal/db` helpers.
- After the rebase and 02, the verification command plus `internal/task/models`
  passed with `-race`: 484 passed, 0 skipped, 17 top-level PostgreSQL tests.
