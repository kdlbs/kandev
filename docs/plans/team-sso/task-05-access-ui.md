---
id: "05-access-ui"
specification_version: 1
title: "Configure and inspect team access"
status: pending
wave: 5
depends_on: ["04-refresh"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-SSO-005
  - REQ-AUTH-SSO-006
acceptance_criteria:
  - AC-AUTH-SSO-005.1
  - AC-AUTH-SSO-005.2
  - AC-AUTH-SSO-006.5
system_design:
  - ../../specs/auth/system-design/team-sso.md
---

# Task 05: Configure and inspect team access

## Summary

Wire boot, login, account connection, Access Control policy editor and unit directory into existing settings and auth state. Verify the result before the next delivery.

## In scope

Wire boot, login, account connection, Access Control policy editor and unit directory into existing settings and auth state. Stage settings without activation. Show deadlines, immediate binding-wide revocation warning and link revocation control. Use isolated active fixtures for login and connection. Localize every supported locale and test focus, contrast and wrapping.

## Out of scope

No browser token validation or client-only authorization.

## Acceptance

- Only valid operator save persists, drafts retained, managed row remains read-only with correct maximum.
- Explicit connection confirmed, no account leak, localized retry and accessible local login remain.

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

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/auth/login-page.tsx",
    "apps/web/components/settings/units/unit-members-dialog.tsx",
    "apps/web/lib/state/slices/auth/types.ts",
    "apps/web/e2e/tests/auth/auth-lifecycle.spec.ts",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/orgunit/store.go"
  ],
  "scenarios": [
    {
      "id": "policy",
      "ac": [
        "AC-AUTH-SSO-005.1"
      ],
      "owner": "05-access-ui",
      "setup": "operator, unit manager, ordinary member, fixture and shared unit",
      "action": "save draft, verify login remains unchanged, apply edit to active fixture, inspect warning, reload, revoke managed link snapshot, reload as unit manager, advance to expiry, try stale, personal and unauthorized saves",
      "expected": "draft cannot activate, binding invalidation explained, only operator saves persist, failed edits retained, revoked and expired managed row read-only with manual maximum after reload",
      "check": "apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "connection",
      "ac": [
        "AC-AUTH-SSO-005.2"
      ],
      "owner": "05-access-ui",
      "setup": "existing member and fixture outage",
      "action": "connect from Security, cancel then retry, sign out, fail provider and use password",
      "expected": "explicit connection confirmed, no account leak, localized retry and accessible local login remain",
      "check": "apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "upgrade-05",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "05-access-ui",
      "setup": "isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes",
      "action": "upgrade the settings UI, reload saved settings and verify the legacy login surface on desktop and phone, compare all compatibility gate checkpoints and restore backups",
      "expected": "startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility and apps/web/e2e/tests/auth/team-sso.spec.ts#unactivated upgrade",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the complete [compatibility release gate](plan.md#compatibility-release-gate) for upgrade-05 before shipping. Keep redacted per-mode data and access comparisons, interruption and restore logs in Results. Any unavoidable incompatibility requires explicit maintainer review before proceeding.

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

- AC-AUTH-SSO-006.5 (upgrade-05) — Given isolated populated SQLite and PostgreSQL copies with auth off, local auth and legacy SSO across supported tenancy modes, upgrade the settings UI, reload saved settings and verify the legacy login surface on desktop and phone, compare all compatibility gate checkpoints and restore backups. Verify startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy login match baseline without mandatory SSO. Check apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility and apps/web/e2e/tests/auth/team-sso.spec.ts#unactivated upgrade.
- AC-AUTH-SSO-005.1 (policy) — Given operator, unit manager, ordinary member, fixture and shared unit, save draft, verify login remains unchanged, apply edit to active fixture, inspect warning, reload, revoke managed link snapshot, reload as unit manager, advance to expiry, try stale, personal and unauthorized saves. Verify draft cannot activate, binding invalidation explained, only operator saves persist, failed edits retained, revoked and expired managed row read-only with manual maximum after reload.
- AC-AUTH-SSO-005.2 (connection) — Given existing member and fixture outage, connect from Security, cancel then retry, sign out, fail provider and use password. Verify explicit connection confirmed, no account leak, localized retry and accessible local login remain.

Use apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection. Capture reload, invalid, unavailable and recovered states and denied API response. Use the auth project with explicit desktop and phone sizes in the spec. Record usability and visual findings separately.

From repository root after implementation. Add all new and changed inputs before collecting evidence.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth tests/auth/team-sso.spec.ts)
```

## Files likely touched

- Host compatibility evidence — apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility

- apps/web/app/auth/login-page.tsx
- apps/web/components/settings/units/unit-members-dialog.tsx
- apps/web/lib/state/slices/auth/types.ts
- apps/web/e2e/tests/auth/auth-lifecycle.spec.ts
- apps/backend/cmd/plugin-fixture/plugin.go
- Test target — apps/web/e2e/tests/auth/team-sso.spec.ts#policy and connection

## Dependencies

04-refresh.

## Risks

Hidden write controls leave an unguarded endpoint. Submit the same edit as a member. Capture reload, invalid, unavailable and recovered states and denied API response.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Results

Pending.
