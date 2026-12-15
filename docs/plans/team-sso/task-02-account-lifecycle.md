---
id: "02-account-lifecycle"
specification_version: 1
title: "Enforce admission, linking and recovery"
status: pending
wave: 2
depends_on: ["01-verified-claims"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-002
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-001.1
  - AC-AUTH-SSO-002.1
  - AC-AUTH-SSO-002.2
  - AC-AUTH-SSO-002.3
  - AC-AUTH-SSO-006.3
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 02: Enforce admission, linking and recovery

## Summary

Add binding and attempt storage, canonical routes, tenant checks, operator-only policy API, link uniqueness, managed org elevation and offline reset. Verify the result before the next delivery.

## In scope

Add binding and attempt storage, canonical routes, tenant checks, operator-only policy API, link uniqueness, managed org elevation and offline reset. Add compatible columns and a legacy-default mode with no production activation writer. Preserve v1 bridge, boot discovery, sessions and legacy tests. Exercise v2 gates only in an isolated seeded fixture. Guard the operator predicate using stored local authority at all control paths. Keep mapped roles inert in live deployments.

## Out of scope

No destructive migration, browser invalidation, live switch, unit writes, public adapter or first-run SSO.

## Acceptance

- Only proof links, one admitted account, correct tenant and mapped role, no operator or admin-only admission.
- No stale cookie or account writes, existing session preserved on denial, retry works.
- Only independent local authorities administer trust and recovery. Their last usable path survives. Legacy installations retain normal sessions.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/auth/service_sso.go",
    "apps/backend/internal/auth/service_sso_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/auth/service.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/boot_state_sso_test.go",
    "apps/backend/internal/plugins/auth_login.go",
    "apps/backend/internal/plugins/auth_login_test.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/auth/service_credentials.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/cmd/plugin-fixture/plugin.go"
  ],
  "scenarios": [
    {
      "id": "identity",
      "ac": [
        "AC-AUTH-SSO-002.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "two tenants, local member, disabled and suspended controls, trusted fixture",
      "action": "try collision, explicit connect, new subject, duplicate provisioning, admin-only and admitted groups, foreign target and spoofed origin",
      "expected": "only proof links, one admitted account, correct tenant and mapped role, no operator or admin-only admission",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": [
        "AC-AUTH-SSO-002.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "two tabs, cross-site origin and concurrent password login",
      "action": "issue then log out between start and finish, attempt cross-site start, swap state, replay, change revision and fail storage",
      "expected": "no stale cookie or account writes, cross-site start does not cancel the attempt or change cookies, existing session preserved on denial, retry works",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": [
        "AC-AUTH-SSO-002.2"
      ],
      "owner": "02-account-lifecycle",
      "setup": "two local authorities plus mapped admin and disconnected IdP",
      "action": "race demotions and disable, reset by eligible ID offline, try ambiguous target, sign in locally",
      "expected": "one usable local authority survives, only selected password rotates, its old credentials fail and setup stays closed",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "legacy",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "isolated active-mode fixture with v1, unapproved v2 and approved adapter",
      "action": "send old directive, replace package after start and invoke with flags off",
      "expected": "no legacy login or cookie, no stale discovery, only fresh approved attempt passes",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "operator",
      "ac": [
        "AC-AUTH-SSO-002.3"
      ],
      "owner": "02-account-lifecycle",
      "setup": "tenancy off and on, unlinked password admin, local instance operator and linked mapped admin",
      "action": "call provider read, trust approval, adapter replacement, policy, flags, recovery and promotion APIs directly with mapped SSO, local and PAT credentials and repeat via socket",
      "expected": "mapped calls denied without writes or secret disclosure, only fresh independent local authority succeeds and tenancy on requires IsOperator",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "intermediate",
      "ac": [
        "AC-AUTH-SSO-006.3"
      ],
      "owner": "02-account-lifecycle",
      "setup": "existing legacy browser sessions, PAT and manual grants",
      "action": "expand schema twice, restart and try production activation and v2 routes",
      "expected": "legacy discovery, sign-in and sessions unchanged, no production switch or v2 credential",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle",
      "surfaces": []
    },
    {
      "id": "upgrade-02",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "02-account-lifecycle",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "interrupt and retry the mode and identity expansion without changing login, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-02 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Use the backend command below with an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

- AC-AUTH-SSO-006.5 (upgrade-02) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, interrupt and retry the mode and identity expansion without changing login, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-002.1 (identity) — Given two tenants, local member, disabled and suspended controls, trusted fixture, try collision, explicit connect, new subject, duplicate provisioning, admin-only and admitted groups, foreign target and spoofed origin. Verify only proof links, one admitted account, correct tenant and mapped role, no operator or admin-only admission.
- AC-AUTH-SSO-002.1 (ownership) — Given two tabs, cross-site origin and concurrent password login, issue then log out between start and finish, attempt cross-site start, swap state, replay, change revision and fail storage. Verify no stale cookie or account writes, cross-site start does not cancel the attempt or change cookies, existing session preserved on denial, retry works.
- AC-AUTH-SSO-002.2 (recovery) — Given two local authorities plus mapped admin and disconnected IdP, race demotions and disable, reset by eligible ID offline, try ambiguous target, sign in locally. Verify one usable local authority survives, only selected password rotates, its old credentials fail and setup stays closed.
- AC-AUTH-SSO-001.1 (legacy) — Given isolated active-mode fixture with v1, unapproved v2 and approved adapter, send old directive, replace package after start and invoke with flags off. Verify no legacy login or cookie, no stale discovery, only fresh approved attempt passes.
- AC-AUTH-SSO-002.3 (operator) — Given tenancy off and on, unlinked password admin, local instance operator and linked mapped admin, call provider read, trust approval, adapter replacement, policy, flags, recovery and promotion APIs directly with mapped SSO, local and PAT credentials and repeat via socket. Verify mapped calls denied without writes or secret disclosure, only fresh independent local authority succeeds and tenancy on requires IsOperator.
- AC-AUTH-SSO-006.3 (intermediate) — Given existing legacy browser sessions, PAT and manual grants, expand schema twice, restart and try production activation and v2 routes. Verify legacy discovery, sign-in and sessions unchanged, no production switch or v2 credential.

Use apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle. Capture before/after identity and session counts, cookie absence and recovery event. Nonvisual boundary only. Run SQLite and isolated PostgreSQL subtests with testutil.OpenIsolatedPostgres. Confirm named tests ran on both, no skips.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^(TestSSOAccountLifecycle|TestSSOUpgradeCompatibility)$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- apps/backend/internal/auth/service_credentials.go
- apps/backend/internal/auth/service_sso.go
- apps/backend/internal/auth/service_sso_test.go
- apps/backend/internal/auth/store/schema.go
- apps/backend/internal/auth/service.go
- apps/backend/internal/backendapp/auth.go
- apps/backend/internal/backendapp/auth_plugin_bridge_test.go
- apps/backend/internal/backendapp/boot_state_sso_test.go
- apps/backend/internal/plugins/auth_login.go
- apps/backend/internal/plugins/auth_login_test.go
- apps/backend/internal/org/service.go
- apps/backend/internal/plugins/sso.go
- Test target — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOAccountLifecycle

## Dependencies

01-verified-claims.

## Risks

Effective admin status could bypass local authority checks. Record denial and unchanged configuration on direct writes. A logged-out browser accepts a late callback. Pause exchange across logout. Capture before/after identity and session counts, cookie absence and recovery event.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
