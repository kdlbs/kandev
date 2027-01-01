---
id: "01-slot-contract"
title: "Declare and bind workspace profile inputs"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-004
acceptance_criteria:
  - AC-WORKSPACES-PROFILE-SLOTS-001.1
  - AC-WORKSPACES-PROFILE-SLOTS-001.2
  - AC-WORKSPACES-PROFILE-SLOTS-001.3
  - AC-WORKSPACES-PROFILE-SLOTS-001.4
  - AC-WORKSPACES-PROFILE-SLOTS-004.3
  - AC-WORKSPACES-PROFILE-SLOTS-004.4
system_design:
  - ../../specs/workspaces/system-design/workspace-profile-slots.md
---

# Task 01: Declare and bind workspace profile inputs

## Summary

Deliver a native, versioned metadata contract for declaring slots and binding eligible workspace credentials. This is the persistence and authorization prerequisite for runtime consumers; unsupported required slots must fail closed until their consumer is implemented.

## In scope

- Extend native env/provider source DTOs/models and profile stores, create/update/copy/import projections; server-owned opaque IDs and explicit mutually exclusive source intent.
- Workspace binding read/patch contract with atomic batches, explicit bound/unbound state and revision in reads (0 for never bound), retained monotonically increasing tombstone revision across unbind, workspace `secret.manage`, explicit Shared/Org ownership filter, and current tenant/manager checks.
- Use existing profile and workspace/secret lock owners. Check semantic declaration identity; provider URL changes regenerate its slot. Add reference/deletion/privacy projections and cleanup through existing owners; immutable owning profile kind/ID on binding rows is server-derived for enumeration/cleanup only. Inert old-slot rows are not active secret references. No values or grants in binding rows.
- SQLite/PostgreSQL migrations, table rebuild preservation, requiredstores/conformance and explicit-tag fixture/manifest updates; backup/clone/import/export and downgrade contract. No binding authority copied.

## Out of scope

Credential delivery, rendered UI, live configuration, and new transport or policy owners.

## Acceptance

1. Native API/store round-trips source intent and identity, with old payloads/rows unchanged; copies and remove/recreate cannot reuse authority. Source-ID reuse by a stale clone client is rejected; marker omission cannot implicitly convert an existing slot. Auth-disabled local Shared binding/use and ownership rejection remain covered.
2. Binding-revision conflicts, known-stale declarations, and manager demotion at writer wait fail atomically; a concurrent cross-store slot replacement may leave only inert old-ID rows, never bind the replacement; unrelated label edits preserve bindings. Unbind/rebind cannot reset revision and admit stale updates. Personal/foreign/ineligible choices never bind.
3. Fresh/legacy/rebuilt stores preserve fields and timestamps; required-store and SQLite/PostgreSQL conformance pass. No runtime use record is written by configuration operations.

## Verification

Run from repository root. Use the maintained `WorkspaceProfileSlot`, `WorkspaceProfileBinding`, and `ProfileSecretBinding` test families; the last includes persistence and PostgreSQL authorization-after-wait regressions. The PostgreSQL DSN must point to the repository's disposable test database and must not be printed.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/settings/controller ./internal/agent/settings/store ./internal/task/service ./internal/task/handlers ./internal/task/repository/sqlite -run 'WorkspaceProfileSlot|WorkspaceProfileBinding|ProfileSecretBinding|ProfileWorkspaceSlot|ProfileCredentialSource' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/persistence/requiredstores ./internal/persistence/storeconformance -count=1)
: "${KANDEV_TEST_POSTGRES_DSN:?Set an isolated PostgreSQL test DSN}"
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite ./internal/agent/settings/store ./internal/persistence/storeconformance -run 'WorkspaceProfileSlot|WorkspaceProfileBinding|ProfileSecretBinding|ProfileWorkspaceSlot|ProfileCredentialSource|Upgrade|Conformance' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use deterministic writer barriers and two PostgreSQL connections for stale removal/ABA and demotion, not sleeps. Extend the registered upgrade fixture named by native persistence guidance; record exact test methods/results. Run `bash scripts/lint-go-changed <actual-changed-go-files>` on the task's real paths after tests stabilize.

## Files likely touched

- `apps/backend/internal/task/models/models.go`, `internal/task/repository/sqlite/`, `internal/task/service/`, `internal/task/handlers/` under `apps/backend/`.
- `apps/backend/internal/agent/settings/{models,dto,controller,store}/`.
- `apps/backend/internal/persistence/{requiredstores,storeconformance}/`; native external profile adapter/contracts if they project changed fields.

## Dependencies

None. Read the [system design](../../specs/workspaces/system-design/workspace-profile-slots.md#native-sources-and-binding-api) and [identity ADR](../../decisions/2026-12-09-workspace-profile-slot-identity.md). Confirm the semantic input and binding write boundary before runtime integration.

## Risks

Profile and task storage are distinct owners. A binding to an old ID may be inert after a concurrent replacement; it must never attach to the replacement. Avoid a distributed transaction or broad updated-at fence. Keep policy/destination checks within their existing owners.

## Parallelism

`sequential`

## Inputs

Requirements 001/004, native profile CRUD/copy, `GetBindableForWorkspace`, workspace handlers, step-2 commit `6511c9b6`, persistence guidance.

## Results

Implemented native Agent env/provider and Executor env declarations, server-generated opaque IDs, copy/recreate identity fences, provider-destination identity, and metadata-only workspace GET/PATCH APIs. Binding persistence uses atomic CAS batches, revision tombstones, immutable cleanup ownership, existing workspace writer/advisory lock, and active-reference cleanup. Managers bind only current eligible Org/local Shared secrets; collaborators receive safe summaries.

Focused declaration/controller/store/service race suites passed. Full required-store/upgrade conformance passed for SQLite and PostgreSQL; independent PostgreSQL writer-lock demotion, stale-batch rollback, transfer lock compatibility, tombstones, owner immutability, and no-op checks passed. An initial executable native integration exposed a nested SQLite writer during Org eligibility; validation now precedes the binding transaction, with current manager/declaration/CAS checked after writer admission and secret authority checked again on release. Final integrated changed-Go lint passed for all 88 changed Go files; SQL guard passed.


### Required-command receipts

The verification recipes above were corrected during PR review to include the actual binding test names. Do not infer execution of a literal command from aggregate coverage.

| Required command | Recorded outcome |
| --- | --- |
| Focused grouped race recipe, corrected selector | Not run as that single corrected command. Native declaration/controller/DTO/service/HTTP race checks and the separate binding persistence command ran as recorded in task 05. |
| Full `requiredstores` / `storeconformance` race recipe | Historical SQLite/PostgreSQL suites passed before publication integration; the exact literal command receipt was not preserved. Not rerun for this review batch. |
| Isolated PostgreSQL DSN prerequisite | Satisfied by an owned disposable PostgreSQL 17 test container for review follow-up; DSN is not published. |
| Corrected PostgreSQL profile/conformance recipe | Not run as that single corrected command. Separate independent-connection profile-source, binding persistence, authorization-after-wait, and deletion-race checks are recorded in task 05. |
| `go run ./cmd/sqlguard ./internal` | Historical pass; review follow-up result recorded in task 05. |
| `python3 scripts/list-docs.py validate` | Historical pass; final follow-up result recorded in task 05. |
| `python3 scripts/lint-spec-files.py --all` | Historical pass; final follow-up result recorded in task 05. |
| `git diff --check` | Historical pass; final follow-up result recorded in task 05. |

Actual maintained persistence methods include `TestProfileSecretBindingPersistence`, `TestProfileSecretBindingDatabaseRestart`, `TestProfileSecretBindingExecutorHardDeletion`, `TestPostgresProfileSecretBindingPersistence`, `TestPostgresProfileSecretBindingConcurrentAbsentInsert`, `TestPostgresProfileSecretBindingAuthorizationAfterWait`, `TestPostgresProfileSecretBindingFirstInsertSerializesDeletion`, and `TestPostgresProfileSecretBindingDeletionWinsFirstInsert`. Source-race and new inventory-provenance tests are owned by task 05.
