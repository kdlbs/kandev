---
created: 2026-11-28
status: in_progress
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
  - REQ-AUTH-SINGLE-SIGN-ON-002
  - REQ-AUTH-SINGLE-SIGN-ON-003
  - REQ-AUTH-SINGLE-SIGN-ON-004
  - REQ-AUTH-SINGLE-SIGN-ON-005
  - REQ-AUTH-SINGLE-SIGN-ON-006
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
  - ../../specs/auth/system-design/single-sign-on-deployment.md
  - ../../specs/auth/system-design/single-sign-on-browser-credentials.md
legacy_specs: []
---

# Implementation Plan: Single sign-on

## Overview

This plan delivers usable OIDC single sign-on (SSO) on top of the existing
`auth` plugin capability. The implementation starts from the approved proposal
for [#5570](https://github.com/kdlbs/kandev/issues/5570), including
[ADR 2026-11-28](../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md).

The order follows safety first. Task 01 closes the current contract's
login-CSRF, namespace, and email-linking gaps before new capability lands.
Policy and authority come next, and every later slice depends on them. Linking
and setup follow. Local-login restriction comes last, because its guard needs
linked identities and recovery passwords. Documentation and release close the
package.

## Scope

### In scope

- Bound attempts, assertion v2, host-owned outcomes, host-derived identity
  keys, and removal of automatic email linking.
- Provider policy, issuer pinning, the SSO authority, an atomic last-admin
  guard, and Settings > System > Single sign-on.
- Linking, the initial recovery password, first admin through SSO, and
  local-login restriction.
- The `kdlbs/kandev-plugin-oidc` plugin, public guides, and stale-spec cutover.

### Out of scope

- SAML, SCIM, IdP logout, SSO session age, and multiple issuers per plugin.
- Workspace or unit membership from IdP groups, SSO invite acceptance, v1
  identity migration, and forward auth.

## Technical approach

| Task | Boundary | Key changes |
| --- | --- | --- |
| 01 | `internal/plugins`, `internal/auth`, `backendapp`, login page, plugin fixture | Canonical origin, host state and browser attempts; relay credential stripping, typed outcomes and isolated v2 identities. Production SSO remains closed until Task 04 completes issuer migration. |
| 02 | `auth/store`, `user/store`, plugin lifecycle, settings UI | Provider approval, tenant scope, generation-fenced replacement, shared auth mutation guard, code admission authority, and provider settings. |
| 04 | `auth`, Account security UI | `POST /identities/links`, the link intent and session check, identity routes, and `SetInitialPassword`. |
| 05 | `auth`, setup wizard | Shared transactional setup with a monotonic marker; default-org bootstrap; setup offer filter and outcome. |
| 03 | `auth`, login, invite, settings pages, config catalog | Persist and enforce local-login mode; protect recovery authority in the shared mutation boundary. |
| 06 | `kdlbs/kandev-plugin-oidc` | OIDC adapter and staged release candidate; no publication dependency. |
| 07 | Host and plugin release tooling, public docs and curated registry | Prove broker and legacy writer cutover, smoke and promote the staged archive, and reconcile the catalog. |

Use one shared mutation guard for the rare database writes that change auth
invariants, and an in-memory attempt table for expiry and callback ownership.
OIDC handling remains in the plugin; code admission remains in the host.

## ASCII UI preview

The previews are illustrative. They use the existing `Card`, `Button`, `Input`,
`Select`, `Switch`, and `Alert` primitives, and all copy goes through i18next.

### UI-01: Login page, local login `admins` (Tasks 01, 03)

```text
+----------------------------------------+
|           [lock] Sign in to Kandev     |
|  ! Sign-in expired. Try again.         |  <- only with ?sso_error
|  [ Continue with Authentik          ]  |  <- one per offered provider
|  ---------------- or ----------------  |
|  > Administrator sign-in               |  <- `admins`; hidden in `none`;
|    Email    [....................]     |     expanded inline in `all`
|    Password [....................]     |
|    [ Sign in ]                         |
+----------------------------------------+
```

On a phone, the page keeps the same single full-width column. Provider buttons
come first unless local login is `all`, which keeps today's form-first order.
Applies to AC-001.5, AC-001.6 and AC-003.3 (short IDs use the
`AC-AUTH-SINGLE-SIGN-ON` prefix). Rendered checks: desktop/phone login and
local-login specs below; errors remain visible without dropping the session.

### UI-02: Settings > System > Single sign-on (Tasks 02, 03)

```text
Single sign-on
+-- Local login ----------------------------------------------+
| Who can sign in with a password  (o) Everyone (default)     |
|                                  ( ) Administrators only    |
|                                  ( ) Nobody (SSO only)      |
| (env-forced badge when KANDEV_AUTH_LOCAL_LOGIN is set)      |
+-------------------------------------------------------------+
+-- kandev-plugin-oidc / oidc                 [x] Enabled ----+
| Button label           [Authentik                      ]    |
| Redirect URI           https://kandev.example/api/v1/auth/  |
|                 sso/callback/kandev-plugin-oidc/oidc       |
|                        [Copy]                               |
| Approved issuer        https://auth.example/application/... |
| Authorization endpoint https://auth.example/.../authorize/  |
|                        [Re-pin...]  ! issuer mismatch seen  |
| Allowed email domains  [example.com, corp.example      ]    |
| Group rules                                                 |
|   [kandev-admins   ] -> [Admin  v]  ! grants Kandev admin [x]|
|   [+ Add rule]                                              |
| Everyone else          [Member v]  (Member | Guest | Deny)  |
| [x] Update role on every sign-in                            |
| [ ] Trust unverified emails from this provider              |
| Target  [Default organization on first setup v] (staging)   |
|                                              [ Save ]       |
+-------------------------------------------------------------+
```

Applies to AC-002.2, AC-002.11, AC-002.12 and AC-003.6. The existing System
settings content region is the only scroll owner. On phone, reuse the mobile
Account Security settings layout: each rule stacks group above role, and Save
stays in normal flow below its card, avoiding keyboard or safe-area overlap.
Disabled providers stay listed; no providers gives a marketplace link.
Rendered check: `mobile-sso-settings.spec.ts` scrolls to and taps Save,
asserts the hit target is at least 44px and contained, and verifies no
horizontal overflow and that the saved policy persists.

During auth-disabled staging, this target is distinct from org-less sign-in
(AC-005.1). Desktop/phone setup specs exercise the staged target after
restart. AC-002.14 and AC-002.15 add locked Feature Toggles rows and
quarantined-package/source approval to existing settings surfaces:

```text
Feature Toggles:  Organizations [Instance operator only]
Plugins:         Legacy plugin [Quarantined] [ Review approval ]
                 Update source [Paused]      [ Review approval ]
```

Reuse each settings screen's scroll owner, with labels and review actions
stacked on phone. The desktop and mobile SSO settings specs verify the
controls match the actor's authority and remain reachable.

### UI-03: Settings > Account > Security, Linked identities (Task 04)

```text
+-- Sign-in methods ------------------------------------------+
| Password     not set                       [ Set password ] |
| Authentik    linked 2026-12-01                [Disconnect]  |
| Google       not linked                       [ Connect ]   |
| ! Sign-in link expired. Try again.  <- only with ?sso_error |
+-------------------------------------------------------------+
```

On a phone, the rows stack and each action sits on its own line. Disconnect is
disabled, with its reason, when AC-AUTH-SINGLE-SIGN-ON-004.5 applies.
Applies to AC-004.1, AC-004.3, AC-004.5 and AC-004.6. Rendered checks:
`sso-link.spec.ts` and `mobile-sso-link.spec.ts` complete Connect and show
the unlink guard and recovery password controls inside the scroll region.

### UI-04: Setup wizard (Task 05)

```text
| ! You are not allowed to sign in.     |
| [ Continue with Authentik           ] |
| -- or create an admin with a password |
| Display name / Email / Password       |
| [ Create admin                      ] |
```

AC-005.1 through AC-005.3. The existing login/setup Card remains a
single-column surface on phones and desktop; its document scrolls vertically
with safe-area padding when content exceeds the dynamic viewport.
`mobile-sso-setup.spec.ts` tests denial then success on the rendered wizard.

### UI-05: Invite rejected by local-login policy (Task 03)

```text
| This invitation cannot be accepted.   |
| Ask your administrator for access.    |
| [ Back to sign in                   ]  |
```

AC-003.7. Same single-column public Card on both viewports, with no password
form for a blocked invite. `mobile-sso-local-login.spec.ts` verifies the
message and Back action after opening a previously issued invite.

## Tests

| AC | Evidence |
| --- | --- |
| 001.1-001.3, 001.8 | `internal/auth/attempts_test.go` (mismatch, reuse, expiry, crossed overlap, capacity refusal without eviction) |
| 001.4, 001.5, 001.7, 001.9 | `internal/plugins/auth_login_test.go`, `handlers_webhook_auth_test.go` (outcomes with no directive or a plugin error, non-callback directive, cookie stripped on unrelated webhooks) |
| 001.6 | `apps/web/app/auth/login-page.test.tsx`, `sso-login.spec.ts`, `mobile-sso-login.spec.ts` |
| 001.10, 001.11 | Dispatcher and middleware tests (disabled mode, obsolete callback and read-only failure); desktop/phone login and provider-replacement flows |
| 002.1, 002.9 | `internal/auth/service_sso_test.go` (v1 isolation, cross-provider subject, existing-email rejection across orgs) |
| 002.2-002.8, 002.10, 002.11 | `internal/auth/sso_policy_test.go`, `internal/user/store/role_guard_test.go` (repin fencing, tenant eligibility, concurrent demotions and disable, SQLite and multi-connection PostgreSQL) |
| 002.12, 002.13 | `handlers_sso_test.go`, `plugins/admission_test.go`, `sso-settings.spec.ts`, `mobile-sso-settings.spec.ts` |
| 002.14-002.16 | Runtime override and plugin admission tests, `TestPostgresSSOCutover`, corresponding SQLite startup cases, and settings specs |
| 003.* | `internal/auth/service_local_login_test.go`, `sso-local-login.spec.ts`, `mobile-sso-local-login.spec.ts` |
| 004.* | `service_sso_link_test.go`, `TestPostgresSSOLinkSessionReplacement`, `TestAuthRecoverPasswordLauncher`, `sso-link.spec.ts`, `mobile-sso-link.spec.ts` |
| 005.* | `internal/auth/service_setup_test.go` (migration, concurrent attempts, restart after identity loss), `sso-setup.spec.ts`, `mobile-sso-setup.spec.ts` |
| 006.1-006.5, 006.7 | Plugin repo `go test ./...`, package verification, and Task 07 installed-artifact tests on compatible and pre-v2 hosts |
| 006.6 | Task 07 manual Authentik run on a dedicated IdP application, recorded on #5570 |
| 006.8 | Task 07 broker/promotion integration and registry resolver, retention and workflow tests |

## E2E tests

The suites run through `pnpm e2e:run`, which builds the SPA and backend. Desktop
specs run in the `auth` project; `mobile-*` uses `mobile-chrome`. Host-flow
specs use the fixture adapter and disposable HTTPS origins with distinct
host ports. Task 07 also verifies the actual official archive.

## Work orders

- [x] [Task 01: Bound sign-in attempt](task-01-bound-sign-in-transaction.md)
- [x] [Task 02: Provider sign-in policy](task-02-provider-sign-in-policy.md)
- [x] [Task 03: Local login restriction](task-03-local-login-restriction.md)
- [x] [Task 04: Identity linking and recovery password](task-04-identity-linking.md)
- [x] [Task 05: First admin through SSO](task-05-setup-bootstrap.md)
- [ ] [Task 06: Official OIDC plugin](task-06-official-oidc-plugin.md)
- [ ] [Task 07: Documentation, release, and cutover](task-07-docs-release-cutover.md)

The tasks run in waves:

| Wave | Tasks |
| --- | --- |
| 1 | 01 |
| 2 | 02, and 06 in parallel because it lives in another repo |
| 3 | 04 |
| 4 | 05 |
| 5 | 03 |
| 6 | 07 |

## Verification results

Implementation authorized at `50417731a6ebca021061e93ad412eefea92adfa8`.
Task 01 is verified through the exact route/storage gate, disposable HTTPS
IdP and plugin subprocess, and desktop and phone sign-in suites. Task 01's
intermediate gate kept v2 dispatch closed; Task 04 verified production wiring
after the competing browser credential issuers adopted v2. Task 02 passes
the exact pin, SQLite/PostgreSQL
startup cutover, rollback, restore, authority, and Sync/poller publication
gates, plus desktop and phone Settings. Task 04 passed its exact paired-browser,
real launcher and dual-engine storage gates. Tasks 05 and 03 passed their
desktop and phone scenarios and named PostgreSQL evidence gates.

Tasks 06 and 07 remain open. The standalone adapter and promotion client are
available in the separate local repository and bundle listed in Task 06.
Task 07's 84 registry and release tests and both stamped-host Playwright
scenarios passed locally. The hosts in that rehearsal are locally stamped
builds, not the published Stable release pair. Read Task 07 for the exact
external cutover and qualification gates and what the local tests prove.

In the disposable `/dev/sdd` verification checkout, `make fmt` passed.
`make typecheck test lint` first stopped in TypeScript at the default Node
heap limit. With Node 24 and an 8 GiB heap, typecheck reached the backend
test target. The backend suite recorded failures and timeouts (including
`internal/agent/mcpconfig` and `internal/backendapp`); the run was stopped
before consuming more fixture resources. This is not a full verification pass.
Standalone `make lint` exited 2 before analysis because another
`golangci-lint` held its lock. The partial implementation committed with
the normal changed-package hooks.

The repeat in the disposable checkout used Node 24, an 8 GiB Node heap and
a disposable PostgreSQL DSN. `make fmt` exited 0; `make typecheck test lint`
completed typecheck, recorded backend test failures (including
`internal/office/routines`), and timed out after 1,200 seconds in
`test-backend`. The chained lint target was not reached. See Task 01 for
the scoped SQLite, PostgreSQL, desktop and phone evidence.

A subsequent run after the provider Settings and setup transaction changes
timed out at 1,800 seconds in the web portion of `make fmt`. That attempt
did not reach `make typecheck test lint`. The changed-package Go and web hooks
and scoped acceptance checks are distinct from the final suite.

The final `/dev/sdd` checkout first lacked generated release-note and
changelog JSON. After `pnpm run prebuild` in `apps/web`, `make fmt` exited 0
and `make typecheck test lint` passed typecheck but exited 2 in
`test-backend`; the chained lint target was not reached. The backend run
logged PostgreSQL connection failures, failures outside the SSO suites, and
10-minute timeouts in `internal/backendapp` and
`internal/task/repository/sqlite`. The disposable PostgreSQL service had
stopped; it was restarted before re-running the affected SSO gates.
The focused real launcher test passed both engines, and the full auth
and plugins package check passed all nine named PostgreSQL cases with
zero skips.
The separate standalone `make lint` exited 2 before analysis because
the system-wide `golangci-lint` lock was held. A serial-runner retry and
the independent full web unit test both timed out after 1,200 seconds.
Separate `lint-web`, `lint-harness`, `lint-specs`, and `lint-architecture`
checks each exited 0.
The standalone CLI suite passed all five tests; the independent
`test-scripts` run timed out at 230 seconds.

GitHub did not resolve `kdlbs/kandev-plugin-oidc` to the current identity.
The standalone local checkout and exact adapter commit are listed in Task 06.
Real candidate staging requires access to the official repository, a protected
private staging repository, and the active signed compatibility floor and
its independently configured public key. Task 07 additionally requires
provider-backed disposable rehearsals and signed Stable host and cutover
records. No live release authority, repository credentials, Pages policy,
tags, artifacts, or registry entries changed.

## Risks

- V2 stops v1 adapters, isolates legacy links and forces one browser re-login.
  PATs remain valid. Explain scoped trust migration before upgrades.
- Removing automatic email linking means existing users connect once from the
  Security page.
- An admin rule hands admin grants to whoever controls the IdP group. The UI
  shows a warning, and only the SSO authority can edit rules.
- Moving instance-wide plugin trust to operators affects existing org admins.
  Ship it together with the v2 host contract; do not publish an interim
  build that offers auth providers without the admission guard.
- `SameSite=Lax` requires query-mode callbacks, so `form_post` IdPs are
  unsupported.
- [INFERENCE] Authentik's default `email` mapping may emit
  `email_verified: false`. The guide covers editing the mapping or enabling
  the trust toggle.
- Organizations remain a draft. The `org_id` handling in Tasks 02 and 03
  follows the implementation shipped at that time.

## Open questions

- Should forward auth (trusted proxy headers) be a separate future proposal?
- Should the official plugin support multiple issuers in v1? A plugin ID
  installs once, so v1 offers one OIDC IdP per instance.
