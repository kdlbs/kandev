---
id: "01-shared-secret-storage"
title: "Shared secret storage and management"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-004
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-001.1
  - AC-WORKSPACES-SHARED-SECRETS-001.2
  - AC-WORKSPACES-SHARED-SECRETS-001.3
  - AC-WORKSPACES-SHARED-SECRETS-001.4
  - AC-WORKSPACES-SHARED-SECRETS-001.5
  - AC-WORKSPACES-SHARED-SECRETS-001.7
  - AC-WORKSPACES-SHARED-SECRETS-001.8
  - AC-WORKSPACES-SHARED-SECRETS-004.3
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 01: Shared secret storage and management

## Summary

Add `owner_kind` and `use_policy` to secrets and the `shared_secret_uses` table.
Managers can create, change, reveal, and delete Shared secrets through the existing HTTP and WebSocket contracts.
Personal paths can never reach a workspace-owned row.

## In scope

- Schema migrations, the `shared_secret_uses` table, and indexes. Update the `requiredstores` descriptor and `storeconformance`.
- `owner_kind = 'user'` on every personal query. New `*Shared` store methods.
- `SharedSecretAuthority` on `secrets.Service`, wired in `backendapp` to `WorkspaceDecisionByID`.
- Create and update payload fields, the list merge for workspace readers, and `CanManage`.
- Copy and move rejection for Shared secrets, and rejection when authentication is off.
- Keeping usage rows when a Shared secret is deleted, and deleting them with their workspace.

## Out of scope

- Runtime resolution, admission, and the usage list endpoint (Task 02).
- UI (Task 04).

## Acceptance

- Manager, collaborator, and viewer tests pass for create, update, policy change, reveal, delete, and list. Ownership transfer moves management.
- A test that calls every personal store method on a workspace-owned row gets `ErrNotFound` or no row.
- `storeconformance` passes for SQLite, and for PostgreSQL when `KANDEV_TEST_POSTGRES_DSN` is set.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/secrets ./internal/backendapp -run 'Shared|Secret' -count=1)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -race -trimpath ./internal/persistence/storeconformance ./internal/persistence/requiredstores -count=1)
```

## Files likely touched

- `apps/backend/internal/secrets/models.go`
- `apps/backend/internal/secrets/sqlite_store.go`
- `apps/backend/internal/secrets/store.go`
- `apps/backend/internal/secrets/user_visible_store.go`
- `apps/backend/internal/secrets/service.go`
- `apps/backend/internal/secrets/handlers.go`
- `apps/backend/internal/secrets/shared_store.go` (new)
- `apps/backend/internal/secrets/shared_service_test.go`, `shared_store_test.go` (new)
- `apps/backend/internal/backendapp/prompt_sync_wiring.go`
- `apps/backend/internal/backendapp/shared_secret_authority_test.go` (new)
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/` (secrets adapter)

## Dependencies

None.

## Risks

- Personal-query coverage: a missed filter leaks Shared rows. The exhaustive store-method test guards this.
- The schema history change requires an update to the upgrade fixture and manifest (see `apps/backend/PERSISTENCE-GUIDANCE.md`).

## Parallelism

`sequential`

## Inputs

- [Data model](../../specs/workspaces/system-design/shared-secrets.md#data-model), [Management authority](../../specs/workspaces/system-design/shared-secrets.md#management-authority), [API contract](../../specs/workspaces/system-design/shared-secrets.md#api-contract).
- Existing patterns: `secrets/copy_move_test.go`, `secrets/postgres_store_test.go`.

## Results

Implemented `owner_kind` and `use_policy`, the `shared_secret_uses` table, Shared management authority, personal-query isolation, copy/move rejection, and usage retention until workspace deletion. Added service, store, handler, concurrent-column-preservation, and ownership-transfer tests; the required-store catalog and upgrade fixture cover the new table.
