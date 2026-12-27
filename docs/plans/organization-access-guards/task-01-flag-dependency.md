---
id: "01-flag-dependency"
title: "Validate organization flag transitions"
status: implemented
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ORG-GUARDS-001
acceptance_criteria:
  - AC-AUTH-ORG-GUARDS-001.1
  - AC-AUTH-ORG-GUARDS-001.2
system_design:
  - ../../specs/auth/system-design/organization-access-guards.md
---

# Validate organization flag transitions

## Summary

Keep both persisted and effective flags valid. Explain the prerequisite before save.

## In scope

Test the four pairs, mixed sources, concurrent changes, reset and restart.
Update all locales and document recovery in the organization guide.

## Out of scope

Operator lifecycle actions and new feature flags.

## Acceptance

- Invalid writes return 409 without persistence. Invalid startup stops before service.
- Valid paired drafts save in safe order and survive restart on desktop and mobile.

## ASCII UI preview

    Organizations [on]
    Enable Authentication & users first.
    [Save changes disabled]

## Verification

From the repository root, install web dependencies once, extend the named suites and run

    make install-web
    (cd apps/backend && go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/backendapp -run 'RuntimeFlag|Organization|ConcurrentOppositeWrites|PostgresValidated')
    pnpm --dir apps/web e2e:run --host --project auth tests/auth/organization-flags.spec.ts
    pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-organization-flags.spec.ts

## Files likely touched

- apps/backend/internal/backendapp/main.go
- apps/backend/internal/runtimeflags/service.go and handlers.go
- apps/web/components/settings/system/feature-toggles-settings.tsx
- docs/public/organizations.md

## Dependencies

Existing runtime flag store and startup resolver.

## Risks

Check mixed sources before enforcing failure. Document temporary recovery overrides.

## Results

Implemented on 2026-12-15.

- Runtime flag writes validate the resolved pair inside the store transaction; PostgreSQL uses an advisory lock plus an explicit read-committed isolation level, and SQLite uses its serialized writer.
- PostgreSQL write/reset and repeatable-read-default concurrency regressions run when `KANDEV_TEST_POSTGRES_DSN` is set.
- Invalid writes return HTTP 409 with `error_code: organization_requires_auth` and persist nothing.
- Startup resolves persisted overrides before validating, logs both feature names and the temporary-recovery steps, and never rewrites preferences.
- Feature Toggles checks draft values, explains the prerequisite beside Organizations, blocks saving, saves authentication before organizations when enabling, saves organizations before authentication when disabling, and reloads saved state after a partial failure.
- Locales and the organizations guide document the dependency and recovery path.

Verification passed:

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/backendapp -run 'RuntimeFlag|Organization')`
- `(cd apps/web && pnpm e2e:run --host --project auth tests/auth/organization-flags.spec.ts)`
- `(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/auth/mobile-organization-flags.spec.ts)`
