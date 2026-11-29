---
id: "02-provider-sign-in-policy"
title: "Provider sign-in policy"
status: pending
wave: 2
depends_on:
  - "01-bound-sign-in-transaction"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-002
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-002.2
  - AC-AUTH-SINGLE-SIGN-ON-002.3
  - AC-AUTH-SINGLE-SIGN-ON-002.4
  - AC-AUTH-SINGLE-SIGN-ON-002.5
  - AC-AUTH-SINGLE-SIGN-ON-002.6
  - AC-AUTH-SINGLE-SIGN-ON-002.7
  - AC-AUTH-SINGLE-SIGN-ON-002.8
  - AC-AUTH-SINGLE-SIGN-ON-002.10
  - AC-AUTH-SINGLE-SIGN-ON-002.11
  - AC-AUTH-SINGLE-SIGN-ON-002.12
  - AC-AUTH-SINGLE-SIGN-ON-002.13
  - AC-AUTH-SINGLE-SIGN-ON-002.14
  - AC-AUTH-SINGLE-SIGN-ON-002.15
  - AC-AUTH-SINGLE-SIGN-ON-002.16
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 02: Provider sign-in policy

## Summary

The SSO authority configures each provider's policy. The host enforces that
policy, pins the provider's issuer, and protects the last admin atomically. The
same authority governs all privileged plugin admission and update sources.

## In scope

- Provider approval before discovery, canonical redirect URI projection,
  atomic re-pin/link removal with generation checks, and tenant fencing.
- Shared lifecycle admission, including boot quarantine of unapproved
  legacy bytes, source pausing, and exact-artifact approval for transitions
  into/out of `auth` and poller activation. Include host-local approval
  configuration and operator review controls.
- Use the same authority in `runtimeflags.Service.SetOverride` for both
  trust-boundary flags. Check set and clear, prospective-pair validity,
  host-local confirmation of legacy overrides and applied vs pending mode.
- Common auth mutation transaction and tenant-authorized last-admin rules.
  Preserve user status on sync and serialize session revocation with link
  commits when Task 04 adopts the guard.
- Introduce and backfill the durable marker; move password setup to the
  shared transaction. Purge all pre-v2 browser sessions once, preserving
  PATs, legacy links and setup completion. Task 05 adds SSO setup.
- Filtering boot providers by enabled policy and by policy label.
- The `/settings/system/single-sign-on` provider cards, the sidebar entry, and
  locales.

## Out of scope

- The local-login section, which Task 03 owns.
- Connect, which Task 04 owns.
- The setup offer filter, which Task 05 owns.

## Acceptance

- Validate re-pin fencing and tenant/role writes. Exercise production startup
  migration on a fresh DB, initialized DB with disabled bootstrap user and
  legacy link/session/PAT, forced rollback and restart. Require the named
  multi-connection PostgreSQL cases and corresponding SQLite cases.
- Verify valid resolved startup using mixed sources, invalid resolved
  pairs, and removing an environment pin. Observe liveness-only startup and
  refusal to expose app routes/readiness on invalid config. Hold the after-ready
  worker and show unapproved code is already absent from UI, bundle, tool
  and webhook surfaces and sources are paused. Recheck exact approved
  bytes/sources after restart and reject unapproved sync/poller candidates.
- Desktop/phone E2E approves a provider, checks its canonical URI from an
  alternate origin, denies a login, and disables/re-enables after reload.
  Check the flag and plugin settings' disabled or quarantined states.
  Confirm a callback for the replaced or removed provider does not change
  the signed-in browser session.
  An otherwise matching attempt on a disabled policy shows `not_allowed`;
  a stale or unknown attempt remains `expired`.

## ASCII UI preview

UI-02 provider card, from [plan](plan.md#ui-02-settings--system--single-sign-on-tasks-02-03).
AC-002.2, AC-002.11 and AC-002.12. One scrolling column on phone.
`mobile-sso-settings.spec.ts` verifies Save containment, tap target and
persistence. Task 03 adds the local-login section.
AC-002.14 and AC-002.15: reuse current Feature Toggles rows and the mobile
Plugins list/card. An org admin sees the authority requirement; an operator
can open quarantined package/source details and confirm the exact approval.
Cover the inline controls in the same desktop and mobile settings specs.

```text
+-- kandev-plugin-oidc / oidc                 [x] Enabled ----+
| Button label  [Authentik]   Redirect URI  .../callback [Copy] |
| Approved issuer / authorization endpoint          [Re-pin...] |
| Group rules  [kandev-admins] -> [Admin v] ! grants admin [x]|
| Everyone else [Member v]  [x] Update role on every sign-in  |
|                                              [ Save ]       |
| Organizations       [Locked: instance operator only]        |
| Legacy native plugin [Quarantined] [ Review approval ]       |
+-------------------------------------------------------------+
```

## Verification

```bash
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/user/... ./internal/plugins/... ./internal/runtimeflags ./internal/backendapp -run 'SSO|Boot|RuntimeFlag|Override' -count=1)
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(set -o pipefail; cd apps/backend && go test -tags fts5 -json -run '^(TestPostgresSSORoleGuard|TestPostgresSSOCutover)$' ./internal/user/store ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestPostgresSSORoleGuard/ConcurrentDemotions","TestPostgresSSORoleGuard/ConcurrentDisable",
    "TestPostgresSSOCutover/FreshDatabase","TestPostgresSSOCutover/InitializedDatabase",
    "TestPostgresSSOCutover/MigrationRollback","TestPostgresSSOCutover/RepeatStartup"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/web && pnpm vitest run components/settings/system/single-sign-on-settings.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-settings.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-settings.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/store/{schema.go,store.go,models.go}`
- `apps/backend/internal/user/store/{store.go,sqlite.go}` and the new
  `role_guard_test.go`
- `apps/backend/internal/auth/{sso_policy.go,sso_authority.go,service_sso.go,service_users.go}`
  and tests
- `apps/backend/internal/auth/httpapi/handlers_sso.go` and tests
- `apps/backend/internal/plugins/{handlers,marketplace_handlers,autoupdate}.go`
  and the shared admission service and tests
- `apps/backend/internal/backendapp/{boot_state.go,helpers.go}`
- `apps/backend/internal/runtimeflags/{service,handlers}.go` and override
  persistence/migration, Feature Toggles and plugin management settings.
- `apps/web/components/settings/system/single-sign-on-settings.tsx` and its
  test, `apps/web/src/settings-routes.tsx`, `settings-tree.tsx`,
  `apps/web/lib/api/domains/auth-api.ts`, and locale files
- `apps/web/e2e/tests/auth/{sso-settings,mobile-sso-settings}.spec.ts`

## Dependencies

Task 01.

## Risks

- The PostgreSQL helper defaults to one connection; use it only if the test
  raises the pool limits and proves both writers held distinct connections.
- An authority-only transition affects org admins' instance plugin controls.

## Parallelism

`sequential`

## Inputs

- Design sections: Provider policy, SSO authority, Persistence, and HTTP API.
- The `users-self-actions.spec.ts` patterns.

## Results

Pending.
