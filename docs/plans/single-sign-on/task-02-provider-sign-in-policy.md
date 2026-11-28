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
  - AC-AUTH-SINGLE-SIGN-ON-002.1
  - AC-AUTH-SINGLE-SIGN-ON-002.2
  - AC-AUTH-SINGLE-SIGN-ON-002.3
  - AC-AUTH-SINGLE-SIGN-ON-002.4
  - AC-AUTH-SINGLE-SIGN-ON-002.5
  - AC-AUTH-SINGLE-SIGN-ON-002.6
  - AC-AUTH-SINGLE-SIGN-ON-002.7
  - AC-AUTH-SINGLE-SIGN-ON-002.8
  - AC-AUTH-SINGLE-SIGN-ON-002.9
  - AC-AUTH-SINGLE-SIGN-ON-002.10
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 02: Provider sign-in policy

## Summary

Operators configure each provider's domain, email trust, group-to-role rules,
default role, role sync, and target organization. The host enforces the
configuration on every SSO sign-in.

## In scope

- The `auth_sso_policies` table and store methods.
- The pure `resolveSignIn` function.
- `CompleteExternalLogin` enforcement, including last-admin preservation during
  sync.
- The operator policy routes.
- Filtering boot providers by enabled policy.
- The `/settings/system/single-sign-on` page (provider cards), sidebar entry,
  and locales.

## Out of scope

- The local-login section (Task 03), Connect buttons (Task 04), and setup
  (Task 05).

## Acceptance

- Table-driven resolver tests cover every branch in the design's Provider
  policy order.
- Service tests prove org placement, admin-link refusal, and the warning that
  keeps the last admin.
- `sso-settings.spec.ts` and its mobile variant save a deny-default policy. The
  fixture identity is then rejected with `not_allowed`.

## ASCII UI preview

UI-02 provider card, from [plan](plan.md#ui-02-settings--system--single-sign-on-tasks-02-and-03)
(the local-login section is added in Task 03).

```text
+-- Authentik  (kandev-oidc / oidc)            [x] Enabled ---+
| Allowed email domains  [example.com                     ]   |
| Group rules  [kandev-admins] -> [Admin v] ! grants admin [x]|
| Everyone else          [Member v]                           |
| [x] Update role on every sign-in                            |
| [ ] Trust unverified emails from this provider              |
|                                              [ Save ]       |
+-------------------------------------------------------------+
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/auth/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/web && pnpm vitest run components/settings/system)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-settings.spec.ts tests/auth/mobile-sso-settings.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/store/{schema.go,store.go,models.go}`
- `apps/backend/internal/auth/{sso_policy.go,service_sso.go}` and tests
- `apps/backend/internal/auth/httpapi/handlers_sso.go` and tests
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/web/components/settings/system/single-sign-on-settings.tsx`,
  `apps/web/src/settings-routes.tsx`, `apps/web/components/app-sidebar/sections/settings/settings-tree.tsx`,
  `apps/web/lib/api/domains/auth-api.ts`, locale files
- `apps/web/e2e/tests/auth/{sso-settings,mobile-sso-settings}.spec.ts`

## Dependencies

Task 01.

## Risks

- The organization feature is still a draft. Hide the organization selector
  when organizations are off.
- Role sync must use the existing last-admin guard. It must not add a parallel
  guard.

## Parallelism

`sequential`

## Inputs

- Design sections: Provider policy, Persistence, and HTTP API.
- `service_users.go` last-admin guard, and `users-self-actions.spec.ts`.

## Results

Pending.
