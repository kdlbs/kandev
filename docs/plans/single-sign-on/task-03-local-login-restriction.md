---
id: "03-local-login-restriction"
title: "Local login restriction"
status: done
wave: 5
depends_on:
  - "02-provider-sign-in-policy"
  - "04-identity-linking"
  - "05-setup-bootstrap"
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

The SSO authority can limit password sign-in or turn it off. The mutation
guard preserves an authority with a recovery password after the mode changes,
including on role, credential and provider changes.

## In scope

- The `auth_login_settings` table, `effectiveLocalLogin`, and
  `KANDEV_AUTH_LOCAL_LOGIN`, registered in the config catalog.
- `ErrLocalLoginDisabled` in `Login`, `CreateInvite`, and `AcceptInvite`.
- Serialize local-login decisions with password session issuance and invite
  create/accept. Check the verified password's revision under the guard;
  invite consume, provisioning and session issuance are one transaction.
- The local-login routes with the 409 guard, and `StatePayload.localLogin`.
- Track eligible successful sign-in at the provider generation; apply recovery
  guards at every mutation that can invalidate recovery, including org
  lifecycle and planned provider loss. Validate environment overrides
  through the same restriction prerequisites before serving.
- Login page modes, the invite page message, the settings section, and locales.

## Out of scope

- Changes to the personal access token (PAT) flow.
- Probing IdP health beyond checking whether a provider is offered.

## Acceptance

- Service tests cover these cases:
  - Every mode combined with every role.
  - The fallback from `none` to `admins`.
  - Restriction denied without current SSO evidence or a recovery authority.
  - A concurrent mutation cannot remove the last recovery authority; an org
    admin without the operator tier does not count with organizations on.
  - An outage leaves the documented recovery password path available.
  - Invite creation/acceptance blocked; PATs remain usable.
  - A concurrent restriction before password or invite commit issues no
    session and does not change invite or account state; run also on
    PostgreSQL with independent connections and deterministic barriers.
- Desktop and phone E2E change the mode, assert the sign-in controls and
  open a blocked invite; verify its original role or tenant does not change.

## ASCII UI preview

UI-01, UI-02 local-login section and [UI-05](plan.md#ui-05-invite-rejected-by-local-login-policy-task-03).
AC-003.3, AC-003.6 and AC-003.7. Shared single column, with no blocked
invite form. `mobile-sso-local-login.spec.ts` taps Back to sign in.

```text
|  [ Continue with Authentik          ]  |
|  ---------------- or ----------------  |
|  > Administrator sign-in               |  <- `admins`; hidden in `none`

| Who can sign in with a password  (o) Everyone ( ) Admins ( ) Nobody |

| This invitation cannot be accepted.   |
| Ask your administrator for access.    |
| [ Back to sign in                   ]  |
```

## Verification

```bash
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/common/config -count=1)
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(set -o pipefail; cd apps/backend && go test -tags fts5 -json -run '^TestPostgresSSOLocalLoginCommit$' ./internal/auth -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestPostgresSSOLocalLoginCommit/Password","TestPostgresSSOLocalLoginCommit/InviteCreate",
    "TestPostgresSSOLocalLoginCommit/InviteAccept","TestPostgresSSOLocalLoginCommit/LastRecoveryAuthority"] - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/web && pnpm vitest run app/auth/login-page.test.tsx components/settings/system/single-sign-on-settings.test.tsx)
(cd apps/web && pnpm e2e:run --project auth -- tests/auth/sso-local-login.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome -- tests/auth/mobile-sso-local-login.spec.ts)
```

## Files likely touched

- `apps/backend/internal/auth/{service_credentials.go,service_invites.go,local_login.go,state.go}`
- `apps/backend/internal/auth/store/schema.go` and
  `apps/backend/internal/auth/httpapi/handlers_sso.go`
- `apps/backend/internal/common/config/catalog.go`
- `apps/web/app/auth/{login-page.tsx,invite-page.tsx}`,
  `apps/web/components/settings/system/single-sign-on-settings.tsx`,
  `apps/web/lib/state/slices/auth/types.ts`, and locale files
- `apps/web/e2e/tests/auth/{sso-local-login,mobile-sso-local-login}.spec.ts`

## Dependencies

- Task 02 provides the authority and the providers.
- Task 04 provides linked identities and recovery passwords.
- Task 05 provides SSO-only admins to test the guard.

## Risks

- A correct password combined with a 403 reveals that the password is valid.
  AC-AUTH-SINGLE-SIGN-ON-003.2 accepts this.

## Parallelism

`sequential`

## Inputs

- Design section: Local login restriction.
- `auth-lifecycle.spec.ts`.

## Results

The exact tagged auth/config package suite and PostgreSQL JSON gate passed
(`bg_263`), including all four named interleavings with no skips. The first
backend red run failed all four named cases on each database because
the undesired commits succeeded. The two frontend unit files passed 10 tests
(`bg_262`). The exact desktop and phone Playwright commands each passed one
case, zero skips (`local://441.log`): change the actual saved policy, show
the expected disclosures and provider links, and preserve the original
invite after the blocked flow.
