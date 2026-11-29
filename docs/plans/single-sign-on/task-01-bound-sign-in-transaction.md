---
id: "01-bound-sign-in-transaction"
title: "Bound sign-in attempt"
status: pending
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
  - REQ-AUTH-SINGLE-SIGN-ON-002
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-001.1
  - AC-AUTH-SINGLE-SIGN-ON-001.2
  - AC-AUTH-SINGLE-SIGN-ON-001.3
  - AC-AUTH-SINGLE-SIGN-ON-001.4
  - AC-AUTH-SINGLE-SIGN-ON-001.5
  - AC-AUTH-SINGLE-SIGN-ON-001.6
  - AC-AUTH-SINGLE-SIGN-ON-001.7
  - AC-AUTH-SINGLE-SIGN-ON-001.8
  - AC-AUTH-SINGLE-SIGN-ON-001.9
  - AC-AUTH-SINGLE-SIGN-ON-002.1
  - AC-AUTH-SINGLE-SIGN-ON-002.9
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 01: Bound sign-in attempt

## Summary

The host accepts an identity only in these conditions:

- The identity arrives on its provider's declared callback.
- It is bound to the single live attempt of the browser that started the
  attempt.
- It is stored under a host-derived provider key.

Every callback outcome is a host redirect. Automatic email linking is removed.

## In scope

- **Manifest:** `AuthProvider.Callback`, unique provider IDs and keys, and the
  `SSOProviders()` skip rules. The provider projection uses the composite
  `pluginId/providerId`.
- **Attempts:** `attempts`, with a hard cap and no eviction of pending
  attempts, plus the bounded initiate limiter.
- **Canonical origin and relay:** one host-only binding cookie; host-issued
  protocol state; strip binding and session cookies and reserved headers on
  all routes. Use exact HTTPS origin matching including trusted proxy handling.
- **Assertion v2:** parsing, separate `auth_sso_identities` storage, and
  rejection of existing-email matches. Never resolve or delete v1 rows.
- **Outcomes:** `CompleteLogin` on every callback, including when it carries no
  directive. Implements the `login` intent only, with outcome redirects and
  `sso_error` on the login page in all locales.
- **Plugin fixture:** the fake auth provider asserts a configurable identity
  and the binding it stored.

## Out of scope

- Task 02 supplies persisted approval and admission. Until then no production
  provider is offered. The isolated fixture injects a static approved provider
  in its test harness only; do not add a production bypass.
- Link and setup intents, local login, and documentation cutover are separate.

## Acceptance

- Go tests cover these cases:
  - State mismatch, replay, expiry, restart, cross-provider overlap, and
    a stale/in-flight callback followed by successful current completion.
  - Capacity refusal without eviction.
  - Non-callback directives and failures before and after plugin dispatch.
  - Custom and port-scoped session and binding cookies stripped across
    multiple Cookie headers; spoofed metadata removed.
  - Cross-provider subject, a v1 row resembling a v2 key, and an existing
    email in another tenant.
- Desktop and phone E2E sign in through the fixture. A replayed callback in a
  fresh context shows `expired`.

## ASCII UI preview

UI-01 error banner, from [plan](plan.md#ui-01-login-page-local-login-admins-tasks-01-03).
AC-001.5 and AC-001.6: shared single-column banner, above the retry action.
Check the rendered retry on `sso-login.spec.ts` and `mobile-sso-login.spec.ts`.

```text
|  ! Sign-in expired. Try again.         |  <- ?sso_error=expired
|  [ Continue with Fixture IdP       ]   |
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/web && pnpm vitest run app/auth/login-page.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-login.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-login.spec.ts)
```

## Files likely touched

- `apps/backend/internal/plugins/manifest/manifest.go`
- `apps/backend/internal/plugins/{auth_login.go,sso.go,handlers.go}` and tests
- `apps/backend/internal/auth/{attempts.go,ratelimit.go,service_sso.go,state.go}`
  and tests
- `apps/backend/internal/auth/store/` (v2 identity storage)
- `apps/backend/internal/backendapp/{auth.go,boot_state.go,helpers.go}`
- `apps/backend/cmd/plugin-fixture/` (auth provider and manifest)
- `apps/web/app/auth/login-page.tsx`, new `login-page.test.tsx`, and locale files
- `apps/web/e2e/tests/auth/{sso-login,mobile-sso-login}.spec.ts`, plus a
  replacement for `sso-login-screenshot.spec.ts`

## Dependencies

None. The ADR must be accepted first.

## Risks

- The bridge signature change ripples into `backendapp/helpers.go` wiring.
- Removing email linking changes behavior for any private v1 plugin user. The
  release notes must say so.

## Parallelism

`sequential`

## Inputs

- Design sections: Attempts, Identity ownership, Control flow, and Outcomes.
- `handlers_webhook_auth_test.go`, `auth_login_test.go`, and the
  `auth-lifecycle.spec.ts` patterns.

## Results

Pending.
