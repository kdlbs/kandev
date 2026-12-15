---
id: "01-verified-claims"
specification_version: 1
title: "Negotiate verified claims"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-001.1
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 01: Negotiate verified claims

## Summary

Extend SDK proto, generated bindings, manifest negotiation and the in-tree fixture. Verify the result before the next delivery.

## In scope

Extend SDK proto, generated bindings, manifest negotiation and the in-tree fixture. Add a reusable compatibility test harness for populated installations. Bind requests to approved package, endpoint and revision. Keep v2 private and unreachable from login until cutover. Preserve existing legacy behavior and sessions through every unactivated release. Run the compatibility check in the manifest.

## Out of scope

No provider network, policy activation or publication.

## Acceptance

- Only approved matching v2 yields facts, no credentials or fallback.
- Complete empty and non-empty group sets pass after exact duplicate deduplication; invalid results fail with no side effects.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/plugin.go",
    "pluginsdk/protocol_test.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/auth_login.go",
    "apps/backend/internal/plugins/auth_login_test.go",
    "apps/backend/internal/plugins/sso_test.go",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/cmd/plugin-fixture/main_test.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/orgunit/store.go"
  ],
  "scenarios": [
    {
      "id": "claims",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "01-verified-claims",
      "setup": "approved fixture plus old host and v1 variants",
      "action": "negotiate and exchange the design vectors, mutate digest mid-flight and invoke from a different plugin",
      "expected": "only approved matching v2 yields facts, no credentials or fallback",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract",
      "surfaces": []
    },
    {
      "id": "incomplete",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "01-verified-claims",
      "setup": "valid complete empty and non-empty baselines",
      "action": "accept a complete non-empty set, then omit envelope, send partial, unknown status, wrong issuer, duplicate or oversized IDs, timeout and malformed email",
      "expected": "complete empty and non-empty sets pass, exact duplicate values deduplicate once, incomplete or malformed results fail with no side effects",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract",
      "surfaces": []
    },
    {
      "id": "upgrade-01",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "01-verified-claims",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "upgrade the host and fixture without enabling the new contract, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Implement the reusable isolated upgrade harness in the host suite. Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-01 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Use the backend command below with an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

- AC-AUTH-SSO-006.5 (upgrade-01) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, upgrade the host and fixture without enabling the new contract, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-001.1 (claims) — Given approved fixture plus old host and v1 variants, negotiate and exchange the design vectors, mutate digest mid-flight and invoke from a different plugin. Verify only approved matching v2 yields facts, no credentials or fallback.
- AC-AUTH-SSO-001.1 (incomplete) — Given valid complete empty and non-empty baselines, accept a complete non-empty set, then omit envelope, send partial, unknown status, wrong issuer, duplicate or oversized IDs, timeout and malformed email. Verify complete empty and non-empty sets pass, exact duplicate values deduplicate once, incomplete or malformed results fail with no side effects.

Use apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract. Capture sanitized RPC transcripts and rejected downgrade attempts. Nonvisual boundary only.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
make -C pluginsdk test
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOV2Contract$' ./internal/plugins)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- pluginsdk/proto/kandev/plugin/v1/plugin.proto
- pluginsdk/plugin.go
- pluginsdk/protocol_test.go
- apps/backend/internal/plugins/sso.go
- apps/backend/internal/plugins/auth_login.go
- apps/backend/internal/plugins/auth_login_test.go
- apps/backend/internal/plugins/sso_test.go
- apps/backend/cmd/plugin-fixture/plugin.go
- apps/backend/cmd/plugin-fixture/main_test.go
- Test target — apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract

## Dependencies

None.

## Risks

Old webhook fallback bypasses checks. Force a missing RPC. Capture sanitized RPC transcripts and rejected downgrade attempts.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
