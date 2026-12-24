---
id: "02-account-lifecycle"
specification_version: 1
title: "Enforce admission, linking and recovery"
status: done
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

Implement the host account lifecycle behind the legacy-default sign-in mode. Exercise admission, account linking, provisioning, organization role mapping and recovery with a seeded v2 fixture. The installed default continues to use the current password and v1 sign-in paths.

## In scope

- Persist one provider binding, revisions, browser attempts, identity links and the source of mapped organization administration. Store a durable legacy mode with the new schema.
- Wire canonical browser routes to the private verified-claims exchange from [order 01](task-01-verified-claims.md). Add operator-only draft policy and trust controls with inactive settings in legacy mode.
- Protect an independent local password path with serialized administration and offline recovery. Preserve startup, setup, credentials, sessions, provider discovery, settings, access and data on ordinary upgrade.

## Out of scope

Production activation and cutover, forced logout on upgrade, account enrollment or migration, first-admin SSO, password sign-in restrictions, and public adapter or webhook v2 work. Unit creation or membership writes from SSO, group-to-unit rules, grant reconciliation, snapshot expiry and revocation across credentials, new settings UI and provider or deployment qualification belong outside this order.

## Acceptance

- In the v2 fixture, a complete identity from the approved binding can sign in only to its configured scope. An existing account requires explicit proof of both identities. New accounts and concurrent callbacks resolve to one eligible member identity, with any mapped organization administration stored separately.
- A superseded or denied attempt leaves the browser's current credentials and account state intact. Provider, storage and commit failures allow a fresh attempt. Ordinary upgrade preserves the established sign-in and database behavior in all ten populated upgrade cases.
- An independent local password authority alone can administer SSO trust, policy and recovery. The last usable authority survives competing changes. Host-local recovery rotates a selected existing credential while setup stays closed.

## Implementation boundaries

### Mode, persistence and trust

- Use the existing auth writer for additive, versioned expansion. Add a singleton mode initialized once to `legacy`, binding/revision records, browser generations and expiring attempts, and `sso_links` with separate mapped authority and credential provenance. Prefer new tables or compatible nullable/defaulted columns. In a single transaction per expansion, serialize on the writer, validate table, index and constraint shape, record the version and commit. Retry after pre-commit rollback or lost acknowledgement with one version, one default mode row and no duplicate records. Leave legacy identities, cookie namespaces, auth configuration and session validity intact. Treat unversioned legacy sessions as generation zero.
- Restrict v2 sign-in and role projection to a test-owned seeded active mode. The production binary accepts normal legacy mode and refuses to serve an activated database before a supported cutover exists. Unknown, unreadable or unexpectedly missing mode after expansion fails closed for login selection. A staged draft or unavailable adapter in a confirmed legacy installation leaves readiness and v1 access intact. The schema version, plugin install, startup, settings writes and runtime flags confer no activation authority.
- Before v2 discovery, start and callback commit, require completed local setup, `ModeEnabled`, one approved native auth-contract-2 binding, canonical HTTPS origin, pinned issuer and authorization endpoint, client ID, group claim, secret reference and fixed scope. Scope is an active organization with Organizations on and explicit single-instance scope with Organizations off. Changing tenant, issuer or client requires a new binding after retirement. Auth or tenancy changes invalidate attempt eligibility. The host resolves configuration with current approval, actual loaded digest and runtime generation as in `plugins.Service.StartSSOV2` and `FinishSSOV2`. Keep the approved revision snapshot and recheck it on both sides of each RPC and under the write guard at commit. Use a short-lived dispatch/approval fence for the commit and release it before response delivery. Keep SQL locks out of adapter I/O.
- Consume only the order 01 typed result. Require its exact issuer and opaque subject, verified email and complete bounded group envelope. Retain the existing 256-entry, 256-byte ID and 128 KiB response bounds, exact group comparisons and complete-empty semantics. In legacy mode keep `ssoProvidersForBoot` and `pluginSSOBridge` on the current v1 behavior. In the seeded v2 mode, discovery offers only approved host routes and every legacy login directive is consumed and denied. Continue stripping plugin `Set-Cookie`. Exercise unsupported contract, inactive adapter and changed loaded revision without a public assertion path.

### Canonical attempts and account writes

- Expose host `GET /api/v1/sso/:binding/start` for anonymous sign-in, `POST /api/v1/sso/:binding/connect` for an authenticated member on the same origin with fresh password proof, and `GET /api/v1/sso/:binding/callback` for the provider's return. Compare the effective HTTPS scheme, host and port to the configured origin using the trusted-proxy boundary. Keep the general same-host CORS behavior out of this decision. Start requires same-origin browser navigation evidence. A valid provider redirect can cross origins and must present the bound browser secret and state at the canonical callback. Connect and policy edits require same-origin CSRF checks. Allow fixed local destinations only. Reject ambiguous code, state, origin or cookie input before effects.
- Establish stable browser ownership before creating an attempt. Persist a state digest, separate browser-secret digest, intent, binding and approval revision, nonce, expiry, generation and predecessor session/user or anonymous marker. Use the existing five-minute exchange window or an earlier expiry. Bound outstanding attempts and expire old records without evicting valid predecessors for unrelated browsers. A newer accepted start supersedes the older attempt for that browser. A wrong-origin or wrong-browser request changes neither cookies nor the valid attempt. Compare and claim once before Finish. At commit compare intent, deadline, generation, current predecessor and credential proof again. Retain the generation across session deletion. Serialize same-browser password login, logout, connect and SSO credential issuance in the seeded mode. Use generation-specific credentials in the canonical instance namespace and resolve only the current generation, including when a committed response reaches the browser out of order.
- Validate one or more admission constraints. AND configured classes, OR their values, compare the normalized email's exact domain and compare groups by exact ID. An admin group by itself cannot admit a user. A domain-only policy with verified complete empty groups yields a member. Recheck user eligibility and bound tenant at commit, including suspended, disabled, absent and foreign cases. Match existing v2 links by `(binding, issuer, subject)` before consulting email. Keep `(binding, user)` unique as well. A known eligible subject retains its user ID even if its verified email changes. Keep stored email and legacy identity rows intact.
- For an unknown subject, deny a normalized collision in any scope. Only connect may link the current eligible local member by matching verified email with the same active tenant, current cookie session and fresh local password proof. Exclude guests, manually privileged users, instance operators, recovery accounts and users with a conflicting link. Connect commits the link alone and retains the local session. Mapped authority requires a fresh admitted sign-in. An unmatched eligible subject provisions a scoped active member, v2 link, session and redacted audit in one host transaction. Provisioning never creates a local password. The SSO callback makes zero unit writes. The new user's first private workspace follows the existing `CreateWorkspace` and `PersonalUnitID` path with the tenant and owner from the authenticated identity. Deny ordinary password reset for a v2-only account and deny conflicting manual promotion while a link is live.
- Under a consistent lock order recheck binding, browser, user/tenant and link eligibility using the same writer. Use SQLite immediate writer admission and PostgreSQL transaction-scoped locks and unique constraints. Roll back provision/link/session and success audit together on failure. A competing insert losing uniqueness requires fresh sign-in and current eligibility resolution. A failed, canceled, obsolete or replayed attempt emits no session or clearing cookie, and may record only consumption and a separate redacted denial event. Emit the host-only Secure, HttpOnly, SameSite=Lax cookie after a successful committed sign-in. Keep callback responses non-cacheable with no referrer and fixed recovery destinations. Use generic 400 invalid attempt, 403 denial and 503 retry outcomes, including the seeded storage-unavailable path. Record public outcomes without account enumeration or provider text. Keep callback query strings, proof material, raw credentials and claims out of logs and evidence.

### Authority and recovery

- Derive the SSO control predicate from stored user status, a usable local password, live link absence, local-password session provenance and fresh proof for sensitive mutations. Require a persisted manual admin with Organizations off or persisted `IsOperator` with an active home tenant with Organizations on. Retained inert identity rows do not create a live link. Sessions without established password provenance must authenticate again for these new controls. PAT, synthetic, legacy SSO, projected admin and linked-account password credentials cannot qualify. Keep the regular password path available independently of provider state.
- Apply the predicate at the service mutation boundary and for sensitive reads. Cover binding read, approval/digest replacement, native install/update/config and approval changes that affect the binding, admission/role policy, auth/tenancy boundary settings and recovery. Recheck after a stale save or authority change. Exercise both reachable HTTP and socket entry points and verify unavailable operations are absent. Cover indirect authority mutation through user creation or promotion, role/status edits, resets, invitations and tenant suspension or deletion where applicable. In legacy mode limit new controls to inert preparation. Existing non-SSO settings and management behavior remains available.
- Preserve the stored manual member role. Project a mapped admin only for allowed same-scope organization operations in the seeded mode. Keep `IsOperator` false and exclude the projection from independent local authority counts, trust management, protected configuration and ownership, and authorization to reach workspaces. Reuse workspace authorization and compare personal, unrelated, foreign and manual-grant controls. Full managed snapshot reconciliation, expiry and cross-credential revocation remain in [order 04](task-04-refresh.md).
- With an approved binding, require a usable local recovery path in the bound scope and an independent instance authority when Organizations is on. Serialize operations that can remove either last authority, including disable, delete, demote, link, reset and tenant changes, with the same predicate and writer guard. Prove the survivor can sign in with the IdP unavailable. Offline recovery uses the existing backend ownership boundary, the database fence below, an immutable account ID and private interactive input. Refuse recovery if either target identity or exclusive access is uncertain. Reject missing, ambiguous, disabled, foreign, linked or non-local targets. Rotate only the selected pre-existing password, revoke only that target's affected sessions and tokens and commit redacted audit together. Preserve roles, setup, other credentials and provider state. A failed reset leaves the old password path usable. There is no remote reset override.

### Offline PostgreSQL recovery

Use an explicit DBA maintenance window for the selected database and one direct PostgreSQL connection for the host-local command. The enforced application-writer boundary is the PostgreSQL primary and database OID. It covers separate Kandev homes, separate login roles and older binaries. Keep the existing host ownership and writer checks for SQLite.

1. Gracefully stop Kandev writers. Before closing admission, open the direct recovery connection to the configured primary. Confirm the trusted endpoint, `pg_is_in_recovery() = false`, the cluster identifier from `pg_control_system()`, database name and OID, and the initialized Kandev schema. Verify the same target from a DBA connection to a different database on that primary. Keep the original backend PID through the operation. Refuse pooled or reconnecting connections, primary changes and wrong, uninitialized or ambiguous targets. Read the new password privately before beginning the write transaction.
2. The DBA explicitly records the original `datallowconn` value and commits `ALTER DATABASE <target> WITH ALLOW_CONNECTIONS false` from the other database. PostgreSQL then refuses new client sessions to that database, including privileged clients. Existing sessions can finish and disconnect. The operator waits for them to exit or aborts the maintenance attempt. This command never closes other sessions. Ordinary Kandev startup uses its existing credentials and settings with no catalog privileges or admission changes. The DBA-side gate requires a database owner or superuser. The separate recovery credential needs visibility of all backend activity, access to the target auth tables and permission to lock the catalog row. Qualify this with a PostgreSQL superuser confined to the maintenance window. An ordinary database owner alone cannot take that row lock. Keep these privileges out of the application's configured login. [Database admission](https://www.postgresql.org/docs/18/sql-alterdatabase.html), [row-lock permissions](https://www.postgresql.org/docs/18/sql-select.html).
3. Begin a bounded write transaction on the same recovery connection. Select the target OID's row in `pg_catalog.pg_database` `FOR UPDATE NOWAIT`, recheck name and `datallowconn = false`, and hold the row lock until commit or rollback. The lock prevents a concurrent `ALTER DATABASE` from reopening the gate during the credential write. First inspect globally visible `pg_locks` for any other holder of the shared database object lock (`locktype = 'object'`, `database = 0`, `classid = 'pg_catalog.pg_database'::regclass`, `objid = target OID`, `objsubid = 0`). PostgreSQL holds this startup lock across the admission check until backend activity is registered. Then clear the statistics snapshot and read fresh `pg_stat_activity` for the same OID, before any credential mutations. Refuse active or idle peers and prepared transactions for the target. Reading the locks first covers a connection that passed admission before the DBA closed the gate and has yet to register. Treat limited visibility, a conflicting lock, or an unreadable catalog as refusal. [PostgreSQL 16 startup](https://github.com/postgres/postgres/blob/REL_16_STABLE/src/backend/utils/init/postinit.c), [PostgreSQL 18 startup](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/utils/init/postinit.c), [lock visibility](https://www.postgresql.org/docs/18/view-pg-locks.html), [activity snapshots](https://www.postgresql.org/docs/18/monitoring-stats.html), [prepared transactions](https://www.postgresql.org/docs/18/view-pg-prepared-xacts.html).
4. Require the DBA to exclude application background writers that bypass ordinary client admission. Refuse an enabled logical subscription for the target or any deployment where that exclusion cannot be established. In the same transaction, take `ACCESS EXCLUSIVE NOWAIT` locks in fixed order on the recovery read/write relations, including users, orgs, persisted authority settings, the SSO mode and links, identities, sessions, tokens, their grant dependencies and success audit. This also fences the recovery's data from server-side writers that bypass client admission. Recheck completed setup, authority eligibility and the exact credential, then rotate, revoke and audit atomically. Keep lock, statement and idle-in-transaction waits bounded. Permissions, catalog or table lock failures roll back before credential mutation. [LOCK TABLE](https://www.postgresql.org/docs/18/sql-lock.html).
5. On rollback or process loss, PostgreSQL releases the transaction locks and rolls back uncommitted changes when it closes the session. The separately committed admission gate stays closed. The DBA verifies the transaction ended and the outcome before restoring the recorded admission setting from the control database. If commit acknowledgement was lost, keep Kandev stopped. Reenter the maintenance window with a new pinned connection and re-close and re-prove the fence before inspecting the audit operation ID and credential revision. Avoid automatic reset retry or reopen. Successful recovery closes the recovery connection and the DBA explicitly restores admission before the normal startup and login check. The same procedure covers interruption before mutation and after the write but before commit.

Support this path only where the DBA can prove these prerequisites. A managed service that withholds the catalog lock or activity visibility gets a read-only refusal from the offline command. Its usual startup, password login and policies use the ordinary role. This is a recovery prerequisite, independent of SSO activation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/sso-test-results.py",
    ".github/scripts/sso_test_results_test.py",
    ".github/scripts/sso_editor_clock_overlay.py",
    ".github/scripts/sso_editor_clock_overlay_test.py",
    ".github/workflows/sso-account-lifecycle-validation.yml",
    "apps/backend/go.mod",
    "apps/backend/internal/auth/service.go",
    "apps/backend/internal/auth/service_sso.go",
    "apps/backend/internal/auth/service_sso_test.go",
    "apps/backend/internal/auth/service_credentials.go",
    "apps/backend/internal/auth/service_users.go",
    "apps/backend/internal/auth/service_users_tenancy_test.go",
    "apps/backend/internal/auth/service_sso_link_authority_test.go",
    "apps/backend/internal/auth/service_invites.go",
    "apps/backend/internal/auth/service_test.go",
    "apps/backend/internal/auth/service_sso_controls.go",
    "apps/backend/internal/auth/service_sso_controls_test.go",
    "apps/backend/internal/auth/service_sso_authority.go",
    "apps/backend/internal/auth/service_sso_authority_mutation_test.go",
    "apps/backend/internal/auth/service_sso_database_lifecycle_test.go",
    "apps/backend/internal/auth/service_sso_login_generation_test.go",
    "apps/backend/internal/auth/service_sso_policy_recovery_test.go",
    "apps/backend/internal/auth/service_sso_mode_test.go",
    "apps/backend/internal/auth/service_sso_v2.go",
    "apps/backend/internal/auth/service_sso_v2_test.go",
    "apps/backend/internal/auth/offline_recovery.go",
    "apps/backend/internal/auth/service_sso_recovery_test.go",
    "apps/backend/internal/auth/authn/identity.go",
    "apps/backend/internal/auth/httpapi/handlers.go",
    "apps/backend/internal/auth/httpapi/sso_browser_test.go",
    "apps/backend/internal/auth/httpapi/handlers_admin.go",
    "apps/backend/internal/auth/httpapi/cookie.go",
    "apps/backend/internal/auth/httpapi/sso.go",
    "apps/backend/internal/auth/httpapi/sso_controls.go",
    "apps/backend/internal/auth/httpapi/sso_origin_test.go",
    "apps/backend/internal/auth/httpapi/sso_control_test.go",
    "apps/backend/internal/auth/httpmw/middleware.go",
    "apps/backend/internal/auth/httpmw/middleware_test.go",
    "apps/backend/internal/auth/httpmw/public_sso_test.go",
    "apps/backend/internal/auth/httpmw/sso_origin.go",
    "apps/backend/internal/auth/httpmw/sso_origin_test.go",
    "apps/backend/internal/auth/store/account_mutation.go",
    "apps/backend/internal/auth/store/mutation.go",
    "apps/backend/internal/auth/store/session_tx.go",
    "apps/backend/internal/auth/store/sso_attempts.go",
    "apps/backend/internal/auth/store/sso_bindings.go",
    "apps/backend/internal/auth/store/sso_bindings_test.go",
    "apps/backend/internal/auth/store/sso_links.go",
    "apps/backend/internal/auth/store/sso_mode.go",
    "apps/backend/internal/auth/store/sso_models.go",
    "apps/backend/internal/auth/store/sso_schema.go",
    "apps/backend/internal/auth/store/sso_schema_test.go",
    "apps/backend/internal/auth/store/models.go",
    "apps/backend/internal/auth/store/schema.go",
    "apps/backend/internal/auth/store/store.go",
    "apps/backend/internal/authz/resolve.go",
    "apps/backend/internal/authz/gin.go",
    "apps/backend/internal/authz/resolve_test.go",
    "apps/backend/internal/backendapp/auth.go",
    "apps/backend/internal/backendapp/auth_test.go",
    "apps/backend/internal/backendapp/auth_plugin_bridge_test.go",
    "apps/backend/internal/backendapp/sso_account_lifecycle_test.go",
    "apps/backend/internal/backendapp/sso_plugin_adapter_test.go",
    "apps/backend/internal/backendapp/sso_test_database_test.go",
    "apps/backend/internal/backendapp/boot_state.go",
    "apps/backend/internal/backendapp/boot_state_sso_test.go",
    "apps/backend/internal/backendapp/boot_state_sso_active_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/helpers_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/ownershiplock/targets.go",
    "apps/backend/internal/backendapp/ownershiplock/lock.go",
    "apps/backend/internal/backendapp/persistence_middleware.go",
    "apps/backend/internal/backendapp/settings_domain_operations.go",
    "apps/backend/internal/backendapp/sso_upgrade_cells_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
    "apps/backend/internal/backendapp/usage_history_toggle_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_harness_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_prior_runner_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_precommit_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_snapshot_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_seed_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_access_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_legacy_test.go",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/manifest.json",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-sqlite.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-01/prior-postgres.sql",
    "apps/backend/internal/backendapp/testdata/team-sso/upgrade-02/manifest.json",
    "apps/backend/internal/backendapp/storage.go",
    "apps/backend/internal/backendapp/trustedproxies.go",
    "apps/backend/internal/db/postgres.go",
    "apps/backend/internal/org/controller.go",
    "apps/backend/internal/org/service.go",
    "apps/backend/internal/org/store.go",
    "apps/backend/internal/orgunit/store.go",
    "apps/backend/internal/orgunit/service.go",
    "apps/backend/internal/task/handlers/workspace_handlers.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_unit_placement.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/store/sqlite_tenancy.go",
    "apps/backend/internal/user/store/sso_accounts.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/plugins/auth_login.go",
    "apps/backend/internal/plugins/auth_login_test.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/handlers_management_auth_test.go",
    "apps/backend/internal/plugins/handlers_webhook_auth_test.go",
    "apps/backend/internal/plugins/marketplace_handlers.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/sso.go",
    "apps/backend/internal/plugins/sso_v2_approval_test.go",
    "apps/backend/internal/plugins/themes_handlers.go",
    "apps/backend/internal/runtimeflags/handlers.go",
    "apps/backend/internal/runtimeflags/config.go",
    "apps/backend/internal/runtimeflags/service.go",
    "apps/backend/internal/runtimeflags/handlers_test.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/backend/internal/settingscatalog/catalog.go",
    "apps/backend/internal/settingscatalog/catalog_test.go",
    "apps/backend/internal/launcher/launcher.go",
    "apps/backend/internal/launcher/maintenance_database.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_run.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go",
    "apps/backend/internal/launcher/maintenance_auth_recovery_postgres_helpers_test.go",
    "apps/backend/cmd/kandev/main.go",
    "apps/backend/cmd/plugin-fixture/plugin.go",
    "apps/backend/cmd/plugin-fixture/auth_v2.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto"
  ],
  "scenarios": [
    {
      "id": "identity",
      "ac": [
        "AC-AUTH-SSO-002.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "isolated v2 fixture with two tenants, local and legacy links, eligible and ineligible users, complete claims and scoped manual grants",
      "action": "sign in, test domain and group rules, exercise email collision, connect with both proofs, race first provision, try disabled and cross-tenant targets, then create the new account's first private workspace via the existing endpoint",
      "expected": "one scoped account and link, connect retains the session, mapped admin is confined to organization operations, the callback writes no unit rows, and first workspace creation uses the account's own private unit and tenant",
      "check": "apps/backend/internal/backendapp/sso_account_lifecycle_test.go#TestSSOAccountLifecycle; apps/backend/internal/auth/service_sso_v2_test.go#TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": [
        "AC-AUTH-SSO-002.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "real TLS handler fixture, two tabs with a shared cookie jar and a separate browser, controlled Finish and commit boundaries",
      "action": "try wrong origin and browser, replay, replace or expire an attempt, race login and logout with Finish and delivery, and inject storage or commit failure",
      "expected": "only the current eligible attempt can commit or issue a valid new session, existing cookie and account state remain usable after denial, and a fresh attempt recovers",
      "check": "apps/backend/internal/auth/httpapi/sso_browser_test.go#TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership; apps/backend/internal/auth/httpapi/sso_browser_test.go#TestSSOBrowserCallbackDeliveryUsesNewestGeneration; apps/backend/internal/auth/httpmw/sso_origin_test.go#TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": [
        "AC-AUTH-SSO-002.2"
      ],
      "owner": "02-account-lifecycle",
      "setup": "independent local password authorities, unrelated credentials and disconnected IdP, plus a disposable PostgreSQL primary with a separate DBA database and a pinned old backend using the target through a different home",
      "action": "race authority changes, try offline reset with another backend or in-flight connection, close admission and race a late client and reopen, interrupt the recovery transaction, then reset the eligible immutable ID",
      "expected": "a usable independent authority survives. A competing writer or missing gate proof causes refusal without credential mutation. PostgreSQL excludes late clients while recovery holds the gate. Explicit recovery rotates and revokes credentials only for the chosen account",
      "check": "apps/backend/internal/auth/service_sso_recovery_test.go#TestOfflineRecoveryRotatesOnlySelectedLocalAuthority; apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go#TestOfflineRecoveryPostgresFence",
      "surfaces": []
    },
    {
      "id": "legacy",
      "ac": [
        "AC-AUTH-SSO-001.1"
      ],
      "owner": "02-account-lifecycle",
      "setup": "isolated active-mode fixture with v1, unapproved and approved v2 adapters and a real private RPC",
      "action": "check discovery and directive handling, declare missing RPC or incomplete groups, revoke approval or replace loaded revision during the flow, then retry with a fresh approved attempt",
      "expected": "only the fresh approved v2 flow succeeds and all rejected paths preserve credentials and access",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract; apps/backend/internal/backendapp/boot_state_sso_active_test.go#TestSSOProvidersForBootUsesSeededHostBinding; apps/backend/internal/backendapp/auth_test.go#TestProductionSSOModeAcceptsLegacyAndRefusesActive",
      "surfaces": []
    },
    {
      "id": "operator",
      "ac": [
        "AC-AUTH-SSO-002.3"
      ],
      "owner": "02-account-lifecycle",
      "setup": "Organizations off and on, an eligible local tenant admin, a separate verified local operator, linked mapped admin and multiple credential kinds",
      "action": "deny direct connect while the local account is privileged, demote through ordinary account management, connect with fresh password proof, and verify a later mapped-admin sign-in preserves account ID, tenant, workspace ownership and history while the independent operator still signs in locally without the IdP; then exercise protected controls and authority changes",
      "expected": "only the eligible independent password authority can administer SSO, with a current proof for mutations. Linking preserves existing account and workspace history, and denied calls disclose no secrets or commit changes",
      "check": "apps/backend/internal/auth/service_sso_link_authority_test.go#TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority; apps/backend/internal/auth/service_sso_controls_test.go#TestSSOControlMutationRequiresFreshLocalPasswordSession",
      "surfaces": []
    },
    {
      "id": "intermediate",
      "ac": [
        "AC-AUTH-SSO-006.3"
      ],
      "owner": "02-account-lifecycle",
      "setup": "production-equivalent legacy-default wiring with populated v1 state, live sessions, PAT and manual grants",
      "action": "restart, stage policy, install a v2 declaration, and exercise v2 routes, production activation attempts and v1 sign-in",
      "expected": "mode remains legacy, startup, sessions and v1 discovery/login work, and the staged binding issues no v2 credential or authority",
      "check": "apps/backend/internal/auth/service_sso_mode_test.go#TestServiceLoadsDurableSSOMode; apps/backend/internal/backendapp/boot_state_sso_test.go#TestSSOProvidersForBootGuards; apps/backend/internal/plugins/sso_test.go#TestSSOProvidersPreservesLegacyPublicDefault",
      "surfaces": []
    },
    {
      "id": "upgrade-02",
      "ac": [
        "AC-AUTH-SSO-006.5"
      ],
      "owner": "02-account-lifecycle",
      "setup": "ten independently populated SQLite and PostgreSQL targets seeded by the historical prior pinned in each order manifest, plus an unmodified 4eb25bceff1b control build with synthetic configuration and credentials",
      "action": "upgrade normally, restart twice, interrupt the order 02 expansion before commit and after commit before acknowledgement on separate copies, retry each twice and restore matched prior snapshots",
      "expected": "all ten cases preserve every original row and column while allowing only the exact classified #5943, #5953, #5978 and #5983 control schema additions and the SSO expansion; exact added tables, defaults, contents, sessions and legacy sign-in are asserted without skips",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (order 02 selection)",
      "surfaces": []
    }
  ]
}
```

## Verification

The populated historical seed verifies that `task_session_background_work` starts with zero rows, then inserts one explicit row using only columns from each historical schema. The unmodified base control must add `command` as non-null text with an empty-string default, backfill that old row to `''`, and preserve every original row value on SQLite and PostgreSQL.

Run the tests through the normal host routes and read back durable effects through an independent connection. Use a locally trusted TLS server and a synthetic adapter through the private RPC for the v2 fixture. Seed mode and binding from tests only. Use disposable SQLite files and `testutil.OpenIsolatedPostgres` for lifecycle cases. Run both engines with deterministic clocks, barriers and faults at the real boundary. Keep revised and new test files in the input list before collecting evidence. Observe the existing [TDD test-value gate](../../../.agents/skills/tdd/SKILL.md#test-value-gate).

The highest-risk case is a Finish response captured before a local sign-in and logout that arrives after the browser is anonymous again. Pause Finish before commit and verify zero link or session writes after ownership changes. In a separate test, hold delivery of an earlier committed response, deliver a newer credential outcome first and verify effective cookie readback still follows the newer outcome. Prove the generation advances even with no session row and a fresh sign-in succeeds. Use the same setup without a competing action as the positive control. A second risk is a mapped admin satisfying a raw admin check and removing the final recovery path. Exercise an ordinary allowed org action, then the same identity against every protected mutation, with the genuine operator as the positive control.

- **identity · AC-AUTH-SSO-002.1** — Test domain-only complete-empty, domain near-match, both constraints, and admitted admin versus admin-only denial. For known and unknown subjects compare normalized email collisions including foreign tenants. Exercise connect with wrong email, stale password proof, guest/admin/operator/recovery targets, SSO-only and conflicting links. Re-read users, links, passwords, sessions, roles, ownership and grant rows after each path. Race two callbacks with one subject and use a fresh attempt after the loser. In `identity/first-private-workspace`, seed two tenants and prove unit and membership digests match before and immediately after successful provisioning. Using the new session, call `POST /api/v1/workspaces` for the account's first workspace with a foreign owner in the request. Read back the workspace owner and tenant and the personal unit's owner, tenant, kind and root. Verify creation used the new account's identity, the unit came from the workspace request, and another member and the foreign tenant cannot read the workspace. Other users' manual unit and workspace grants remain usable.
- **ownership · AC-AUTH-SSO-002.1** — Test mismatched HTTPS authority and untrusted forwarding, cross-site Start followed by the still-valid callback, invalid callback pairs, one reservation, two tabs and another browser, expiry, replay, restart, password-login/logout ordering and a late connect after session replacement. Inject adapter and storage failures before and during commit, including success audit. Assert HTTP status, safe redirect, cookie attributes and absence on failure, before/after session and link state, and fresh retry. Check the 503 result when the seeded app is still unready and when a required store or credential read fails.
- **legacy · AC-AUTH-SSO-001.1** — In the v2 fixture, test v1, an unapproved v2 adapter, missing RPC, absent or incomplete groups, adapter outage and stale approval or loaded revision during Finish and before commit. No fallback login, forwarded directive or plugin cookie. The approved fresh adapter is the positive control. Verify provider list and boot projection agree.
- **operator · AC-AUTH-SSO-002.3** — Prove configured active scope, local-password provenance and commit-time authority with identical eligible-user PAT and password cases, mapped SSO and linked local credentials, and tenant admin without `IsOperator`. Test auth off and both tenancy settings. Check server-side denial or absence for each direct and indirect control, stale edits, flags, wrong origin and available socket actions. Verify no configuration or role changes and no secret in responses. A permitted read exposes redacted policy only.
- **recovery · AC-AUTH-SSO-002.2** — Race losing two authorities across connections, including tenant status and the affected user-management boundaries. Assert the surviving local login while IdP is unavailable. Try missing, disabled, foreign, mapped and linked targets, wrong database and failure after password update. Verify old/new login, target/unrelated PAT and cookie outcomes, unchanged setup and one redacted recovery event on successful reset. Use a disposable PostgreSQL database, control connection and pinned prior #5950 writer for the following checks.
  - `other-home` — Start the old backend in a different home against the exact target and prove its ordinary role can write. Commit the gate while it is still connected. The recovery command refuses with both a no-write digest and the old password and credentials still valid after reopening. The live backend is left alone. Exercise the missing maintenance privilege case with an ordinary database owner.
  - `startup-in-flight` — Start a client before gate closure and hold it in PostgreSQL initialization until after recovery preflight. Use the startup object lock and an isolated blocking lock on `pg_db_role_setting` to prove it passed admission but is still absent from the target activity snapshot. The recovery command refuses before writing. Release the barrier, drain the client and repeat the exclusive proof.
  - `late-writer` — After preflight in the admitted recovery transaction, try a fresh direct connection as the old backend's role and a privileged login. Both receive database admission refusal. A DBA attempting to reopen from the other database times out on the catalog row lock. An unrelated database stays connectable.
  - `interruption` — Interrupt the command after password update and before commit. Check rollback and lock release and prove the admission gate remains closed until the DBA restores it. Retain the old password, sessions, tokens and audit. Verify unknown commit acknowledgement resolves by the durable operation ID in a freshly proven maintenance window.
  - `exclusive-commit` — Run the complete maintenance path with the IdP unavailable, restore admission explicitly and start the application with its original ordinary role. Confirm the new password works, the old one fails, only the target's credentials changed or were revoked, and recovery committed one audit record. Missing status visibility or exclusive locks, an open gate and a wrong target are all no-mutation refusals.
- **intermediate · AC-AUTH-SSO-006.3** — With legacy sessions and plugin sign-in working at baseline, stage a draft and exercise restarts, unsupported activation inputs and default routes. Record mode, readiness, discovery, legacy login, existing cookie and PAT access, protected settings and manual grant digests. On disposable targets, verify that production rejects an activated marker and fails closed on a missing or unknown installed mode. Compare local and auth-off startup through the upgrade matrix.
- **upgrade-02 · AC-AUTH-SSO-006.5** — Extend the existing populated harness and [compatibility release gate](plan.md#compatibility-release-gate). For fresh delivery evidence, pin order 02 to its historical #5950 source `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`; preserve order 01’s independent #5931 source `a56c3eea74571fd69b15190db39f349849bee6da`. Build the separate unmodified base control from `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f` and compare every populated historical fixture through it before comparing the candidate. Keep both historical manifests distinct. The control explicitly permits `task_session_launch_environments` (#5943), the three `tasks.agent_project_*` columns, the exact seven #5953 project tables, `task_session_background_work.command` (#5978) and `user_repository_recent_use` (#5983). The two additional historical tables and seven new project tables must be empty. Existing task rows must retain every original value; the new task values are NULL, empty string and empty string. Compare all other schema, indexes, data and files strictly. Seed and capture snapshots with the pinned prior executable, then probe with the candidate. Keep the order 01 selection and its pins available for rechecks. Use test-only overlays for prior runners. Before applying the deterministic editor-default timestamp overlay, hash the original `apps/backend/internal/editors/store/sqlite.go` from the candidate, historical and control sources and refuse the comparison unless all three byte sequences match. Capture config, keys and plugin bytes with each database. Cover `sqlite` and `postgres` crossed with `auth-off/no-tenancy`, `local/tenancy-off`, `local/tenancy-on`, `legacy-plugin/tenancy-off` and `legacy-plugin/tenancy-on`. Include disabled users, suspended and foreign tenants, personal/shared workspace access, working and revoked credentials and unchanged legacy identity links. Compare keyed table and file digests before mutating probes. Record readiness, setup and settings, new and existing password and v1 sign-ins, cookie and PAT outcomes, and allowed and denied workspace reads and writes. Compare the historical fixture through the unmodified base control using strict original-column and row comparisons. Assert the exact table set and control column/index delta, defaults and empty added-table contents; then compare the candidate with that control, allowing only the named SSO tables and session columns. Assert the version markers directly. Include negative controls proving historical data drift, wrong defaults and unexpected schema fail. Exercise each side of the **new** migration commit with a fresh target and two retries. Require proof of the order 02 migration marker and distinguish it from the outer startup version acknowledgement. Restore matched backups to empty disposable targets and probe them with the prior build. Apply the deterministic editor-default timestamp source overlay to the candidate, historical and base-control binaries; preserve strict comparison of all original rows and values. Record revisions, engine versions, checkpoints and allowed probe changes. Missing cases, skips, unexplained differences or missing proof block shipping.

All scenarios observe the host boundary. There is no rendered UI change in this order. The plan's desktop and phone sign-in, connection and recovery flows remain assigned to 05 and 07.

Run from repository root after implementation. Supply a disposable PostgreSQL server with a keyword DSN for `KANDEV_TEST_POSTGRES_DSN` and permission to create temporary databases. The test selector `KANDEV_SSO_UPGRADE_ORDER=02` is for the compatibility harness only.

```bash
set -euo pipefail
test -n "$(printenv KANDEV_TEST_POSTGRES_DSN)"
mkdir -p "$HOME/.cache/kdev-control/runs"
sso02_run=$(mktemp -d "$HOME/.cache/kdev-control/runs/team-sso-02.XXXXXX")
sso02_prior="$sso02_run/order-02-prior-source"
sso02_prior_binary="$sso02_run/prior-binary"
sso02_recovery_prior="$sso02_run/recovery-prior-source"
sso02_recovery_binary="$sso02_run/recovery-prior-binary/prior-backendapp.test"
export GOMAXPROCS=1
unset KANDEV_SSO_UPGRADE_PRIOR_REVISION
mkdir -p "$sso02_prior" "$sso02_recovery_prior" "$(dirname "$sso02_recovery_binary")"
git archive --output="$sso02_run/order-02-prior-source.tar" 5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 apps/backend pluginsdk
tar -xf "$sso02_run/order-02-prior-source.tar" -C "$sso02_prior"
git archive --output="$sso02_run/recovery-prior-source.tar" 5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 apps/backend pluginsdk
tar -xf "$sso02_run/recovery-prior-source.tar" -C "$sso02_recovery_prior"
python3 .github/scripts/sso_editor_clock_overlay.py \
  --source apps/backend/internal/editors/store/sqlite.go \
  --output-dir "$sso02_run/editor-clock-overlay"
export KANDEV_SSO_EDITOR_OVERLAY_SOURCE="$sso02_run/editor-clock-overlay/editors-store-fixed-time.go"

(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 \
  ./internal/auth/... ./internal/authz ./internal/plugins ./internal/org ./internal/user/store \
  ./cmd/kandev ./cmd/plugin-fixture) > "$sso02_run/core-race.log" 2>&1
(cd apps/backend && KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso02_prior" \
  go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 -json \
  -run '^Test(SSOAccountLifecycle|PluginSSOBridgeSessionCookieName|SSOProvidersForBootGuards|SSOProvidersForBootUsesSeededHostBinding|ProductionSSOModeAcceptsLegacyAndRefusesActive)$' \
  ./internal/backendapp) > "$sso02_run/lifecycle.jsonl"
(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=02 \
  KANDEV_SSO_UPGRADE_PRIOR_REVISION=5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 \
  KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso02_prior" \
  KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT="$sso02_prior_binary" \
  KANDEV_SSO_UPGRADE_CONTROL_BINARY_OUTPUT="$sso02_run/base-control-binary" \
  KANDEV_SSO_UPGRADE_REPORT="$sso02_run/upgrade-02.json" \
  go test -p 1 -parallel 1 -trimpath -tags fts5 \
  -overlay="$sso02_run/editor-clock-overlay/editor-overlay.json" -timeout 45m -count=1 -json \
  -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$sso02_run/upgrade-02.jsonl"

python3 - "$sso02_recovery_prior" "$sso02_run/recovery-overlay.json" "$PWD/apps/backend/internal/backendapp" <<'PY'
import json
from pathlib import Path
import sys

prior, overlay, candidate = map(Path, sys.argv[1:])
names = (
    "sso_upgrade_harness_test.go",
    "sso_upgrade_snapshot_test.go",
    "sso_upgrade_seed_test.go",
    "sso_upgrade_prior_runner_test.go",
    "sso_upgrade_access_test.go",
    "sso_upgrade_legacy_test.go",
)
replace = {str(prior / "apps/backend/internal/backendapp" / name): str(candidate / name)
           for name in names}
overlay.write_text(json.dumps({"Replace": replace}, indent=2) + "\n")
PY
(cd "$sso02_recovery_prior/apps/backend" && go test -p 1 -trimpath -tags fts5 \
  -overlay "$sso02_run/recovery-overlay.json" -c -o "$sso02_recovery_binary" ./internal/backendapp)

for engine in 16 18; do
  dsn_var="KANDEV_TEST_POSTGRES_DSN_$engine"
  test -n "$(printenv "$dsn_var")"
  (cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$(printenv "$dsn_var")" \
    KANDEV_TEST_SSO_PRIOR_BACKEND_BINARY="$sso02_recovery_binary" \
    KANDEV_TEST_SSO_PRIOR_BACKEND_SOURCE="$sso02_recovery_prior" \
    go test -p 1 -parallel 1 -trimpath -tags fts5 -count=1 -json -timeout 30m \
    -run '^TestOfflineRecoveryPostgresFence$' ./internal/launcher) \
    > "$sso02_run/recovery-pg$engine.jsonl"
done

python3 - "$sso02_run" <<'PY'
import json
from pathlib import Path
import sys

run = Path(sys.argv[1])
engines = ("sqlite", "postgres")
modes = ("auth-off/no-tenancy", "local/tenancy-off", "local/tenancy-on",
         "legacy-plugin/tenancy-off", "legacy-plugin/tenancy-on")
cases = {f"{engine}/{mode}" for engine in engines for mode in modes}

def require_passes(file, expected, reject_skips=True):
    events = [json.loads(line) for line in (run / file).read_text().splitlines()]
    passed = {event.get("Test") for event in events if event["Action"] == "pass"}
    missing = expected - passed
    skipped = [event.get("Test") for event in events if event["Action"] == "skip"]
    if missing or (reject_skips and skipped):
        raise SystemExit(f"{file}: missing={sorted(missing)}, skipped={skipped}")

require_passes("lifecycle.jsonl", {
    "TestSSOAccountLifecycle",
    "TestSSOAccountLifecycle/sqlite/identity/first-private-workspace",
    "TestSSOAccountLifecycle/postgres/identity/first-private-workspace",
    "TestPluginSSOBridgeSessionCookieName",
    "TestSSOProvidersForBootGuards",
    "TestSSOProvidersForBootUsesSeededHostBinding",
    "TestProductionSSOModeAcceptsLegacyAndRefusesActive",
}, reject_skips=False)
require_passes("upgrade-02.jsonl", {"TestSSOUpgradeCompatibility"} |
               {f"TestSSOUpgradeCompatibility/{case}" for case in cases})
recovery = {"TestOfflineRecoveryPostgresFence"}
recovery |= {f"TestOfflineRecoveryPostgresFence/{case}" for case in
             ("other-home", "late-writer", "startup-in-flight-object-lock-refuses-before-mutation",
              "interruption", "exclusive-commit")}
recovery.add("TestOfflineRecoveryPostgresFence/other-home/ordinary-database-owner-lacks-maintenance-proof")
require_passes("recovery-pg16.jsonl", recovery)
require_passes("recovery-pg18.jsonl", recovery)
report = json.loads((run / "upgrade-02.json").read_text())
if report["prior_revision"] != "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713" or report["control_revision"] != "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f" or set(report["cells"]) != cases:
    raise SystemExit("upgrade report does not match the historical #5950 pin, separate base control, and ten expected cells")
matching = {
    "baseline", "base-control", "upgrade", "restart-1", "restart-2", "unsupported-opt-in",
    "interrupt-retry-1", "interrupt-retry-2", "post-commit-retry-1",
    "post-commit-retry-2", "matched-prior-restore",
}
interrupted = {"interrupt-before-commit", "interrupt-after-commit-before-version-ack"}
for case, proof in report["cells"].items():
    checkpoints = proof["checkpoints"]
    missing = (matching | interrupted) - checkpoints.keys()
    drift = {name for name in matching & checkpoints.keys() if not checkpoints[name]["match_baseline"]}
    if not proof["engine_version"] or missing or drift:
        raise SystemExit(f"{case}: missing checkpoints={sorted(missing)}, drift={sorted(drift)}")
print("Seeded startup and lifecycle checks passed; PostgreSQL 16/18 recovery fences passed; populated upgrade matrix passed 10/10 with zero skips.")
PY

(cd apps/backend && go run -p 1 -trimpath ./cmd/sqlguard ./internal) > "$sso02_run/sqlguard.log" 2>&1
(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 ./internal/persistence/storeconformance -count=1) > "$sso02_run/storeconformance.log" 2>&1
go_flags=$(go env GOFLAGS)
make -C apps/backend test GOFLAGS="$go_flags -p=1 -parallel=1" > "$sso02_run/backend-test.log" 2>&1
find "$sso02_run" -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > "$sso02_run/SHA256SUMS"
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/team-sso
git diff --check
```

Supply the disposable server's DBA test credential through the existing test DSN. Exercise ordinary startup and recovery refusal with a separate ordinary application role in the fixture. Run the PostgreSQL recovery subtests serially on the repository's PostgreSQL 16 and 18 test baselines and record server versions. Retain sanitized JSONL, per-cell reports and hashes with the actual candidate and input digest in Results. The full backend run in order 01 has a recorded timeout and an unchanged office/routines fixture failure. Check any recurrence against the pinned baseline, give it a separate verdict, and keep the focused matrix and conformance gates independent.

### Revalidation of shared order 01 inputs

Parent approval covers revalidation when implementation changes inputs hashed by order 01. Preserve prior Results and manifests. Refresh order 01 with its historical #5931 executable `a56c3eea74571fd69b15190db39f349849bee6da` and order 02 with #5950 `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`; use `4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f` only as the independently built base control. For each engine and order, compare the populated historical fixture through that control before checking the candidate. Classify the exact #5943 and #5983 added tables, #5953 project tables/task columns, and #5978 command default; no unknown differences or broad ignores pass. Verify legacy data, exact defaults, empty added tables and strict negative controls. Preserve earlier 4eb-only reports as control attempts, not as the historical matrices. Require all ten cells per order with no skips and retain each JSONL/report and hash.

```bash
set -euo pipefail
test -n "$(printenv KANDEV_TEST_POSTGRES_DSN)"
mkdir -p "$HOME/.cache/kdev-control/runs"
sso01_run=$(mktemp -d "$HOME/.cache/kdev-control/runs/team-sso-01-recheck.XXXXXX")
sso01_prior="$sso01_run/prior-source"
export GOMAXPROCS=1
mkdir -p "$sso01_prior"
git archive --output="$sso01_run/prior-source.tar" a56c3eea74571fd69b15190db39f349849bee6da apps/backend pluginsdk
tar -xf "$sso01_run/prior-source.tar" -C "$sso01_prior"
python3 .github/scripts/sso_editor_clock_overlay.py \
  --source apps/backend/internal/editors/store/sqlite.go \
  --output-dir "$sso01_run/editor-clock-overlay"
export KANDEV_SSO_EDITOR_OVERLAY_SOURCE="$sso01_run/editor-clock-overlay/editors-store-fixed-time.go"
go_flags=$(go env GOFLAGS)
make -C pluginsdk test GOFLAGS="$go_flags -p=1 -parallel=1" > "$sso01_run/pluginsdk.log" 2>&1
(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 \
  ./internal/plugins ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime \
  ./cmd/plugin-fixture) > "$sso01_run/contract.log" 2>&1
(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=01 \
  KANDEV_SSO_UPGRADE_PRIOR_REVISION=a56c3eea74571fd69b15190db39f349849bee6da \
  KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso01_prior" \
  KANDEV_SSO_UPGRADE_CONTROL_BINARY_OUTPUT="$sso01_run/base-control-binary" \
  KANDEV_SSO_UPGRADE_REPORT="$sso01_run/upgrade-01.json" \
  go test -p 1 -parallel 1 -trimpath -tags fts5 \
  -overlay="$sso01_run/editor-clock-overlay/editor-overlay.json" -timeout 45m -count=1 -json \
  -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$sso01_run/upgrade-01.jsonl"
python3 - "$sso01_run" <<'PY'
import json
from pathlib import Path
import sys

run = Path(sys.argv[1])
engines = ("sqlite", "postgres")
modes = ("auth-off/no-tenancy", "local/tenancy-off", "local/tenancy-on",
         "legacy-plugin/tenancy-off", "legacy-plugin/tenancy-on")
cases = {f"{engine}/{mode}" for engine in engines for mode in modes}
events = [json.loads(line) for line in (run / "upgrade-01.jsonl").read_text().splitlines()]
passed = {event.get("Test") for event in events if event["Action"] == "pass"}
expected = {"TestSSOUpgradeCompatibility"} | {f"TestSSOUpgradeCompatibility/{case}" for case in cases}
missing = expected - passed
skipped = [event.get("Test") for event in events if event["Action"] == "skip"]
report = json.loads((run / "upgrade-01.json").read_text())
if report["prior_revision"] != "a56c3eea74571fd69b15190db39f349849bee6da" or report["control_revision"] != "4eb25bceff1b278c8dfe5a728c7b1b8778bdaa1f" or set(report["cells"]) != cases:
    raise SystemExit("order 01 report does not match the historical #5931 pin, separate base control, and ten expected cells")
if missing or skipped:
    raise SystemExit(f"order 01 matrix missing={sorted(missing)} skipped={skipped}")
for case, proof in report["cells"].items():
    if not proof["engine_version"]:
        raise SystemExit(f"{case}: engine version missing")
    if "base-control" not in proof["checkpoints"]:
        raise SystemExit(f"{case}: base-control checkpoint missing")
print("Order 01 compatibility matrix passed 10/10 with zero skips.")
PY
find "$sso01_run" -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > "$sso01_run/SHA256SUMS"
```

Require the `base-control` checkpoint in each order 01 cell, validate the exact additive schema and negative controls, and assert the ten-cell transcript has no skips. The report must name #5931 as prior and 4eb as control. Recompute the work-order fingerprints and rerun package validation before giving a completion verdict.

## Files likely touched

- Auth service, HTTP handlers, cookie/proxy integration, org authority guards and auth store paths listed in Scenarios. Keep v2 lifecycle and expansion in focused sibling files. Wire boot, legacy-bridge gating and required-store verification at the existing backend boundaries.
- Keep the existing fixture and order 01 private RPC. Extend lifecycle and compatibility test helpers, add `testdata/team-sso/upgrade-02/manifest.json` with revision/source checks, and update the explicit-tag store-conformance manifest for the new auth schema contract. Declare the actual paths in Scenarios before implementation evidence.
- Use the backend ownership lock and a dedicated, pinned PostgreSQL maintenance connection for the offline recovery entry point. Keep test cases for real TLS routing and recovery with the owning backend packages. The workspace route, task service and personal placement paths are verification inputs for the normal first workspace request.

## Reuse and attribution

@Fclem's open [draft #5934](https://github.com/kdlbs/kandev/pull/5934) was inspected at `6937a1e9dedd2dd761d44384065a6b064a4b0773`. The maintainer asked for incremental integration with attribution and ordinary-upgrade continuity. [Integration commitment](https://github.com/kdlbs/kandev/pull/5934#issuecomment-7750340277).

- Adapt host-owned attempt, failure and ownership concepts from `attempts.go`, `auth/httpmw/sso_browser.go`, `browser_delivery.go` and the browser store tests. Retain the predecessor and generation/credential-delivery fences. Persist the scoped attempts and use the order 01 typed RPC and current HTTPS/approval checks. Keep the browser namespace change isolated to the seeded path. [9f7ccc5](https://github.com/kdlbs/kandev/commit/9f7ccc507786dbce88e6cfee2bf97726aebaed59), [861173a](https://github.com/kdlbs/kandev/commit/861173a7dce6eba9ac3982dda3a74f3d2601289c).
- Adapt `service_sso_account.go`, `sso_identities.go`, `sso_link.go` and the SQLite/PostgreSQL link-replacement tests. Key links by approved binding and issuer, enforce verified email and fresh current-session proof on connect, preserve raw roles, and commit account/link/session together for sign-in. Carry the linking and provisioning portions only. [6f6c14b](https://github.com/kdlbs/kandev/commit/6f6c14b0e3bf303439c5f827a8244fd06ee7e4b6), [0d291a7](https://github.com/kdlbs/kandev/commit/0d291a7303867126eb8b8e114a3c80c3cf1bd582).
- Reuse the transaction and tenant guard patterns in `store/mutation.go`, `service_sso_policy.go` and the offline recovery and role-change tests. Count independent password authorities. For recovery require an existing eligible credential, dropping the draft's password insertion, and add target-only token revocation and atomic audit. Keep password verification independent of SSO policy. [adf5c36](https://github.com/kdlbs/kandev/commit/adf5c36e93779e30509895cdf1d667e1c446afef), [0d291a7](https://github.com/kdlbs/kandev/commit/0d291a7303867126eb8b8e114a3c80c3cf1bd582), [d53a205](https://github.com/kdlbs/kandev/commit/d53a205b623a77862cc86e5f546c1b39e750f1d0).
- Adapt HTTPS fixture and unavailable-path coverage from `sso_browser_test.go` and `sso_e2e_fixture_test.go` to exercise the already merged v2 fixture. Carry the outcomes for same-origin controls, bound callbacks and browser recovery. Keep changes to setup, frontend, CI and release tooling outside the port. [9379ca4](https://github.com/kdlbs/kandev/commit/9379ca45686ccb2bf5294f2659840493eac4f0ff), [9f7ccc5](https://github.com/kdlbs/kandev/commit/9f7ccc507786dbce88e6cfee2bf97726aebaed59).

For later authorized implementation, preserve original Git authorship for intact extracted work. Credit adapted code and tests in the eventual PR with the source commit links and `Co-authored-by: Clément Fiere <clement@fiere.fr>` where reused, following #5950. Leave the draft as a reference. Its webhook assertion transport, startup cutover, first-admin setup, password restrictions, broad package/release changes and browser frontend boot changes are outside this order.

## Dependencies

01-verified-claims from [#5950](https://github.com/kdlbs/kandev/pull/5950), `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`, following the [#5931 design](https://github.com/kdlbs/kandev/pull/5931). Eligibility requires current package and predecessor evidence. Parent authorization is separate.

## Risks

- Browser credentials can change during the adapter call and after commit before delivery. A session ID alone misses the login-then-logout case. Require the generation and real cookie-jar proof in `ownership`.
- A mapped administrator can satisfy generic admin checks or indirectly destabilize a local recovery account. Confirm the direct and indirect boundaries in `operator` and `recovery`. Treat mutable native trust as an activation blocker if a tenant can still replace the approved code.
- A simultaneous provision or reset can commit only part of the lifecycle if its stores use different writers. Exercise fault injection, independent readback and retry on both engines.
- PostgreSQL can admit a connection just before the gate closes and before session statistics show it. Require the ordered PostgreSQL lock/activity proof and the controlled startup race test. A crash leaves that database's admission closed until the DBA resolves the recorded operation and restores the original setting.
- A green harness can still exercise the previous migration or skip a prior-build run. Require the order 02 marker, fault boundary and all ten report cells. Keep the prior selector and baseline explicit.

## Review decisions

- The maintainer's [2026-12-17 clarification on #5929](https://github.com/kdlbs/kandev/issues/5929#issuecomment-7774649248) keeps privileged direct linking denied, then uses ordinary demotion, explicit connection and a fresh mapped-admin sign-in to verify the existing account ID, workspace ownership and history. The independent recovery admin must remain usable. Keep this in the existing identity/operator coverage; defer any activation or enrollment gaps to order 07.
- Parent review on 2026-12-16 accepted the browser generation and local operator boundaries and the lazy personal placement path. The identity scenario now proves the callback writes no unit rows and the first workspace belongs to the correct owner and tenant.
- The same review authorized the scoped order 01 revalidation above. The existing evidence is retained and current passing proof is required for changed inputs.
- The 2026-12-17 implementation authorization accepts the qualified PostgreSQL boundary only for offline recovery. Per-database admission closure and restoration stay under explicit DBA control; the application does not change the gate or terminate peers. Managed installations without complete exclusion proof retain ordinary startup and local login and receive an offline-recovery refusal.

## Parallelism

`sequential`. One worker. Run heavy verification commands serially.

## Inputs

[Requirements](../../specs/auth/requirements/team-sso.md), [design](../../specs/auth/system-design/team-sso.md), [ADR](../../decisions/2026-12-15-host-owned-team-sso.md) and [package manifest](plan.md). The host owns account and organization authority. Unit mapping and provider-specific protocol handling remain in their later orders. [#5570](https://github.com/kdlbs/kandev/issues/5570), [#5929](https://github.com/kdlbs/kandev/issues/5929), [maintainer scope and compatibility commitment](https://github.com/kdlbs/kandev/issues/5929#issuecomment-7750339471).

## Results

Hosted SSO run 51192408373 on candidate `7bca80075cb17c81ef70c3da11897b378095d79e` passed all order 01/02 focused, auth, recovery, integration and PostgreSQL 16/18 evidence with checker and artifacts verified. Order 02 fingerprint `3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9`. Earlier Results archives retained under `~/.cache/kdev-control/runs/`; earlier observed notes compacted to fit 64 KiB.

Hosted prerequisite run 51311336230 attempt 1 tested `8807e94bbab0391dc2e753c43c7422db5d222fa7` against the approved order 05 plan. Appended 7 verified receipts. Pre-refresh Results JSON is retained verbatim at `~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/archive/task-02-account-lifecycle-results-before-refresh.json` (SHA-256 `1e841bfc2d96852f6bc49d1c799869bdb6684d65885ad25a00cd175f5896478b`) and in the matching file at #6084. Compact historical observations retain their full text in that archive.

```json
[
{"id":"identity","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"ownership","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"recovery","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"legacy","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"operator","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"intermediate","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"upgrade-02","attempt":1,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass"},
{"id":"identity","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"ownership","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"recovery","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"legacy","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"operator","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"intermediate","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"upgrade-02","attempt":2,"revision":"5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty","digest":"812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"identity","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"ownership","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"recovery","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"legacy","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"operator","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"intermediate","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"upgrade-02","attempt":3,"revision":"cca878b6195752a464b7174aa19cb2f78b0eb457-dirty","digest":"c9b2a14c09f98de1f5c0cfcaca1b32a6b4b8a4493812400810317d1425de27e6","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"identity","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"Archived.","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained."},
{"id":"ownership","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"recovery","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"The integer-compatible home-organiz...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained."},
{"id":"legacy","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"operator","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained."},
{"id":"intermediate","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"The saved legacy-default, boot and ...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained."},
{"id":"upgrade-02","attempt":4,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","digest":"195262be80391d6b539110c4ede0e35de9b15151ed66cfe6f94714c55968e832","observed":"The current compatibility implement...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained."},
{"id":"identity","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"The real organization fixture chang...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"ownership","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"recovery","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"The integer-compatible predicate an...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"legacy","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"operator","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"intermediate","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"The matrix now seeds completed usag...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"upgrade-02","attempt":5,"revision":"b33ba2a28237008e300df833a0f5726d1f38da72-dirty","observed":"Changed Go files pass the scoped st...","evidence":[".github/workflows/sso-account-lifecycle-validation.yml"],"verdict":"blocked","resolution":"Retained.","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9"},
{"id":"ownership","revision":"a4743175ed24d6a0a315766e2fbe1d14866bef60-dirty","digest":"f150d90042ec4eb0d88aea96fa159d56f2a36665480a3393b40206bd8e93be3b","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":6},
{"id":"legacy","revision":"a4743175ed24d6a0a315766e2fbe1d14866bef60-dirty","digest":"f150d90042ec4eb0d88aea96fa159d56f2a36665480a3393b40206bd8e93be3b","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":6},
{"id":"operator","revision":"a4743175ed24d6a0a315766e2fbe1d14866bef60-dirty","digest":"f150d90042ec4eb0d88aea96fa159d56f2a36665480a3393b40206bd8e93be3b","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":6},
{"id":"upgrade-02","revision":"a4743175ed24d6a0a315766e2fbe1d14866bef60","digest":"275283c01cee607d1a428db6a9e756b3f1154c88cfbed30e3f6355adfd7da9f9","observed":"GitHub rejected the job-level runne...","evidence":["https://github.com/kdlbs/kandev/actions/runs/50436100628"],"verdict":"blocked","resolution":"Retained.","attempt":6},
{"id":"ownership","revision":"cbf850b000b3d46234a44000e136d50e4e830c6e-dirty","digest":"a89b4b96552ba57317f8341842ea8351d7018fa6f1121d2faca6462c980f2897","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":7},
{"id":"legacy","revision":"cbf850b000b3d46234a44000e136d50e4e830c6e-dirty","digest":"a89b4b96552ba57317f8341842ea8351d7018fa6f1121d2faca6462c980f2897","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":7},
{"id":"operator","revision":"cbf850b000b3d46234a44000e136d50e4e830c6e-dirty","digest":"a89b4b96552ba57317f8341842ea8351d7018fa6f1121d2faca6462c980f2897","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso02-delivery-20261218/results-sha256-ledger.json"],"verdict":"pass","resolution":"Retained.","attempt":7},
{"id":"upgrade-02","revision":"cbf850b000b3d46234a44000e136d50e4e830c6e","digest":"f150d90042ec4eb0d88aea96fa159d56f2a36665480a3393b40206bd8e93be3b","observed":"Run 50437479374 failed its first or...","evidence":["https://github.com/kdlbs/kandev/actions/runs/50437479374"],"verdict":"blocked","resolution":"Retained.","attempt":7},
{"id":"identity","attempt":6,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/backendapp-integration.jsonl"],"verdict":"pass","resolution":"Retained."},
{"id":"ownership","attempt":8,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl":"df13c2394f5f6dfb46f5af63af13ce47edeefeff42c7d5e596723a938b142e19","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"recovery","attempt":6,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/recovery-16.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/recovery-18.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/recovery-16.jsonl":"0a82e58f18ca7b8055150ce234156095fb90ea691a37cb405309497465b03ed5","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/recovery-18.jsonl":"17014952d260c6d1e8eca6ebc70c71dfbdfbe7f8bd0b74c1f20ddb15247c8e6c","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"legacy","attempt":8,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl":"df13c2394f5f6dfb46f5af63af13ce47edeefeff42c7d5e596723a938b142e19","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"operator","attempt":8,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl":"96911e4b7b1a646edff7f76f24f7c387538ba483b62857f3d9b841f4bfab4bb3","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"intermediate","attempt":6,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/focused/extracted/prerequisite-focused.jsonl":"df13c2394f5f6dfb46f5af63af13ce47edeefeff42c7d5e596723a938b142e19","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"upgrade-02","attempt":8,"revision":"ecb209722493497a2ceedbb3146848e0596d0bec","digest":"8c174f8a7e204bc58effeb1239c1038f32d783b229df9db2dcde75b7bc1bc3b4","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json":"5e7c82d7bc5d5b5d6ef38c1b7817abc90648240a19b9a8771b59234fdd2d98ba","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json":"54554d2273ea946d5f045262d59792f4b4b9d0c09a572d7fd461d029e2fbdb27","~/.cache/kdev-control/runs/team-sso-prereq-ecb2097-20261219/run-summary.json":"df17bd8723218f8d83d1739483e938d87ad462fe9a080c76f4cb93c2353a4bd1"},"verdict":"pass","resolution":"Retained."},
{"id":"identity","attempt":7,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Order 01 jobs in run 50542409703 fa...","verdict":"blocked","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb"}},
{"id":"ownership","attempt":9,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker.log","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/editor-overlay-test.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt":"4098b9d6ef4e664e4f0b8bf7342ec1fcb4fe4b58a1eb26df87c73bd8a08284cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/prerequisite-focused.jsonl":"e6b87c52ee83af85827fa3dcf039bbbc91fb8fa991cfe3ab58edff0f195b9a98","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker.log":"2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log":"7f798bb9f54387942b77dea7e59534a2389c229256165b1a2f5a5ea85dce126e","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/editor-overlay-test.log":"89bd513200ef2d1a53613aa8c35b4257914dc6861c2908972e29460bcb67eb70"}},
{"id":"recovery","attempt":7,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Order 02 jobs in run 50542409703 fa...","verdict":"blocked","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb"}},
{"id":"legacy","attempt":9,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker.log","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/editor-overlay-test.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/identity.txt":"4098b9d6ef4e664e4f0b8bf7342ec1fcb4fe4b58a1eb26df87c73bd8a08284cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/prerequisite-focused.jsonl":"e6b87c52ee83af85827fa3dcf039bbbc91fb8fa991cfe3ab58edff0f195b9a98","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker.log":"2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/checker-negative.log":"7f798bb9f54387942b77dea7e59534a2389c229256165b1a2f5a5ea85dce126e","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/focused/extracted/editor-overlay-test.log":"89bd513200ef2d1a53613aa8c35b4257914dc6861c2908972e29460bcb67eb70"}},
{"id":"operator","attempt":9,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Order 01 jobs in run 50542409703 fa...","verdict":"blocked","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb"}},
{"id":"intermediate","attempt":7,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Focused hosted job passed TestServi...","verdict":"blocked","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb"}},
{"id":"upgrade-02","attempt":9,"revision":"354e392e93f3e51fc0c5e8cd9848570de671bf7a","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Run 50542409703 attempt 1 on 354e39...","verdict":"fail","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/run-summary.json":"2ef7dc8e689ee05c1c1f8588744434cf3c8d792091302beae80060ae748d2522","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/jobs.json":"12d0395eb77204471e23274cd61e368608ce0673ea145ddc8094b2304b66a6cb","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/identity.txt":"35bb28319a79a0c0c6c13f96db3860524bb3e46530258939f54eb767ce965c2e","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json":"9b1e6e7f61c4675fd0f71c98ae6ed9caf4be95580eefb413603c8d798c9f05dd","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.jsonl":"4f863c61cc48d49b7fe56582d468c3a58c4ec144782579e619c01955c72c6d88","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/identity.txt":"e3f2ab50d7b8436a57788d40558bcc2e70603893263b416fd672b92e2839b976","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json":"6adce6f216ae3511e78efa06b9564b7f8f17e23af2b0d0833e88ad6b05dbf244","~/.cache/kdev-control/runs/team-sso-unit-grants-354e392-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.jsonl":"1210a91f0f8e86473e2f5ece1942276de283eb7b6ddcb800853ad32be400af2b"}},
{"id":"identity","attempt":8,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-sqlite.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-18/extracted/auth-postgres-18.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/backendapp-integration.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-sqlite.jsonl":"b221aeee8e16a726121b63c7239a886a1833cd449d4059bf7217a985aaa7194f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl":"9a1bbf6d6fc3b43b1bcbd86e5988647c72771ce9640a162ce9aefc639495d92e","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-18/extracted/auth-postgres-18.jsonl":"39905a9524caf5817c5ec3ba989a04d02a71c520506001dd4bfdfa5907f6294f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/backendapp-integration.jsonl":"50ea096324f28ee9ea4f325c0b571c5b53645f39aefcb04ff69ab85d69bcc2e0"}},
{"id":"ownership","attempt":10,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker-negative.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt":"4039e5001a59cc6a56fb7fa538cbfba9da6a17e33223d9484e2403f49fc9e454","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl":"cc549aab7438f1ce764a40a26f71d6e1ac3ce18edd29465106f4973073346931","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log":"2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker-negative.log":"14c864dfbdd17c2efe5d4644d542bf86d92f4ebcf7e8f96db5c0211e9bbe14d6"}},
{"id":"recovery","attempt":8,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json"]},
{"id":"legacy","attempt":10,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker-negative.log"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt":"4039e5001a59cc6a56fb7fa538cbfba9da6a17e33223d9484e2403f49fc9e454","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl":"cc549aab7438f1ce764a40a26f71d6e1ac3ce18edd29465106f4973073346931","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log":"2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker-negative.log":"14c864dfbdd17c2efe5d4644d542bf86d92f4ebcf7e8f96db5c0211e9bbe14d6"}},
{"id":"operator","attempt":10,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-sqlite.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-18/extracted/auth-postgres-18.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-sqlite.jsonl":"b221aeee8e16a726121b63c7239a886a1833cd449d4059bf7217a985aaa7194f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-16/extracted/auth-postgres-16.jsonl":"9a1bbf6d6fc3b43b1bcbd86e5988647c72771ce9640a162ce9aefc639495d92e","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-01-postgres-18/extracted/auth-postgres-18.jsonl":"39905a9524caf5817c5ec3ba989a04d02a71c520506001dd4bfdfa5907f6294f"}},
{"id":"intermediate","attempt":8,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/identity.txt":"4039e5001a59cc6a56fb7fa538cbfba9da6a17e33223d9484e2403f49fc9e454","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/prerequisite-focused.jsonl":"cc549aab7438f1ce764a40a26f71d6e1ac3ce18edd29465106f4973073346931","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/focused/extracted/checker.log":"2bea4afd600399dba713ce14bbf50d5baee10c725f01374a432d3be9fdd19696","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json":"4532e0ba9e18af7d3d2d0c29d43bf69e4ff7b5db9f7b37fcc01092579cf9504f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json":"a4a8f52a0daf1c301d80091dbee6f00b8440a342235abe7fa42c8b79bc1a1b10"}},
{"id":"upgrade-02","attempt":10,"revision":"cf8511ef6a4c6a5d3103ab30f889db8bdad7f911","digest":"0e63cd5a2659c564241ff9dc8685c4b860375cc7a4221307c469fa5afcef7ecd","observed":"Archived.","verdict":"pass","resolution":"Retained.","evidence":["~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.jsonl","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/identity.txt","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/run-summary.json":"c77670a3c15f6b5624201cde76835044fd1803d05e0119cea28119ac46922b40","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/identity.txt":"aba8cb3ca39e815726ac9bbd010e904caaff60258811152bc6edeb5fba72ba65","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.json":"4532e0ba9e18af7d3d2d0c29d43bf69e4ff7b5db9f7b37fcc01092579cf9504f","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-16/extracted/upgrade-02.jsonl":"1f55deb208b5b9026899dd3373b91e9190f7677a2b4e3c788a4b6bc046b17f10","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/identity.txt":"b3024c6dbdce78e74e8fc2eb3e7009bdea3b22594f4fe13e2f58a1d8ea474173","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.json":"a4a8f52a0daf1c301d80091dbee6f00b8440a342235abe7fa42c8b79bc1a1b10","~/.cache/kdev-control/runs/team-sso-unit-grants-cf8511e-20261219/matrix/sso-account-lifecycle-02-postgres-18/extracted/upgrade-02.jsonl":"64ff4dac663a0fcf1ace4b093b1fe9f3ae603b550fef9e38f4360a893f35e3ca"}},
{"id":"identity","attempt":9,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-01-postgres-16/backendapp-integration.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-01-postgres-16/backendapp-integration.jsonl":"5021b852e746e0886160a69b686f5a04ef3b114566ef1d66576d87384a7de12e"}},
{"id":"ownership","attempt":11,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-prerequisite-focused/prerequisite-focused.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-prerequisite-focused/prerequisite-focused.jsonl":"2b6af8850d0289ae362c31655ab130710748678ae19c285dbdb1372ae49ea038"}},
{"id":"recovery","attempt":9,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/recovery-16.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/recovery-16.jsonl":"3dd86047f31ca73ff5702036a67eee18e7dbd28c7e37da71e4c41e30c0f84f0d"}},
{"id":"legacy","attempt":11,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-prerequisite-focused/prerequisite-focused.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-prerequisite-focused/prerequisite-focused.jsonl":"2b6af8850d0289ae362c31655ab130710748678ae19c285dbdb1372ae49ea038"}},
{"id":"operator","attempt":11,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-01-postgres-16/auth-postgres-16.jsonl"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-01-postgres-16/auth-postgres-16.jsonl":"fdc5523b610549a0ebca8287d3aec0948d04f8634c371850815ffb9f0c90aa46"}},
{"id":"intermediate","attempt":9,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/upgrade-02.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/upgrade-02.json":"ddc3dd4ab411642313d60835af0802b3934805e2c35970280aa5f046a410287f"}},
{"id":"upgrade-02","attempt":11,"revision":"af7fb2fb5db246b696a650dbf4a5c209f1ce63ef","digest":"7625ef561c0a5dcaf90531fa9bccc7d87eecf8ebcfe6095728cd6045792e2f4a","observed":"Archived.","verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/upgrade-02.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/verified-run-summary.json":"c04de32880c4eef8fc38ef3b18479c083042d61534c71de2725d9b214722c767","~/.cache/kdev-control/runs/team-sso-04-prereq-cce8131e-20261221.ya4da2/artifacts/sso-account-lifecycle-02-postgres-16/upgrade-02.json":"ddc3dd4ab411642313d60835af0802b3934805e2c35970280aa5f046a410287f"}},
{"id":"identity","attempt":10,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"ownership","attempt":12,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"recovery","attempt":10,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"legacy","attempt":12,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"operator","attempt":12,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"intermediate","attempt":10,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"upgrade-02","attempt":12,"revision":"1001f29b366021f1a77232ecdd8f9904be146ee1","digest":"b08aa580c477850a9d5af9da9319ae8edf1eb161600f8290f5626fc84cb5cf0a","observed":"Archived.","evidence":["~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-04-refresh-a6eb9be6-20261222.WM7lyg/results-ledger.json":"397cebf9071e8fb94b914d00e9d801f19c59292b0bd06e46b85d3aa81f473f9a"},"verdict":"pass","resolution":"Fresh hosted pass; prior evidence retained."},
{"id":"identity","attempt":11,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"ownership","attempt":13,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"recovery","attempt":11,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"legacy","attempt":13,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"operator","attempt":13,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"intermediate","attempt":11,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"upgrade-02","attempt":13,"revision":"a58cdf8d2c479603ac344326e9cd739bb58d09a4","digest":"e456cf0cb24946c5c225a71eafc6b48e2972b5004b8e0b551e5651a535a1fb3c","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-review-fix-a58cdf8-20261222/results-ledger.json":"f6cc6236d309fe415ee9673e8e0b7a26760b2dd619bfdb295b7a765738b18efc"},"verdict":"pass","proof_kind":"hosted"},
{"id":"identity","attempt":12,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"ownership","attempt":14,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"recovery","attempt":12,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"legacy","attempt":14,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"operator","attempt":14,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"intermediate","attempt":12,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"upgrade-02","attempt":14,"revision":"b25a73a9084c4611b0635a0bd4e2eff424df5be1","digest":"0a5bff34417fa416b9e4be4c5a9b4c17ce0e2301b07bcf7d93950a46e06ec1a2","observed":"Archived.","resolution":"Fresh hosted pass; prior evidence retained.","evidence":["/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json"],"sha256":{"/root/.cache/kdev-control/runs/team-sso-04-fix3-b25a73a-20261222/results-ledger.json":"c85e0ae0c71587c16edef2272fab8ab986bfe709b211bbe1aa19c0260b546ce1"},"verdict":"pass","proof_kind":"hosted"},
{"id":"identity","attempt":13,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"ownership","attempt":15,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"recovery","attempt":13,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"legacy","attempt":15,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"operator","attempt":15,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"intermediate","attempt":13,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"upgrade-02","attempt":15,"revision":"7bca80075cb17c81ef70c3da11897b378095d79e","digest":"3cd15cc67766b92e88e7df57eac65a5cbb78dee6d2ccdc6040eb3c2d65db2bd9","observed":"Archived.","resolution":"Fresh pass.","evidence":["~/.cache/kdev-control/runs/t4-7bca800/s.json"],"sha256":{"~/.cache/kdev-control/runs/t4-7bca800/s.json":"0306533d4134bac1188a584d302505ecfe77a7d0e3821fe3bc28ff3efcee6805"},"verdict":"pass","proof_kind":"hosted"},
{"id":"identity","attempt":14,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Both engines passed identity and first-private-workspace controls.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-identity.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-identity.json":"d1699531c37e01129c77b8c44219352fe4651ee0773c186490bf385cc6f440d9"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"ownership","attempt":16,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Browser ownership, generation delivery and origin checks passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-ownership.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-ownership.json":"8be682f3eccea56c7c04c4d5dddac1c0ba07702f8cec6ebbf575d0282e5bad2b"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"recovery","attempt":14,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Offline recovery, both PostgreSQL fences and deliberate DSN-only controls passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-recovery.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-recovery.json":"e0c77a45a309b9d4e28eeebffcb4630ee22fc424f8ddbf8c4f92f12a89fdd343"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"legacy","attempt":16,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Boot, v2 contract and unactivated legacy login probes passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-legacy.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-legacy.json":"0e586dcfd86f384d6661a3b0f9d848adf0d566e3cae0ec0106d89518df01d45f"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"operator","attempt":16,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Local operator, mapped administrator and credential controls passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-operator.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-operator.json":"6b9b3132e03ffb255928366e3cf1a246d6526597f38a6d26e9938c7ee1516159"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"intermediate","attempt":14,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Durable mode, startup/default guards and populated startup passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-intermediate.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-intermediate.json":"45028724ff27e37936420f21d296e2a0b8761eaaaf0e19a3bc17bbcecf1cb09d"},"resolution":"Hosted prerequisite refresh 51311336230."},
{"id":"upgrade-02","attempt":16,"revision":"8807e94bbab0391dc2e753c43c7422db5d222fa7","digest":"bf60468cf0de11e586aeb01e2785b79660744246a3342b55b7667f9e82029c40","proof_kind":"hosted","verdict":"pass","observed":"Both populated account-lifecycle upgrade matrices passed.","evidence":["~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-upgrade-02.json"],"sha256":{"~/.cache/kdev-control/runs/team-sso-05-prereq-431dd105.XyCq3p/r/02-upgrade-02.json":"9aab6f2614bf36a0f846c1c46716bfbb4acb807c95a634a779fccc9d68df3fbd"},"resolution":"Hosted prerequisite refresh 51311336230."}
]
```
