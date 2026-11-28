---
id: "04-identity-linking"
title: "Identity linking"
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
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 04: Identity linking

## Summary

A signed-in user, including an admin, can connect and disconnect provider
identities from Settings > Account > Security. A link never changes the user's
role or session.

## In scope

- The `link` intent (`?intent=link` with a real session).
- `LinkExternal`.
- The identity list and delete routes, including the last-method guard.
- `SSOProvider.linkUrl`.
- The Linked identities card and locales.

## Out of scope

- Admin management of other users' identities.

## Acceptance

- Service tests show three behaviors:
  - Linking to self succeeds for an admin.
  - Linking an identity owned by another user is rejected.
  - Deleting the last usable method returns 409.
- `sso-link.spec.ts` covers Connect, then Disconnect. The mobile variant covers
  the stacked layout.

## ASCII UI preview

UI-03, from the [plan](plan.md#ui-03-settings--account--security-linked-identities-task-04).

```text
| Authentik   ana@example.com   linked 2026-12-01  [Disconnect]|
| Google      (not linked)                         [ Connect ] |
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/web && pnpm vitest run components/settings/account)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-link.spec.ts tests/auth/mobile-sso-link.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_sso.go,login_transactions.go}` and tests
- `apps/backend/internal/auth/store/store.go`, `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/web/components/settings/account/` (new linked-identities card), locale files
- `apps/web/e2e/tests/auth/{sso-link,mobile-sso-link}.spec.ts`

## Dependencies

Task 02.

## Risks

- The initiate request must resolve the caller's session even though the
  webhook is public. Confirm that `httpmw` attaches identity on deferred plugin
  webhook paths.

## Parallelism

`sequential`

## Inputs

- Design section: Intents.
- `account-security-hostnames.spec.ts` patterns.

## Results

Pending.
