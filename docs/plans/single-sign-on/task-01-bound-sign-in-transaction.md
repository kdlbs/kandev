---
id: "01-bound-sign-in-transaction"
title: "Bound sign-in transaction"
status: pending
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-001.1
  - AC-AUTH-SINGLE-SIGN-ON-001.2
  - AC-AUTH-SINGLE-SIGN-ON-001.3
  - AC-AUTH-SINGLE-SIGN-ON-001.4
  - AC-AUTH-SINGLE-SIGN-ON-001.5
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 01: Bound sign-in transaction

## Summary

Each login directive must come from a declared callback. The directive must
match a single-use transaction that is bound to the browser that started it.
After accepting or rejecting the directive, the host redirects the browser
itself.

## In scope

- Manifest `AuthProvider.Callback`, validation, and `SSOProviders()` skip
  rules.
- The in-memory `loginTransactions` store and initiate rate limiting.
- The `kandev_sso_txn` cookie and the `X-Kandev-Login-Binding` request header.
- Parsing assertion v2 (the `login` intent only).
- Replacing `AuthLoginBridge.LoginExternal` with `BeginLogin` and
  `CompleteLogin`.
- Host 303 redirects and `sso_error` codes.
- Rendering `sso_error` on the login page in all locales.
- Adding a fake auth provider to the plugin fixture.
- Amending ADR 0050, `plugins-01.md` (External login), and
  `docs/public/plugins-manifest.md` and `plugins-authoring.md`.

## Out of scope

- Policy (all identities resolve as today), link intent, setup intent, and
  local login.

## Acceptance

- Unit tests prove rejection for mismatched, reused, expired, and non-callback
  directives. They also prove that plugin `Location`, body, and `Set-Cookie`
  are never relayed after a directive.
- `sso-login.spec.ts` signs in through the fixture provider. It also shows the
  expired message when the callback is replayed in a fresh browser context.

## ASCII UI preview

UI-01 error banner, from [plan](plan.md#ui-01-login-page-local-login-admins-tasks-01-and-03).
For this task, only the banner is added. The rest of the layout is unchanged.

```text
|  ! Sign-in link expired. Try again.    |  <- ?sso_error=expired
|  [ Continue with Fixture IdP       ]   |
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/web && pnpm vitest run app/auth)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-login.spec.ts)
```

## Files likely touched

- `apps/backend/internal/plugins/manifest/manifest.go`
- `apps/backend/internal/plugins/{auth_login.go,sso.go,handlers.go}` and tests
- `apps/backend/internal/auth/{login_transactions.go,service_sso.go}` and tests
- `apps/backend/internal/backendapp/{auth.go,boot_state.go}`
- `apps/backend/cmd/plugin-fixture/` (auth provider and manifest)
- `apps/web/app/auth/login-page.tsx`, `apps/web/lib/i18n` locale files
- `apps/web/e2e/tests/auth/sso-login.spec.ts`
- `docs/decisions/0050-plugin-external-auth-capability.md`,
  `docs/specs/plugins/system-design/plugins-01.md`, `docs/public/plugins-*.md`

## Dependencies

None. The ADR must be accepted first.

## Risks

- Changing the bridge signature affects `backendapp/helpers.go` wiring and the
  existing `sso-login-screenshot.spec.ts`. Update or replace that spec.
- The cookie path `/api/plugins/` must match the port-scoped naming used by
  `CookieNameForRequest`.

## Parallelism

`sequential`

## Inputs

- Design sections: Sign-in transaction, Control flow, and Data and contracts.
- `handlers_webhook_auth_test.go`, `auth_login_test.go`, and the
  `auth-lifecycle.spec.ts` patterns.

## Results

Pending.
