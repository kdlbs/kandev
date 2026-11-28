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
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
---

# Task 05: First admin through SSO

## Summary

In setup mode, the first SSO sign-in that passes provider policy becomes the
admin. It follows the same promotion, backfill, and tenant placement as the
password wizard.

## In scope

- The `setup` intent.
- A setup branch under `setupMu` that reuses `Setup` backfills and the
  `adminCreated` hook, with the external identity as the commit point.
- Fallback to `login` when setup has already completed.
- Provider buttons in the setup wizard.

## Out of scope

- Policy configuration during setup mode. Bootstrap uses the defaults or a
  policy saved before setup was enabled.

## Acceptance

- Service tests show these behaviors:
  - Setup promotes the default user and claims data.
  - A concurrent password setup wins cleanly.
  - A failed placement leaves setup retryable.
- `sso-setup.spec.ts` completes setup through the fixture provider and lands on
  `/` as admin.

## ASCII UI preview

UI-04, from the [plan](plan.md#ui-04-setup-wizard-task-05).

```text
|  [ Continue with Authentik          ]  |
|  -- or create an administrator with a password --  |
|  Display name / Email / Password  [ Create admin ] |
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/auth/... -count=1)
(cd apps/web && pnpm vitest run app/auth)
(cd apps/web && pnpm e2e:raw --project=auth tests/auth/sso-setup.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_setup.go,service_sso.go}` and tests
- `apps/web/app/auth/setup-wizard.tsx`, locale files
- `apps/web/e2e/tests/auth/sso-setup.spec.ts`

## Dependencies

Tasks 02 and 04. Both tasks share `service_sso.go` and transaction intents.

## Risks

- Extract the setup sequence into a shared helper instead of duplicating it.
  Two copies would drift.

## Parallelism

`sequential`

## Inputs

- Design section: Intents.
- `service_setup.go`, and the setup flow in `auth-lifecycle.spec.ts`.

## Results

Pending.
