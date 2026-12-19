---
id: "04-refresh"
specification_version: 1
title: "Reconcile each successful login atomically"
status: pending
wave: 4
depends_on: ["03-unit-sources"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-004
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-003.2
  - AC-AUTH-SSO-004.1
  - AC-AUTH-SSO-004.2
  - AC-AUTH-SSO-004.3
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 04: Reconcile each successful login atomically

## Summary

Join auth and grant stores in one transaction. Verify the result before the next delivery.

## In scope

- Consume order 03's `sso_unit_grants`, `sso_unit_link_authority` and `sso_unit_user_grant_generations` through the same auth writer transaction. Mutate link and user generations on revocation, enforce ordering and policy revision invalidation, record audit, expose freshness, and retire links safely. Enforce the shared eight-hour snapshot deadline on local, SSO, PAT and live socket paths independently of session lifetime. Keep writers isolated to seeded v2 tests pending activation.
- Before enabling either managed-grant or rule-target writes, implement the durable tenant deletion fence in the [unit grant design](../../specs/auth/system-design/team-sso.md#unit-grant-projection-and-deletion). Store current rule targets as restricted references even when a rule grants access to nobody. Under the shared auth-to-organization-to-unit lock order, refuse referenced deletion before cleanup or record durable deletion intent. New writes check that intent in their writer transaction. Keep the intent through restart and cleanup retries.
- Provide the scoped, audited cleanup through the existing fresh-local-operator controls for a selected rule, revoked link or retiring binding. Preserve unrelated and manual rows. A remaining reference keeps the actionable conflict. An authorized retry can proceed once the targeted references are cleared.

## Out of scope

No background polling, directory sync or policy UI.

## Acceptance

- Exact managed set, member and manual viewer remain, stale login cannot restore access.
- Before and after rows identical on failure except attempt and denial audit, no session emitted, retry commits once. Referenced deletion refuses before effects, and retry after scoped cleanup and interruption completes without duplicate effects or recreated references.
- Expiry or revocation blocks stale admin and unit access across every credential. A protected write committed before a policy edit remains; no protected write relying on revoked authority commits after it. Manual access survives subject to account status. Re-enable cannot renew authority. Audit contains reason without secrets.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/auth/service_sso.go",
    "apps/backend/internal/auth/service_sso_test.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_v2.go",
    "apps/backend/internal/auth/store/mutation.go",
    "apps/backend/internal/auth/httpapi/sso_controls.go",
    "apps/backend/internal/org/controller.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/org/store.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/service.go",
    "apps/backend/internal/auth/service_credentials.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/cmd/plugin-fixture/plugin.go"
  ],
  "scenarios": [
    {
      "id": "replace",
      "ac": [
        "AC-AUTH-SSO-004.1"
      ],
      "owner": "04-refresh",
      "setup": "domain-admitted mapped admin with manual viewer and two browsers",
      "action": "repeat, remove admin, lower unit role, send complete empty, finish older login last",
      "expected": "exact managed set, member and manual viewer remain, stale login cannot restore access",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh",
      "surfaces": []
    },
    {
      "id": "rollback",
      "ac": [
        "AC-AUTH-SSO-004.1"
      ],
      "owner": "04-refresh",
      "setup": "existing grants and mandatory team admission",
      "action": "deny missing team, simulate incomplete claims, inject failure after delete and before session, retry",
      "expected": "before and after rows identical on failure except attempt and denial audit, no session emitted, retry commits once",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh",
      "surfaces": []
    },
    {
      "id": "revoke",
      "ac": [
        "AC-AUTH-SSO-004.2"
      ],
      "owner": "04-refresh",
      "setup": "old session, active subscription, PAT and local login",
      "action": "remove group on admitted login, expire session, simulate outage then disable locally and inspect audit",
      "expected": "removed data inaccessible by HTTP and socket, current PAT cannot exceed rights, disable blocks all, audit contains reason without secrets",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh",
      "surfaces": []
    },
    {
      "id": "deadline",
      "ac": [
        "AC-AUTH-SSO-004.3"
      ],
      "owner": "04-refresh",
      "setup": "controlled clock, mapped admin and maintainer, manual viewer, local session, SSO session, PAT and open subscription",
      "action": "deny admission, try incomplete groups and outage, use PAT and local login just before eight hours, then attempt admin update, workflow write and subscription delivery at and beyond deadline",
      "expected": "no extension even during inactivity, stale admin and maintainer denied on every path, SSO expired, socket closed, manual viewer remains usable locally and via scoped PAT despite retained rows",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh",
      "surfaces": []
    },
    {
      "id": "invalidation",
      "ac": [
        "AC-AUTH-SSO-004.3"
      ],
      "owner": "04-refresh",
      "setup": "fresh snapshots with independent manual grants, cached authority and pending callbacks for each case",
      "action": "delete mapping, revoke one link, disable then re-enable binding and user separately, race a protected write against a policy edit, read cached authority after revocation and expiry, replay pending callbacks before fresh login",
      "expected": "binding changes invalidate all its snapshots and cached authority, link action affects one, a write committed before a policy edit remains and no protected write relying on revoked authority commits after it, cache cannot outlive a revision, generation or deadline, old sockets and callbacks fail, re-enable restores no managed rights, disabled user credentials remain revoked, fresh admitted SSO alone can restore eligible rights",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh",
      "surfaces": []
    },
    {
      "id": "tenant-delete-fence-04",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "owner": "04-refresh",
      "setup": "Disposable SQLite and PostgreSQL host fixtures, independent writers, a tenant with a referenced unit, an expired or revoked grant, a current rule target with no grants, and independent manual and foreign-tenant rows.",
      "action": "Race deletion preflight against grant and rule-target commits in both orders. Exercise the actionable scoped conflict. Clear a selected revoked link, then remove the remaining current target through the authorized API. Interrupt after durable deletion intent and during cleanup, resume with fresh connections, retry the same tenant deletion, and attempt a concurrent writer before and after the retry.",
      "expected": "If a reference commits first, deletion leaves all affected tenant data intact and explains the blocker. Scoped cleanup preserves unrelated sources and manual rows. If deletion intent commits first, competing writes cannot recreate references. The intent survives interruption, retry completes cleanup without duplicate effects, and subsequent writes cannot attach to the deleted tenant. Foreign tenant data and access agree with the baseline.",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh/{sqlite,postgres}/tenant-delete-fence",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "authorized exact-head GitHub Actions validation",
        "disposable SQLite and PostgreSQL services with independent writers"
      ]
    },
    {
      "id": "upgrade-04",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "04-refresh",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "upgrade with unactivated reconciliation and reuse sessions, tokens and role checks, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-04 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Use the backend command below with an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

- AC-AUTH-SSO-006.5 (upgrade-04) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, upgrade with unactivated reconciliation and reuse sessions, tokens and role checks, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-004.1 (replace) — Given domain-admitted mapped admin with manual viewer and two browsers, repeat, remove admin, lower unit role, send complete empty, finish older login last. Verify exact managed set, member and manual viewer remain, stale login cannot restore access.
- AC-AUTH-SSO-004.1 (rollback) — Given existing grants and mandatory team admission, deny missing team, simulate incomplete claims, inject failure after delete and before session, retry. Verify before and after rows identical on failure except attempt and denial audit, no session emitted, retry commits once.
- AC-AUTH-SSO-004.2 (revoke) — Given old session, active subscription, PAT and local login, remove group on admitted login, expire session, simulate outage then disable locally and inspect audit. Verify removed data inaccessible by HTTP and socket, current PAT cannot exceed rights, disable blocks all, audit contains reason without secrets.
- AC-AUTH-SSO-004.3 (deadline) — Given controlled clock, mapped admin and maintainer, manual viewer, local session, SSO session, PAT and open subscription, deny admission, try incomplete groups and outage, use PAT and local login just before eight hours, then attempt admin update, workflow write and subscription delivery at and beyond deadline. Verify no extension even during inactivity, stale admin and maintainer denied on every path, SSO expired, socket closed, manual viewer remains usable locally and via scoped PAT despite retained rows.
- AC-AUTH-SSO-004.3 (invalidation) — Given fresh snapshots with independent manual grants, cached authority and pending callbacks for each case, delete mapping, revoke one link, disable then re-enable binding and user separately, race a protected write against a policy edit, read cached authority after revocation and expiry, replay pending callbacks before fresh login. Verify binding changes invalidate all its snapshots and cached authority, link action affects one, a write committed before a policy edit remains and no protected write relying on revoked authority commits after it, cache cannot outlive a revision, generation or deadline, old sockets and callbacks fail, re-enable restores no managed rights, disabled user credentials remain revoked, fresh admitted SSO alone can restore eligible rights.
- AC-AUTH-SSO-003.2 (tenant-delete-fence-04) — In both engines force each order of the writer and deletion race with separate connections. Compare row and access state for both outcomes. Require actionable refusal and scoped cleanup for the selected reference, including a current rule with zero grants. Interrupt and resume deletion after marking and during cleanup. Verify the durable fence, successful retry and unrelated tenant state independently. Require both named subtest passes before enabling writers.

Use apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh. Record transaction snapshots, audit reason, old HTTP and PAT results and socket disconnect. Nonvisual boundary only. Run SQLite and isolated PostgreSQL subtests with testutil.OpenIsolatedPostgres. Confirm named tests ran on both, no skips.

From the repository root in authorized hosted CI after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^(TestSSORefresh|TestSSOUpgradeCompatibility)$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- apps/backend/internal/orgunit/service.go
- apps/backend/internal/auth/service_credentials.go
- apps/backend/internal/auth/service_sso.go
- apps/backend/internal/auth/service_sso_controls.go and the existing operator API
- apps/backend/internal/auth/service_sso_test.go
- apps/backend/internal/org/{service,store,controller}.go
- apps/backend/internal/orgunit/store.go
- Order 03 orgunit transaction helpers for the link snapshot, generation and grants
- apps/backend/internal/backendapp/auth.go
- apps/backend/internal/backendapp/auth_plugin_bridge_test.go
- apps/backend/internal/auth/service.go
- Test target — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSORefresh

## Dependencies

[03-unit-sources](task-03-unit-sources.md) supplies the schema, use-time projections and pre-effect deletion guards. The writer and cleanup changes depend on that accepted contract and verification.

## Risks

An expired mapped admin can retain a privileged socket. Advance a controlled clock and attempt a privileged action and subscription delivery. Deletion commits before replacement. Inject a session insert failure after grant removal. Record transaction snapshots, audit reason, old HTTP and PAT results and socket disconnect.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
