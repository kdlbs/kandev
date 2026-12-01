---
id: "04-identity-linking"
title: "Identity linking and recovery password"
status: done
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
  - ../../specs/auth/system-design/single-sign-on-browser-credentials.md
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
- Adopt the shared browser ownership transition for the existing password
  and invite issuers, password setup and logout, including expiry/revocation.
  Open production login discovery and login/link dispatch in `ModeEnabled`
  in the same change, only after all issuer and lifecycle writers
  participate. Leave `ModeSetup` closed to SSO until Task 05.
  Activate the canonical public-shell and verified-hydration path in that
  same change; earlier production builds keep the existing boot transport.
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
  - Two overlapping issuances with the same predecessor, and two first
    issuances without a predecessor. Delay the losing response until after
    the winner; it writes no cookie. Also delay initial-password commit and
    let revocation or replacement win; no password hash is written.
  - Revoke or expire the winning first session before the loser commits.
    The loser issues no cookie or session and cannot consume an invite or
    provision an account. The revision still fences the stale request.
  - Admit an SSO login with a valid browser binding and no session cookie.
    During the IdP round trip, issue a password session on that binding,
    assert the revision advanced, then revoke it and assert no live
    predecessor. Deliver the delayed callback with the same binding and no
    session cookie, not a revoked cookie. Assert the original attempt is
    still current, reserves normally, and passes a valid adapter assertion
    and current policy to the ownership decision. Reject on the stored
    revision mismatch, not attempt deletion or an invalid credential.
    Assert no new cookie, session or account. A fresh SSO start and
    callback in the same final state succeeds. Run both on both engines.
  - An admitted invite loses without consumption or provisioning if SSO
    issues and expires first.
  - Same-host alias login and logout with a custom cookie name: neither
    writes, clears, or revokes the canonical cookie/session.
  - Cross-tenant linking and identities owned by another user.
  - Removing the last usable method.
  - A built launcher driven through a local terminal against a disposable
    initialized database: restore login without echoing credentials,
    revoke old sessions, and preserve roles, user count and setup state.
- Desktop and phone E2E: Connect, then Disconnect, then Set password.
- On desktop and phone, hold an already-committed issuance HTTP response
  before its Set-Cookie reaches the browser. Revoke its live session
  independently, then issue a new session for a different user on the
  same binding and deliver that response first. Release the held response
  into the same browser cookie jar. Verify both slots were actually
  installed before the protected request identifies the newer user;
  a request with only the revoked slot cannot authenticate. Cover a custom
  namespace and verify cleanup cannot delete the live slot.
- In desktop and phone browser projects, race two normal boots in a fresh
  browser context. Hold one response, let the other finish, commit a
  session, then release the held response. Repeat with navigation, page
  close and application abort, including around renewal. If a late
  response reaches the jar it must preserve the same ownership identity,
  and the committed session must remain usable.
- On both engines, hold each existing issuer across the binding's
  full-lifetime threshold: SSO login, password login and setup, and invite
  acceptance. Task 05 owns SSO setup.
  Reject without consuming an invite or writing session, account, or setup
  state. Renew the same binding and retry (fresh IdP attempt for SSO);
  verify the resulting cookie receives the full configured lifetime.
- Hold renewal before its Set-Cookie reaches the browser. Read back the
  old envelope, cross the old full-TTL threshold, and verify the issued
  but unconfirmed renewal does not permit credential, account, invite or
  setup writes. Cover SSO already in flight while another tab renews.
  Deliver and confirm the exact renewal; retry and verify the full TTL.
  Then deliver a held older same-binding envelope beyond its individual
  lease deadline, with its confirmation record pruned. The newer session
  remains usable and the confirmed mark, revision and session identity
  stay unchanged; the old envelope cannot confirm a renewal.
  Separately, hold an old binding response, reset IndexedDB and cookies,
  and establish and sign in on a new binding in the same context. Deliver
  the old envelope while the new revision cookie remains visible. Verify
  neither namespace authenticates and the SPA shows localized recovery
  via an isolated cookie jar, without changing either session in storage.
  With no cookie-level conflict signal, change only the browser's saved
  identity and require public-only HTML, app-state and rejected protected
  hydration. Check this in the real browser, not only the render branch.
  In `SSO-04 paired identity readback` on both viewports, change only
  IndexedDB during a valid SSO login attempt, keeping the binding cookie
  and ownership snapshot unchanged.
  Assert adapter completion, the host success redirect to `/`, and a
  committed session with its exact credential slot for that binding.
  Independently observe that the real return readback sends that exact
  newly issued slot. Require typed identity-mismatch recovery, not
  `browser_credential_missing`, with no protected payload or authenticated
  mount. Restore the matching IndexedDB identity without reissuing or
  changing cookies, then read back the same route with the same live
  credential. Require seeded protected data and an authenticated SPA mount.
  As a control, keep the attempt valid but introduce conflicting
  same-origin cookie namespaces. Assert direct start and the pending
  callback both reject with no adapter dispatch or auth mutation.
- Name the production-wiring cases `EnabledOfferAndDispatch` and
  `SetupSSOClosed`. After completed setup, verify an approved provider is
  in boot and direct start/callback reach the eligible adapter. In
  `ModeSetup`, the same declaration shows no offer; direct start/callback
  create no attempt, adapter dispatch, credential or session. Run the
  password-then-revocation check through the production issuance guard.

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
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
: "${KANDEV_TEST_POSTGRES_DSN:?Set and export a disposable PostgreSQL test DSN}"
(cd apps/backend && go test -tags fts5 -json -run '^(Test(Postgres|SQLite)SSOLinkSessionReplacement|TestAuthRecoverPasswordLauncher)$' ./internal/auth ./cmd/kandev -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestAuthRecoverPasswordLauncher/SQLite","TestAuthRecoverPasswordLauncher/PostgreSQL"] +
   (["RevocationWins","ReplacementWins","ConcurrentReplacement","ConcurrentFirstIssuance",
     "FirstWinnerRevoked","FirstWinnerExpired","PasswordThenRevocationFencesSSO",
     "SSOThenExpiryFencesInvite","OffOriginCustomCookie","DelayedInitialPassword"] |
    map(. as $case | ["TestPostgresSSOLinkSessionReplacement/","TestSQLiteSSOLinkSessionReplacement/"] |
    map(. + $case)) | flatten) - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/backend && go test -tags fts5 -json -run '^TestSSOProductionIntents$' ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  (["TestSSOProductionIntents/EnabledOfferAndDispatch","TestSSOProductionIntents/SetupSSOClosed"]
    - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
(cd apps/web && pnpm vitest run components/settings/account/linked-identities-card.test.tsx)
: "${TMPDIR:?Set TMPDIR to the verified cache-drive temp directory}"
report=$(mktemp "$TMPDIR/sso-readback.XXXXXX.json")
trap 'rm -f "$report"' EXIT
export PLAYWRIGHT_JSON_OUTPUT_FILE="$report"
for target in 'auth:sso-link.spec.ts' 'mobile-chrome:mobile-sso-link.spec.ts'; do
  project=${target%%:*}
  spec=${target#*:}
  : > "$report"
  (cd apps/web && pnpm e2e:run --host --project "$project" -- "tests/auth/$spec" --reporter=json)
  jq -e --arg project "$project" '
    [.suites[] | .. | objects | select(.title == "SSO-04 paired identity readback") |
      .tests[]?] |
    length == 1 and all(.[]; .projectName == $project and .status == "expected"
      and .expectedStatus == "passed" and .results[-1].status == "passed")
  ' "$report"
done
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

- The exact `go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1`
  command exited 0 with the disposable PostgreSQL DSN. The named no-skip
  gates returned `true` for the ten SQLite and ten PostgreSQL
  session-replacement cases, the two real launcher PTY cases, and
  `EnabledOfferAndDispatch` and `SetupSSOClosed`.
- `TestSQLiteSSOBrowserFullTTL` and `TestPostgresSSOBrowserFullTTL` passed all
  four issuers on both engines. An issued but unconfirmed renewal did not
  advance the lease; the retried credential after confirmation got exactly
  the configured TTL in storage. The production wiring test also held a
  first SSO attempt across password issuance and revocation and observed a
  successful fresh attempt on the same binding.
- `linked-identities-card.test.tsx`: two passed. Playwright's exact desktop and
  phone `--host` commands each passed 12 tests, zero skips or unexpected
  results. Both JSON gates returned `true` for the named paired identity
  readback case (`local://433.log`). Exact browser proof followed the fixes
  for shared pnpm cache layout and the redirect preemption in the test:
  the revocation case now verifies the real IdP callback outcome and absence
  of a credential before rendering the returned public route.
