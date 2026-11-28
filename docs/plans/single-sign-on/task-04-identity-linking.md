---
id: "04-identity-linking"
title: "Identity linking and recovery password"
status: pending
wave: 3
depends_on:
  - "02-provider-sign-in-policy"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-004
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-004.1
  - AC-AUTH-SINGLE-SIGN-ON-004.2
  - AC-AUTH-SINGLE-SIGN-ON-004.3
  - AC-AUTH-SINGLE-SIGN-ON-004.4
  - AC-AUTH-SINGLE-SIGN-ON-004.5
  - AC-AUTH-SINGLE-SIGN-ON-004.6
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 04: Identity linking and recovery password

## Summary

A signed-in user starts Connect through a same-origin POST. The link completes
only when the same session is still active at callback time. Users can
disconnect an identity or set an initial password from Settings > Account >
Security.

## In scope

- `POST /api/v1/auth/identities/links` and the `link` intent, with session and
  user checks at callback.
- Identity list and delete with the usable-method guard.
- `POST /api/v1/auth/password/initial`.
- The Sign-in methods card and locales.

## Out of scope

- Admin management of other users' identities.

## Acceptance

- Service tests cover:
  - A cross-site GET initiate with `intent=link` and no attempt, which yields
    `expired`.
  - Logout, revocation, and account switch before the callback.
  - Linking an identity that belongs to another user.
  - Removing the last usable method.
  - An admin linking their own account.
- Desktop and phone E2E: Connect, then Disconnect, then Set password.

## ASCII UI preview

UI-03, from [plan](plan.md#ui-03-settings--account--security-linked-identities-task-04).

```text
| Password     not set                       [ Set password ] |
| Authentik    linked 2026-12-01                [Disconnect]  |
| Google       not linked                       [ Connect ]   |
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/web && pnpm vitest run components/settings/account/linked-identities-card.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-link.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-link.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_sso.go,attempts.go,service_credentials.go}`
  and tests
- `apps/backend/internal/auth/store/store.go` and
  `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/web/components/settings/account/linked-identities-card.tsx` and its
  test, plus locale files
- `apps/web/e2e/tests/auth/{sso-link,mobile-sso-link}.spec.ts`

## Dependencies

Task 02.

## Risks

- The callback must resolve the caller's session on a public webhook. Confirm
  that `httpmw` attaches identity on deferred plugin webhook paths.

## Parallelism

`sequential`

## Inputs

- Design sections: Intents and Local login restriction.
- `account-security-hostnames.spec.ts`.

## Results

Pending.
