---
id: "07-deployment"
specification_version: 1
title: "Gate activation and rehearse recovery"
status: pending
wave: 7
depends_on: ["06-official-oidc"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-006.2
  - AC-AUTH-SSO-006.3
  - AC-AUTH-SSO-006.4
  - AC-AUTH-SSO-006.5
  - AC-AUTH-SSO-006.6
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 07: Gate activation and rehearse recovery

## Summary

Deliver the sole explicit activation path and rehearse the complete migration on isolated copies. Leave installations in their existing mode by default.

## In scope

Implement the offline switch, account preflight, audited attended enrollment, matching rehearsal evidence checks, durable mode and retry checks from the design. Keep all existing v1 tests for unactivated mode. Align ADR 0050 and related auth and plugin references only on acceptance. Update authentication and team access guides with exact operator steps, callback, claim completeness limits, migration marker queries, restore, retirement and emergency disable. Exercise packaged adapter separately from fixture. Record tested versions and provider-specific evidence.

## Out of scope

No live cutover, automatic linking, blanket provider support claim or public release.

## Acceptance

- Preflight blocks unproven accounts. Remediation preserves user IDs, ownership and manual rights, with privileged accounts local.
- One explicit switch after rehearsal, one browser reauthentication, no legacy bypass or repeated invalidation. Old login works after isolated restore.
- Maintainer reaches both teams, admin subset manages org only with independent unit reach, outsider excluded, no stale access after disable.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/public/authentication.md",
    "docs/public/team-access.md",
    "apps/backend/internal/backendapp/boot_state_sso_test.go",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/web/e2e/tests/auth/auth-lifecycle.spec.ts",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/service_credentials.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/plugins/auth_login.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/cmd/kandev/main.go",
    "apps/backend/internal/orgunit/store.go"
  ],
  "scenarios": [
    {
      "id": "restore",
      "ac": [
        "AC-AUTH-SSO-006.2"
      ],
      "owner": "07-deployment",
      "setup": "quiesced v1 copy on each database with local authority, PAT and manual grants",
      "action": "rehearse isolated activation, interrupt before readiness, inspect marker and counts, restore matched snapshot and verify credentials",
      "expected": "one browser reauthentication, legacy directive rejected, PAT and manual rows intact, old login works after isolated restore",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation",
      "surfaces": []
    },
    {
      "id": "okta",
      "ac": [
        "AC-AUTH-SSO-006.2"
      ],
      "owner": "07-deployment",
      "setup": "separate fixture and real Okta application with team, admin subset and outsider",
      "action": "sign in, add descendant, inspect protected writes, remove admin then team, disable denied user and recover locally",
      "expected": "maintainer reaches both teams, admin subset manages org only with independent unit reach, outsider excluded, no stale access after disable",
      "check": "apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#team rollout",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "switch",
      "ac": [
        "AC-AUTH-SSO-006.3"
      ],
      "owner": "07-deployment",
      "setup": "intermediate release sequence and final build on both databases with legacy sessions",
      "action": "run compatibility checks, attempt activation with missing rehearsal and stale digest, fault before commit, activate with matching rehearsal, replay v1 callback, then simulate lost confirmation and retry after new local login",
      "expected": "missing or stale rehearsal rejects without changing mode or session generation, precommit failures preserve legacy sessions, committed switch refuses every v1 route even in outage, one generation advance, identical retry preserves new login, conflicting retry denied",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation",
      "surfaces": []
    },
    {
      "id": "accounts",
      "ac": [
        "AC-AUTH-SSO-006.4"
      ],
      "owner": "07-deployment",
      "setup": "legacy-only member, local member with legacy link, local-only user, passwordless manual admin, guest, disabled account and independent recovery authorities",
      "action": "block activation, reject email-only proof and missing second authority, enroll missing passwords with attended proof, verify local access, change credential to invalidate proof, recheck, activate and explicitly connect eligible members",
      "expected": "same IDs, ownership and manual grants throughout, existing passwords unchanged, no automatic link, privileged and guest users remain local, disabled account remains blocked, collision cannot take over another user",
      "check": "apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#legacy accounts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "upgrade-07",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "07-deployment",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "upgrade directly and through each release, retry interrupted migrations and restart the final build before opt-in, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    },
    {
      "id": "opt-in-failure",
      "ac": [
        "AC-AUTH-SSO-006.6"
      ],
      "owner": "07-deployment",
      "setup": "isolated upgraded copies on both engines with existing local and legacy users",
      "action": "request unsupported activation, fail before commit and separately fail readiness after commit, follow diagnostics and restore when required",
      "expected": "only opt-in blocked, existing credentials and new login work before commit or after verified restoration, no setup or access change",
      "check": "apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#failed opt-in",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-07 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Use the backend command below with an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

- AC-AUTH-SSO-006.5 (upgrade-07) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, upgrade directly and through each release, retry interrupted migrations and restart the final build before opt-in, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-006.6 (opt-in-failure) — Given isolated upgraded copies on both engines with existing local and legacy users, request unsupported activation, fail before commit and separately fail readiness after commit, follow diagnostics and restore when required. Verify only opt-in blocked, existing credentials and new login work before commit or after verified restoration, no setup or access change. Check apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#failed opt-in.
- AC-AUTH-SSO-006.2 (restore) — Given quiesced v1 copy on each database with local authority, PAT and manual grants, rehearse isolated activation, interrupt before readiness, inspect marker and counts, restore matched snapshot and verify credentials. Verify one browser reauthentication, legacy directive rejected, PAT and manual rows intact, old login works after isolated restore.
- AC-AUTH-SSO-006.2 (okta) — Given separate fixture and real Okta application with team, admin subset and outsider, sign in, add descendant, inspect protected writes, remove admin then team, disable denied user and recover locally. Verify maintainer reaches both teams, admin subset manages org only with independent unit reach, outsider excluded, no stale access after disable.
- AC-AUTH-SSO-006.3 (switch) — Given intermediate release sequence and final build on both databases with legacy sessions, run compatibility checks, attempt activation with missing rehearsal and stale digest, fault before commit, activate with matching rehearsal, replay v1 callback, then simulate lost confirmation and retry after new local login. Verify missing or stale rehearsal rejects without changing mode or session generation, precommit failures preserve legacy sessions, committed switch refuses every v1 route even in outage, one generation advance, identical retry preserves new login, conflicting retry denied.
- AC-AUTH-SSO-006.4 (accounts) — Given legacy-only member, local member with legacy link, local-only user, passwordless manual admin, guest, disabled account and independent recovery authorities, block activation, reject email-only proof and missing second authority, enroll missing passwords with attended proof, verify local access, change credential to invalidate proof, recheck, activate and explicitly connect eligible members. Verify same IDs, ownership and manual grants throughout, existing passwords unchanged, no automatic link, privileged and guest users remain local, disabled account remains blocked, collision cannot take over another user.

Use apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation for switch and restore and apps/web/e2e/tests/auth/team-sso-rollout.spec.ts for legacy accounts and team rollout. Capture redacted account ID comparisons, generation and mode before and after each failure and retry. Keep redacted restore logs and separate fixture and real Okta captures with package digest and database version. Missing live evidence blocks support. Use the auth project with explicit desktop and phone sizes in the spec. Record usability and visual findings separately. Run SQLite and isolated PostgreSQL subtests with testutil.OpenIsolatedPostgres. Confirm named tests ran on both, no skips.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^(TestSSOUpgradeCompatibility|TestSSOActivation)$' ./internal/backendapp)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth tests/auth/team-sso-rollout.spec.ts)
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/team-sso
git diff --check
git diff --check -- docs/plans/team-sso
git status --short -- docs/plans/team-sso
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- apps/backend/cmd/kandev/main.go
- apps/backend/internal/backendapp/auth.go
- apps/backend/internal/plugins/auth_login.go
- apps/backend/internal/auth/store/schema.go
- apps/backend/internal/auth/service_credentials.go
- apps/backend/internal/backendapp/auth_plugin_bridge_test.go
- docs/public/authentication.md
- docs/public/team-access.md
- apps/backend/internal/backendapp/boot_state_sso_test.go
- apps/backend/cmd/plugin-fixture/plugin.go
- apps/web/e2e/tests/auth/auth-lifecycle.spec.ts
- Test target — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOActivation
- Test targets — apps/web/e2e/tests/auth/team-sso-rollout.spec.ts#team rollout, #legacy accounts and #failed opt-in

## Dependencies

06-official-oidc. Requires dedicated provider credentials, an isolated restore environment and an explicit decision on the proposed breaking changes before shipping the switch.

## Risks

Incorrectly coupling preflight to startup can lock out a working installation. Capture readiness, password and legacy sign-in and existing browser session results after failed opt-in.

A lost activation response could log everyone out twice. Retry after creating a new session and verify its survival. Fixture success masks Okta group omission. Repeat removal against the dedicated application. Keep redacted restore logs and separate fixture and real Okta captures with package digest and database version. Missing live evidence blocks support.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
