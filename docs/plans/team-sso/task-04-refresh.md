---
id: "04-refresh"
specification_version: 1
title: "Reconcile each successful login atomically"
status: done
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

Commit a successful verified sign-in, its exact managed access and its session in one host transaction. Use that authority at HTTP and socket boundaries and preserve independent access through expiry, revocation and cleanup. Prove the changes on seeded v2 fixtures and populated unactivated installations.

## In scope

- Consume order 03's `sso_unit_grants`, `sso_unit_link_authority` and `sso_unit_user_grant_generations` through the same auth writer transaction. Keep account, link, mapped administrator, exact per-rule managed sources, generation, session and success audit in that commit. Keep manual and direct rows independent. Mutate link and user generations on revocation, expose freshness and enforce the shared eight-hour deadline on local, SSO, PAT and live socket paths.
- Before enabling either managed-grant or rule-target writes, implement the durable tenant deletion fence in the [unit grant design](../../specs/auth/system-design/team-sso.md#unit-grant-projection-and-deletion). Store current rule targets as restricted references even when a rule grants access to nobody. Under the shared auth-to-organization-to-unit lock order, refuse referenced deletion before cleanup or record durable deletion intent. New writes check that intent in their writer transaction. Keep the intent through restart and cleanup retries.
- Provide the scoped, audited cleanup through the existing fresh-local-operator controls for a selected rule, revoked link or retiring binding. Preserve unrelated and manual rows. A remaining reference keeps the actionable conflict. An authorized retry can proceed once the targeted references are cleared.
- Implement the host fence for bound settings and vault writes in [binding-config-04](#binding-config-04). Keep configuration and write approval ordering in host code. Allow v2 only in isolated seeded fixtures for this order.

## Out of scope

Background polling, directory sync, UI implementation, adapter or SDK changes and activation belong outside this order. Order 05 owns `binding-coverage-05` and exact policy-group coverage approval. Order 06 integrates the packaged adapter after 05. Order 07 owns production activation.

## Acceptance

- A fresh admitted login commits the exact managed set, success audit and session together. Complete-empty removes the selected managed sources. Denials, failed writes and stale attempts leave prior access and credentials intact. Existing manual and direct rows survive every outcome.
- Expiry at eight hours, binding changes and user or link revocation remove managed authority at use. Protected writes and queued socket events respect the current revision, generations and deadline. Same-slot rotation and other bound writes require durable suspension first, with an explicit reapproval path after failure.
- A referenced tenant or unit refuses deletion before cleanup. Scoped cleanup and interrupted deletion converge without recreating references. The unactivated SQLite and PostgreSQL install retains startup, settings, sessions, data and access through upgrade, restart, rollback and matched restore.

## Implementation sequence

1. Reconcile the [01–03 prerequisites](plan.md#prerequisite-for-order-04) on the reviewed base before production or permanent test changes. Keep the start dependency on 03.
2. Extend the existing auth and orgunit schema owners with additive ordering and audit fields, current rule-target references and the tenant deletion marker in the organization owner. Validate schema per engine under the writer lock and commit each owned marker with its DDL. Capture the precise columns, defaults, keys and initial rows in the compatibility comparator. Keep the established auth mode and v1 session interpretation.
3. Use `WithAuthMutation`, `LockSSOProviderBinding`, `commitSSOV2InTransaction` and the order 03 `SetUserGrantGenerationInTransaction` and `ReplaceLinkGrantsInTransaction` helpers. Allocate the start sequence before provider I/O and compare it with link and user watermarks when the subject is resolved. Recheck admission, target and deletion scope in the commit. Publish the cookie, cache invalidation and socket close only after commit. Audit new grants, revoked sources and stale or failed attempts using stable IDs and safe reason codes. A rollback of a successful path includes its success audit and invalidation events.
4. Use one snapshot for mapped admin and unit authorization. Use credential resolution and existing workspace access checks on ordinary HTTP, bulk, assignment and event paths. Recheck managed-only writes in their owning DB transaction before commit. Extend the gateway's existing revocation and subscription checks to actual sends and idle deadlines. Close affected sockets and retain independent local/PAT policy for eligible accounts.
5. Fence referenced target creation and tenant deletion under the same writer locks. Use the existing operator API and conditional revision to remove or retarget one rule, clear a specific revoked link's grant references, or retire the binding. Keep a remaining current rule as a conflict. After interruption, require the ordinary deletion authorization and same immutable tenant ID before resuming existing cleanup.

### binding-config-04

Recompute live identity in host config and runtime code from validated issuer, endpoint and client configuration, canonical redirect, scopes, group source/claim and confirmation, package and loaded generation, exact slot reference and current nonsecret revision metadata. Reject unreadable or mismatched approval at discovery, Start, Finish and the commit pin. Resolve the configured slot through the vault and prove same-slot writes advance its revision. Keep raw config and secret values out of audit and evidence.

Inventory each actual writer before wiring the fence. Cover host `UpdateConfig`, config file save, secret store/rollback/removal, install replacement and uninstall prefix purge, and any host-managed rotation or restore that can address the slot. Check `pluginHost.SetSecret` and `DeleteSecret`, automation vault writes and generic secret mutation routes for namespace reachability. If a path can address the bound slot, require the same pre-write suspension, or prove that path is denied before effects. Reuse the host dispatch/configuration fence and the durable auth revision, with the dispatch fence acquired before the auth writer. Synchronize reapproval with the write or verified recovery, including separate database connections. Do not hold an auth SQL transaction during vault or adapter I/O.

Commit suspension, revision advance and audit before touching config or the vault. If that commit fails, both config and vault retain their previous state. If any later write, compensation or plugin restart fails, the new revision stays suspended across process restart. An old Finish and managed snapshot remain invalid even if the settings bytes never changed or rollback restored them. Verify live state again before explicit operator reapproval. Carry the independent exact group-set approval to order 05 under AC-AUTH-SSO-005.1. The 05 tests cover set changes, stale starts and callbacks, reapproval and unchanged-set policy edits retaining coverage while revoking managed grants.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/auth/authn/identity.go",
    "apps/backend/internal/auth/httpapi/sso.go",
    "apps/backend/internal/auth/httpapi/sso_controls.go",
    "apps/backend/internal/auth/httpmw/middleware.go",
    "apps/backend/internal/auth/service.go",
    "apps/backend/internal/auth/service_credentials.go",
    "apps/backend/internal/auth/service_sso.go",
    "apps/backend/internal/auth/service_sso_authority.go",
    "apps/backend/internal/auth/service_sso_cleanup.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_controls_test.go",
    "apps/backend/internal/auth/service_sso_login_generation_test.go",
    "apps/backend/internal/auth/service_sso_refresh.go",
    "apps/backend/internal/auth/service_sso_refresh_audit.go",
    "apps/backend/internal/auth/service_sso_test.go",
    "apps/backend/internal/auth/service_sso_v2.go",
    "apps/backend/internal/auth/service_sso_v2_test.go",
    "apps/backend/internal/auth/service_users.go",
    "apps/backend/internal/auth/store/account_mutation.go",
    "apps/backend/internal/auth/store/mutation.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/auth/store/session_tx.go",
    "apps/backend/internal/auth/store/sso_attempts.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_mode.go",
    "apps/backend/internal/auth/store/sso_models.go",
    "apps/backend/internal/auth/store/sso_refresh.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/auth/store/store.go",
    "apps/backend/internal/authz/maintainer_test.go",
    "apps/backend/internal/authz/resolve.go",
    "apps/backend/internal/authz/roles.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/gateway_owner_delivery_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/org_secret_postgres_test.go",
    "apps/backend/internal/backendapp/orgunits.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/backendapp/sso_plugin_adapter_test.go",
    "apps/backend/internal/backendapp/sso_refresh_access_test.go",
    "apps/backend/internal/backendapp/sso_refresh_audit_test.go",
    "apps/backend/internal/backendapp/sso_refresh_binding_test.go",
    "apps/backend/internal/backendapp/sso_refresh_replace_rollback_test.go",
    "apps/backend/internal/backendapp/sso_refresh_socket_test.go",
    "apps/backend/internal/backendapp/sso_refresh_tenant_fence_test.go",
    "apps/backend/internal/backendapp/sso_refresh_test.go",
    "apps/backend/internal/backendapp/sso_test_database_test.go",
    "apps/backend/internal/backendapp/sso_unit_grants_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_access_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_fullstartup_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_precommit_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-03/manifest.json",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-04/manifest.json",
    "apps/backend/internal/db/schema.go",
    "apps/backend/internal/editors/store/sqlite.go",
    "apps/backend/internal/gateway/websocket/access.go",
    "apps/backend/internal/gateway/websocket/client.go",
    "apps/backend/internal/gateway/websocket/dispatch_scope.go",
    "apps/backend/internal/gateway/websocket/hub.go",
    "apps/backend/internal/gateway/websocket/hub_access_revocation_test.go",
    "apps/backend/internal/gateway/websocket/notification_scheduler.go",
    "apps/backend/internal/gateway/websocket/sso_revalidation_test.go",
    "apps/backend/internal/org/controller.go",
    "apps/backend/internal/org/deletion.go",
    "apps/backend/internal/org/deletion_schema_test.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/org/store.go",
    "apps/backend/internal/orgunit/controller.go",
    "apps/backend/internal/orgunit/maintainer_test.go",
    "apps/backend/internal/orgunit/models.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/orgunit/sso_grants.go",
    "apps/backend/internal/orgunit/sso_grants_checks.go",
    "apps/backend/internal/orgunit/sso_grants_projection_test.go",
    "apps/backend/internal/orgunit/sso_grants_schema.go",
    "apps/backend/internal/orgunit/sso_grants_test.go",
    "apps/backend/internal/orgunit/sso_rule_targets.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/store_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/owner_actions.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/plugins/automation.go",
    "apps/backend/internal/plugins/config.go",
    "apps/backend/internal/plugins/config_test.go",
    "apps/backend/internal/plugins/host.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/service_config.go",
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/sso_fence.go",
    "apps/backend/internal/plugins/sso_fence_test.go",
    "apps/backend/internal/plugins/sso_v2_approval_test.go",
    "apps/backend/internal/plugins/store/fs_store.go",
    "apps/backend/internal/secrets/internal_plugin_test.go",
    "apps/backend/internal/secrets/user_visible_store.go",
    "apps/backend/internal/secrets/value_revisions.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/profile_secret_bindings_patch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_authority.go",
    "apps/backend/internal/task/service/managed_write.go",
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/task/service/service_members.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_unit_reach.go"
  ],
  "scenarios": [
    {
      "id": "replace",
      "ac": [
        "AC-AUTH-SSO-004.1",
        "AC-AUTH-SSO-003.2"
      ],
      "owner": "04-refresh",
      "setup": "Seed a domain-admitted account with mapped admin, overlapping group rules, manual viewer and direct collaborator grants, descendants and two browser identities.",
      "action": "Log in twice, lower and remove selected rule matches, remove mapped admin, then submit complete empty. Finish a callback from another browser with an older start sequence. Connect an eligible local account separately and try an invalid unit target.",
      "expected": "Exact per-rule managed rows match each committed snapshot. Effective access follows the remaining strongest source, both manual and direct rows match their original values, and stale Finish issues no session or new audit success. Connect records only the link. Invalid targets leave access intact.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/replace",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "standard",
      "cadence": "integrated",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "rollback",
      "ac": [
        "AC-AUTH-SSO-004.1"
      ],
      "owner": "04-refresh",
      "setup": "Use an admitted sign-in with grants to remove, retained working sessions and a redacted audit reader. Include a separate case with mandatory group admission.",
      "action": "Send missing, incomplete, malformed or unavailable claims and a complete set that fails admission. Inject failure after grant removal, during new session insert and during success audit. Retry with a fresh start and exercise loss of acknowledgement after commit.",
      "expected": "Identity, access, browser generation, previous credentials and success audit are unchanged on failed commit. No new session cookie or close event leaves the host. A fresh attempt commits once. A lost acknowledgement neither duplicates a commit nor delivers an obsolete session.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/rollback",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "revoke",
      "ac": [
        "AC-AUTH-SSO-004.2"
      ],
      "owner": "04-refresh",
      "setup": "Use a managed admin and maintainer, a second link in another account, working password/SSO sessions, a scoped PAT, a subscription and a pending callback whose anonymous Start predates revocation.",
      "action": "Reconcile a narrower admitted set, revoke a selected link, disable a user, re-enable, finish the held callback, and exercise disconnect and retirement with a sole-identity account.",
      "expected": "The prior managed privileges disappear at HTTP and socket use. Link revocation preserves manual access and the unrelated link. Disable revokes sessions and tokens, re-enable restores only eligible manual rights, and the old callback cannot restore authority. Disconnection preserves rows owned by other sources and prevents reprovisioning a retired subject. Audit gives ordered outcomes without claims or secrets.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/revoke",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "standard",
      "cadence": "integrated",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "deadline",
      "ac": [
        "AC-AUTH-SSO-004.3"
      ],
      "owner": "04-refresh",
      "setup": "Set a host clock and a shared mapped-admin and unit snapshot with manual and direct overlap. Open password and SSO browser sessions, a scoped PAT and idle sockets.",
      "action": "Verify before the eight-hour deadline, at equality and after it. Use a password login and PAT and simulate denied, incomplete and unavailable refresh. Queue an event across the deadline and leave a socket idle.",
      "expected": "Only a fresh admitted login can extend authority. The captured verification time governs the boundary even when commit was delayed. The SSO-issued session is capped and the idle socket closes. Scoped local access falls back to eligible manual or direct rights. Queued and new managed-only frames or writes are denied.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/deadline",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "standard",
      "cadence": "integrated",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "invalidation",
      "ac": [
        "AC-AUTH-SSO-004.3"
      ],
      "owner": "04-refresh",
      "setup": "Seed a current binding revision, mapped authority, independent access, a held callback, protected HTTP and socket writes and an event queued for send.",
      "action": "Delete a mapping or disable/re-enable the binding. Exercise link and user generation changes. Pause writes after the first permission check and order commits on both sides of revocation. Miss or delay a revocation notification, then sign in and open a fresh connection.",
      "expected": "Only a write that commits first persists. Old revision or generation loses managed authority before protected commit and before queued delivery, even without the notification. A reconnect re-evaluates authority. Re-enable revives neither old snapshots nor disabled credentials. Fresh admitted SSO restores only current eligible rights and an old notification leaves its connection open.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/invalidation",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "tenant-delete-fence-04",
      "ac": [
        "AC-AUTH-SSO-003.2"
      ],
      "owner": "04-refresh",
      "setup": "Create disposable tenants and independent writers, an expired or revoked grant, a current rule target with no grants and independent manual and foreign-tenant rows.",
      "action": "Race deletion against grant and rule-target writes in both orders. Exercise scoped operator cleanup and remaining-reference conflict. Interrupt after durable intent and during cleanup, resume with fresh connections and test consecutive deletions against the last-tenant check.",
      "expected": "Committed references cause a redacted, actionable refusal before cleanup. Targeted cleanup preserves unrelated sources and manual grants. Committed intent survives interruption, fences new writes, and retry removes only the selected tenant once. Foreign access and the last surviving tenant remain intact.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/tenant-delete-fence-04",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "binding-config-04",
      "ac": [
        "AC-AUTH-SSO-004.3"
      ],
      "owner": "04-refresh",
      "setup": "Seed an approved host binding, effective managed authority, local recovery, live settings and vault metadata, and a Finish held across its RPC/commit boundary.",
      "action": "Change scope, group source/claim or confirmation, swap the bound ref, rotate the value in the same slot and exercise each reachable writer or denied path. Race the held Finish in both orders. Inject suspension, config, vault and runtime restart failures and attempt stale approval after restart.",
      "expected": "Discovery, Start and Finish require matching live approval. Suspension, revision and audit precede the first write. Failure before suspension produces no writes and failure after it leaves the binding suspended across restart even with restored bytes. Old Finish cannot create a session after suspension and a prior commit loses managed authority on suspension. Fresh approval requires verified live inputs and independent local proof.",
      "check": "apps/backend/internal/backendapp/sso_refresh_test.go#TestSSORefresh/{sqlite,postgres}/binding-config-04",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "high",
      "cadence": "early",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18"
      ]
    },
    {
      "id": "upgrade-04",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "04-refresh",
      "setup": "Use populated copies with a pinned #6041 historical executable, independently built reviewed main control, and the exact candidate. Include five supported auth/tenancy modes on SQLite and PostgreSQL, working and revoked credentials and existing data.",
      "action": "Compare equal-startup prior and base-control snapshots, then upgrade, restart twice, exercise both sides of each applicable migration and retry twice, block unsupported opt-in and restore a matched backup to a fresh target. Run strict comparator and checker negatives.",
      "expected": "Each cell preserves startup, setup, settings, prior and new login, identities, sessions, PATs, original schema and values, data and access. Only the exact reviewed additive deltas and expected version markers differ. Interrupted commits and restore match their expected snapshots. Missing or skipped cases, or unrelated schema/data changes, fail the gate.",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility plus TestSSOUpgradeComparatorRejectsUnapprovedDifferences/order04 and verify upgrade --order 04",
      "surfaces": [],
      "phase": "implement",
      "blocking_gate": "implement",
      "verification_kind": "hosted",
      "risk": "standard",
      "cadence": "integrated",
      "prerequisites": [
        "parent-approved exact-head GitHub Actions validation",
        "isolated SQLite and PostgreSQL on majors 16 and 18",
        "pinned historical and independent control source, matching backup inputs and checked editor overlay"
      ]
    }
  ]
}
```

## Verification

### Seeded v2 host scenarios

The highest-risk outcome is a suspended binding, deleted rule or revoked link being restored by an earlier Finish, or serving a queued frame after losing authority. Pause both sides of each race with deterministic barriers, use independent DB connections and a controlled clock, and capture durable state and downstream behavior. Use the existing typed fake, login cookie handling, real request handlers and the WebSocket client. This order has no rendered layout changes. Exercise the nonvisual contract in the host integration fixture.

Use the named children below under `TestSSORefresh/{sqlite,postgres}/<scenario>`. The planned `refresh` checker pins each path beneath both engines, verifies one passing package terminal and exactly one run/pass per case, and fails on missing, duplicate, skipped or failed results. Retain the report for the first failure and the distinct retry.

| Scenario | Required child cases | Retained evidence |
|---|---|---|
| `replace` | `exact-replacement`, `complete-empty-admitted`, `newest-across-browsers`, `connect-only`, `invalid-target` | Per-rule grant and manual/direct row digests, mapped role and effective role via list, ordinary request, assignment and event readback. |
| `rollback` | `denied-or-incomplete`, `after-grant-delete`, `session-write`, `success-audit`, `lost-acknowledgement` | Before/after keyed data, browser generation, session/audit cardinality and header or notification outcomes. Preserve failed attempts. |
| `revoke` | `admitted-loss`, `selected-link`, `disable-reenable`, `older-unresolved-subject`, `disconnect-retire` | Audit ordering, credential and socket outcomes, unaffected sources and subject tombstone readback. |
| `deadline` | `verified-time-boundary`, `no-renewal-on-failure`, `idle-and-queued-socket` | Verified time, deadline and credential expiry, use before/at/after the boundary and actual queue delivery and close outcomes. |
| `invalidation` | `binding-revision`, `user-and-link-generation`, `protected-write-orders`, `missed-notification`, `fresh-login` | Committed write readback and transaction order, cached authority changes and downstream denial. |
| `tenant-delete-fence-04` | `reference-first`, `deletion-first`, `scoped-cleanup`, `interrupted-cleanup`, `last-tenant` | Conflict before effects for grant and zero-match rule references, durable intent and cleanup through retry, foreign tenant and manual row fingerprints. |
| `binding-config-04` | `live-mismatch`, `same-slot`, `settings-and-vault-writers`, `finish-orders`, `write-failure`, `restart-and-reapproval` | Live and approved digests, binding revision before the first write, denied or serialized Finish, unaffected recovery and unrelated settings, retained suspension after compensation or restart. |

### Populated upgrade and recovery

Run the complete [compatibility release gate](plan.md#compatibility-release-gate). Extend `TestSSOUpgradeCompatibility` and the existing result checker with a separate 04 profile and manifest. Pin the proposed historical build to #6041 `d644dac4783aa387ff09727083d3bda8cbc083aa` and the separately built control to reviewed main `ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6`. Record source, fixture and binary digests. Review any later control pin and its exact allowed delta before running. Keep the 01, 02 and 03 historical executables, controls, strict comparisons and failed attempts intact.

Use independent historical, control and candidate binaries. Carry the exact, source-checked editor clock overlay forward, and build any test-only comparison overlay into all participating runners where required. Seed and capture with the historical binary. Compare identical startup counts from historical to control, then control to candidate. Check table and index definitions, key/row counts, keyed values, exact defaults and files before probes, and allow only individually named startup effects with proof. Freeze order 04's exact empty reference and deletion-marker tables, ordering and suspension fields, audit fields, indexes and version markers in the reviewed comparator. Check every original column, row and file. Exercise negative controls for an unexpected table, changed original data or files, wrong default, populated new table or missing index and marker. Preserve the exact differences classified by the prior profiles.

In each PostgreSQL 16 and 18 job cover SQLite and that major for all five modes: auth off without tenancy, local with tenancy off and on, and legacy plugin login with tenancy off and on. Populate working and revoked credentials, disabled and suspended accounts or tenants, legacy and local links, manual roles, memberships and direct grants, owned/personal/shared/foreign workspaces and application data. Include settings, keys and installed plugin bytes. On ordinary boot and two restarts verify readiness and setup, actual existing and new password/v1 sign-ins, old cookie and PAT outcomes, and allowed and denied workspace reads and writes. Unactivated fixtures preserve the live auth default and browser generations even with staged v2 settings.

With fresh targets, interrupt each new migration before commit and after commit before the outer startup version acknowledgement. Retry each twice. Record the migration-owned marker, exact rollback, post-commit shape, outer marker and zero duplicate effects independently. Probe an unsupported opt-in while legacy remains usable. Restore the matched pre-upgrade database, config, keys and plugin files into an empty isolated target and repeat startup and access with the corresponding prior binary. Preserve both the failure and the repaired attempt. Any in-place downgrade or live rollout is outside this order.

### Hosted commands and evidence

Extend the read-only `SSO Account Lifecycle Validation` workflow with `04 / PostgreSQL 16` and `04 / PostgreSQL 18` after prerequisite clearance. Review the workflow definition, candidate checkout, path filters, toolchain, runner and evidence schema before authorization. Use the existing `main` PR filter or an approved exact-ref manual run. Keep serial Go commands inside each job and reuse the workflow's isolated fixtures. Depend on normal CI for broad backend coverage where the actual jobs match. Run the required SQL guard and conformance check once on the final approved inputs with PostgreSQL enabled. Persist sanitized JSONL, reports, both pins, workflow and checkout IDs, database versions, exit statuses and member hashes for failed attempts as well as passes. Check the test roots and cases, report checkpoints and hashes before accepting success.

From the repository root in approved hosted CI. The 04 profile prepares the isolated DSN, historical/control sources, editor overlay and private evidence directory. Add every new or changed input before collecting receipts.

```bash
set -euo pipefail
test -n "$KANDEV_TEST_POSTGRES_DSN"
test "$KANDEV_SSO_UPGRADE_ORDER" = "04"
test "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" = "d644dac4783aa387ff09727083d3bda8cbc083aa"
test -d "$KANDEV_SSO_UPGRADE_PRIOR_SOURCE"
test -f "$KANDEV_SSO_EDITOR_OVERLAY_FILE"
test -d "$SSO_EVIDENCE_DIR"
test -n "$KANDEV_SSO_UPGRADE_REPORT"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -race -count=1 -json \
  -run '^(TestSSORefresh|TestSSOUpgradeComparatorRejectsUnapprovedDifferences|TestSSOUpgradeManifestPinsHistoricalRevision)$' \
  ./internal/backendapp) > "$SSO_EVIDENCE_DIR/refresh-04.jsonl"
python3 .github/scripts/sso-test-results.py verify refresh --jsonl "$SSO_EVIDENCE_DIR/refresh-04.jsonl"
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -tags fts5 -overlay="$KANDEV_SSO_EDITOR_OVERLAY_FILE" \
  -timeout 120m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$SSO_EVIDENCE_DIR/upgrade-04.jsonl"
python3 .github/scripts/sso-test-results.py verify upgrade --order 04 \
  --jsonl "$SSO_EVIDENCE_DIR/upgrade-04.jsonl" --report "$KANDEV_SSO_UPGRADE_REPORT" \
  --prior "$KANDEV_SSO_UPGRADE_PRIOR_REVISION" --candidate "$(git rev-parse HEAD)"
python3 .github/scripts/sso_test_results_test.py -v > "$SSO_EVIDENCE_DIR/checker-negative-04.log" 2>&1
python3 .github/scripts/sso_editor_clock_overlay_test.py
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal)
(cd apps/backend && go test -p=1 -parallel=1 -trimpath -race -count=1 ./internal/persistence/storeconformance)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- Login, revocation and cleanup in `apps/backend/internal/auth/{service_sso_v2,service_sso_controls,service_credentials,service_users}.go`, `auth/httpapi/sso_controls.go` and the existing auth store schema and mutation helpers.
- Rules, provenance and deletion in `apps/backend/internal/orgunit/{sso_grants,sso_grants_schema,store}.go` and `apps/backend/internal/org/{service,store,controller}.go`.
- Live provider approval in `apps/backend/internal/backendapp/auth.go` and the existing host config, secret and dispatch paths listed in [binding-config-04](#binding-config-04).
- Credential and subscription enforcement in `apps/backend/internal/gateway/websocket/{access,client,dispatch_scope,hub}.go` and existing authorization consumers.
- Integration and strict matrix verification in `apps/backend/internal/backendapp/sso_refresh_test.go`, `sso_upgrade_order04_test.go`, the shared runner and comparison tests, and `testdata/team-sso/upgrade-04/manifest.json`. Extend the 04 workflow job and checker profiles and the required store conformance fixtures.

## Dependencies

[03-unit-sources](task-03-unit-sources.md) supplies the schema, use-time projections and pre-effect deletion guards. The writer and cleanup changes require that contract and the approved 01–03 refresh. Parent review and execution clearance are pending. Keep existing Results and statuses through Analysis. The plan gate remains blocked while inherited receipts are stale.

## Risks

An in-flight Finish can commit with obsolete authority if the ordering check and the grant/session transaction are separated. A same-slot secret rotation can leave the settings digest unchanged. Force both commit orders and inspect the persisted revision, old access and next protected operation. A tenant cleanup race can leave destructive side effects before the reference conflict. Exercise both winners and restart from durable deletion intent. A successful upgrade comparison can hide drift if allowed changes are broad. Require explicit schema and row expectations and negative controls.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md) and the source and test patterns above.

## Contributor input

Reviewed Clément Fiere's (@Fclem) closed, unmerged draft at `6937a1e9dedd2dd761d44384065a6b064a4b0773`. Reuse the selective reserved-callback barrier and cookie readback pattern from `sso_pins_test.go`, and the two-engine rollback checkpoints from `sso_repin_rollback_test.go`. The latter keeps the original approval when the approval transaction itself aborts. Apply that check before durable suspension. The separate post-suspension vault failure case keeps the new revision suspended. Use the established typed RPC, auth mutation and unit provenance already in main. Carry author credit for adapted tests or logic in any eventual contribution, preserve original authorship for verbatim commits, and link back to the draft and maintainer commitment. [Draft #5934](https://github.com/kdlbs/kandev/pull/5934), [Maintainer integration commitment](https://github.com/kdlbs/kandev/pull/5934#issuecomment-7750340277)

## Results

Hosted SSO run 51192408373 on candidate `7bca80075cb17c81ef70c3da11897b378095d79e` passed all nine jobs with checker/artifacts verified. Order 04 `befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b`; order 02 `3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9`. Archives: `~/.cache/kdev-control/runs/` (runs 51028755612, 51058026558, 51092662589, 51138604913, 51160635922).

Hosted prerequisite run 51311336230 attempt 1 tested `8807e94bbab0391dc2e753c43c7422db5d222fa7` against the approved order 05 plan. Appended 8 verified receipts. Pre-refresh Results JSON is retained verbatim at `~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/archive/task-04-refresh-results-before-refresh.json` (SHA-256 `6c61b16949016e84aa8c86137b314eeb5f99079db734d0fc0857d28c3e706588`) and in the matching file at #6084. Compact historical observations retain their full text in that archive.

Hosted run 51409243062 attempt 1 tested PR #6132 head `9011c43a4e0a5eece70318311c6e7de8c2179329`. The full prior Results are preserved at `~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/04-refresh-results-before.md` (SHA-256 `64ee055f798df74f45242ed3c3b8a4513c536b15e8af1a0636bcd7c3f29e7db7`). Some historical entries link to that archive for their original proof lists and hashes.


Full pre-run receipt objects and per-file hashes are preserved in `results-archive-51607485025.json` (SHA-256 `d13f5aa2ee4a561e0f3a1893c6f53ec94c1bbfa77b7affa28ffe19d9ffe227cd`). Every prior attempt remains in this inline history with its original verdict, evidence paths, revision and resolution.

```json
[{"id":"replace","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all replace cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"rollback","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all rollback cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"revoke","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all revoke cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"deadline","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all deadline cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"invalidation","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all invalidation cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all tenant-delete-fence-04 cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"binding-config-04","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Run 51028755612 order 04 PG16/PG18 (artifacts 17535739286/17537123005) passed all binding-config-04 cases on SQLite and PostgreSQL; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"upgrade-04","attempt":1,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"69b383e26247ad0038214c588a4e20e90bf928d2c3998315e6caba75b41a42ec","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/04-refresh-results-before.md"],"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","proof_kind":"hosted"},{"id":"replace","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Run 51058026558 order 04 PG16/PG18 (artifacts 17550918050/17550171306) passed all replace cases on SQLite and PostgreSQL, including literal complete-empty replacement; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"rollback","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Run 51058026558 order 04 PG16/PG18 (artifacts 17550918050/17550171306) passed all rollback cases on SQLite and PostgreSQL, including denied/incomplete and rollback order assertions; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"revoke","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"deadline","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"invalidation","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"binding-config-04","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"upgrade-04","attempt":2,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"ba9cd6d7d3324c5fc5c389421b192c27ea8ea25c7a66e5a53d2b8f19fbb3dfb5","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/04-refresh-results-before.md"],"verdict":"pass","proof_kind":"hosted"},{"id":"replace","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Run 51092662589 order 04 PG16/PG18 (artifacts 17565418349/17565147184) passed all replace cases on SQLite and PostgreSQL, including literal complete-empty replacement; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"rollback","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Run 51092662589 order 04 PG16/PG18 (artifacts 17565418349/17565147184) passed all rollback cases on SQLite and PostgreSQL, including denied/incomplete and rollback order assertions; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"revoke","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Run 51092662589 order 04 PG16/PG18 (artifacts 17565418349/17565147184) passed all revoke cases on SQLite and PostgreSQL, including stale cleanup generation guard and revocation checks; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"deadline","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"invalidation","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Run 51092662589 order 04 PG16/PG18 (artifacts 17565418349/17565147184) passed all invalidation cases on SQLite and PostgreSQL, including zero-ManagedUntil and commit-deadline rechecks; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"binding-config-04","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"upgrade-04","attempt":3,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"edfad2b534452e6a1dd158b184681e9acda8aef3fbf984f300bb1fe81d479fde","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/04-refresh-results-before.md"],"verdict":"pass","proof_kind":"hosted"},{"id":"replace","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"rollback","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"revoke","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Run 51138604913 order 04 PG16/PG18 (artifacts 17587265773/17586625669) passed all revoke cases on SQLite and PostgreSQL, including scoped revocation and ordered audit checks; each refresh-04.jsonl had 135 test passes and zero skips/failures; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"deadline","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"invalidation","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"binding-config-04","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/verified-run-summary.json","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-acceptance-15bbae3-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"upgrade-04","attempt":4,"revision":"15bbae3aa3fbe159c0de6984941efb5ba7662d30","digest":"359c3fa5e9bf67e6c252f436d0da9ac398ad4f879720646af31dfb45095f7a44","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/archive/04-refresh-results-before.md"],"verdict":"pass","proof_kind":"hosted"},{"id":"replace","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed replace on SQLite/PostgreSQL with stored audit deltas; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"rollback","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed rollback on SQLite/PostgreSQL with stored audit rollback invariants; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"revoke","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed revoke on SQLite/PostgreSQL including ordered audit checks; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"deadline","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed deadline on SQLite/PostgreSQL including owner-only fallback and queued workspace checks; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"invalidation","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed invalidation on SQLite/PostgreSQL; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed tenant-delete-fence-04 on SQLite/PostgreSQL; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"binding-config-04","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed binding-config-04 on SQLite/PostgreSQL; 135 passes/job; checker verified.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/refresh-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/refresh-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"upgrade-04","attempt":5,"revision":"ece7b1487bfc32cfd2fdb48cc07a1c63cd49ba69","digest":"308c21918e0e9eb13a558a92460aa1be968688ce94fb02e819a56773a8a6535f","observed":"Run 51160635922 order 04 PG16/PG18 passed ten cells each on sqlite:3.51.1 and postgres:16.16/18.7 against prior d644dac4 and control ce1d68a2; 11 passes/job; PG16 guards passed.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/upgrade-04.json","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-16/upgrade-04.jsonl","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/upgrade-04.json","/root/.cache/kdev-control/runs/team-sso-04-ownerfallback-ece7b14-20261222/artifacts/sso-account-lifecycle-04-postgres-18/upgrade-04.jsonl"],"verdict":"pass","proof_kind":"hosted"},{"id":"replace","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 replace passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"rollback","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 rollback passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"revoke","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 revoke passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"deadline","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 PG16/PG18 deadline selectors passed; 135/job. Standalone TestGatewayOwnerFallbackUsesCurrentOwnerAfterCommittedTransfer passed in Backend Tests shard 3/4 job 158119838951 artifact 17607682006 (run 51192408458).","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"invalidation","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 invalidation passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"tenant-delete-fence-04","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 tenant-delete-fence-04 passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"binding-config-04","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 binding-config-04 passed; 135/job.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"upgrade-04","attempt":6,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"befa3d5719c95a42522412f3b671450402a553ab45da499497c1c94472a1707b","observed":"Run 51192408373 order 04 upgrade-04 passed ten cells on sqlite:3.51.1/postgres:16.16/18.7; 11/job; PG16 guards passed.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"verdict":"pass","proof_kind":"hosted"},{"id":"replace","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact replace subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-replace.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"rollback","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact rollback subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-rollback.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"revoke","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact revoke subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-revoke.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"deadline","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact deadline subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-deadline.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"invalidation","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact invalidation subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-invalidation.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"tenant-delete-fence-04","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact tenant-delete-fence-04 subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-tenant-delete-fence-04.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"binding-config-04","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact binding-config-04 subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-binding-config-04.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"upgrade-04","attempt":7,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"9fa853ab31f1f4ba62446186c7d94a4616306a632ce4e9f1c89e5654ff913edf","proof_kind":"hosted","verdict":"pass","observed":"Both populated refresh upgrade matrices, strict comparator and manifest and PG16 persistence guards passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/04-upgrade-04.json"],"resolution":"Hosted prerequisite refresh 51311336230."},{"id":"replace","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact replace subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-replace.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"rollback","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact rollback subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-rollback.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"revoke","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact revoke subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-revoke.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"deadline","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact deadline subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-deadline.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"invalidation","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact invalidation subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-invalidation.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"tenant-delete-fence-04","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact tenant-delete-fence-04 subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-tenant-delete-fence-04.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"binding-config-04","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed the exact binding-config-04 subtests.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-binding-config-04.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"upgrade-04","attempt":8,"revision":"9011c43a4e0a5eece70318311c6e7de8c2179329","digest":"5beecd4c259c268008a16ef155383fa10dace7090cd62594735f9d256fca1b63","proof_kind":"hosted","verdict":"pass","observed":"Both populated refresh upgrade matrices, strict comparator and manifest and PG16 persistence guards passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-pr6132-9011c43.RpaxkAej/04-upgrade-04.json"],"resolution":"Exact-head hosted run 51409243062."},{"id":"replace","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Refresh replacement and stale-finish selectors passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"rollback","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Failure/rollback, lost-ack and fresh-attempt selectors passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"revoke","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Scoped revoke and disable/re-enable behavior passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"deadline","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Refresh deadline and managed-session cap selectors passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"invalidation","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Revision/generation invalidation and queue-admission fences passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"tenant-delete-fence-04","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Committed reference refusal and targeted tenant cleanup selectors passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"binding-config-04","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Live configuration approval and callback invalidation selectors passed on PostgreSQL 16/18.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"upgrade-04","attempt":9,"revision":"2fa6783a19bb5030ad2b17544837afc8cb75cf63","tested_revision":"395851b36f1aad89656dfd980de7ace8d8935ce2","digest":"0929c2fb72342a75b5303c26cc034c6195c4ef59bd2f73120ba812d98b8c9974","proof_kind":"hosted","verdict":"pass","observed":"Both populated refresh upgrade matrices and persistence guards passed.","evidence":["/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-05-pr6132-merged-2fa-51607485025/evidence-ledger.json":"64e47d2945b9320dfb344db770a1b776c011f3e294da002a972ca865b38b5562"},"resolution":"Hosted run 51607485025 on PR head 395851b36f1aad89656dfd980de7ace8d8935ce2; order input digest matches merged main 2fa6783a19bb5030ad2b17544837afc8cb75cf63."},{"id":"replace","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Refresh replacement and stale-finish selectors passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"rollback","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Failure/rollback, lost-ack and fresh-attempt selectors passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"revoke","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Scoped revoke and disable/re-enable behavior passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"deadline","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Refresh deadline and managed-session cap selectors passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"invalidation","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Revision/generation invalidation and queue-admission fences passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"tenant-delete-fence-04","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Committed reference refusal and targeted tenant cleanup selectors passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"binding-config-04","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Live configuration approval and callback invalidation selectors passed on PostgreSQL 16/18.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}},{"id":"upgrade-04","attempt":10,"revision":"245c6b1e876befd899f90ad88812773e3892fbb8","tested_revision":"245c6b1e876befd899f90ad88812773e3892fbb8","digest":"2075efb3482908518dff0723e0e3adfcd8d4f8cc5883a3ca7cfc1e2d2104fb4d","proof_kind":"hosted","verdict":"pass","observed":"Both populated refresh upgrade matrices and persistence guards passed.","resolution":"Prerequisite refresh on exact candidate 245c6b1e876befd899f90ad88812773e3892fbb8, run 51644449423 attempt 1. Earlier receipts retain their original inputs.","evidence":["/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-06-prereq-51644449423-aExA79/evidence-ledger.json":"b6658407a8e68cb6df21eaa79aac3ea26d046e9cd5b1b38ff286fdd2bd250afb"}}]
```
