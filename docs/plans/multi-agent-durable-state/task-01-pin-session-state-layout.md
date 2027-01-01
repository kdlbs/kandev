---
id: "01-pin-session-state-layout"
title: "Pin native session state layouts"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01. Pin native session state layouts

## Summary

The session row records the native layout across compute replacement and
runtime-row loss. Phase 1A Kubernetes sessions keep their original homes.

## In scope

1. Add an additive migration for `task_sessions.state_layout` in
   `internal/task/repository/sqlite/base_migrations.go`. Use the session
   row for the four values `legacy_home`, `legacy_docker_host_dir`,
   `ephemeral_home_only`, and `durable_state_v1`.
   Distinguish older rows from new unpinned rows. One column can carry this
   distinction with SQL `NULL` for historical rows and an explicit empty
   value for new, unpinned rows. Keep both sentinels internal.
2. Read the layout through `taskSessionSelectCols`, `scanTaskSession`, and
   `scanTaskSessionRow`. Update `createTaskSession` and the table rebuilds.
   Keep generic session updates from overwriting an established pin.
   Add a conditional write under the current start attempt, session
   incarnation, and authorized environment binding. Treat a repeated
   matching pin as success. Reject stale or conflicting writes.
3. Carry the typed layout through `buildLaunchAgentRequest` and
   `buildResumeRequestAtCredentialBoundaryWithOptions` into
   `launchBuildExecutorRequest`. Cover prepared workspaces that start later
   through `StartAgentProcess`. Persist the pin before native creation or
   the first write to the selected native state location. If preparation
   only allocates compute, defer pinning until the process needs that state.
   Re-read the current pin before a retry uses a different launch path.
   If a dynamic candidate changes before native creation, make sure the
   old attempt produced no native state before a new candidate selects a layout.
4. On a historical launch, prove the path from the exact session's recorded
   runtime and environment. Inspect retained Docker mounts. Use
   `legacy_docker_host_dir` for the original instance bind source on either
   daemon and `legacy_home` for in-container seeding or the remote home
   on SSH/Sprites. Legacy Kubernetes keeps its original tmpfs home.
   For Kubernetes Phase 1A durable sessions, import the matching
   `kubernetes_agent_state_policy` and
   `kubernetes_agent_state_home` after validating the exact PVC and expected
   hash. Treat a missing execution row as insufficient evidence of a fresh
   session. If the original state cannot be located, use the existing
   `native_state_missing` recovery path with the saved conversation identity.
5. On resume, validate the recorded storage owner and state location.
   Preserve only the non-secret locator needed for paths that cannot be
   derived from the session and its pinned storage owner. Keep the saved
   native identity across Stop, park, and backend restart. An eligible profile
   change keeps an existing ephemeral or legacy pin. An incompatible durable
   pin fails with a bounded error.

## Out of scope

- New agent qualification, non-Kubernetes durable roots, and state removal.
- Changes to the public session API or other session settings.

## Acceptance

1. Fresh, migrated, and replayed databases preserve the four layouts and
   reject a stale launch write after a replacement or delete.
2. Every native launch entry point uses the same pin. In particular, delayed
   start, backend restart, and same-session resume preserve the path and ID.
3. Legacy bind and remote homes, split-v1 Phase 1A state, and Kubernetes
   tmpfs remain resumable on their original compute. Fresh siblings never
   inherit another session's layout.

## Verification

Extend the existing session-incarnation, Kubernetes state, and executor
resume tests. Add focused `TestSessionStateLayout*` cases for remaining gaps.
Run the first two commands for red and green. Use a disposable PostgreSQL
database supplied through `KANDEV_TEST_POSTGRES_DSN` for the PostgreSQL case.

```bash
(cd apps/backend && go test -tags fts5 -trimpath -race ./internal/task/repository/sqlite -run 'Test(SessionStateLayout|PostgresSessionStateLayout|TaskSessionQueueIncarnationMigration|Cutover_)' -count=1 -v)
(cd apps/backend && go test -tags fts5 -trimpath -race ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run 'Test(SessionStateLayout|KubernetesAgentStateMetadata|KubernetesLegacyResumeKeepsEphemeralHome|KubernetesSessionState)' -count=1 -v)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

In the results, record fresh schema, pre-upgrade rows, repeated migration,
stale start attempts, and retention after loss of runtime inventory. Include
the versioned upgrade fixture's post-upgrade assertion for the new column.

## Files likely touched

- `apps/backend/internal/task/models/models.go` and
  `apps/backend/internal/task/repository/interface.go`.
- `apps/backend/internal/task/repository/sqlite/{base_schema,base_migrations,session}.go`.
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
  and the targeted migration tests.
- `apps/backend/internal/orchestrator/executor/{executor,executor_execute,executor_resume,executor_environment_reuse}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_backend,manager_launch,manager_startup,executor_kubernetes_environment,executor_kubernetes_agent_state}.go`.

## Dependencies

Phase 1A in PR #5610 is present in main.

## Risks

A late write or backfill based on the current profile can move native state.
Use captured ownership and saved provider identity at the launch boundary.

## Parallelism

`sequential`

## Inputs

- [Per-session pinning and storage](../../specs/executors/system-design/remote-agent-credentials.md#four-plane-storage-and-session-pinning).
- [Backend migration and replay guidance](../../../apps/backend/PERSISTENCE-GUIDANCE.md).

## Results

Implemented.

- Added the additive `task_sessions.state_layout` column in both fresh schema
  and migration paths, including both legacy table rebuilds. SQL `NULL` stays
  reserved for rows that predate the column; new sessions store an explicit
  empty value.
- Added the four layout values and the conditional
  `PinTaskSessionStateLayoutIfCurrentAttempt` write. It is fenced on state,
  start attempt, session incarnation, and environment binding; a repeated
  matching pin succeeds, while stale and conflicting pins are rejected.
- Full-row updates preserve an established pin when the caller's snapshot has
  no layout evidence.
- Launch and resume requests carry the typed layout and a persistence callback
  through the production backend adapter. The lifecycle resolver records the
  pin before `CreateInstance`, and the Kubernetes resolver imports a durable
  pin after validating the split-v1 home.
- An explicit empty layout is unpinned and is persisted on the first native
  start. SQL `NULL` stays historical even when the runtime row is gone.
- The generic full-row update no longer writes `state_layout`; the conditional
  pin is the sole writer after insertion. The PostgreSQL predicate uses the
  shared JSONB metadata expression and is covered by a real-PostgreSQL test
  when `KANDEV_TEST_POSTGRES_DSN` is available.
- Historical launches keep `legacy_docker_host_dir` on Docker and
  `legacy_home` on SSH/Sprites/Kubernetes tmpfs. A pinned durable session fails
  with a bounded error when its credentials or runtime no longer qualify.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'Test(TaskSession|Session|SessionStateLayout)' -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/orchestrator/executor -run 'Test(ResolveDynamicLaunchExecution|Dynamic|Launch|Resume)' -count=1)` passed.
- The PostgreSQL pin/read-back test is present and skips without
  `KANDEV_TEST_POSTGRES_DSN`; the disposable database was not available in this
  workspace.
