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
`auth` plugin capability. Implementation must wait until maintainers accept
[ADR 2026-11-28](../../decisions/2026-11-28-host-owned-sso-sign-in-policy.md)
in the tracking issue.

The order is driven by safety and dependencies:

1. Bind every callback to the browser that started sign-in. This closes the
   login-CSRF gap in the current contract.
2. Add host policy, because every later slice uses it.
3. Add linking, bootstrap, and the official plugin.
4. Add local-login restriction last, because its lockout guard needs a linked
   identity and an offered provider.

## Scope

### In scope

- Host sign-in transactions, assertion v2, host-owned redirects, and error codes.
- Operator-managed provider policy and the System > Single sign-on page.
- Local-login restriction with lockout and recovery guards.
- Identity linking from Settings > Account > Security.
- First admin through SSO in setup mode.
- The `kdlbs/kandev-plugin-oidc` plugin and public setup documentation.

### Out of scope

- SAML, SCIM, IdP logout, SSO-specific session age, and multiple issuers for one
  plugin installation.
- Workspace or organization-unit membership from IdP groups.
- Forward-auth and trusted-header authentication.

## Technical approach

### Wave 1: transaction (Task 01)

- `internal/plugins/manifest`: Add `AuthProvider.Callback` with validation.
- `internal/plugins`: Update `sso.go` skip rules, `auth_login.go` (v2 struct and
  `BeginLogin`/`CompleteLogin` bridge), and `handlers.go` (`webhook` and
  `writeWebhookResponse`).
- `internal/auth`: Add `login_transactions.go` and refactor `service_sso.go`.
- `internal/backendapp/auth.go`: Update `pluginSSOBridge`.
- `apps/backend/cmd/plugin-fixture`: Add a fake auth provider that asserts a
  configurable identity, for tests.

### Wave 2: policy and plugin (Tasks 02 and 06)

- Task 02:
  - `auth/store/schema.go`: Add `auth_sso_policies`.
  - Add the pure resolver `auth/sso_policy.go`.
  - Add operator routes in `auth/httpapi/handlers_sso.go`.
  - Filter boot providers in `backendapp/boot_state.go`.
  - Add the web settings page.
- Task 06: This work happens in the new repository `kdlbs/kandev-plugin-oidc`
  (created from `kdlbs/kandev-plugin-template` with `/create-kandev-plugin`).
  In this repository, add the SSO section to `docs/public/authentication.md`.

### Wave 3: account flows (Tasks 04, 05, and 03)

- Task 04: Add the link intent, identity routes, and Account security card.
- Task 05: Add the setup intent in `service_sso.go`, reuse the `Setup`
  backfills, and add buttons in `setup-wizard.tsx`.
- Task 03:
  - Add `auth_login_settings`.
  - Add `effectiveLocalLogin`.
  - Add the checks in `Login` and `AcceptInvite`.
  - Update the login and invite pages, and add the section to the settings page.

### Simplicity

One policy table and one settings row hold all new configuration.
Transactions are stored in memory, using the same pattern as `loginLimiter`.
Plugins keep doing protocol work only. The design adds no proto change and
introduces no new plugin capability.

## ASCII UI preview

These views are illustrative. Use the existing `Card`, `Button`, `Input`,
`Select`, and `Switch` primitives. All copy uses i18next.

### UI-01: Login page, local login `admins` (Tasks 01 and 03)

```text
+----------------------------------------+
|           [lock] Sign in to Kandev     |
|  ! Sign-in link expired. Try again.    |  <- only with ?sso_error
|  [ Continue with Authentik          ]  |  <- primary, one per provider
|  ---------------- or ----------------  |
|  > Administrator sign-in               |  <- disclosure (admins mode)
|    Email    [....................]     |     hidden entirely in `none`
|    Password [....................]     |     expanded inline in `all`
|    [ Sign in ]                         |
+----------------------------------------+
```

The phone layout uses the same single column at full width. Provider buttons
come first when local login is not `all`. When local login is `all`, the
current order (form first) remains.

### UI-02: Settings > System > Single sign-on (Tasks 02 and 03)

```text
Single sign-on
+-- Local login ----------------------------------------------+
| Who can sign in with a password  (o) Everyone (default)     |
|                                  ( ) Administrators only    |
|                                  ( ) Nobody (SSO only)      |
| (env-forced badge when KANDEV_AUTH_LOCAL_LOGIN is set)      |
+-------------------------------------------------------------+
+-- Authentik  (kandev-oidc / oidc)            [x] Enabled ---+
| Allowed email domains  [example.com, corp.example      ]    |
| Group rules                                                 |
|   [kandev-admins   ] -> [Admin  v]  ! grants Kandev admin [x]|
|   [engineering     ] -> [Member v]                       [x]|
|   [+ Add rule]                                              |
| Everyone else          [Member v]  (Member | Guest | Deny)  |
| [x] Update role on every sign-in                            |
| [ ] Trust unverified emails from this provider              |
| New accounts join      [Default org v]  (orgs on only)      |
|                                              [ Save ]       |
+-------------------------------------------------------------+
```

On phone, each group rule stacks as `group` above `role` with a full-width
remove control. Save is pinned to the bottom of the provider card. With no
providers, the page shows an empty state that links to the plugin marketplace.

### UI-03: Settings > Account > Security, Linked identities (Task 04)

```text
+-- Linked identities ----------------------------------------+
| Authentik   ana@example.com   linked 2026-12-01  [Disconnect]|
| Google      (not linked)                         [ Connect ] |
+-------------------------------------------------------------+
```

On phone, the rows stack, with the action on its own line. Disconnect is
disabled and shows its reason when AC-AUTH-SINGLE-SIGN-ON-004.3 applies.

### UI-04: Setup wizard (Task 05)

UI-01 adds provider buttons above the existing setup form, followed by an "or
create an administrator with a password" divider.

## Tests

| AC | Evidence |
| --- | --- |
| 001.1, 001.2, 001.5 | `internal/auth/login_transactions_test.go`, `internal/plugins/auth_login_test.go` (binding mismatch, reuse, expiry, non-callback directive) |
| 001.3, 001.4 | `internal/plugins/handlers_test.go` (303 target, plugin body/Location discarded), `e2e/tests/auth/sso-login.spec.ts` |
| 002.1-002.9 | `internal/auth/sso_policy_test.go` (table-driven resolver), `internal/auth/service_sso_test.go` (provision org, admin-link refusal, sync and last admin) |
| 002.10, 003.1, 003.6 | `internal/auth/httpapi/handlers_sso_test.go` (operator guard, env-forced), `e2e/tests/auth/sso-settings.spec.ts`, `mobile-sso-settings.spec.ts` |
| 003.2-003.5, 003.7, 003.8 | `internal/auth/service_local_login_test.go`, `e2e/tests/auth/sso-local-login.spec.ts` |
| 004.* | `internal/auth/service_sso_link_test.go`, `e2e/tests/auth/sso-link.spec.ts` |
| 005.* | `internal/auth/service_sso_setup_test.go` (concurrent setup race), `e2e/tests/auth/sso-setup.spec.ts` |
| 006.* | Plugin repository: `go test ./...` with a `httptest` OIDC provider. Manual run against Authentik. |

## E2E tests

All tests are in the Playwright `auth` project and use the plugin-fixture fake
provider.

- Sign-in success and an expired callback (001.*).
- Policy deny and role mapping (002.*).
- Admins-only and `none` modes (003.*).
- Connect and Disconnect (004.*).
- Setup through SSO (005.*).

Mobile specs cover UI-02 and UI-03.

## Work orders

- [ ] [Task 01: Bound sign-in transaction](task-01-bound-sign-in-transaction.md)
- [ ] [Task 02: Provider sign-in policy](task-02-provider-sign-in-policy.md)
- [ ] [Task 03: Local login restriction](task-03-local-login-restriction.md)
- [ ] [Task 04: Identity linking](task-04-identity-linking.md)
- [ ] [Task 05: First admin through SSO](task-05-setup-bootstrap.md)
- [ ] [Task 06: Official OIDC plugin](task-06-official-oidc-plugin.md)

Order:

1. Task 01.
2. Tasks 02 and 06. These tasks are parallel-safe because Task 06 is in another
   repository.
3. Task 04, then Task 05, then Task 03.

## Verification results

Pending. Blocked on maintainer acceptance of the ADR.

## Risks

- Assertion v2 intentionally stops unpublished v1 auth plugins from signing in.
  Release notes must say so.
- Admin-by-group gives IdP administrators authority over Kandev admins. The UI
  warning and the operator-only page reduce this risk.
- `SameSite=Lax` requires query-mode callbacks. IdPs that are forced to use
  `form_post` are unsupported.
- [INFERENCE] Authentik's default `email` scope mapping can emit
  `email_verified: false`. Operators either edit the mapping or enable "Trust
  unverified emails". The Authentik guide must cover both options.
- Organizations are still a draft spec. Task 02's `org_id` handling must follow
  the organization implementation that ships at that time.

## Open questions

- Should Kandev keep forward-auth (trusted proxy headers) as a separate future
  proposal?
- Should the official plugin support multiple issuers in v1? A plugin ID can be
  installed only once, so v1 supports one OIDC IdP for each instance.
