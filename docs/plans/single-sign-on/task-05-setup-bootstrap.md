---
id: "05-setup-bootstrap"
title: "First admin through SSO"
status: done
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
  - ../../specs/auth/system-design/single-sign-on-deployment.md
  - ../../specs/auth/system-design/single-sign-on-browser-credentials.md
---

# Task 05: First admin through SSO

## Summary

In setup mode, an SSO identity whose group rules resolve to `admin` completes
setup through `completeSetup`. The password wizard uses the same function.
`completeSetup` re-reads durable state, so at most one setup ever completes.

## In scope

- Use the shared setup transaction and monotonic completion marker from
  Task 02 for SSO completion and restart recovery.
- Support the staging-only default organization target while both flags
  are off. Resolve it on the first restart with both on and bind it on the
  setup commit. Do not offer it as an unscoped regular provider.
- Require host-local exact-byte approval before first operator-only
  startup; an auth-off installation is not approval. Require an eligible
  provider and admin rule; preserve the first-admin operator grant.
- Open `ModeSetup` production discovery and start/callback dispatch only
  in the same change as setup admission and completion checks.
- Error banners and provider buttons in the setup wizard, with locales.

## Out of scope

- Configuring policy after setup starts. The operator prepares the policy
  while auth is disabled, as the Task 07 guide describes.

## Acceptance

- Service tests cover:
  - A race between password setup and SSO setup.
  - Two SSO providers racing.
  - Cancellation after commit and restart after removing all SSO links.
  - Stage the default target with both flags off and restart with both on.
  - Password setup wins; the staged provider remains unavailable until
    configured by the operator. Initialized flags-off cannot stage again.
  - Reject a non-admin identity, an unavailable default tenant or a provider
    configured for a different tenant.
  - Commit first-admin setup but discard the credential response. In the
    same cookie jar, show localized missing-credential recovery and refuse
    another issuance without the live predecessor. Sign in from an
    isolated jar; the original owner/revision and durable setup marker
    are unchanged and first-admin promotion happened exactly once.
- Replace Task 04's intermediate `SetupSSOClosed` case with
  `SetupEligibleDispatch` using normal production wiring: boot, direct
  start and callback admit only setup-eligible providers. Direct requests
  for an otherwise configured ineligible provider create no attempt,
  reach no adapter and cannot complete first-admin setup.
- In `SetupToLoginDispatch`, admit a real setup attempt, then complete
  password setup in a different browser. The original browser snapshot
  and reservation must remain current. A staging-only provider is
  rejected before adapter dispatch; a regular-eligible provider dispatches
  as ordinary login and cannot run setup. Verify a mode change during
  adapter I/O denies completion rather than reinterpreting the assertion.
- Desktop and phone E2E stage two adapters with valid policies before
  bootstrap. Approve one by digest through startup config. After enabling
  both flags, only that adapter is offered; exercise denial and admin
  completion. Test setup races and restart on both database engines.
  On both engines use the full-lifetime issuance guard for SSO setup:
  a held callback with too little binding lease writes no setup state,
  account, identity or session. Renew the same binding and start a fresh
  attempt; the winner gets the full configured cookie lifetime.

## ASCII UI preview

UI-04, from [plan](plan.md#ui-04-setup-wizard-task-05).
AC-005.1 through AC-005.3. The wizard has one scroll owner; the banner and
admin action remain reachable on phone. Verify on `mobile-sso-setup.spec.ts`.
UI-02 staging row (AC-005.1): use a labeled, touch-accessible picker in the
provider settings form. Verify the staged target survives restart in the
desktop and phone setup specs.

```text
|  ! You are not allowed to sign in.     |  <- ?sso_error=not_allowed
|  [ Continue with Authentik          ]  |  <- admin-rule providers only
|  -- or create an administrator with a password --  |
```

## Verification

```bash
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(set -o pipefail; cd apps/backend && go test -tags fts5 -json -run '^TestPostgresSSOSetupConcurrency$' ./internal/auth -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestPostgresSSOSetupConcurrency/PasswordWins","TestPostgresSSOSetupConcurrency/CompetingProviders",
    "TestPostgresSSOSetupConcurrency/RestartAfterCredentialRemoval"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/backend && go test -tags fts5 ./internal/auth/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/backend && go test -tags fts5 -json -run '^TestSSOProductionIntents$' ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestSSOProductionIntents/SetupEligibleDispatch","TestSSOProductionIntents/SetupToLoginDispatch",
    "TestSSOProductionIntents/EnabledOfferAndDispatch"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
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

The PostgreSQL exact concurrency gate returned `true` for all three required
cases with zero skips; the same cases passed on SQLite. The tagged auth
suite passed. `go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp
-count=1` exited 0, and the production intent gate returned `true` for all
three named cases without skips (`bg_259`). The exact desktop and phone
Playwright commands each passed one case, without skips (`local://441.log`),
including real v2 setup and missing-credential readback. The setup wizard
unit test passed within the 55-case auth and plugin settings run.
