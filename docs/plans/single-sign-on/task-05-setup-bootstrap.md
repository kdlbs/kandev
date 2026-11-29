---
id: "05-setup-bootstrap"
title: "First admin through SSO"
status: pending
wave: 4
depends_on:
  - "02-provider-sign-in-policy"
  - "04-identity-linking"
plan: "plan.md"
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-005
acceptance_criteria:
  - AC-AUTH-SINGLE-SIGN-ON-005.1
  - AC-AUTH-SINGLE-SIGN-ON-005.2
  - AC-AUTH-SINGLE-SIGN-ON-005.3
  - AC-AUTH-SINGLE-SIGN-ON-005.4
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 05: First admin through SSO

## Summary

In setup mode, an SSO identity whose group rules resolve to `admin` completes
setup through `completeSetup`. The password wizard uses the same function.
`completeSetup` re-reads durable state, so at most one setup ever completes.

## In scope

- Use the shared setup transaction and monotonic completion marker from
  Task 02 for SSO completion and restart recovery.
- Setup intent for an approved provider with an admin rule and default-tenant
  placement; preserve the existing first-admin operator grant.
- Error banners and provider buttons in the setup wizard, with locales.

## Out of scope

- Configuring policy after setup starts. The operator prepares the policy
  while auth is disabled, as the Task 07 guide describes.

## Acceptance

- Service tests cover:
  - A race between password setup and SSO setup.
  - Two SSO providers racing.
  - Cancellation after commit and restart after removing all SSO links.
  - Migration of existing installed state, including a disabled bootstrap user.
  - A non-admin IdP member or a provider in another tenant being refused.
- Desktop and phone E2E render provider denial on the wizard, then finish
  with an approved admin identity.

## ASCII UI preview

UI-04, from [plan](plan.md#ui-04-setup-wizard-task-05).
AC-005.1 through AC-005.3. The wizard has one scroll owner; the banner and
admin action remain reachable on phone. Verify on `mobile-sso-setup.spec.ts`.

```text
|  ! You are not allowed to sign in.     |  <- ?sso_error=not_allowed
|  [ Continue with Authentik          ]  |  <- admin-rule providers only
|  -- or create an administrator with a password --  |
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/web && pnpm vitest run app/auth/setup-wizard.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-setup.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-setup.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_setup.go,service_sso.go}` and tests
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/web/app/auth/setup-wizard.tsx`, the new `setup-wizard.test.tsx`, and
  locale files
- `apps/web/e2e/tests/auth/{sso-setup,mobile-sso-setup}.spec.ts`

## Dependencies

- Task 02 provides admin rules.
- Task 04 shares `service_sso.go` and the intents.

## Risks

- An E2E run that enters setup mode must restart to a baseline afterward,
  following the existing auth-project pattern.

## Parallelism

`sequential`

## Inputs

- Design sections: Setup completion and Intents.
- `service_setup.go`.

## Results

Pending.
