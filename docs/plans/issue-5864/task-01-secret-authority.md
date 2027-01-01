---
id: "01-secret-authority"
title: "Reuse the locked PostgreSQL connection for org-secret authority"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-003
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-001.1
  - AC-WORKSPACES-ORG-SECRETS-001.2
  - AC-WORKSPACES-ORG-SECRETS-001.3
  - AC-WORKSPACES-ORG-SECRETS-001.4
  - AC-WORKSPACES-ORG-SECRETS-001.5
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-003.2
  - AC-WORKSPACES-ORG-SECRETS-003.3
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 01 · Reuse the locked PostgreSQL connection

## Summary

The guarded callback holds the only available connection and requests another
through the ordinary authority readers. Keep the lock and run those reads on
its transaction, retaining each service's current decision rules.

## In scope

1. First add `TestOrgSecretPostgresSingleConnection` to the backend integration
   suite. Use `testutil.OpenIsolatedPostgres` for one shared reader/writer,
   production `IdentityForUser`, `organizationStatusChecker`,
   `sharedSecretAuthorityFor` and task workspace resolution with unit reach.
   Seed active tenant, admin, non-owner member, direct and inherited access
   and a hidden selection. Limit to one open connection after setup. Bound each
   operation with a caller deadline and compare `Stats().WaitCount` deltas.
   First demonstrate that a permitted metadata read of a seeded secret fails
   after its precheck. Avoid a resolver that just returns a constant identity.
2. Pass context to snapshot and eligibility-merge callbacks through
   `OrgSecretStore` and `UserVisibleStore`. Supply the derived context to
   `validateOrgCreation`, `checkOrgSnapshot` and the merge after applicable
   locks. Update `orgUseCheck`, manager, visibility and merge closures to use
   their callback context. Keep preflight and unguarded reads unchanged.
3. In `internal/db` use a private context key to associate a query-only
   interface with the originating PostgreSQL pool during these callbacks.
   Match the underlying pool before selecting that reader. Cover
   `QueryRowContext`, `QueryRowxContext` and `QueryxContext`. Keep SQL,
   rebinding, row cleanup and error handling local to each store. Preserve
   READ COMMITTED semantics even across a lock wait. Keep transaction lifetime
   inside secrets and exposure insertion outside the snapshot.

## Out of scope

Pool and timeout changes, global query interception, new grants, schema,
SQLite transaction changes, policy duplication and new task admission rules.

## Acceptance

1. With one connection, allowed create, metadata, reference, reveal, visible
   selection edit, delivery, subsequent task check and delete succeed without
   a pool wait. Exercise a non-owner in a unit with direct membership and a
   second actor relying on inherited reach. Preserve hidden selections.
2. Validate-only records nothing. Delivery records one use before release.
   After revocation, deny reference, release and further task use without
   another exposure. An unauthorized edit leaves stored data unchanged.
3. Keep the multi-connection `TestOrgAtomicManagementRechecksAfterLockWait`
   and `TestOrgAtomicPolicyAndWorkspaceDecisionShareRevision` interleavings.
   Add a demotion subtest in `TestOrgSecretPostgresSingleConnection`. Hold
   the secret lock from a separate connection to the same schema, wait for
   the guarded request to queue via `pg_locks`, then demote the account and
   commit from the blocker. Check denial and unchanged data.
   Cancellation releases the transaction for the next permitted call.

## Verification

Run from the repository root with an isolated PostgreSQL DSN exported. Run the
first test before and after the correction. A skipped database test is incomplete.

```bash
set -e
: "${KANDEV_TEST_POSTGRES_DSN:?isolated PostgreSQL required}"
(cd apps/backend && go test -trimpath ./internal/backendapp -run '^TestOrgSecretPostgresSingleConnection$' -count=1 -v)
(cd apps/backend && go test -trimpath -race ./internal/secrets ./internal/db ./internal/org ./internal/orgunit ./internal/user/store -count=1)
(cd apps/backend && go test -trimpath -race ./internal/backendapp ./internal/task/repository/sqlite -run 'OrgSecret|SharedMCP|WorkspaceMember|GetWorkspace' -count=1)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
bash scripts/lint-go-changed \
  apps/backend/internal/{db/org_secret_reader,org/store,orgunit/store,user/store/sqlite}.go \
  apps/backend/internal/task/repository/sqlite/{workspace,workspace_members}.go \
  apps/backend/internal/secrets/org_{store,visible_store,service,task_admission}.go \
  apps/backend/internal/secrets/org_{atomic_postgres,atomic_review,concurrency,review_regressions}_test.go \
  apps/backend/internal/backendapp/org_secret_postgres_test.go
git diff --check
```

## Files likely touched

Under `apps/backend/internal/`:

- `db/org_secret_reader.go` (new), `user/store/sqlite.go` (`GetUser`),
  `org/store.go` (`Get`), `orgunit/store.go` (`Get`, `AncestorRoles`),
  `task/repository/sqlite/workspace.go` (`GetWorkspace`) and
  `task/repository/sqlite/workspace_members.go` (`GetWorkspaceMember`).
- `secrets/org_store.go`, `secrets/org_visible_store.go`,
  `secrets/org_service.go`, `secrets/org_task_admission.go`.
- `backendapp/org_secret_postgres_test.go` (new), `secrets/org_atomic_postgres_test.go`,
  `secrets/org_atomic_review_test.go`, `secrets/org_concurrency_test.go` and
  `secrets/org_review_regressions_test.go` for callback signatures and lock tests.

## Dependencies

None. PostgreSQL is required for verification.

## Risks

A captured outer context silently reacquires the pool. An early snapshot can
miss a demotion. Never retain the reader beyond the callback or retry a query
outside a failed transaction.

## Parallelism

Sequential.

## Inputs

[Authority criteria](../../specs/workspaces/requirements/org-owned-secrets.md),
[transaction design](../../specs/workspaces/system-design/org-owned-secrets.md#authority-reads-under-the-secret-lock),
`backendapp/workspace_clone_postgres_test.go`, `backendapp/shared_secret_authority.go`,
`secrets/org_workspace_deletion_test.go` and the [baseline](plan.md#evidence-and-scope).

## Results

Implemented the transaction-scoped authority reader and updated the five stores
and service callbacks. Guarded PostgreSQL transactions now explicitly select
READ COMMITTED so a repeatable-read session default cannot hide a demotion
committed while the secret lock is queued. With one PostgreSQL connection the
full lifecycle test adds no `Stats().WaitCount`; the lock-wait update and reveal
denial companions (running the waiting session under a repeatable-read default)
and the cancellation companion also pass. Verification run with an isolated
PostgreSQL 18.6 DSN:

- `go test -trimpath ./internal/backendapp -run '^TestOrgSecretPostgresSingleConnection' -count=1` passed.
- `go test -trimpath -race ./internal/secrets ./internal/db ./internal/org ./internal/orgunit ./internal/user/store -count=1` passed.
- `go test -trimpath -race ./internal/backendapp ./internal/task/repository/sqlite -run 'OrgSecret|SharedMCP|WorkspaceMember|GetWorkspace' -count=1` passed.
- `go run -trimpath ./cmd/sqlguard ./internal` exited 0.
- `go test -trimpath -race ./internal/persistence/storeconformance -count=1` passed.
- `bash scripts/lint-go-changed ...` reported `0 issues`; `git diff --check` and `gofmt -l` are clean.
