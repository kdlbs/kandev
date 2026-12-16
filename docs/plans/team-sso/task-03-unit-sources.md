---
id: "03-unit-sources"
specification_version: 1
title: "Preserve independent membership sources"
status: pending
wave: 3
depends_on: ["02-account-lifecycle"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-003.1
  - AC-AUTH-SSO-003.2
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 03: Preserve independent membership sources

## Summary

Add managed table, indexes and scoped deletion guards. Verify the result before the next delivery.

## In scope

Add managed table, indexes and scoped deletion guards. Merge manual and managed roles in ancestor, bulk, directory and single-resource reads. Store validity deadlines and revocation generations with source references. Exclude inactive, stale and expired sources before ranking. Exercise with seeded test data, leaving legacy authorization unchanged. Extend existing maintainer tests across both database drivers.

## Out of scope

No provider calls, policy evaluation or new permission scopes.

## Acceptance

- Lists and direct reads agree: only shared descendants are writable within maintainer scopes, sibling, private, foreign and moved-out reads are denied, and admin alone has no reach.
- Manual row unchanged by migration, maximum falls to collaborator, remaining source survives, referenced deletion blocked.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/orgunit/store_test.go",
    "apps/backend/internal/orgunit/maintainer_test.go",
    "apps/backend/internal/authz/resolve.go",
    "apps/backend/internal/authz/maintainer_test.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/cmd/plugin-fixture/plugin.go"
  ],
  "scenarios": [
    {
      "id": "inherit",
      "ac": [
        "AC-AUTH-SSO-003.1"
      ],
      "owner": "03-unit-sources",
      "setup": "shared parent plus sibling, private, foreign and moved-out workspaces",
      "action": "seed managed maintainer, create a descendant then move it outside the mapped subtree, try workflow authoring, protected edits, transfer and deletion with admin and member, and read sibling, private and foreign workspaces",
      "expected": "lists and direct reads agree, only shared descendants writable within maintainer scopes, sibling, private, foreign and moved-out reads denied, admin alone has no reach",
      "check": "apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources",
      "surfaces": []
    },
    {
      "id": "overlap",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "owner": "03-unit-sources",
      "setup": "legacy manual viewer, direct collaborator and two managed rules",
      "action": "upgrade twice, lower and remove strongest, expire remaining managed source, remove manual separately and delete referenced unit",
      "expected": "manual row unchanged by migration, maximum falls to collaborator, expired rows do not rank, referenced deletion blocked",
      "check": "apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources",
      "surfaces": []
    },
    {
      "id": "upgrade-03",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "03-unit-sources",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "interrupt managed table and index creation and retry with overlapping manual grants, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-03 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

Use the backend command below with an isolated test DSN. Confirm TestSSOUpgradeCompatibility ran for both engines and every applicable mode without skips.

- AC-AUTH-SSO-006.5 (upgrade-03) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, interrupt managed table and index creation and retry with overlapping manual grants, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility.
- AC-AUTH-SSO-003.1 (inherit) — Given shared parent plus sibling, private, foreign and moved-out workspaces, seed managed maintainer, create a descendant then move it outside the mapped subtree, try workflow authoring, protected edits, transfer and deletion with admin and member, and read sibling, private and foreign workspaces. Verify lists and direct reads agree, only shared descendants writable within maintainer scopes, sibling, private, foreign and moved-out reads denied, admin alone has no reach.
- AC-AUTH-SSO-003.2 (overlap) — Given legacy manual viewer, direct collaborator and two managed rules, upgrade twice, lower and remove strongest, expire remaining managed source, remove manual separately and delete referenced unit. Verify manual row unchanged by migration, maximum falls to collaborator, expired rows do not rank, referenced deletion blocked.

Use apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources. Record both database migrations and role decisions per resource and source. Nonvisual boundary only. Run SQLite and isolated PostgreSQL subtests with testutil.OpenIsolatedPostgres. Confirm named tests ran on both, no skips.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN" || exit 1
export KANDEV_TEST_POSTGRES_DSN
make -C apps/backend test
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOGrantSources$' ./internal/orgunit)
(cd apps/backend && go test -v -trimpath -tags fts5 -count=1 -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- apps/backend/internal/orgunit/store.go
- apps/backend/internal/orgunit/service.go
- apps/backend/internal/orgunit/store_test.go
- apps/backend/internal/orgunit/maintainer_test.go
- apps/backend/internal/authz/resolve.go
- apps/backend/internal/authz/maintainer_test.go
- Test target — apps/backend/internal/orgunit/maintainer_test.go#TestSSOGrantSources

## Dependencies

02-account-lifecycle.

## Risks

A bulk read drops a weaker source. Compare it to individual reads after downgrade. Record both database migrations and role decisions per resource and source.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
