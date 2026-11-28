---
id: "03-local-login-restriction"
title: "Local login restriction"
status: pending
wave: 5
depends_on:
  - "02-provider-sign-in-policy"
  - "04-identity-linking"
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

An operator can limit password sign-in to admins or disable it completely. The
host guards against lockout and supports environment-variable recovery.

## In scope

- The `auth_login_settings` table, `effectiveLocalLogin`, and
  `KANDEV_AUTH_LOCAL_LOGIN` (registered in the config catalog).
- `ErrLocalLoginDisabled` in `Login` and `AcceptInvite`.
- The local-login routes and the 409 guard.
- `StatePayload.localLogin`.
- Login page modes, the invite page message, the local-login section of the
  settings page, and locales.

## Out of scope

- Changes to personal access tokens, and IdP availability probing beyond
  "provider offered".

## Acceptance

- Service tests cover each mode with each role and the fallback from `none` to
  `admins`. They also show that PAT authentication is unaffected.
- `sso-local-login.spec.ts` covers three behaviors:
  - An admin links an identity and switches to `none`.
  - The password form disappears.
  - A member password returns `local_login_disabled`.

## ASCII UI preview

UI-01 and the UI-02 local-login section, from the [plan](plan.md#ui-01-login-page-local-login-admins-tasks-01-and-03).

```text
|  [ Continue with Authentik          ]  |
|  ---------------- or ----------------  |
|  > Administrator sign-in               |  <- `admins`; hidden in `none`

| Who can sign in with a password  (o) Everyone ( ) Admins ( ) Nobody |
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/common/config -count=1)
(cd apps/web && pnpm vitest run app/auth components/settings/system)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-local-login.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_credentials.go,service_invites.go,local_login.go,state.go}`
- `apps/backend/internal/auth/store/schema.go`, `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/backend/internal/common/config/catalog.go`
- `apps/web/app/auth/{login-page.tsx,invite-page.tsx}`,
  `apps/web/components/settings/system/single-sign-on-settings.tsx`,
  `apps/web/lib/state/slices/auth/types.ts`, locale files
- `apps/web/e2e/tests/auth/sso-local-login.spec.ts`
- `docs/public/authentication.md` (recovery variable)

## Dependencies

Tasks 02 and 04. The 409 guard needs linked identities.

## Risks

- The response for a correct password plus a disabled local login reveals that
  the password is valid. This trade-off is accepted in
  AC-AUTH-SINGLE-SIGN-ON-003.2.

## Parallelism

`sequential`

## Inputs

- Design section: Local login restriction.
- `auth-lifecycle.spec.ts`.

## Results

Pending.
