---
created: 2026-12-15
status: draft
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-002
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-004
  - REQ-AUTH-SSO-005
  - REQ-AUTH-SSO-006
system_design:
  - ../../specs/auth/system-design/team-sso.md
legacy_specs: []
---

# Shared sign-in and team access

## Overview

[Issue 5570](https://github.com/kdlbs/kandev/issues/5570) supplies the sign-in proposal. [Issue 5929](https://github.com/kdlbs/kandev/issues/5929) adds descendants. Follow the [maintainer split](https://github.com/kdlbs/kandev/issues/5929#issuecomment-7747201927). This first delivery contains documentation only. Orders 01 through 07 correspond to parent items 2 through 8. Each requires separate authorization on a base containing its predecessor. Run serially with one worker. Check contributor overlap before every handoff.

## Scope

### In scope

Host trust, admission, explicit linking, recovery, provenance, login refresh, responsive settings, separate adapter and rollout proof.

### Out of scope

No release broker, Pages queue, publisher migration, general updater redesign, first-run SSO, mandatory SSO, immediate IdP revocation or support promise for untested providers.

## Technical approach

Use the [auth design](../../specs/auth/system-design/team-sso.md) and [ADR](../../decisions/2026-12-15-host-owned-team-sso.md). Extend pluginsdk/proto/kandev/plugin/v1/plugin.proto first so apps/backend/cmd/plugin-fixture can drive all host paths. In activated mode bypass AuthenticateExternal email resolution in apps/backend/internal/auth/service_sso.go and gate SSOProviders in apps/backend/internal/plugins/sso.go. Expand auth storage with binding, attempt, sso_links and role source records. Extend apps/backend/internal/orgunit/store.go with sso_unit_grants before joining refresh to session creation. Reuse ResolveWorkspace, boot state and unit settings. Avoid per-workspace copies. Orders 01–06 cannot switch a live installation. Order 02 adds the legacy-default mode and isolates the v2 path for fixture tests. Order 03 adds independent grant storage, 04 checks the shared eight-hour deadline on every credential and 05 exposes staged settings. Order 06 supplies the adapter without activation.

Order 07 alone delivers the proposed offline activation command and migration-only enrollment. Block until every affected active user proves local login, an independent local authority exists and a matched rehearsal including restore passes. Atomically replace v1 admission and invalidate old browser sessions once. Operator notice and approval precede any live switch. Running the orders never authorizes switching a deployment.

| Adapter | Transport and identity | Outcome | Proof |
|---|---|---|---|
| Fixture | private v2 RPC, issuer and subject with complete groups | host policy | claims, replace |
| Official OIDC | code and PKCE to v2 RPC | conditional Okta support | protocol, okta |
| Unactivated | existing v1 webhook | retain current login and sessions | upgrade-01 through upgrade-07 |
| Activated legacy or unsupported | v1 header, missing RPC or partial claims | deny and offer local path | incomplete, restore |

## ASCII UI preview

UI-01 Desktop, Access Control > Single sign-on, AC-AUTH-SSO-005.1

```text
Access Control | Provider [Okta]  Issuer [https://id.example]
  Sign-on      | Callback [Copy]  Secret [Replace]
  Units        | Admission [team] Admin [platform-admin]
               | Group    Unit      Role
               | team     Shared    maintainer  [Edit]
               | Recovery [Test local login]  [Save draft]
               | Conflict - edits retained     [Reload]
Units > Shared | A  Managed maintainer  Manual viewer [Edit]
               | Effective viewer   Managed expired
```

UI-02 Phone, same settings and full-page rule editor, AC-AUTH-SSO-005.1

```text
< Access Control         < Rules
Sign-on                  Edit rule
Provider and callback    Group [team]
Admission and admin      Unit [Shared]
Rules (0) [+ Add]        Role [maintainer]
Recovery [Test]          [Apply]
[Save draft]             [Cancel]
```

UI-03 Login and Account > Security, both sizes, AC-AUTH-SSO-005.2

```text
Sign in                   Security
[Continue with Okta]      [Connect Okta]
Unavailable [Retry]       Confirm password [Continue]
[Use password]            Connected / Refresh on SSO login
```

Keep back navigation visible. Scroll the form, stack member details on phone and show one UI-03 column per route. Drafts never enable login. Show a separate operator action to revoke a live snapshot, expiry on both layouts and a warning before applying changes to an active binding. Require recovery proof before activation, disable duplicate submissions while loading and focus the first error. Labels and spacing are illustrative. Compare keyboard navigation and localized states in policy and connection checks at 1440x900 and 390x844.

## Compatibility release gate

AC-AUTH-SSO-006.5 is a shipping condition for each order, including 07 before activation. Order 01 owns the reusable upgrade fixture. Each order owns a separate run against its candidate. Order 07 also owns AC-AUTH-SSO-006.6 and repeats both stepwise upgrades and a direct upgrade from the supported pre-initiative release. Use only disposable populated copies with synthetic credentials and isolated provider fixtures. Never point tests at a live installation.

1. For **each** SQLite and PostgreSQL baseline exercise auth off without tenancy, local authentication with tenancy off and on, and legacy plugin login with tenancy off and on. Include multiple tenants, disabled users and a suspended tenant where supported. Seed nondefault settings, users, identity links, manual roles, memberships, owners, protected resources, personal and shared workspaces, boards, tasks and messages. Include working and revoked credentials.
2. Start the prior build. Record readiness, setup and settings, legacy provider list, old cookie and PAT outcomes, new login results and a user-by-workspace matrix of allowed and denied reads and writes. Take consistent isolated backups of database, configuration, keys and plugin bytes. Compare keyed counts and content digests for every existing application table, including identity links and manual grants. Keep secrets out of evidence. Compare before probes that change timestamps, or account individually for expected probe writes.
3. Upgrade with no SSO configuration, restart twice, and compare the baseline after each step. On fresh copies interrupt each applicable expansion before commit and after commit before acknowledgement, restart and retry twice. Verify one completed version per step, no duplicate rows, no forced setup or logout, identical settings, data, credential behavior and access, and no new provider requirement. For candidates without schema changes exercise interruption at startup and retry against the most recent expansion where present. Restore backups into separate empty targets, start the matching prior build and repeat comparisons.
4. Attempt unsupported opt-in. Check normal startup and legacy access continue. In 07 also inject pre-commit failure and post-commit readiness failure, verify actionable diagnostics, safe restart or matched restore and both existing and new sign-in. Test lost confirmation separately from rollback. No automatic v1 fallback after activation.

Retain per-order build and baseline revisions, database versions, mode, sanitized comparison reports, interruption point, restore evidence, access results and test output in Results. Missing matrix cells, unexplained differences or skipped checks block shipping. Any unavoidable incompatibility requires explicit maintainer review before proceeding. Capture the impact, recovery and decision. The proposed explicit activation remains a separate decision.

## Tests

Planned file and method targets follow. Extend existing suites before adding cases.

- AC-AUTH-SSO-001.1 / claims → apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract
- AC-AUTH-SSO-001.1 / incomplete → apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract
- AC-AUTH-SSO-006.5 / upgrade-01 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-002.1 / identity → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.1 / ownership → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.2 / recovery → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-001.1 / legacy → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-002.3 / operator → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-006.3 / intermediate → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle
- AC-AUTH-SSO-006.5 / upgrade-02 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-003.1 / inherit → apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources
- AC-AUTH-SSO-003.2 / overlap → apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources
- AC-AUTH-SSO-006.5 / upgrade-03 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-004.1 / replace → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.1 / rollback → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.2 / revoke → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / deadline → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-004.3 / invalidation → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh
- AC-AUTH-SSO-006.5 / upgrade-04 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-005.1 / policy → apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection
- AC-AUTH-SSO-005.2 / connection → apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection
- AC-AUTH-SSO-006.5 / upgrade-05 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility and apps/web/e2e/tests/auth/team-sso.spec.ts#unactivated upgrade
- AC-AUTH-SSO-006.1 / protocol → external oidc_test.go#TestOIDCExchange
- AC-AUTH-SSO-006.5 / upgrade-06 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-006.2 / restore → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.2 / okta → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#team rollout
- AC-AUTH-SSO-006.3 / switch → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- AC-AUTH-SSO-006.4 / accounts → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#legacy accounts
- AC-AUTH-SSO-006.5 / upgrade-07 → apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility
- AC-AUTH-SSO-006.6 / opt-in-failure → apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#failed opt-in

## E2E tests

Use apps/web/e2e/tests/auth/team-sso.spec.ts in project auth for AC-AUTH-SSO-005.1, AC-AUTH-SSO-005.2 and the unactivated UI check in AC-AUTH-SSO-006.5. Use team-sso-rollout.spec.ts alongside it for AC-AUTH-SSO-006.2, AC-AUTH-SSO-006.4 and AC-AUTH-SSO-006.6. Exercise login, denial, recovery, inheritance and removal at both sizes. Keep real provider proof separate from deterministic CI.

## Work orders

- [x] [Task 01: Negotiate verified claims](task-01-verified-claims.md)
- [x] [Task 02: Enforce admission, linking and recovery](task-02-account-lifecycle.md)
- [ ] [Task 03: Preserve independent membership sources](task-03-unit-sources.md)
- [ ] [Task 04: Reconcile each successful login atomically](task-04-refresh.md)
- [ ] [Task 05: Configure and inspect team access](task-05-access-ui.md)
- [ ] [Task 06: Deliver the separate OIDC adapter](task-06-official-oidc.md)
- [ ] [Task 07: Gate activation and rehearse recovery](task-07-deployment.md)

## Verification results

The last complete passing order 01/#5931 and order 02/#5950 matrices used control `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f`. A later order 01 run executed all ten cells without skips but failed on changed default-off `usage_history_migration_state` rows; deterministic cursor seeding and disabled-startup coverage are now added but await Actions. The corrected order 02 matrix and PostgreSQL 16/18 recovery fences also await Actions. `origin/main` advanced to `89cd8549f041bd978cc6320ce5dc906a6508f480`; the merge preview is conflict-free, and standard PR CI covers the updated merge base while the SSO workflow checks the exact PR head with the approved historical pins and 4eb control. Independent review remains blocked pending updated evidence. Orders 03–07 remain pending.

## Risks

A denied former member can retain managed authority for the remainder of eight hours. Operators can revoke a snapshot immediately. Applying any policy edit requires fresh SSO for managed rights even for unaffected groups. Require a tested disable procedure. A tenant-controlled native package would invalidate host policy. Block activation until operator exclusivity is proven. Snapshot restoration loses intervening writes. Keep writes closed through migration checks.

## Open questions

- Order 01 keeps the existing SDK handshake. Require explicit contract 2, native auth capability and optional RPC support irrespective of the host version string. Determine the distributable adapter’s minimum stamped host in 06 before publication.
- Before 02, confirm single binding, independent local authority and group limits. Before 04 confirm the eight-hour deadline across all credentials. Before 07 approve or revise the proposed attended enrollment, v1 retirement and one-time browser reauthentication. Preserve current deployment until explicit activation.
- Before 06, verify external repository ownership, SDK distribution and publication authority. Contributor participation is unconfirmed. No publication is authorized here.
- Before rollout, prove Okta group completeness and approve any additional provider matrix, including Authentik. Do not infer support from fixture results.
