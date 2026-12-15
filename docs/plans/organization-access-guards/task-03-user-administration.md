---
id: "03-user-administration"
title: "Scope user administration to the current organization"
status: implemented
wave: 3
depends_on: ["02-operator-actions"]
plan: "plan.md"
requirements:
  - REQ-AUTH-ORG-GUARDS-001
acceptance_criteria:
  - AC-AUTH-ORG-GUARDS-001.4
system_design:
  - ../../specs/auth/system-design/organization-access-guards.md
---

# Scope user administration

## Summary

Limit Users and account management to the caller's organization. Protect
the last active admin independently for each organization.

## In scope

List, role, status, last-admin checks, stale rows and documentation of limits.

## Out of scope

Host resources and instance-wide administration privileges.

## Acceptance

- Two organizations see only their own rows. Foreign changes return the
  missing-user response with no account, session or token changes.
- Concurrent local demotions preserve an active admin. Disabling tenancy
  restores existing single-team behavior.

## ASCII UI preview

    Users
    Alex   Admin   [Disable disabled]
    Sam    Member  [Make admin]

## Verification

Extend the existing self-action suites, install web dependencies once, then run from the root

    make install-web
    (cd apps/backend && go test -trimpath -tags fts5 ./internal/auth/... ./internal/user/store)
    pnpm --dir apps/web e2e:run --host --project auth tests/auth/users-self-actions.spec.ts
    pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-users-self-actions.spec.ts

## Files likely touched

- apps/backend/internal/auth/service_users.go
- apps/backend/internal/user/store/sqlite_tenancy.go
- apps/web/e2e/tests/auth/users-self-actions.spec.ts
- docs/public/organizations.md

## Dependencies

Task 02 preserves operator access while exercising the two-admin fixture.

## Risks

Retained organization IDs after disabling tenancy must not activate filtering.

## Results

Implemented on 2026-12-15.

- With organizations active, account lists, creation, invites, invite revocation, and role/status changes use the caller's organization; foreign accounts and invites return the missing-target response and leave credentials and invites untouched.
- Enabling organizations assigns pre-organization invitations to the default organization, so their links remain revocable and join the intended tenant.
- Environment-gated PostgreSQL tests cover concurrent partial updates and concurrent demotions with independent connections.
- Omitted role/status fields are resolved from the locked row, so concurrent partial updates cannot overwrite each other; revocation follows the committed result.
- The scoped role/status update enforces the last active admin guard in one organization transaction; concurrent demotions serialize and preserve an active admin.
- Disabling organizations restores the unscoped single-team path even when account org IDs are retained.
- The Users page derives rows and last-admin availability from the scoped response and refreshes stale rows after a missing target.
- Public documentation now states the organization-scoped account boundary and the remaining install-wide/system gaps.

Verification passed:

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth/... ./internal/user/store)`
- `(cd apps/web && pnpm e2e:run --host --project auth tests/auth/users-self-actions.spec.ts)`
- `(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-users-self-actions.spec.ts)`
