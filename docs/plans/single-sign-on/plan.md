---
created: 2026-11-28
status: draft
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
  - REQ-AUTH-SINGLE-SIGN-ON-002
  - REQ-AUTH-SINGLE-SIGN-ON-003
  - REQ-AUTH-SINGLE-SIGN-ON-004
  - REQ-AUTH-SINGLE-SIGN-ON-005
  - REQ-AUTH-SINGLE-SIGN-ON-006
system_design:
  - ../../specs/auth/system-design/single-sign-on.md
legacy_specs: []
---

# Implementation Plan: Single sign-on

## Overview

This plan delivers usable OIDC single sign-on (SSO) on top of the existing
`auth` plugin capability. Implementation waits until maintainers accept
[ADR 2026-11-28](../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md)
in [#5570](https://github.com/kdlbs/kandev/issues/5570).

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
| 01 | `internal/plugins`, `internal/auth`, `backendapp`, login page, plugin fixture | `AuthProvider.Callback` and its rules. Cookie and header stripping in `flattenHeaders`. `attempts` with hard capacity. `BeginLogin`/`CompleteLogin`. v2 parsing. `sso:` identity keys. Removal of `resolveExternalUser` email linking. Outcome redirects. |
| 02 | `auth/store`, `user/store`, `auth/httpapi`, `plugins` route guards, settings UI | `auth_sso_policies`, `resolveSignIn`, issuer pin and repin, `ssoAuthority()`, `UpdateRoleStatusKeepingAdmin`, the provider-list API, and the settings page. |
| 04 | `auth`, Account security UI | `POST /identities/links`, the link intent and session check, identity routes, and `SetInitialPassword`. |
| 05 | `auth`, setup wizard | `completeSetup` shared by both setup paths, the admin-rule offer filter, and the setup intent. |
| 03 | `auth`, login, invite, and settings pages, config catalog | `auth_login_settings`, `effectiveLocalLogin`, and checks in `Login`, `CreateInvite`, and `AcceptInvite`. |
| 06 | `kdlbs/kandev-plugin-oidc` | OIDC adapter on assertion v2. |
| 07 | `docs/public`, `docs/specs`, ADR 0050, plugin registry | Guides, the release, and cutover. |

This approach adds one policy table, one settings row, and one in-memory
table. It adds no proto change and no new capability. Plugins stay
protocol-only.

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
| Redirect URI           https://kandev.example/api/plugins/  |
|                        kandev-plugin-oidc/webhooks/callback |
|                        [Copy]                               |
| Pinned issuer          https://auth.example/application/... |
|                        [Re-pin...]  ! issuer mismatch seen  |
| Allowed email domains  [example.com, corp.example      ]    |
| Group rules                                                 |
|   [kandev-admins   ] -> [Admin  v]  ! grants Kandev admin [x]|
|   [+ Add rule]                                              |
| Everyone else          [Member v]  (Member | Guest | Deny)  |
| [x] Update role on every sign-in                            |
| [ ] Trust unverified emails from this provider              |
| New accounts join      [Default org v]  (orgs on only)      |
|                                              [ Save ]       |
+-------------------------------------------------------------+
```

The page lists disabled providers too. On a phone, each rule stacks the group
above the role with a full-width remove control, and Save is pinned to the
bottom of the card. When no providers exist, the page shows an empty state
that links to the plugin marketplace.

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

### UI-04: Setup wizard (Task 05)

UI-01's error banner and provider buttons, only for providers with an admin
rule, sit above the existing form, separated by the divider "or create an
administrator with a password".

## Tests

| AC | Evidence |
| --- | --- |
| 001.1-001.3, 001.8 | `internal/auth/attempts_test.go` (mismatch, reuse, expiry, crossed overlap, capacity refusal without eviction) |
| 001.4, 001.5, 001.7, 001.9 | `internal/plugins/auth_login_test.go`, `handlers_webhook_auth_test.go` (outcomes with no directive or a plugin error, non-callback directive, cookie stripped on unrelated webhooks) |
| 001.6 | `apps/web/app/auth/login-page.test.tsx`, `sso-login.spec.ts`, `mobile-sso-login.spec.ts` |
| 002.1, 002.9 | `internal/auth/service_sso_test.go` (cross-provider subject, existing-email rejection across orgs) |
| 002.2-002.8, 002.10, 002.11 | `internal/auth/sso_policy_test.go`, `internal/user/store/role_guard_test.go` (concurrent demotions, other-org admin) |
| 002.12, 002.13 | `internal/auth/httpapi/handlers_sso_test.go`, `internal/plugins/handlers_management_auth_test.go`, `sso-settings.spec.ts`, `mobile-sso-settings.spec.ts` |
| 003.* | `internal/auth/service_local_login_test.go`, `sso-local-login.spec.ts` |
| 004.* | `internal/auth/service_sso_link_test.go` (cross-site start, logout, account switch), `sso-link.spec.ts`, `mobile-sso-link.spec.ts` |
| 005.* | `internal/auth/service_setup_test.go` (password versus SSO race, refresh failure after commit, non-admin rejection), `sso-setup.spec.ts` |
| 006.1-006.5 | Plugin repo `go test ./...` against an `httptest` OIDC provider |
| 006.6 | Task 07 manual Authentik run, recorded on #5570 |

## E2E tests

The suites run through `pnpm e2e:run`, which builds the SPA and backend. Desktop
specs run in the `auth` project. `mobile-*` specs run in `mobile-chrome`. Both
use the plugin-fixture fake provider.

## Work orders

- [ ] [Task 01: Bound sign-in attempt](task-01-bound-sign-in-transaction.md)
- [ ] [Task 02: Provider sign-in policy](task-02-provider-sign-in-policy.md)
- [ ] [Task 03: Local login restriction](task-03-local-login-restriction.md)
- [ ] [Task 04: Identity linking and recovery password](task-04-identity-linking.md)
- [ ] [Task 05: First admin through SSO](task-05-setup-bootstrap.md)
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

Pending, blocked on maintainer acceptance of the ADR.

## Risks

- Assertion v2 deliberately stops v1 auth plugins from signing in, and v1
  identities become unreachable. The release notes must say so.
- Removing automatic email linking means existing users connect once from the
  Security page.
- An admin rule hands admin grants to whoever controls the IdP group. The UI
  shows a warning, and only the SSO authority can edit rules.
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
