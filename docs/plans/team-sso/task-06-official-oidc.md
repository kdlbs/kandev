---
id: "06-official-oidc"
specification_version: 1
title: "Deliver the separate OIDC adapter"
status: pending
wave: 6
depends_on: ["05-access-ui"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-006.1
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 06: Deliver the separate OIDC adapter

## Summary

Recheck contributor branches and repository access. Verify the result before the next delivery.

## In scope

Recheck contributor branches and repository access. Under separate authority use the official template and plugin authoring workflow, pin released SDK, configure confidential client and trusted issuer, implement both RPCs, CI, packaging, digest verification and contributor test guide. Never register a v1 fallback or trigger host activation. Record external revision and test inputs in this order.

## Out of scope

No monorepo production plugin, automatic publication, catalog change or release broker.

## Acceptance

- Valid v2 only, no tokens in output or logs, old host cannot initiate even if manifest checks skipped.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "pluginsdk/sdk-release.json",
    "docs/public/plugins-authoring.md",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/cmd/plugin-fixture/plugin.go"
  ],
  "scenarios": [
    {
      "id": "protocol",
      "ac": [
        "AC-AUTH-SSO-006.1"
      ],
      "owner": "06-official-oidc",
      "setup": "local signed OIDC fixture, old and v2 hosts",
      "action": "exchange code, rotate keys, corrupt nonce, signature, audience, issuer, expiry and groups, try old host",
      "expected": "valid v2 only, no tokens in output or logs, old host cannot initiate even if manifest checks skipped",
      "check": "external oidc_test.go#TestOIDCExchange",
      "surfaces": []
    },
    {
      "id": "upgrade-06",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "06-official-oidc",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "install the packaged adapter on the compatible unactivated host and restart without provider configuration, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the host compatibility check from the matching Kandev checkout against the pinned archive before the separate plugin verification. No host code change belongs to this order. Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-06 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Host check from the Kandev root, using only an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

- AC-AUTH-SSO-006.5 (upgrade-06) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, install the packaged adapter on the compatible unactivated host and restart without provider configuration, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-006.1 (protocol) — Given local signed OIDC fixture, old and v2 hosts, exchange code, rotate keys, corrupt nonce, signature, audience, issuer, expiry and groups, try old host. Verify valid v2 only, no tokens in output or logs, old host cannot initiate even if manifest checks skipped.

Use external oidc_test.go#TestOIDCExchange. Record external commit, SDK pin, archive SHA-256, CI and signed fixture results, with no secrets. Nonvisual boundary only.

From the authorized external checkout after implementing the named test. Pin the external source and test hashes in Results.

```bash
set -e
test -f go.mod && go test -race -count=1 ./...
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- pluginsdk/proto/kandev/plugin/v1/plugin.proto
- pluginsdk/sdk-release.json
- docs/public/plugins-authoring.md
- Test target — external oidc_test.go#TestOIDCExchange

## Dependencies

05-access-ui. Requires repository authority and a consumable SDK version.

## Risks

Filtered tokens look complete. Simulate provider truncation and require denial. Record external commit, SDK pin, archive SHA-256, CI and signed fixture results, with no secrets.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
