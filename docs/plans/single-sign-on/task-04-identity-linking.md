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

- Link initiation and password creation require exact canonical Origin and
  a browser session. Serialize the callback's session and tenant recheck
  with revocation and all browser session replacement paths.
- Identity list and delete with the usable-method guard.
- `POST /api/v1/auth/password/initial`.
- `kandev auth recover-password --user-id ID`, host-local offline recovery
  with no role changes and no setup re-entry.
- The Sign-in methods card and locales.

## Out of scope

- Admin management of other users' identities.

## Acceptance

- Service tests cover:
  - Cross-site and cross-port starts, untrusted forwarding and PAT-only starts.
  - A blocked adapter callback during logout or when another account
    replaces the browser session. No link is created; the new session
    remains live. Assert this with barriers on SQLite and PostgreSQL.
  - Cross-tenant linking and identities owned by another user.
  - Removing the last usable method.
  - An actual built launcher running offline recovery against a disposable
    initialized database: restored login, revoked old sessions, no new
    user or grant, no setup reopening.
- Desktop and phone E2E: Connect, then Disconnect, then Set password.

## ASCII UI preview

UI-03, from [plan](plan.md#ui-03-settings--account--security-linked-identities-task-04).
AC-004.1, AC-004.3, AC-004.5 and AC-004.6. Phone actions stack; E2E checks
the session-loss outcome and the guarded Disconnect on both viewports.

```text
| Password     not set                       [ Set password ] |
| Authentik    linked 2026-12-01                [Disconnect]  |
| Google       not linked                       [ Connect ]   |
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/backend && go test -tags fts5 ./cmd/kandev -run '^TestAuthRecoverPasswordLauncher$' -count=1)
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(set -o pipefail; cd apps/backend && go test -tags fts5 -json -run '^(TestPostgresSSOLinkSessionReplacement|TestPostgresAuthRecoverPasswordLauncher)$' ./internal/auth ./cmd/kandev -count=1 | jq -es 'map(select(.Action == "pass") | .Test) | index("TestPostgresSSOLinkSessionReplacement") != null and index("TestPostgresAuthRecoverPasswordLauncher") != null')
(cd apps/web && pnpm vitest run components/settings/account/linked-identities-card.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-link.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-link.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_sso.go,attempts.go,service_credentials.go}`
  and tests
- `apps/backend/internal/auth/store/store.go` and
  `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/backend/internal/launcher/` and `apps/backend/cmd/kandev/` actual
  launcher tests on SQLite and PostgreSQL.
- `apps/web/components/settings/account/linked-identities-card.tsx` and its
  test, plus locale files
- `apps/web/e2e/tests/auth/{sso-link,mobile-sso-link}.spec.ts`

## Dependencies

Task 02.

## Risks

- Middleware identity is not sufficient at commit; re-read the origin session
  while holding the same guard that revocation uses.

## Parallelism

`sequential`

## Inputs

- Design sections: Intents and Local login restriction.
- `account-security-hostnames.spec.ts`.

## Results

Pending.
