---
created: 2026-12-14
status: implemented
requirements:
  - REQ-AUTH-ORG-GUARDS-001
system_design:
  - ../../specs/auth/system-design/organization-access-guards.md
legacy_specs: []
---

# Preserve operator access

## Overview

Prevent invalid flag combinations and operator lockout. Deliver the flag
checks first so lifecycle tests always start with a valid identity.

## Scope

Cover persisted settings, startup and operator self-actions. Scope user
administration to the current organization. Leave account recovery and plugin roles unchanged.

## Technical approach

Validate the resolved pair during writes and boot. Guard lifecycle requests
before mutation and mirror the restrictions in Settings. Use existing
localized settings and organization controls.

## ASCII UI preview

    Feature Toggles
    Authentication & users     [off]
    Organizations               [on]
    Enable Authentication & users first.
    [Save changes disabled]

    Organizations
    Default organization    Active
    [Add administrator] [Suspend disabled] [Delete disabled]
    You can't suspend or delete your own organization.

Stack controls and wrap reasons on phones. Keep existing controls for other teams.

## Tests

Exercise override precedence, concurrent saves, startup and identity guards
with real stores. Verify unchanged records after rejected operations.

## E2E tests

Run desktop and mobile saves across restarts and the full second organization
lifecycle. Confirm login remains available after rejected self-actions.

## Work orders

| Wave | Work order | Status |
| --- | --- | --- |
| 1 | [Flag dependency](task-01-flag-dependency.md) | Implemented |
| 2 | [Operator actions](task-02-operator-actions.md) | Implemented |
| 3 | [User administration](task-03-user-administration.md) | Implemented |

## Verification results

Baseline QA reproduced the three failures on disposable SQLite instances.

Implementation verified on 2026-12-15:

- `go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/org ./internal/auth/... ./internal/user/store ./internal/backendapp`
- `go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/org ./internal/auth/... ./internal/user/store` with focused dependency, tenancy, concurrency and last-admin cases
- `pnpm exec vitest run` for feature toggles, organizations and users-table component suites
- `pnpm run typecheck` and `pnpm run i18n:check`
- Desktop and mobile E2E suites for organization flags, operator self-actions, organization layout and user self-actions
- `bash scripts/lint-go-changed` and the web Oxlint configuration on changed files
- Review fixes: PostgreSQL advisory-lock statements rebind parameters and write in read-committed transactions; partial role/status updates resolve omitted fields under the transaction lock and revoke from the committed row; invite listing and revocation are organization-scoped with a missing-invite response for foreign targets; pre-organization invites move to the default organization during migration; failed feature-toggle saves preserve newer edits and show a localized error. PostgreSQL write/reset, repeatable-read-default and user-concurrency regressions run when `KANDEV_TEST_POSTGRES_DSN` is available.

## Risks

Existing invalid configurations will need recovery instructions before
upgrade. A temporary environment lock must allow the operator to repair the
other setting. Previously suspended operators need separate recovery.
