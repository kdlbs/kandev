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
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 02: Provider sign-in policy

## Summary

The SSO authority configures each provider's policy. The host enforces that
policy, pins the provider's issuer, and protects the last admin atomically. The
same authority guards every mutation of an `auth`-capable plugin.

## In scope

- The `auth_sso_policies` table, `resolveSignIn`, issuer pin, repin, and the
  mismatch flag.
- The `ssoAuthority()` middleware, applied to the auth policy routes and to the
  plugin mutation routes for `auth`-capable plugins.
- `UpdateRoleStatusKeepingAdmin`, which replaces `ensureAnotherAdmin` for
  every writer.
- Filtering boot providers by enabled policy and by policy label.
- The `/settings/system/single-sign-on` provider cards, the sidebar entry, and
  locales.

## Out of scope

- The local-login section, which Task 03 owns.
- Connect, which Task 04 owns.
- The setup offer filter, which Task 05 owns.

## Acceptance

- Resolver tests are table-driven and cover every step. Store tests prove that
  two concurrent demotions keep one admin and that an admin in another org does
  not count.
- Authority tests show these results:
  - An org admin is denied when orgs are on.
  - An admin is allowed when orgs are off.
  - The synthetic user is allowed only while auth is disabled.
  - A non-authority caller gets 403 on plugin config for an `auth`-capable
    plugin.
- On desktop and phone, E2E saves a deny-default policy. The fixture identity
  then gets `not_allowed`. The test disables and re-enables the provider after
  a reload.

## ASCII UI preview

UI-02 provider card, from [plan](plan.md#ui-02-settings--system--single-sign-on-tasks-02-03).
Task 03 adds the local-login section.

```text
+-- kandev-plugin-oidc / oidc                 [x] Enabled ----+
| Button label  [Authentik]   Redirect URI  …/callback [Copy] |
| Pinned issuer https://auth.example/...    [Re-pin...]       |
| Group rules  [kandev-admins] -> [Admin v] ! grants admin [x]|
| Everyone else [Member v]  [x] Update role on every sign-in  |
|                                              [ Save ]       |
+-------------------------------------------------------------+
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/user/... ./internal/plugins/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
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
- `apps/backend/internal/plugins/handlers.go` (route guards) and
  `handlers_management_auth_test.go`
- `apps/backend/internal/backendapp/{boot_state.go,helpers.go}`
- `apps/web/components/settings/system/single-sign-on-settings.tsx` and its
  test, `apps/web/src/settings-routes.tsx`, `settings-tree.tsx`,
  `apps/web/lib/api/domains/auth-api.ts`, and locale files
- `apps/web/e2e/tests/auth/{sso-settings,mobile-sso-settings}.spec.ts`

## Dependencies

Task 01.

## Risks

- `UpdateRoleStatusKeepingAdmin` needs correct transaction semantics on both
  SQLite and Postgres.
- Orgs are still a draft. Hide the org selector while orgs are off.

## Parallelism

`sequential`

## Inputs

- Design sections: Provider policy, SSO authority, Persistence, and HTTP API.
- The `users-self-actions.spec.ts` patterns.

## Results

Pending.
