---
id: "01-bound-sign-in-transaction"
title: "Bound sign-in attempt"
status: done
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
  - AC-AUTH-SINGLE-SIGN-ON-001.10
  - AC-AUTH-SINGLE-SIGN-ON-001.11
  - AC-AUTH-SINGLE-SIGN-ON-002.1
  - AC-AUTH-SINGLE-SIGN-ON-002.9
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
  - ../../specs/auth/system-design/single-sign-on-browser-credentials.md
---

# Task 01: Bound sign-in attempt

## Summary

The host accepts an identity only in these conditions:

- The identity arrives on its provider's declared callback.
- It is bound to the single live attempt of the browser that started the
  attempt.
- It is stored under a host-derived provider key.

The host redirects callback outcomes except temporary storage or startup
failures on exact canonical browser routes, which return standalone
localized 503 HTML instead. Automatic email linking is removed.

## In scope

- **Manifest:** `AuthProvider.Callback`, unique provider IDs and keys, and the
  `SSOProviders()` skip rules. The provider projection uses the composite
  `pluginId/providerId`.
- **Attempts:** `attempts`, with a hard cap and no eviction of pending
  attempts, plus the bounded initiate limiter. Initialize persistent browser
  ownership at successful issuance; capture revision and predecessor at
  start, and use that snapshot for guarded SSO completion, never a new
  admission at callback. Task 02 adopts the shared auth mutation guard.
  Own revision-scoped session cookie naming and resolution, safe cleanup
  and the delivery bound. Initially exercise SSO-only issuance through it;
  Task 04 adopts the same path for existing credential issuers.
  Verify exact-name lookup over repeated Cookie headers with different
  orders, duplicate-match rejection, and no fallback to stale slots.
  Withhold cleanup after observing retired slots; reaching the budget
  must refuse issuance without side effects or hiding the current slot.
  After observation, deliver a pre-observation Cookie snapshot late; it
  must not release capacity. Only fresh absence with the binding-specific
  challenge releases it. Deliver held response headers after server
  expiry while preserving the original Date; inspect the real browser
  jar and verify time alone never releases the reservation. Verify the
  localized isolated-browser recovery when delivery remains uncertain.
  Remove IndexedDB state and the binding envelope but keep retired slot
  cookies. Bootstrap must refuse new capacity or adoption and show the
  isolated-browser recovery path.
- **Canonical origin and relay:** port-suffixed host-only binding cookies,
  host-issued protocol state and stable host start/callback routes. Strip
  the whole cookie family and reserved headers on all relays.
- **Assertion v2:** parsing, separate `auth_sso_identities` storage, and
  rejection of existing-email matches. Never resolve or delete v1 rows.
- **Outcomes:** host-owned dispatch and feedback page, including retired
  callbacks, missing directives and localized 503s on canonical browser
  paths. Do not change unrelated API responses.
- **Plugin fixture:** the fake auth provider asserts a configurable identity
  and the binding it stored.

## Out of scope

- Task 02 supplies persisted approval and admission. Production v2
  discovery and direct dispatch stay closed until Task 04 migrates all
  competing issuers. Use an isolated fixture, not a production bypass.
- Link and setup intents, local login, and documentation cutover are separate.

## Acceptance

- Go tests cover these cases:
  - State mismatch, replay, expiry, restart, cross-provider overlap, and
    a stale/in-flight callback followed by successful current completion.
  - Capacity refusal without eviction.
  - Non-callback directives and failures before and after plugin dispatch.
  - Auth-disabled direct start and callback with a ready staged provider
    do not dispatch, reserve state or issue credentials.
  - Provider removal or key change, restart, and independent credential and
    persistence errors without identity or session writes.
  - `TestSSOBrowserStorageUnavailable` runs the same route matrix on the
    held bootstrap listener and the real application router with either a
    degraded required-store gate or a cookie-lookup-only failure.
    Exercise direct canonical HTTPS, trusted forwarded origin, untrusted
    forwarded scheme/host, wrong method, origin or path, and link POST.
    Only exact canonical start and callback return localized 503 HTML,
    without redirects or cookie mutation. During bootstrap, `/health`
    succeeds, `/ready` fails and neighboring APIs retain JSON.
    Use the stable `Mode/Variant/Route` subtest names from the verification
    block: both Start and Callback per variant, then standalone LinkPOST
    and AdjacentAPI controls in each mode.
  - With only the required-store gate degraded, adjacent APIs and link
    POST retain its `persistence_unavailable` JSON 503. Neither browser
    routes nor those controls reach auth or dispatch, or mutate cookies.
  - With required stores healthy, fail only the session-cookie lookup and
    send a valid PAT alongside the cookie. Exact routes return the HTML
    503 with no PAT lookup, dispatch or session write. An adjacent
    PAT-capable API authenticates with the same credentials; without a
    usable PAT it retains typed JSON 503. Also cover custom/port-scoped
    cookies, repeated cookie headers and tenant lookup failure on a
    touch-due session. No session refresh on callback failure.
  - Cross-provider subject, a v1 row resembling a v2 key, and an existing
    email in another tenant.
- Desktop and phone E2E verify stale callback feedback while signed in and
  after query cleanup. In the desktop test, two HTTPS instances on one
  hostname with distinct ports and the same custom cookie base finish SSO
  in one browser. Revisit the first origin after both sessions exist;
  each still hydrates only its own session and neither forwards the
  other origin's credentials.
  Inspect the initial HTML and app-state fallback on an authenticated
  route: neither contains protected state. Correct identity readback
  returns it. With only the saved bootstrap identity in conflict and an
  otherwise live cookie, neither boot transport nor readback discloses
  protected data, and no authenticated SPA mounts.
  Task 02 verifies the provider replacement/removal flows end to end.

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
set -e -o pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1)
(cd apps/backend && go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1)
(cd apps/backend && go test -tags fts5 -json -run '^TestSSOBrowserStorageUnavailable$' ./internal/backendapp -count=1 | jq -es '
  [.[] | select(.Action == "pass") | .Test] as $passed |
  "TestSSOBrowserStorageUnavailable/" as $prefix |
  ((["Bootstrap","RequiredStores","CookieLookup"] |
    map(. as $mode |
      ((["DirectHTTPS","TrustedForwarded","UntrustedForwarded","WrongMethod","WrongOrigin","WrongPath"] |
        map(. as $variant | ["Start","Callback"] | map($variant + "/" + .)) | flatten)
       + ["LinkPOST","AdjacentAPI"]) | map($mode + "/" + .)) | flatten)
    + ["Bootstrap/LivenessAndReadiness","CookieLookup/AdjacentWithoutUsablePAT",
       "CookieLookup/CustomCookie","CookieLookup/PortScopedCookie",
       "CookieLookup/RepeatedCookieHeaders","CookieLookup/TouchDueTenantFailure"]
    | map($prefix + .) | . - $passed | length == 0)
  and all(.[]; .Action != "skip" or .Test == null)')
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
- `apps/backend/internal/backendapp/{auth.go,boot_state.go,helpers.go,httpserver.go,persistence_middleware.go}`
- `apps/backend/cmd/plugin-fixture/` (auth provider and manifest)
- `apps/web/src/auth-gate.tsx` and the host-owned auth outcome screen.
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

Implemented with production dispatch closed as specified. The host validates declared callback pairs, projects
active adapters with a composite key, and reserves their webhook keys from the
generic relay. The relay removes SSO metadata and credential cookie families
and rejects external assertions. The legacy assertion-to-session path and its
email auto-linking are removed without deleting stored identities. Production
boot does not advertise any adapter.
Ordinary browser-session lookup now checks tenant eligibility before touching
the session, so tenant lookup failure leaves its activity and expiry intact.
Canonical GET start and callback paths now share an HTTPS origin classifier
and localized, no-cookie `503` page across bootstrap, required-store
middleware, and read-only credential lookup without PAT fallback.
Healthy canonical start requests are denied and obsolete callbacks reach the
host-owned localized outcome page. Stale callbacks keep the signed-in session.
Durable browser ownership now keeps the confirmed lease high-water mark,
exact revision slot and reservation budget across restarts. Cleanup requires
an observed token and a one-use absence challenge. In the isolated Go flow
fixture, the host links the start snapshot, the adapter's assertion and
transactional credential delivery. Production registers the closed routes
without a dispatcher.

Verification:

- `go test -tags fts5 ./internal/auth/... ./internal/plugins/... -count=1`
  exited 0 (15 packages with passing tests, 2 with no test files).
- The same backend scopes with `-trimpath` passed after the final code changes.
- `go test -tags fts5 -run 'SSO|Boot' ./internal/backendapp -count=1`
  exited 0 with disposable PostgreSQL. An earlier password-less fixture
  DSN caused the PostgreSQL boot smoke to select the default database and
  encounter a duplicate test function. Supplying a dummy password for the
  trusted disposable socket selected the intended database.
- The exact `TestSSOBrowserStorageUnavailable` JSON/JQ check returned
  `true` without skips. The bootstrap test uses the held listener; the
  required-store and cookie-lookup modes use `buildHTTPServer`.
- `pnpm install --frozen-lockfile` exited 0 in a disposable verification
  checkout on `/dev/sdd`.
- `pnpm vitest run app/auth/login-page.test.tsx` failed at the expected
  assertions before the outcome screen implementation, then passed all
  four cases without skips.
- `go test -race -p 6 -trimpath -tags fts5 ./internal/auth ./internal/auth/store
  -run '^TestSSO(Attempt|Assertion|Initiate|Identity)' -count=1` exited 0
  with a disposable PostgreSQL DSN; the SQLite and PostgreSQL identity
  isolation cases both passed without skips.
- The exact desktop `auth` command passed 3 tests and the phone
  `mobile-chrome` command passed 2, without skips. Tests cover stale callback
  feedback and unchanged credentials, successful HTTPS sign-in and protected
  readback, dual-port isolation on desktop, and recovery when the saved
  browser proof conflicts. Desktop also verified a held callback response
  with its original Date, a cookie delivered after the session row expired,
  budget refusal without discarding the current credential, and recovery
  with only retired cookies present. The tests used Chromium headless shell
  149.0.7827.0 from `@sparticuz/chromium@149.0.0` in the verification checkout
  because Playwright's download endpoint refused connections.
- SQL guard exited 0. Store conformance timed out (480 seconds). A focused
  rerun passed `TestUpgradeFixtureManifest` and timed out in
  `TestPreviousStableUpgrade` (250 seconds).
- Race tests passed for the isolated flow and binding readback, and for
  durable lease confirmation, atomic credential replacement and causal
  cleanup against both SQLite and PostgreSQL. SQL guard exited 0 after the
  schema changes.
- The isolated HTTP readback and public boot tests passed. The protected
  loader ran only with an exact proof and live slot. The SDK subprocess
  fixture completed initiate and callback through a disposable HTTPS IdP,
  rejecting mismatched bindings, replaced revisions and replay.
- The frontend IndexedDB, boot and outcome tests passed (27 cases), and
  web typecheck exited 0 in the disposable checkout.

Production SSO remains unavailable until Task 04. Task 02 owns applied
provider admission and the policy and revocation boundary. The isolated SDK
and browser tests are not evidence of production adapter admission.
