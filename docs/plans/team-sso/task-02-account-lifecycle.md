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
    "apps/backend/internal/backendapp/sso_upgrade_order02_test.go",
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
      "ac": ["AC-AUTH-SSO-002.1"],
      "owner": "02-account-lifecycle",
      "setup": "isolated v2 fixture with two tenants, local and legacy links, eligible and ineligible users, complete claims and scoped manual grants",
      "action": "sign in, test domain and group rules, exercise email collision, connect with both proofs, race first provision, try disabled and cross-tenant targets, then create the new account's first private workspace via the existing endpoint",
      "expected": "one scoped account and link, connect retains the session, mapped admin is confined to organization operations, the callback writes no unit rows, and first workspace creation uses the account's own private unit and tenant",
      "check": "apps/backend/internal/backendapp/sso_account_lifecycle_test.go#TestSSOAccountLifecycle; apps/backend/internal/auth/service_sso_v2_test.go#TestSSOV2ProvisioningLinksSubjectAndPreservesStoredEmail",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": ["AC-AUTH-SSO-002.1"],
      "owner": "02-account-lifecycle",
      "setup": "real TLS handler fixture, two tabs with a shared cookie jar and a separate browser, controlled Finish and commit boundaries",
      "action": "try wrong origin and browser, replay, replace or expire an attempt, race login and logout with Finish and delivery, and inject storage or commit failure",
      "expected": "only the current eligible attempt can commit or issue a valid new session, existing cookie and account state remain usable after denial, and a fresh attempt recovers",
      "check": "apps/backend/internal/auth/httpapi/sso_browser_test.go#TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership; apps/backend/internal/auth/httpapi/sso_browser_test.go#TestSSOBrowserCallbackDeliveryUsesNewestGeneration; apps/backend/internal/auth/httpmw/sso_origin_test.go#TestEffectiveRequestOriginRejectsUntrustedOrAmbiguousForwarding",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": ["AC-AUTH-SSO-002.2"],
      "owner": "02-account-lifecycle",
      "setup": "independent local password authorities, unrelated credentials and disconnected IdP, plus a disposable PostgreSQL primary with a separate DBA database and a pinned old backend using the target through a different home",
      "action": "race authority changes, try offline reset with another backend or in-flight connection, close admission and race a late client and reopen, interrupt the recovery transaction, then reset the eligible immutable ID",
      "expected": "a usable independent authority survives. A competing writer or missing gate proof causes refusal without credential mutation. PostgreSQL excludes late clients while recovery holds the gate. Explicit recovery rotates and revokes credentials only for the chosen account",
      "check": "apps/backend/internal/auth/service_sso_recovery_test.go#TestOfflineRecoveryRotatesOnlySelectedLocalAuthority; apps/backend/internal/launcher/maintenance_auth_recovery_postgres_test.go#TestOfflineRecoveryPostgresFence",
      "surfaces": []
    },
    {
      "id": "legacy",
      "ac": ["AC-AUTH-SSO-001.1"],
      "owner": "02-account-lifecycle",
      "setup": "isolated active-mode fixture with v1, unapproved and approved v2 adapters and a real private RPC",
      "action": "check discovery and directive handling, declare missing RPC or incomplete groups, revoke approval or replace loaded revision during the flow, then retry with a fresh approved attempt",
      "expected": "only the fresh approved v2 flow succeeds and all rejected paths preserve credentials and access",
      "check": "apps/backend/internal/plugins/sso_test.go#TestSSOV2Contract; apps/backend/internal/backendapp/boot_state_sso_active_test.go#TestSSOProvidersForBootUsesSeededHostBinding; apps/backend/internal/backendapp/auth_test.go#TestProductionSSOModeAcceptsLegacyAndRefusesActive",
      "surfaces": []
    },
    {
      "id": "operator",
      "ac": ["AC-AUTH-SSO-002.3"],
      "owner": "02-account-lifecycle",
      "setup": "Organizations off and on, an eligible local tenant admin, a separate verified local operator, linked mapped admin and multiple credential kinds",
      "action": "deny direct connect while the local account is privileged, demote through ordinary account management, connect with fresh password proof, and verify a later mapped-admin sign-in preserves account ID, tenant, workspace ownership and history while the independent operator still signs in locally without the IdP; then exercise protected controls and authority changes",
      "expected": "only the eligible independent password authority can administer SSO, with a current proof for mutations. Linking preserves existing account and workspace history, and denied calls disclose no secrets or commit changes",
      "check": "apps/backend/internal/auth/service_sso_link_authority_test.go#TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority; apps/backend/internal/auth/service_sso_controls_test.go#TestSSOControlMutationRequiresFreshLocalPasswordSession",
      "surfaces": []
    },
    {
      "id": "intermediate",
      "ac": ["AC-AUTH-SSO-006.3"],
      "owner": "02-account-lifecycle",
      "setup": "production-equivalent legacy-default wiring with populated v1 state, live sessions, PAT and manual grants",
      "action": "restart, stage policy, install a v2 declaration, and exercise v2 routes, production activation attempts and v1 sign-in",
      "expected": "mode remains legacy, startup, sessions and v1 discovery/login work, and the staged binding issues no v2 credential or authority",
      "check": "apps/backend/internal/auth/service_sso_mode_test.go#TestServiceLoadsDurableSSOMode; apps/backend/internal/backendapp/boot_state_sso_test.go#TestSSOProvidersForBootGuards; apps/backend/internal/plugins/sso_test.go#TestSSOProvidersPreservesLegacyPublicDefault",
      "surfaces": []
    },
    {
      "id": "upgrade-02",
      "ac": ["AC-AUTH-SSO-006.5"],
      "owner": "02-account-lifecycle",
      "setup": "ten independently populated SQLite and PostgreSQL targets seeded by a pinned #5950 build with synthetic configuration and credentials",
      "action": "upgrade normally, restart twice, interrupt the order 02 expansion before commit and after commit before acknowledgement on separate copies, retry each twice and restore matched prior snapshots",
      "expected": "all ten cases preserve startup, setup, settings, data, identity links, roles, manual grants, workspace access, credentials, sessions and legacy sign-in with one complete expansion and no required SSO configuration",
      "check": "apps/backend/internal/backendapp/auth_plugin_bridge_test.go#TestSSOUpgradeCompatibility (order 02 selection)",
      "surfaces": []
    }
  ]
}
```

## Verification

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
- **upgrade-02 · AC-AUTH-SSO-006.5** — Extend the existing populated harness and [compatibility release gate](plan.md#compatibility-release-gate). Pin the order 02 prior source and fixture manifest to the verified #5950 predecessor. Reuse the order 01 SQL schema inputs where the prior build confirms their shape. Seed and capture snapshots with the pinned prior executable, then probe with the candidate. Keep the order 01 selection and its pins available for rechecks. Use test-only overlays for prior runners. Capture config, keys and plugin bytes with each database. Cover `sqlite` and `postgres` crossed with `auth-off/no-tenancy`, `local/tenancy-off`, `local/tenancy-on`, `legacy-plugin/tenancy-off` and `legacy-plugin/tenancy-on`. Include disabled users, suspended and foreign tenants, personal/shared workspace access, working and revoked credentials and unchanged legacy identity links. Compare keyed table and file digests before mutating probes. Record readiness, setup and settings, new and existing password and v1 sign-ins, cookie and PAT outcomes, and allowed and denied workspace reads and writes. Assert the only additions from ordinary upgrade are the reviewed schema and legacy mode/version rows. Exercise each side of the **new** migration commit with a fresh target and two retries. Require proof of the order 02 migration marker and distinguish it from the outer startup version acknowledgement. Restore matched backups to empty disposable targets and probe them with the prior build. Record revisions, engine versions, checkpoints and allowed probe changes. Missing cases, skips, unexplained differences or missing proof block shipping.

All scenarios observe the host boundary. There is no rendered UI change in this order. The plan's desktop and phone sign-in, connection and recovery flows remain assigned to 05 and 07.

Run from repository root after implementation. Supply a disposable PostgreSQL server with a keyword DSN for `KANDEV_TEST_POSTGRES_DSN` and permission to create temporary databases. The test selector `KANDEV_SSO_UPGRADE_ORDER=02` is for the compatibility harness only.

```bash
set -euo pipefail
test -n "$(printenv KANDEV_TEST_POSTGRES_DSN)"
mkdir -p "$HOME/.cache/kdev-control/runs"
sso02_run=$(mktemp -d "$HOME/.cache/kdev-control/runs/team-sso-02.XXXXXX")
sso02_prior="$sso02_run/prior-source"
sso02_prior_binary="$sso02_run/prior-binary"
export GOMAXPROCS=1
mkdir -p "$sso02_prior"
git archive --output="$sso02_run/prior-source.tar" 5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 apps/backend pluginsdk
tar -xf "$sso02_run/prior-source.tar" -C "$sso02_prior"

(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 \
  ./internal/auth/... ./internal/authz ./internal/plugins ./internal/org ./internal/user/store \
  ./cmd/kandev ./cmd/plugin-fixture) > "$sso02_run/core-race.log" 2>&1
(cd apps/backend && KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso02_prior" \
  go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 -json \
  -run '^Test(SSOAccountLifecycle|PluginSSOBridgeSessionCookieName|SSOProvidersForBootGuards|SSOProvidersForBootUsesSeededHostBinding|ProductionSSOModeAcceptsLegacyAndRefusesActive)$' \
  ./internal/backendapp) > "$sso02_run/lifecycle.jsonl"
(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=02 KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso02_prior" \
  KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT="$sso02_prior_binary" \
  KANDEV_SSO_UPGRADE_REPORT="$sso02_run/upgrade-02.json" \
  go test -p 1 -parallel 1 -trimpath -tags fts5 -timeout 45m -count=1 -json \
  -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp) > "$sso02_run/upgrade-02.jsonl"

for engine in 16 18; do
  dsn_var="KANDEV_TEST_POSTGRES_DSN_$engine"
  test -n "$(printenv "$dsn_var")"
  (cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$(printenv "$dsn_var")" \
    KANDEV_TEST_SSO_PRIOR_BACKEND_BINARY="$sso02_prior_binary/prior-backendapp.test" \
    KANDEV_TEST_SSO_PRIOR_BACKEND_SOURCE="$sso02_prior" \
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
if report["prior_revision"] != "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713" or set(report["cells"]) != cases:
    raise SystemExit("upgrade report does not match the pinned prior build and ten expected cells")
matching = {
    "baseline", "upgrade", "restart-1", "restart-2", "unsupported-opt-in",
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

Parent approval covers revalidation when implementation changes an input hashed by order 01. Preserve its previous Results, fixtures and prior pin. Reopen the affected status while revalidating and append fresh passing attempts with the actual current digest, revision and proof hashes before restoring done status and its checked plan entry. Rerun the affected contract, packaging and fixture checks. If compatibility inputs change, run the fresh ten-case matrix below against order 01's original #5931 prior executable as well as the order 02 matrix above against #5950. Keep distinct reports for both pins and require every case to pass with no skips. Compare all original data and access outputs. Any candidate-only additive tables or marker rows allowed by the recheck need explicit shape and content assertions. The approval is for current proof and does not expand the feature scope of order 01.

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
go_flags=$(go env GOFLAGS)
make -C pluginsdk test GOFLAGS="$go_flags -p=1 -parallel=1" > "$sso01_run/pluginsdk.log" 2>&1
(cd apps/backend && go test -p 1 -parallel 1 -trimpath -race -tags fts5 -count=1 \
  ./internal/plugins ./internal/plugins/manifest ./internal/plugins/pkgtar ./internal/plugins/runtime \
  ./cmd/plugin-fixture) > "$sso01_run/contract.log" 2>&1
(cd apps/backend && KANDEV_SSO_UPGRADE_ORDER=01 KANDEV_SSO_UPGRADE_PRIOR_SOURCE="$sso01_prior" \
  KANDEV_SSO_UPGRADE_REPORT="$sso01_run/upgrade-01.json" \
  go test -p 1 -parallel 1 -trimpath -tags fts5 -timeout 45m -count=1 -json \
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
if report["prior_revision"] != "a56c3eea74571fd69b15190db39f349849bee6da" or set(report["cells"]) != cases:
    raise SystemExit("order 01 report does not match the pinned #5931 prior build and ten expected cells")
if missing or skipped:
    raise SystemExit(f"order 01 matrix missing={sorted(missing)} skipped={skipped}")
for case, proof in report["cells"].items():
    if not proof["engine_version"]:
        raise SystemExit(f"{case}: engine version missing")
print("Order 01 compatibility matrix passed 10/10 with zero skips.")
PY
find "$sso01_run" -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > "$sso01_run/SHA256SUMS"
```

Apply the ten-cell and zero-skip assertion above to the order 01 transcript and report with its original prior revision. Recompute the work-order fingerprints and rerun package validation before giving a completion verdict.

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

Implementation evidence is recorded against candidate `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty`, current order 02 scenario digest `812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff`, and disposable PostgreSQL 16.16/18.6 clusters. Attempt 2 below refreshes all seven scenario proofs after the independent review fixes. Mandatory SSO JSON selectors were checked by exact run/pass/skip/fail names; lifecycle coverage passed on SQLite and PostgreSQL 16, offline PostgreSQL recovery passed on versions 16 and 18, and both ten-cell compatibility matrices passed without skips. The standard DSN-only launcher invocation exits 0 with its recovery test skipped only at the explicit specialized-fixture gate.

Order 01 shared inputs are current at digest `2811799f4e2dcccfe6f6cfdc0edd5a77ff40b56d51ef94b6769fb0e203ee856c`; attempt 7 in [Task 01](task-01-verified-claims.md#results) revalidated contract/package behavior and all ten #5931 compatibility cells. The #5950 order 02 matrix also passed all ten cells. The 93 changed backend file paths are all declared in order 02 inputs; candidate file manifests and matrix reports pin the dirty candidate.

The recorded 12-package core race run with a disposable PostgreSQL 16 DSN exited 0 with no failures. It contained one unrelated skip, `plugins/TestServiceInstallPruneFailureDoesNotFailInstall`, because the executor ignores the directory write bit when running as root; `authn` reported no test files. The ten PostgreSQL `user/store` cases that had skipped without a DSN all passed in that run, with zero skips or failures for that package. The prior broad backend run remains limited by its backendapp timeout and an office/routines fixture referencing a missing tasks table on the unchanged #5931 baseline; the focused auth, storage, lifecycle and matrix gates below are reported separately.

The focused PostgreSQL user/store rerun on this candidate passed 223 test runs with zero skips or failures. The broader suite's plugin-root skip and backendapp timeout remain reported above. Adapted components and tests retain the #5934 source commit map in Reuse and attribution; any eventual implementation commit or PR must carry the planned source links and Clément Fiere co-author credit where adapted work is used.

```json
[
  {
    "id": "identity",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "The auth service race selectors passed 17 required scenario roots and 43 test pass events on SQLite and PostgreSQL 16, with zero skips or failures. Both backend lifecycle engine subtests passed the first-private-workspace ownership check. All ten PostgreSQL user/store cases that had skipped without a DSN passed on the disposable PostgreSQL 16 run.",
    "commands": [
      "KANDEV_SSO_TEST_ENGINE=sqlite go test -race -json -count=1 -parallel=1 -run '^(TestSSO.*|TestOfflineRecovery.*|TestAuthenticateExternal.*|TestProvisionExternalUser.*|TestResolveExternalUser.*|TestServiceLoadsDurableSSOMode|TestConcurrentDemotionsKeepAnActiveAdmin|TestLastActiveAdminGuardIsPerOrganization|TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority)$' ./internal/auth",
      "KANDEV_SSO_TEST_ENGINE=postgres KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -race -json -count=1 -parallel=1 -run '<same auth selectors>' ./internal/auth",
      "KANDEV_SSO_TEST_ENGINE=sqlite KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -race -json -count=1 -parallel=1 -run '^TestSSOAccountLifecycle$' ./internal/backendapp"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-auth-race/attempt-20261217T153456Z-1645480/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-auth-race/attempt-20261217T153456Z-1645480/user-store-recheck.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl": "d4d2a5a16a4ebdd5e8db8b6ad939be0bf506e3bba9109b55902bef59b731e3b5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl": "4dc57f90e431565c381ad404d21d8a487d6177f36524f991793d173757f0b6be",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl": "263508c716427c301e0ac5c305dd166d1344cd5dd0e4371eaa0de6f0dde336ee",
      "~/.cache/kdev-control/runs/team-sso-02-auth-race/attempt-20261217T153456Z-1645480/output.jsonl": "3cd6cae0c64cff20dd57c4ae475c30bf3860b11b83d69ad9697242fe780fd9ef",
      "~/.cache/kdev-control/runs/team-sso-02-auth-race/attempt-20261217T153456Z-1645480/user-store-recheck.txt": "771097c8bd1dee21e1210b4353b287e1e6c0d54d5333ce5df2b931a2f0264b9a"
    },
    "verdict": "pass"
  },
  {
    "id": "ownership",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "Both database-engine auth runs passed the concurrent subject callback and stale Finish cases. A Finish captured before password login or logout was rejected after the browser generation changed, while the unchanged-browser positive control passed. The HTTP/API and origin race selector passed seven required checks with zero skips or failures.",
    "commands": [
      "SQLite and PostgreSQL 16 auth service race selectors for concurrent callbacks and TestSSOV2LateFinishAfterPasswordLoginOrLogoutDoesNotWrite",
      "go test -race -json -count=1 -parallel=1 -run '^(TestSSO.*|TestEffectiveRequestOrigin.*)$' ./internal/auth/httpapi ./internal/auth/httpmw"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-lifecycle-race/http-lifecycle.jsonl"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl": "d4d2a5a16a4ebdd5e8db8b6ad939be0bf506e3bba9109b55902bef59b731e3b5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl": "4dc57f90e431565c381ad404d21d8a487d6177f36524f991793d173757f0b6be",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-lifecycle-race/http-lifecycle.jsonl": "124b1923ca741e0617e8745ffad3a9edfb7ddfaeea7fcb74c7e03d38a1193bb9"
    },
    "verdict": "pass"
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "SQLite and PostgreSQL 16 auth recovery authority, eligibility and failed-audit rollback cases passed. On PostgreSQL 16.16 and 18.6, all seven required offline-fence test actions passed with no skips: same-PID prior application peer survives refusal on its usable connection; ordinary database owner lacks maintenance proof; late ordinary and privileged writers are refused while the unrelated control database stays available; startup-in-flight refuses before mutation; real socket loss during reset leaves the old hash and no audit; a lost durable commit acknowledgement is resolved by operation ID in a freshly proven window. Standard DSN-only launcher invocations exited 0 and skipped only at the explicit SSO recovery gate; the fresh run set only a generic, unreachable DSN and no specialized variables.",
    "commands": [
      "KANDEV_TEST_SSO_RECOVERY_POSTGRES=1 go test -race -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json -timeout=30m -run '^TestOfflineRecoveryPostgresFence$' ./internal/launcher (disposable PostgreSQL 16.16 and 18.6, serial runs)",
      "KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN>, with KANDEV_TEST_SSO_RECOVERY_POSTGRES and both prior-backend inputs absent: go test -race -json -count=1 -run '^TestOfflineRecoveryPostgresFence$' ./internal/launcher",
      "KANDEV_TEST_POSTGRES_DSN=<unreachable local test DSN>, with KANDEV_TEST_SSO_RECOVERY_POSTGRES and both prior-backend inputs unset: GOMAXPROCS=1 GOFLAGS='-trimpath -p=1 -toolexec=/usr/local/libexec/kandev-go-lock' go test -json -run '^TestOfflineRecoveryPostgresFence$' -count=1 -p=1 ./internal/launcher (explicit opt-in skip, no database connection)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg16-current/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg16-current/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg18-current/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg18-current/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-focused/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-focused/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/command.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/exit-code.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg16-current/output.jsonl": "ef4e13143b770a3f61eb4060e7fa31a635b7f964787d669420a1419b02445fe8",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg16-current/summary.txt": "e97f97e30228f2dc50d3b6c9548511930ad6c3449db4ef9a2646090d78a019e0",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg18-current/output.jsonl": "bc04d8563490fc7eb244e660eb2ebcc807e0dea2a4572530fd6a75fb26e3500f",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-full-pg18-current/summary.txt": "b4e03bce147e74a1eef674402c82db7ae418e7948f4dac80e5e959d0d5df7e7f",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-focused/output.jsonl": "27f6c26fc0a3a6ed9f7aa0031e729c452795d5e6e84a1ad97bf5a4db2da0e0ef",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-focused/summary.txt": "4a88090ee4893eee579572ed6e3d879d970ab3d70f1f478ea0aef1f748e89b21",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/output.jsonl": "7cc99e2cae68d71e28944c889ffd1cbfdf1e0152b390a5f1bf705b06954cf2fc",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/summary.txt": "81ebf9764f14fca2620262953448cf095d4b37e6daa07e213268b4ee91404516",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/command.txt": "139492f418aa217e9959b0f6ea67ffac8d47801f8dc3703571e4be7e3ec4281e",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-session2/exit-code.txt": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa"
    },
    "verdict": "pass"
  },
  {
    "id": "legacy",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "The private plugin RPC and legacy-default selector produced 147 passing race JSON test events with zero skips or failures. Backend boot discovery and bridge tests passed on SQLite and PostgreSQL 16; the production mode test accepted legacy mode and refused seeded active mode, while v1 provider discovery remained available and no live v2 activation path was introduced.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins",
      "SQLite and PostgreSQL 16 backendapp lifecycle selectors for TestSSOProvidersForBootGuards, TestSSOProvidersForBootUsesSeededHostBinding, PluginSSOBridge and TestProductionSSOModeAcceptsLegacyAndRefusesActive"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-postgres/backendapp-lifecycle-postgres.jsonl"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl": "263508c716427c301e0ac5c305dd166d1344cd5dd0e4371eaa0de6f0dde336ee",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-postgres/backendapp-lifecycle-postgres.jsonl": "5ec958e961d42c311825ee5ad67153644eea29e302f7473696aa2bc8079c1769"
    },
    "verdict": "pass"
  },
  {
    "id": "operator",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "On SQLite and PostgreSQL 16, direct linking for the persisted local admin was denied; ordinary demotion to member, explicit connection and fresh mapped-admin sign-in then retained the original account ID, workspace ownership and history. The separate verified recovery operator kept local password sign-in and operator authority with the IdP unavailable. PAT, mapped and unproven sessions failed protected SSO-control checks.",
    "commands": [
      "SQLite and PostgreSQL 16 auth race selectors for TestLocalAdminDemotesBeforeLinkAndFreshMappedSignInPreservesRecoveryAuthority, TestSSOControlMutationRequiresFreshLocalPasswordSession and TestSSOControlMutationRejectsPATMappedAndUnprovenSessions"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-sqlite-final2/auth-lifecycle-sqlite.jsonl": "d4d2a5a16a4ebdd5e8db8b6ad939be0bf506e3bba9109b55902bef59b731e3b5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-postgres-final/auth-lifecycle-postgres.jsonl": "4dc57f90e431565c381ad404d21d8a487d6177f36524f991793d173757f0b6be"
    },
    "verdict": "pass"
  },
  {
    "id": "intermediate",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "Durable SSO mode and production wiring kept legacy as the default. Boot discovery and the existing v1 bridge passed on SQLite and PostgreSQL 16; staged v2 declarations did not activate login or change sessions, credentials, settings or provider discovery. The populated order 02 matrix also preserved legacy sign-in and access across all ten cells.",
    "commands": [
      "SQLite and PostgreSQL 16 backendapp race selectors for TestProductionSSOModeAcceptsLegacyAndRefusesActive, TestSSOProvidersForBootGuards and PluginSSOBridge",
      "order 02 ten-cell compatibility matrix with strict JSON action and report assertions"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-postgres/backendapp-lifecycle-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-sqlite/backendapp-lifecycle-sqlite.jsonl": "263508c716427c301e0ac5c305dd166d1344cd5dd0e4371eaa0de6f0dde336ee",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-postgres/backendapp-lifecycle-postgres.jsonl": "5ec958e961d42c311825ee5ad67153644eea29e302f7473696aa2bc8079c1769",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.jsonl": "17c4436e6d4dc0adc4a567577eb406770012a871787f3efcccab47cf88dc3e53",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.json": "f54fb0bfabbd1acfa17aaeb4301efbbcbe18a06a3f89369c5bf1240088e23a1c"
    },
    "verdict": "pass"
  },
  {
    "id": "upgrade-02",
    "attempt": 1,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "c8a809005af60bd792711f16bdec6e5d3ff65a1aa4f03b20e241aa6eaea6270e",
    "observed": "The pinned #5950 prior build passed all ten order 02 cells, with eleven expected JSON test passes and zero skips. SQLite 3.51.1 and PostgreSQL 16.16 reports include baseline, upgrade, two restarts, unsupported opt-in, pre-commit interruption with two retries, post-commit/pre-version-ack interruption with two retries and matched prior restore. Read-only schema validation ran on the writer and rejected version-one schemas missing mode or guard and the broken required index without repair or state reset; catalog read failures remained explicit, and the outer rollback case passed on SQLite and PostgreSQL. SQL guard and store conformance gates passed.",
    "commands": [
      "KANDEV_SSO_UPGRADE_ORDER=02 KANDEV_SSO_UPGRADE_PRIOR_SOURCE=<pinned #5950 source> KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run '^TestSSOUpgradeCompatibility$' ./internal/backendapp",
      "go test -json -count=1 -run '^(TestSSOSchemaReplayInsideExistingTransaction|TestSSOSchemaRejectsIncompleteVersionOneWithoutRepair|TestSSOSchemaRejectsBrokenVersionOneIndexWithoutRepair|TestSSOSchemaCatalogReadFailureIsNotTreatedAsAbsence)$' ./internal/auth/store",
      "go run -p 1 -trimpath ./cmd/sqlguard ./internal; go test -p 1 -parallel 1 -trimpath -race ./internal/persistence/storeconformance -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.json",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-schema-pg16/schema-pg16.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-schema-pg16/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storeconformance/storeconformance.log",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storeconformance/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.jsonl": "17c4436e6d4dc0adc4a567577eb406770012a871787f3efcccab47cf88dc3e53",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/upgrade-02.json": "f54fb0bfabbd1acfa17aaeb4301efbbcbe18a06a3f89369c5bf1240088e23a1c",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-current/summary.txt": "b1dca5b15460a54daa21d133299b248e5aaaf587b507bed7fe6a27a4e72a93e1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-schema-pg16/schema-pg16.jsonl": "3796df00368cbd436f6baae8e1205a65a4290bbfe45cbb5f1e6c4be997df9a9d",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-schema-pg16/summary.txt": "627d5b69e34ca1e771112477eb1a67714f235b104f939c7f5a26f3c83c84a3a6",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard/summary.txt": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storeconformance/storeconformance.log": "852eb2e3530eedf952430b2cf0dada12b688b3ebf72e6ff9060e3a0cb5a50416",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storeconformance/summary.txt": "74f4f9edd129bb8d1ded0a001061f9693454c5ffeb13a88d944f8f217c926994"
    },
    "verdict": "pass"
  },
  {
    "id": "identity",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "SQLite and PostgreSQL 16 auth lifecycle selectors each recorded 58 test runs and 58 test pass events, plus a package pass, with zero skips/failures. Coverage includes tenant-bound admission, normalized-email collisions, explicit linking, first provisioning, duplicate-subject races, mapped role confinement and durable state. The seeded backend lifecycle test passed first-private-workspace owner/tenant verification on both engines and found no callback unit or membership writes. Demote/link/fresh mapped-admin sign-in retained the original account ID, workspace ownership/history and separate recovery authority.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -p=1 -run '<selector in selector.txt>' ./internal/auth (SQLite and PostgreSQL 16)",
      "go test -race -json -count=1 -parallel=1 -p=1 -run '^TestSSOAccountLifecycle$' ./internal/backendapp (SQLite and PostgreSQL 16 subtests)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/backendapp-lifecycle.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/user-store.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/candidate-files.sha256",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl": "ee02da869199a4071cdb1e4065c01e8b440a8befdfe5e40197a542a6afff5573",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl": "abc52a4b5cdd16bb175a82ba9748ff8e14ca6abe845ebe9bd7409d123fb6e312",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt": "4ddf74ac7a38be7bddfb38096316381b3b68b79deca069315aceacf0d9a502f9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt": "422ae61797c2570352606e204e5921cfd17d57d5c858a1dee7ee881c273fbcd1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/backendapp-lifecycle.jsonl": "f25b13b80137464b0fa37cb2a5f36d86752e003eea5546642871231d9e7c0ba9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/summary.txt": "a37de443eb38cde44dcc19cfa808d20b8ff7d0e2f409ae6c3cef7409337eee59",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/user-store.jsonl": "311c7c451d395788eb62753224022808badb93ad9187ea20759a6401d25b1e23",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/candidate-files.sha256": "f163ad385dac32942df551d88bcaf5396516cd99ae604e0be8f3675de85a0be8",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/summary.txt": "ca68013bc6ca8b3c411ec6423203ae86056c2aa01a1d7924fdbc4cfe25510b37"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. Exact lifecycle tests and both engine outcomes are in the linked JSONL evidence. Earlier attempts remain preserved."
  },
  {
    "id": "ownership",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "The login service returned the committed browser generation and HTTP used that generation for its cookie name on SQLite and PostgreSQL 16. Browser response reordering, stale Finish after password login/logout, browser ownership and origin validation passed; all selected tests had zero skips/failures.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -p=1 -run '^TestLoginWithBrowserReturnsCommittedGenerationForCookieName$' ./internal/auth (SQLite and PostgreSQL 16)",
      "go test -race -json -count=1 -parallel=1 -p=1 -run '^(TestSSOBrowserRoutesPreserveAttemptAndCookieOwnership|TestSSOBrowserCallbackDeliveryUsesNewestGeneration|TestRequestOriginMatchesRejectsEmptyValue|TestPublicSSORoutesAreExactAndReadOnly|TestEffectiveRequestOrigin.*)$' ./internal/auth/httpapi ./internal/auth/httpmw"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/login-generation-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/login-generation-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/httpapi-httpmw.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl": "ee02da869199a4071cdb1e4065c01e8b440a8befdfe5e40197a542a6afff5573",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl": "abc52a4b5cdd16bb175a82ba9748ff8e14ca6abe845ebe9bd7409d123fb6e312",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt": "4ddf74ac7a38be7bddfb38096316381b3b68b79deca069315aceacf0d9a502f9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt": "422ae61797c2570352606e204e5921cfd17d57d5c858a1dee7ee881c273fbcd1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/login-generation-sqlite.jsonl": "8a994e4742fc33100b01e32105c245bb4e311c4ece93e21fc8cc04957e18569e",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/login-generation-postgres.jsonl": "6337d84ac25efb2e6e65f1f898d77ece38eb386383685ba73de834e45f738933",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/httpapi-httpmw.jsonl": "377d404d37c83c41281c14a1fef714bd7359c9dd00b4a6336368b0f93926d906",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-http-and-login-generation-final/summary.txt": "31fdc7b38ad97b904797388edc13f92fc2eaa70369b77777ab4c50c3012dfe0c"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. This includes the generation-race regression and browser response-ordering controls. Earlier attempts remain preserved."
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "SQLite and PostgreSQL 16 auth recovery races and storage checks passed. Dedicated disposable PostgreSQL 16.16 and 18.6 recovery suites each recorded seven test run/pass events plus package pass and zero skips/failures. They verified the exact old backend peer PID and same usable connection survive refusal, refused without mutation under the ordinary app role, covered ordinary/privileged late connections and unrelated DB availability, distinguished actual lost connection from explicit rollback, and resolved lost commit acknowledgement by operation ID in a fresh proven window. Writer schema validation rejected version-one schemas missing mode/guard or required index without repair/reset and kept catalog read errors distinct. Standard DSN-only launcher invocation exited 0 with its specialized case skipped only at the explicit fixture gate.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -p=1 -run '<selector in selector.txt>' ./internal/auth (SQLite and PostgreSQL 16)",
      "go test -race -p=1 -parallel=1 -trimpath -tags fts5 -count=1 -json -timeout=30m -run '^TestOfflineRecoveryPostgresFence$' ./internal/launcher (disposable PostgreSQL 16.16 and 18.6)",
      "go test -json -count=1 -run '^(TestSSOSchemaReplayInsideExistingTransaction|TestSSOSchemaRejectsIncompleteVersionOneWithoutRepair|TestSSOSchemaRejectsBrokenVersionOneIndexWithoutRepair|TestSSOSchemaCatalogReadFailureIsNotTreatedAsAbsence)$' ./internal/auth/store"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg16.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg18.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg16.summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg18.summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/preflight-pg16.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/preflight-pg18.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/prior-helper.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/store-schema.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/user-store.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/preflight-pg16.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl": "ee02da869199a4071cdb1e4065c01e8b440a8befdfe5e40197a542a6afff5573",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl": "abc52a4b5cdd16bb175a82ba9748ff8e14ca6abe845ebe9bd7409d123fb6e312",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt": "4ddf74ac7a38be7bddfb38096316381b3b68b79deca069315aceacf0d9a502f9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt": "422ae61797c2570352606e204e5921cfd17d57d5c858a1dee7ee881c273fbcd1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg16.jsonl": "a3ec93ef6a5384bc61452dd4aef988e8f3ccb7d4a1fab76289b36820a716d16f",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg18.jsonl": "c460a0f71bf029fe50fbc06d3a9b593fe648d50ca6a83f869b998a598516cb46",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg16.summary.txt": "b0ee2a2b48417d606238b26b41927e54eb90ef20ad9baf478fd7dc6eb87246a8",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/recovery-pg18.summary.txt": "230436fa525c9cf7c8d57b46358a44fc8a499648bce79fed7f1ead7b72e523d5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/preflight-pg16.txt": "603b2cb4b825d289dfb091cf21b86d476f3327dc1a96646cae281158808c81b2",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/preflight-pg18.txt": "645c21a0431e87e69c9a1c159a3472618f6cf3988f1c67a8b261b98be57c71f4",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-recovery-pg16-pg18-final/prior-helper.txt": "26d6ce434e6a377af3139ab8ecd4857d2cd0673e2ab8eb53a82c21d9d40fdbaa",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/store-schema.jsonl": "103b1390092bd2871e23a8a7ac23eacf8e428d7d149962d27d70b3fc9ee0a505",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/user-store.jsonl": "311c7c451d395788eb62753224022808badb93ad9187ea20759a6401d25b1e23",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/preflight-pg16.txt": "049d53dddd4a171fa7e34a3e9e6a4a9be93389dca1918d38d06e54b9804d5387",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl": "de159517d04102628cd35983e6c013d2a7b8d21996658a1d31245acaec75b0f5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt": "8136a8e4f63215c525b8367fa34a3fdaf6aed0e1bbb7b3f0499570af3c4107ba"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. Offline PostgreSQL admission closure/restoration was controlled by the DBA fixture on disposable clusters; application code never changes that setting or terminates peers. Earlier attempts remain preserved."
  },
  {
    "id": "legacy",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "Private v2 contract/default tests passed 147 test events with no skips/failures. The real plugin fixture adapter propagated the host nonce and rejected approval revision revocation during RPC. Boot discovery, v1 bridge and production legacy-default tests passed on SQLite and PostgreSQL 16. The normal DSN-only launcher regression exited 0 with its specialized recovery case gated explicitly; the ten-cell populated matrix retained legacy startup, login, cookies and PAT behavior.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -p=1 -run '^(TestSSOV2Contract|TestSSOProvidersPreservesLegacyPublicDefault)$' ./internal/plugins",
      "go test -race -json -count=1 -parallel=1 -p=1 -run '^(TestPluginSSOBridgeSessionCookieName|TestProductionSSOModeAcceptsLegacyAndRefusesActive|TestSSOProvidersForBootUsesSeededHostBinding|TestSSOProvidersForBootGuards)$' ./internal/backendapp (SQLite and PostgreSQL 16)",
      "KANDEV_TEST_POSTGRES_DSN=<standard DSN> go test -json -count=1 ./internal/launcher (specialized SSO fixture variables unset)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/backendapp-lifecycle.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/summary.txt": "898463745b07bca595593679c35b57e60053263fba28f6ac53397d19072da2bb",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/backendapp-lifecycle.jsonl": "f25b13b80137464b0fa37cb2a5f36d86752e003eea5546642871231d9e7c0ba9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-sqlite.jsonl": "29ecac717bcbaff995f2ca2e36f18593c00c61aeba90668f9a65a9a3ce42bb06",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-postgres.jsonl": "174d451d2a47fabc561c43f431f8957b4c82f8ac931efd78655b9f7985ea2e69",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/summary.txt": "3ce912f49ad9436a57cd5a31f5997b1e7eb212c29e16f9ea25ad5f603fa2eeb6",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl": "de159517d04102628cd35983e6c013d2a7b8d21996658a1d31245acaec75b0f5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt": "8136a8e4f63215c525b8367fa34a3fdaf6aed0e1bbb7b3f0499570af3c4107ba",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl": "e42c1da07976c4bb2caca5cc96b4e376340fb0ff0c4cdb29a899eb4e516cce01",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json": "94ecb89b1860c47e8bd8fef5eee3d74c2a4f453eeeab6bb22e3d3662f3f716a6"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. Active v2 remains test-only; the current production path retains legacy-default behavior. Earlier attempts remain preserved."
  },
  {
    "id": "operator",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "On both engines, direct linking by an eligible privileged local account was denied; demotion, explicit link and fresh mapped-admin sign-in preserved the account ID, workspace ownership/history and independent verified recovery operator. Mapped admins, PATs, legacy/unproven sessions and non-operator admins were denied auth/tenancy boundary flag changes, native plugin-management operations, privileged account creation/promotion, recovery-authority changes and last-operator removal. Concurrent removal/demotion races retained a usable local password admin and, with tenancy on, a local operator. Webhook relay tests stripped session-generation and SSO browser cookies.",
    "commands": [
      "go test -race -json -count=1 -parallel=1 -p=1 -run '<selector in selector.txt>' ./internal/auth (SQLite and PostgreSQL 16)",
      "Host-boundary JSON probe suite for plugin management, runtime flags, mapped-admin HTTP denial and generation/SSO cookie stripping.",
      "go test -race -json -count=1 -parallel=1 -p=1 ./internal/authz ./internal/org ./cmd/kandev"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-host-boundaries-final/host-boundaries.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-host-boundaries-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-authz-org-cli-final/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-authz-org-cli-final/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-sqlite.jsonl": "ee02da869199a4071cdb1e4065c01e8b440a8befdfe5e40197a542a6afff5573",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/auth-postgres.jsonl": "abc52a4b5cdd16bb175a82ba9748ff8e14ca6abe845ebe9bd7409d123fb6e312",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/summary.txt": "4ddf74ac7a38be7bddfb38096316381b3b68b79deca069315aceacf0d9a502f9",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-auth-lifecycle-final/selector.txt": "422ae61797c2570352606e204e5921cfd17d57d5c858a1dee7ee881c273fbcd1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-host-boundaries-final/host-boundaries.jsonl": "3ff2c65e0c92a9d67ae822453a6495380b16d806348d0308f343c2a387ec6bcf",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-host-boundaries-final/summary.txt": "6f67d522e32c3065748283d6731c05212fe9e323c350db57a664dc9324c92e56",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-authz-org-cli-final/output.jsonl": "6e5b3d25cebd0d47cf6acbfa3a82ce7139bcaa69a3bd17f1d53c9a6413b523c1",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-authz-org-cli-final/summary.txt": "3bc7b86642eca3745d602e3b58c4df3143207b9f3673c680ab3da119c790d0b6"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. This includes local-authority controls and positive local recovery/operator controls. Earlier attempts remain preserved."
  },
  {
    "id": "intermediate",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "Durable mode remained legacy by default. Current boot discovery, bridge and production mode selectors passed on SQLite and PostgreSQL 16; seeded v2 declarations did not activate public login or alter credentials, sessions, settings or provider discovery. The DSN-only launcher call no longer fails and skips its recovery fixture only when explicit specialized inputs are absent. All ten order 02 compatibility cells passed without skips.",
    "commands": [
      "SQLite and PostgreSQL 16 backendapp bridge/boot/production-mode race selectors.",
      "go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp (pinned #5950 prior source and disposable PostgreSQL 16)"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-sqlite.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-postgres.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/summary.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-plugin-approval-final/plugin-approval.jsonl": "b9e9185efb50c57a0880ec8d2788f24ce22801d59bb877d083d3d34e87db613b",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-sqlite.jsonl": "29ecac717bcbaff995f2ca2e36f18593c00c61aeba90668f9a65a9a3ce42bb06",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/backendapp-postgres.jsonl": "174d451d2a47fabc561c43f431f8957b4c82f8ac931efd78655b9f7985ea2e69",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-backendapp-lifecycle-engines-final/summary.txt": "3ce912f49ad9436a57cd5a31f5997b1e7eb212c29e16f9ea25ad5f603fa2eeb6",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/output.jsonl": "de159517d04102628cd35983e6c013d2a7b8d21996658a1d31245acaec75b0f5",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-launcher-dsn-only-final/summary.txt": "8136a8e4f63215c525b8367fa34a3fdaf6aed0e1bbb7b3f0499570af3c4107ba",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl": "e42c1da07976c4bb2caca5cc96b4e376340fb0ff0c4cdb29a899eb4e516cce01",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json": "94ecb89b1860c47e8bd8fef5eee3d74c2a4f453eeeab6bb22e3d3662f3f716a6",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/summary.txt": "b4061cd9a4dacfff3bf9a43334da3a781aff534608a37653abe79890e042dc91"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. The matrix and explicit launcher gate preserve ordinary startup and legacy login behavior. Earlier attempts remain preserved."
  },
  {
    "id": "upgrade-02",
    "attempt": 2,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713-dirty",
    "digest": "812fe17007658d192de5bb9e17af741f6e842e71bf3efd71bfd84fd7d0b897ff",
    "observed": "Pinned #5950 baseline and current candidate passed all ten order 02 compatibility cells on SQLite 3.51.1 and PostgreSQL 16.16 with eleven expected test passes and zero skips/failures. Each cell records baseline, upgrade, two restarts, unsupported opt-in, pre-commit interruption and two retries, post-commit/pre-version-ack interruption and two retries, and matched prior restore. Read-only schema checks and outer rollback passed on both engines; SQL guard and persistence-store conformance passed. The report pins prior/candidate revisions and asserts all named cells/checkpoints.",
    "commands": [
      "KANDEV_SSO_UPGRADE_ORDER=02 KANDEV_SSO_UPGRADE_PRIOR_SOURCE=<pinned #5950 source> KANDEV_SSO_UPGRADE_PRIOR_BINARY_OUTPUT=<task-owned prior-binary directory> KANDEV_SSO_UPGRADE_REPORT=<attempt report> KANDEV_TEST_POSTGRES_DSN=<disposable PostgreSQL 16.16 DSN> go test -p=1 -parallel=1 -trimpath -tags fts5 -timeout 45m -count=1 -json -run ^TestSSOUpgradeCompatibility$ ./internal/backendapp",
      "go test -json -count=1 -run schema replay, incomplete version-one, broken-index and catalog-read-failure cases ./internal/auth/store",
      "go run -p=1 -trimpath ./cmd/sqlguard ./internal; go test -p=1 -parallel=1 -trimpath -race ./internal/persistence/storeconformance -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/prior-source.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/preflight-pg16.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/candidate-files.sha256",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/store-schema.jsonl",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard-conformance-final/summary.txt",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard-conformance-final/storeconformance.stdout.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.jsonl": "e42c1da07976c4bb2caca5cc96b4e376340fb0ff0c4cdb29a899eb4e516cce01",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/upgrade-02.json": "94ecb89b1860c47e8bd8fef5eee3d74c2a4f453eeeab6bb22e3d3662f3f716a6",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/summary.txt": "b4061cd9a4dacfff3bf9a43334da3a781aff534608a37653abe79890e042dc91",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/prior-source.txt": "087812ab93aae31e8879a8691dbe6abd0b81d9cae397bc7e5b9c7417dfbf00f3",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-upgrade02-refreshed/preflight-pg16.txt": "fc2bba60209a1a6e9a1bc033e8c437b0b55751edb97f8b5a311af2daa2731905",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/candidate-files.sha256": "f163ad385dac32942df551d88bcaf5396516cd99ae604e0be8f3675de85a0be8",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-candidate-inputs-order02/summary.txt": "ca68013bc6ca8b3c411ec6423203ae86056c2aa01a1d7924fdbc4cfe25510b37",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-storage-and-backendapp-final/store-schema.jsonl": "103b1390092bd2871e23a8a7ac23eacf8e428d7d149962d27d70b3fc9ee0a505",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard-conformance-final/summary.txt": "957ad58251b8c17b2560d29d9699ffd52f00f5f57797a8ed2ef97a66fc29c995",
      "~/.cache/kdev-control/runs/team-sso-02-revalidation/attempt-20261218T-sqlguard-conformance-final/storeconformance.stdout.log": "79772cfd2d9f5b8c248c2e30d5c181b11178301b373f717b1cbc6cbf04738b13"
    },
    "verdict": "pass",
    "resolution": "Current post-review candidate proof. Fresh ten-cell report has strict expected-cell and no-skip assertions. Earlier attempts remain preserved."
  }
]
```
