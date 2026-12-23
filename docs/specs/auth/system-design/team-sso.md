---
status: draft
system: auth
requirements:
  - REQ-AUTH-SSO-001
  - REQ-AUTH-SSO-002
  - REQ-AUTH-SSO-003
  - REQ-AUTH-SSO-004
  - REQ-AUTH-SSO-005
  - REQ-AUTH-SSO-006
---

# Shared sign-in and team access design

[Proposed decision](../../../decisions/2026-12-15-host-owned-team-sso.md) amends [0050](../../../decisions/0050-plugin-external-auth-capability.md) upon adoption. Auth owns the vertical contract. Plugins supply verified facts, organization units supply inheritance and authz enforces resource permissions.

## Trust and exchange (REQ-AUTH-SSO-001, REQ-AUTH-SSO-006)

The following v2 behavior applies after the coordinated switch below. Before activation the only live v2 controls are isolated operator preparation and validation. No v2 sign-in or grants.

**Operator predicate.** Require an active account with a usable local password, no live external link, a local password session and fresh password proof for sensitive mutations. With tenancy off require the persisted manual admin role. With tenancy on require persisted IsOperator and an active home tenant. Never infer either from the effective role, a PAT, a legacy session or mapped elevation. Inert historical rows do not count as links. Use a separate unlinked authority for preparation. Recheck under lock. Require this predicate for provider reads and writes, approval, activation, policy and mapping edits, native trust changes, relevant flags, recovery tests and changes to recovery authorities. Enforce at every HTTP and socket entry point, including indirect promotion or reset through user management. Deny unauthorized writes before effects. Offline recovery requires host access and an eligible local authority target, never a remote admin override. The offline switch and enrollment verify the same stored authority and fresh local password at the console in place of a browser session.

Require ModeEnabled, completed local setup, explicit canonical HTTPS origin, one approved native package digest and plugin ID, auth capability, v2 handshake, pinned HTTPS issuer and authorization endpoint, client ID, secret reference, group claim configuration and fixed active org ID (explicit single-instance scope when tenancy is off). No request-selected tenant. Reject changes of tenant, issuer or client identity in place. Disable and clean up before a new binding. Limit initial deployment to one active binding. A flags or tenancy change invalidates attempts and requires revalidation before reuse.

Verify operator-only protections for native install, update, config and flag paths affecting this boundary before enabling. Reject pending edits from an earlier authority at commit. Verify actual loaded revision against approval at activation, discovery, start and commit. Installation with auth off confers no trust. If native code can be replaced outside this boundary by an untrusted tenant, block rollout. Digest binding cannot sandbox native code.

Extend the Plugin service in pluginsdk/proto/kandev/plugin/v1/plugin.proto with optional StartAuthV2 and FinishAuthV2. Require declared auth plus manifest auth_contract=2 and supported RPCs. Unimplemented means unavailable. Example logical payloads for a single call pair follow. Random values are abbreviated.

```json
{"version":2,"binding":"b7","revision":4,"attempt":"a9","issuer":"https://id.example/oauth2/default","client_id":"web7","redirect_uri":"https://team.example/api/v1/sso/b7/callback","state":"r1","nonce":"n2","group_claim":"groups"}
{"attempt":"a9","authorization_url":"https://id.example/oauth2/default/v1/authorize?client_id=web7&response_type=code&scope=openid%20email%20groups&redirect_uri=https%3A%2F%2Fteam.example%2Fapi%2Fv1%2Fsso%2Fb7%2Fcallback&state=r1&nonce=n2&code_challenge=c3&code_challenge_method=S256"}
{"version":2,"binding":"b7","revision":4,"attempt":"a9","state":"r1","code":"q4"}
{"version":2,"attempt":"a9","issuer":"https://id.example/oauth2/default","subject":"00u7","email":"a@example.org","email_verified":true,"display_name":"A","groups":{"status":"complete","values":["team","platform-admin"]}}
```

The host passes only typed fields. Plugin private configuration resolves the bound secret. Plugin holds nonce, redirect, revision, state and PKCE verifier per attempt for at most five minutes, consumes once and fails closed on restart. Host validates exact endpoint and unique expected redirect, client, state, nonce, code flow and S256 parameters before redirect. Apply [OIDC Core](https://openid.net/specs/openid-connect-core-1_0.html#IDTokenValidation) and [OAuth security BCP](https://www.rfc-editor.org/rfc/rfc9700.html). Plugin uses bounded TLS discovery and exchange with approved destinations, blocks arbitrary redirects and private network pivots, checks issuer, allowed signing algorithm, signature against issuer keys, audience, authorized party, expiry, issued time and nonce. Reject mismatched UserInfo subject. Never send tokens, cookies, role, org, unit or Kandev credentials across this interface.

Use a success/error oneof. Examples of non-success results are `{"error":"unavailable"}` and `{"error":"invalid_token"}`. Host requires matching version, attempt, exact issuer, nonblank opaque subject, verified valid email and present group envelope. Only complete is usable. Represent complete empty by present complete envelope with zero repeated values. Missing envelope, unspecified status, partial, overage, malformed elements, opaque pagination, timeouts and unproven completeness fail even for admission by domain. Plugin must establish provider-specific completeness for the configured group universe or report incomplete. No coercion, trimming or case folding of group IDs. Deduplicate exact values. Proposed caps of 256 groups, 256 UTF-8 bytes per ID and 128 KiB per response reject overflow without truncation. No generic webhook fallback. In activated mode always consume and reject X-Kandev-Auth-Login and strip plugin Set-Cookie.

## Browser and identity (REQ-AUTH-SSO-002)

Filter SSOProviders and auth.ssoProviders to approved host entries. GET /api/v1/sso/b7/start begins anonymous login only. POST /api/v1/sso/b7/connect requires same-origin CSRF protection, current cookie session and fresh local password proof. No PAT linking. GET callback accepts one code and state or terminal denial. Validate canonical routing via trusted proxy policy, never construct redirects from arbitrary headers. Use fixed local destinations, no-store, no-referrer, host-only Secure HttpOnly SameSite=Lax cookies scoped by instance. Reject wrong origin without touching canonical cookies.

Persist hashed random state, separate browser secret, operation, provider revision, expiry, current user/session or anonymous marker and browser generation. Establish browser identity before start. A cross-site or origin-mismatched start is rejected without changing cookies or canceling existing attempts. Serialize ownership changes for that browser across password, logout, connect and SSO, advancing generation even when a session disappears. Atomically claim once before RPC, then compare generation and session again under lock at commit. A newer same-origin start invalidates only earlier attempts for that browser identity. No lock during network calls. Expired, replayed, swapped, logged-out, canceled and obsolete attempts fail without issuing or clearing a session. Require a fresh start after failure. Return generic localized denial (403), invalid attempt (400) or retry (503) even if storage is unavailable. Never echo plugin text.

Example operator policy at revision 4 follows.

```json
{"org":"o1","domains":["example.org"],"admit_any":["team"],"admin_any":["platform-admin"],"rules":[{"id":"m1","group":"team","unit":"shared","role":"maintainer"}]}
```

Require at least one admission constraint. AND configured classes, exact normalized email domain without subdomains, OR within a class. Admin does not imply admission. For domain-only admission complete empty yields member and no grants. With required team missing, deny with no refresh. Check current tenant status and user active state on every path. Store unique (binding, issuer, subject) and (binding, user) in sso_links. Existing link wins independent of email changes, never mutate local email or transfer a link. Ordinary login for an unknown subject with any normalized email collision fails generically. Only the authenticated connect operation may proceed against the caller’s own account. Explicit connect requires same verified account email, same tenant, eligible local member and no conflicting link. Save only the link, then require a fresh SSO login for grants. No guest, manual admin, operator or recovery account connections. Provision new member with org and personal unit, no local password. Prevent adding a local password to SSO-only users by ordinary reset.

Keep manual role as baseline. Store mapped admin separately per link, combine with member at identity resolution and management reads. Never set IsOperator. Exclude managed elevations from recovery counts and guard instance-wide controls from mapped admins. Reject conflicting manual promotion while linked until operator disconnect. Require an active independent local password admin for the tenant and local instance authority when applicable. Verify password login before activation. Serialize disable, delete, demote, reset, link and policy writes against the same recovery invariant including self-action guards. Preserve password sign-in. Host-local recovery uses an audited offline command with exclusive DB access, immutable eligible local authority ID and interactive password input. Rotate only that credential, revoke its sessions and tokens, reject absent, ambiguous, disabled or ineligible targets. Never bootstrap, unsuspend or change roles.

## Grant storage and refresh (REQ-AUTH-SSO-003, REQ-AUTH-SSO-004)

Leave unit_members and direct workspace rows intact. Add sso_unit_grants keyed by (binding, link, rule), with tenant, user, unit, role and policy revision, indexed by user and unit. Enforce referential consistency, restrict deletion of referenced units until unmapped and cleaned. Only same-scope standard units and viewer, collaborator or maintainer are valid. Reject unknown roles, root, personal, foreign, missing or ambiguous targets on save and commit. Keep SetMember and RemoveMember manual. Combine sources in ListMembers, AncestorRoles, UserRoles and AncestorMemberIDs, including bulk visibility and assignment. Rank by authz role order before collapsing per unit. Exclude personal paths from managed inheritance. ResolveWorkspace remains authoritative, including cross-org denial and owner checks. Never copy grants onto workspaces or change team_managed.

Allocate a monotonic attempt start sequence under the auth guard before adapter I/O. Preserve browser generation, same-browser attempt ownership and single-use reservation. At Finish, take the existing dispatch read pin after the RPC and run one `WithAuthMutation` transaction across auth, users, orgunit and audit. Recheck mode, current approval and binding revision, browser and predecessor, scope, deletion intent, active account, admission and valid rule targets. Compare the attempt sequence to the last committed refresh or revocation for the link and the account revocation watermark after resolving the subject, including when its account was unknown at Start. Require a strictly newer sequence. Keep timestamps for expiry and audit. Use sequence order across browsers.

Resolve or provision the account and link under existing uniqueness and recovery checks. A connect only writes the link. For an admitted sign-in, evaluate exact group IDs against server-owned rules, keeping each matching rule as an independent source. Replace the mapped admin bit and the full managed set for that link, including the zero-rule result. Update its authority, ordering and audit, invalidate prior user sessions on access change and create the new session in that transaction. Issue the cookie and publish revocation notifications after a confirmed commit. An uncertain commit requires the matching durable success operation and current session for delivery. A uniqueness conflict or unresolved outcome requires a fresh attempt. Denial or failure may consume the attempt and records a separate redacted outcome. It leaves the existing link, grants and credentials intact.

### Authority deadline and revocation

Persist verified_at and valid_until on the link snapshot shared by mapped admin and unit sources. Use trusted host verification time, with valid_until = verified_at + eight hours, never later because of delayed commit. Cap the new SSO session at that deadline independently. A later successful SSO login replaces the snapshot for all eligible credentials but never extends a prior session. An expired or revoked snapshot must be replaced even when group membership is identical. Password login, PAT creation or use, connection, denied admission, partial groups, temporary outage and inactivity never advance the deadline. Group loss without admitted refresh may therefore leave access for the remaining interval only. No polling.

Apply the same snapshot predicate before combining unit sources and projecting admin in `ResolveSessionToken`, `ResolveBearer`, `ResolveUserIdentity` and management checks. PAT scope intersects current authority. Keep the persisted manual role independent. For a protected write relying on managed authority, recheck inside its writer transaction under the policy and revocation locks and require a current deadline and generations at commit. A write committed before revocation remains. On sockets recheck on message dispatch, subscription and actual send, including queued events. Close affected sockets on post-commit revocation and with an idle connection timer at the deadline. Include the revoked revision or generation in the notification so a delayed notification leaves newer eligible connections open. The per-use check covers missed notifications. Any cache must be revision and generation keyed and expire by the snapshot deadline. Expired rows remain for audit. Eligible local sessions and PATs retain independent rights.

On policy edit including mapping deletion, binding disable or trust withdrawal, atomically advance binding revision, invalidate attempts and revoke prior managed authority for the binding. Disabling a user advances their generation and watermark, invalidates attempts, revokes sessions and tokens and closes sockets. A selected link revocation advances the link generation and watermark while preserving manual access. Use the same sequence allocator as Start and commit these fences under the auth guard. Re-enable restores eligibility for manual rights and requires fresh admitted SSO for managed rights. Disconnect or retirement revokes affected credentials, deletes affected managed sources and preserves manual rows. Disable a sole-identity account first and tombstone its subject against reprovisioning.

Record actor or attempt ID, binding and revision, tenant, ordering information, outcome code, source IDs, role changes and timestamp. Audit policy changes, suspension, revocation and recovery. Exclude codes, state, raw claims, group names, secret values and callback query strings, including from proxy logs. A failed success audit aborts the transaction.

### Bound configuration and secret changes

Compute the live config digest from canonical validated settings on the host. Include issuer and endpoint settings, client ID, canonical redirect, scopes, group claim and source, coverage confirmation and the bound secret reference and verifiable slot revision. Compare effective config and loaded package identity with the approved tuple for discovery, before Start and Finish dispatch, after the RPC and under `PinSSOV2Binding` for commit. Require matching durable approval and live inputs before granting managed authority. Missing or drifting inputs fail the managed path. Use `secrets.ValueRevisionReader` for slot metadata. Keep plaintext and secret-derived hashes out of approval and evidence.

For any mutation that can affect those inputs, take the host configuration/dispatch write fence and then the auth guard. Revalidate independent local operator authority and expected revision. Commit suspension, an advanced revision, pending write identity and a redacted audit before the first settings or vault write, including a same-slot replacement with identical config bytes. Keep approval fenced through writes, compensation and runtime publication. If suspension cannot commit, abort before configuration effects. If a later write fails, use existing config/vault rollback where possible and keep the new revision suspended across restart. Reapproval requires live readback and fresh local proof. Bind completion to the pending write identity and revision. An abandoned write requires verified recovery under exclusive configuration ownership before clearing it. A Finish that pinned and committed first is invalidated by the later suspension. A Finish that reaches commit after suspension cannot publish a session or grants. Legacy mode keeps its current config semantics.

### Unit grant projection and deletion

Order 03 gives the organization-unit store ownership of `sso_unit_grants`, `sso_unit_link_authority` and `sso_unit_user_grant_generations` under `sso_unit_grant_schema_version`. The `requiredstores` catalog initializes `user` before `auth` and `organizations`. Make `organization-units` depend on both `auth` and `organizations`. Run the expansion after those owners and the base unit schema, even when auth is off. Add and validate the tables, keys, references and indexes in one transaction on the immediate SQLite writer or under a namespaced PostgreSQL transaction advisory lock. Reinspect after locking and commit the marker with the DDL. Order 02's auth schema version and rows retain their existing contract.

The link snapshot stores the binding revision, trusted verification time, nullable deadline, link generation and captured user generation for one v2 link. The user-generation row is explicit for managed authority. Each grant records its binding, link, rule, account, scope, target unit, source role and captured revision and link generation. Index account and target-unit reads. Initial expansion creates empty tables. Only explicit verified authority can populate them.

For every managed read, require enabled auth and durable active SSO, a current enabled and approved binding revision, a matching existing link and account, an active user and applicable active tenant, and matching snapshot and user generations. Use one UTC evaluation time and require `verified_at <= now < valid_until` and `valid_until - verified_at <= 8h`, per the [shared deadline](#authority-deadline-and-revocation). Absent or malformed authority is ineligible. Old generations remain ineligible after re-enable. Instance scope applies only with tenancy off and only to unscoped units and workspaces. A retained tenant assignment under order 02 conveys no managed reach into tenant trees when tenancy is off. With tenancy on, require a nonempty matching organization for the binding, account, grant, units and destination workspace. Resolve current unit IDs and placement. Filter out protected targets, personal ancestors, broken paths and scope mismatches before reducing roles. Apply the same predicate to unit membership, single and bulk reach, assignments and reader audiences. Preserve source origins through those checks and apply the shared workspace-role ordering.

Use the same database and `db.Pool.Writer()` handle for both stores. Auth owns verification, revocation and the transaction boundary. Orgunit uses the `*sqlx.Tx` from `WithAuthMutation` for authority and grant writes or readback. Within the database acquire `auth_mutation_guard`, binding, scoped organization, browser, account and link, then affected units in ID order. Keep unit-only transactions off the auth guard. Order 04 consumes the 03 snapshot for both mapped-admin and unit authority. [SQLite transactions](https://www.sqlite.org/lang_transaction.html), [PostgreSQL locking](https://www.postgresql.org/docs/18/explicit-locking.html)

Restrict unit deletion with a database reference from the managed grant to its target. Check references before deleting manual rows in the unit transaction. In `org.Service.Delete`, check tenant references before workspace, account or secret cleanup, and recheck in `DeleteByOrg`. These checks include expired and revoked grants until their references are cleared. Return HTTP 409 for an authorized delete request with the message “Remove the SSO mappings or managed grants for this unit or organization, then retry.” Keep private policy data out of the response.

Under the shared auth-to-unit lock order, recheck tenant, deletion authorization and scoped references before committing a durable deletion marker. Count already-marked tenants as deleting when enforcing the last-tenant rule. Rule targets have restricted unit references even with zero grants. Every affected grant or policy writer checks tenant eligibility and absence of the marker in its transaction. The marker survives interruption and fences new references while existing workspace, account, secret and unit cleanup runs idempotently. An authorized retry resumes by the same tenant ID. Recheck references and remove the marker and tenant in the same final transaction. Retain the unit restriction.

Order 04 owns the scoped, audited operator API for removing or retargeting the selected rule, clearing a selected revoked link's grant references or retiring the selected binding through the existing fresh-local-operator controls. Remove only references associated with that action. A remaining current rule target still blocks deletion and is cleared through a rule or binding change. Preserve unrelated and manual rows and apply the existing binding-revision invalidation policy. For deletion, order 03 adds the guard and proves scoped cleanup with seeded data. Order 04 uses isolated seeded v2 coverage for the writers. Production use requires the order 07 gate.

## Surfaces (REQ-AUTH-SSO-005)

**Policy and preparation (005.1, 005.3).** Access Control uses the redacted
`/api/v1/sso/admin/bindings` contract and conditional policy writes. Reuse
`WithSSOControlMutation` and same-origin checks for draft, approval and
revocation. Create the initial disabled, unapproved draft in the existing
binding and revision tables in legacy mode. Validate targets under the
deletion fence. Live policy writes register current rule references. Order 07
registers validated staged references under the cutover lock.
Show the host-derived callback and vault presence. Link to the adapter's
generated settings for write-only replacement. Check recovery with fresh
local proof against current authority. Save and approval leave the mode and
browser generation intact. Only the offline cutover can expose staged sign-in.

Store `coverage_sha256` on binding revisions in an additive auth schema
version. Empty means unapproved. Compute SHA-256 over the canonical JSON
array of sorted, deduplicated exact group IDs from admission, org-admin and
unit rules. Preview changes against the saved policy. Coverage is a
separate part of the approval tuple alongside
package, live config and slot revision. A source coverage checkbox in adapter
settings is an input to that review. The operator confirms the displayed
set on the current revision. Under the existing fence, re-read config,
package and vault revision and compare that confirmation to the server's
recomputed set. Deny missing or mismatched approval in discovery, dispatch,
commit and managed authority. A changed set saves a suspended revision,
invalidates attempts and revokes managed authority in the policy transaction.
Keep suspension on later saves until explicit reapproval. A real same-set
edit carries valid coverage forward and still advances the policy revision.
Reapproval permits fresh attempts without restoring old grants. Order 06
checks the contract with the packaged adapter.

**Member views (005.2, 005.4).** Extend the guarded unit-directory response
for unit managers with separate manual and managed source details and
the server-evaluated effective role at that unit. Use one evaluation time
and the existing eligibility predicate. Retained inactive sources are
informational. Existing effective-member consumers keep their projection.
Access Control uses link readback for scoped managed revocation. Account
Security reads only the signed-in member's connection eligibility or status.
Use a same-origin password form for connect and fixed clean host destinations
for browser outcomes. Correlate cancellation to the browser's owned attempt
and consume it under the same guard as Finish. Redirect with only a coarse
outcome. Keep existing API errors and legacy login behavior compatible.

**Responsive interaction (005.5).** Reuse shared form state and settings
primitives across layouts. Phone rule editing uses a focused full-height
view with one scroll owner. Keep localized feedback, focus return and
touch actions usable at narrow widths. See the [work order](../../../plans/team-sso/task-05-access-ui.md).

## Coordinated cutover (REQ-AUTH-SSO-006)

### Compatible expansion

AC-AUTH-SSO-006.5 applies equally to orders 01–06 and the final installation before opt-in. With auth off retain the existing unscoped installation and settings. With local auth retain password and token behavior. With legacy SSO retain plugin discovery, callbacks and links. Preserve supported tenancy modes and disabled or suspended states. Do not initialize setup, require a provider, rewrite existing identity or grant rows, change credential validity or advance browser generation on upgrade.

Serialize additive migrations on the database writer. Within one transaction per version create missing tables, nullable or compatible defaulted columns and indexes, verify their expected shape, then record completion in the same commit. A retry after interruption rechecks the committed version and shape, rolls forward only missing steps and never duplicates sources, resets mode or reapplies session invalidation. Do not drop or repurpose legacy fields. Keep provider configuration and compatibility checks outside ordinary startup. A failed optional prerequisite disables only the opt-in. Report the reason and remediation to the operator and continue serving the proven current mode. Distinguish unsupported opt-in from damaged activation metadata. An ambiguous committed security state requires recovery from verified state, never a guess that v1 is safe.

Orders 01–06 remain deployable independently in sequence. Add only backward-compatible schema, including an explicit legacy mode initialized once by the order 02 migration. Treat unversioned browser sessions as generation zero while legacy mode is active. Schema version never selects v2. Until order 07 there is no production transition writer. Keep existing boot discovery, webhook bridge, session resolution, local login, PATs and setup unchanged. New adapter uses private RPCs only. Test v2 with isolated fixtures and seeded mode, never a production bypass flag. Staged settings cannot publish buttons, issue credentials or affect authorization. Unknown, unreadable or unexpectedly missing mode after expansion fails closed. From the first expansion, mode-aware intermediate builds refuse an activated database outside test fixtures. Fence older binaries operationally before switching.

### Account preflight

Order 07 inventories every legacy identity by immutable user ID and tenant, including privileged accounts and users outside the proposed binding. Report missing, ambiguous or unusable local credentials and unproven access to the authorized operator. Block on unresolved active users. Preserve disabled users as disabled and require the same readiness check before reactivation. Verify each affected user can complete local password authentication against the current credential revision. Bind readiness to the user, role, status and credential version. Recheck the inventory under the cutover lock. Existing local-only users retain their credentials and can reconnect after reauthentication. Do not proceed if an independent unlinked operator is unavailable. Establish one through existing local administration while v1 remains usable.

For passwordless legacy users, provide a migration-only attended enrollment before activation. In a separate explicit maintenance operation under exclusive access, an independent local operator verifies the person against the organization's trusted account record and fresh proof of control of the existing legacy identity. Select the exact tenant, user ID and existing provider/subject. The user enters a new password privately at the host console. Create only a missing local identity on that user, audit the operator and target and require a successful local login. Refuse ambiguous ownership, email-only proof, collisions, existing passwords or unverified targets. Require a second independent local authority for a privileged target. If unavailable, keep legacy mode and resolve ownership or restore access through existing administration. Never grant a role, create a replacement user or relax the offline recovery command. This explicit enrollment is separate from read-only preflight and never runs on upgrade.

After activation retain v1 rows inert. Eligible members sign in locally and connect explicitly with fresh proof of both identities. A mismatch blocks connection and leaves local login intact. Guests, manual admins, operators and recovery accounts stay local. Keep ownership, manual access, setup and PAT records. Never import links by email.

### Activation and restore

Order 07 owns the sole production transition, a proposed host-local maintenance command requiring explicit confirmation by the independent operator and fresh local proof. No automatic startup, API, UI save or adapter install can trigger it. Require approved breaking-change policy, a protected database, config, keys and package snapshot outside rotation, and recorded successful activation and restore on an isolated copy using the same schema, build, adapter digest and policy revision. The rehearsal harness exercises the transactional switch and restore on a disposable database without production credentials or live traffic. It cannot change the live marker. Record its result against the candidate. Verify staged provider exchange without issuing credentials, exact trust, tenant, recovery and account readiness. Refuse missing or stale evidence. Drain traffic and stop old writers, sockets and pending callbacks before taking exclusive access and repeating checks.

In one writer transaction compare legacy mode, freeze the selected revision, reject old attempts, advance the browser session generation once, record the activation ID and candidate digest, audit and commit active mode. Reject pre-generation cookies on every path. The same durable mode gates discovery, every webhook login bridge and v2 start and finish. Check it at commit. Active mode with an unavailable or disabled adapter offers local recovery only. No automatic fallback. Reopen traffic only after read-only marker and count checks on the actual database and local and provider smoke checks.

For AC-AUTH-SSO-006.6 run non-mutating readiness checks before draining traffic. For unsupported schema or adapter, missing proof or incompatible tenancy report the failed prerequisite, retain the current configuration and direct the operator to repair it and rerun preflight. Do not force setup or a mode change. Before commit, failure rolls back the switch and preserves existing logins. Verify the unchanged marker, resume the unactivated service and check existing credentials before retrying. After uncertain commit keep traffic closed and inspect the marker. Same ID and digest already active returns success without invalidating newer sessions. Conflicting retries fail. An intact legacy marker permits a fully rechecked retry. After committed failure repair forward or restore the rehearsed matched snapshot with old binaries while isolated. Revoke restored credentials that should no longer work before reopening. Never downgrade in place. Leave writes closed during post-commit smoke checks so the matched restore cannot lose intervening user changes. Verify original settings, identities and access before admitting traffic. Stop delivery for explicit maintainer review of any unavoidable incompatibility.
