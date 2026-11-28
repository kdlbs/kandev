---
id: "03-local-login-restriction"
title: "Local login restriction"
status: pending
wave: 5
depends_on:
  - "02-provider-sign-in-policy"
  - "04-identity-linking"
  - "05-setup-bootstrap"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-003
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-003.1
  - AC-AUTH-SINGLE-SIGN-ON-003.2
  - AC-AUTH-SINGLE-SIGN-ON-003.3
  - AC-AUTH-SINGLE-SIGN-ON-003.4
  - AC-AUTH-SINGLE-SIGN-ON-003.5
  - AC-AUTH-SINGLE-SIGN-ON-003.6
  - AC-AUTH-SINGLE-SIGN-ON-003.7
  - AC-AUTH-SINGLE-SIGN-ON-003.8
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 03: Local login restriction

## Summary

The SSO authority can limit password sign-in to admins or turn it off. A guard
prevents lockout: SSO must be usable, and an admin must keep a recovery
password. An environment variable overrides the setting during recovery.

## In scope

- The `auth_login_settings` table, `effectiveLocalLogin`, and
  `KANDEV_AUTH_LOCAL_LOGIN`, registered in the config catalog.
- `ErrLocalLoginDisabled` in `Login`, `CreateInvite`, and `AcceptInvite`.
- The local-login routes with the 409 guard, and `StatePayload.localLogin`.
- Login page modes, the invite page message, the settings section, and locales.

## Out of scope

- Changes to the personal access token (PAT) flow.
- Probing IdP health beyond checking whether a provider is offered.

## Acceptance

- Service tests cover these cases:
  - Every mode combined with every role.
  - The fallback from `none` to `admins`.
  - A 409 when the caller has no SSO identity or no admin has a password.
  - Blocking invite creation and acceptance.
  - PATs keep working.
- E2E: an admin with a password and a linked identity selects `none`. The
  password form then disappears, and a member's password returns
  `local_login_disabled`.

## ASCII UI preview

UI-01 and the UI-02 local-login section, from [plan](plan.md#ui-01-login-page-local-login-admins-tasks-01-03).

```text
|  [ Continue with Authentik          ]  |
|  ---------------- or ----------------  |
|  > Administrator sign-in               |  <- `admins`; hidden in `none`

| Who can sign in with a password  (o) Everyone ( ) Admins ( ) Nobody |
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/common/config -count=1)
(cd apps/web && pnpm vitest run app/auth/login-page.test.tsx components/settings/system/single-sign-on-settings.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-local-login.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_credentials.go,service_invites.go,local_login.go,state.go}`
- `apps/backend/internal/auth/store/schema.go` and
  `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/backend/internal/common/config/catalog.go`
- `apps/web/app/auth/{login-page.tsx,invite-page.tsx}`,
  `apps/web/components/settings/system/single-sign-on-settings.tsx`,
  `apps/web/lib/state/slices/auth/types.ts`, and locale files
- `apps/web/e2e/tests/auth/sso-local-login.spec.ts`

## Dependencies

- Task 02 provides the authority and the providers.
- Task 04 provides linked identities and recovery passwords.
- Task 05 provides SSO-only admins to test the guard.

## Risks

- A correct password combined with a 403 reveals that the password is valid.
  AC-AUTH-SINGLE-SIGN-ON-003.2 accepts this.

## Parallelism

`sequential`

## Inputs

- Design section: Local login restriction.
- `auth-lifecycle.spec.ts`.

## Results

Pending.
