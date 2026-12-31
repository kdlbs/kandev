---
status: current
system: workspaces
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-001
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
  - REQ-WORKSPACES-ORG-SECRETS-005
  - REQ-WORKSPACES-ORG-SECRETS-006
---

# Org-owned secrets design

## Purpose and boundaries

Extend the existing secret authority, metadata, and use ledger. The [requirements](../requirements/org-owned-secrets.md) own the policy matrix; the [org ownership decision](../../../decisions/2026-12-08-org-owned-secret-authority.md) records its rationale. Source baseline is upstream `25b9bc1ad6f7a6bc0e97cebf90ee5926d3714b1c` after #5773. This design is planned behavior, not a claim of implemented support.

| Requirement | Design section |
| --- | --- |
| `REQ-WORKSPACES-ORG-SECRETS-001` | Authority and contracts |
| `REQ-WORKSPACES-ORG-SECRETS-002` | Binding and consumer integration |
| `REQ-WORKSPACES-ORG-SECRETS-003` | Delivery and subsequent admission |
| `REQ-WORKSPACES-ORG-SECRETS-004` | Automations |
| `REQ-WORKSPACES-ORG-SECRETS-005` | Settings and diagnostics |
| `REQ-WORKSPACES-ORG-SECRETS-006` | Persistence and tenant transition |

## Existing owners and implementation shape

- `internal/secrets` owns encryption, ownership, current org policy, metadata eligibility, delivery recording, and subsequent credential admission. Extend `Service`, its narrow store surfaces, and `RuntimeResolver`; do not expose org rows by widening personal `Get`/`Reveal` SQL.
- `internal/auth` supplies active current account/tenant identity. `internal/authz` owns scopes and workspace role derivation. `task.Service.WorkspaceDecisionByID` remains the workspace-reach authority; org policy adds no reach.
- `internal/org` owns the default-org transition; `backendapp` wires secrets into its existing migration/startup ordering. Its current `EnsureDefaultOrg` assigns users/workspaces only. New secret assignment must complete before tenant-scoped org-secret consumers become ready.
- Profile controllers/task service/catalog services own configuration validation and existing bindings. Lifecycle owns admitted operation context, selected inputs, delivery timing, and accepted runtime state. The LLM proxy broker owns per-operation provider egress; it must consult the same policy service.
- `internal/automation` owns saved creator, choices, grant/protected-run behavior, and trigger cadence. Web settings and hooks project the server-owned metadata and permissions.

No new service, worker, runtime, dependency, configuration owner, secret grant system, or feature flag is needed. Existing Organizations behavior remains independently experimental.

## Authority and contracts

Add `OwnerKindOrg = "org"`. New org-secret IDs use `org-secret:<uuid>`, following existing purpose-namespaced secret IDs. This classifies unavailable/deleted direct references so org failure remains closed without changing legacy personal partial-environment behavior. The prefix grants no authority; all org access still checks current identity, tenant, and policy. Existing personal/Shared IDs are unchanged; no org credentials predate this feature. Keep org rows profile-compatible with `scope = "global"`, no owning workspace, and an explicit tenant discriminator. Personal Global secrets remain personal. Add separate `access_policy` and `allowed_workspace_ids` request/metadata fields; do not overload `SharedSecretUsePolicy`. Default policy only on creation; reject empty/unknown explicitly supplied policies on updates. Omitted fields preserve stored values; explicit empty allowlist clears visible selections only under selected-workspace policy. Reject org fields on personal/Shared requests and invalid ownership/scope combinations.

Use existing `org.config.manage` plus a real active account for central CRUD/settings reveal, enforced inside the service for both HTTP and WebSocket calls. Reject synthetic identities and operator-only authority. Operator status grants no org scope; a real operator account may qualify through its separate current tenant membership and role, consistent with current main. Policy-aware workspace metadata checks require reach and evaluate eligible use separately from value management. A workspace manager can bind only an eligible reference. Profile managers may bind org defaults in their tenant without a workspace; the policy's consuming-workspace check is deferred to runtime. Configuration reference saves never decrypt org credentials or append delivery rows. Automation readability validation may verify decryption internally under existing contracts, but returns no executable value and writes no exposure row. Guarded workflow and automation environment preflight reuse source selection and indexed Git shape validation; known values retain value-dependent checks, while policy/readability-only proofs remain unresolved references rather than empty values. Strict final composition still parses actual secret-backed Git values.

Derive tenant from authoritative identity, never payload or a synthetic owner context. Exact-match assigned org IDs. Empty tenant means only the implicit single org with Organizations off and a real account lacking an assigned tenant; it is never a wildcard. With Organizations on, empty tenant is denied. Preserve assigned IDs when the flag is off; accounts with an assigned tenant remain pinned to it.

Selected-workspace updates validate every newly added/explicitly removed workspace against current reach. Read responses omit inaccessible workspace identifiers. For replacement-form clients, merge the submitted visible selection with existing inaccessible entries in the same transaction, rather than silently deleting hidden entries. An explicit policy change is an intentional org-wide revocation and can supersede all selections. Do not reveal hidden task/workspace metadata through usage or reference counts beyond existing safe redaction conventions.

Extend existing `/api/v1/secrets` CRUD/list/reveal/reference/use contracts and matching WebSocket actions, rather than add a second settings API. Add an explicit org metadata filter to list options so personal lists retain their meaning. Workspace-context picker listing returns eligible org metadata alongside its existing allowed sources. The refreshed account identity also replaces the request identity passed to native workspace and reference-privacy callbacks. A long-lived WebSocket context cannot retain former-tenant reach after the org row lookup has switched to the current tenant. Org metadata is not accessible by guessing an ID. Keep existing missing/inaccessible 404 behavior; reached-but-insufficient management yields 403. Runtime uses safe unavailable-input reasons mapped consistently across launch/automation/proxy clients. Keep user-visible store internal-ID filtering and backend control/compute credentials independent.

## Persistence and tenant transition

Reuse encrypted `secrets` rows and the existing master-key implementation. Add org tenant/access columns via required replayable migrations, plus an eligibility table keyed by secret/workspace. All org lookup/write queries constrain ownership and tenant explicitly. Keep personal/Shared query filters unchanged. A transaction commits name/value/policy/allowlist changes atomically; concurrent eligibility edits must not lose hidden entries. Use existing SQL/dialect transaction patterns and PostgreSQL locking where read-modify-write needs it. Keep secret policy locked while checking current account/workspace eligibility, including non-decrypting reference checks and later task admissions; SQLite reserves its writer before reading the snapshot. Management writes recheck the current manager after lock waits. Updates prepare the visible projection before commit and return the committed metadata and database timestamp without a fallible post-commit read.

### Authority reads under the secret lock

For `AC-WORKSPACES-ORG-SECRETS-001.5`, PostgreSQL uses one connection
throughout each guarded operation. The secret store owns the transaction and
passes a derived context to synchronous creation validation, selection merge
and snapshot checks. Bind a narrow query interface to that context in
`internal/db`, scoped to the originating SQL pool. Only the authority reads
below opt in. Ordinary calls and other pools keep their own readers. Preserve
[SQLite writer admission and separate readers](../../../decisions/2026-10-05-sqlite-writer-transaction-admission.md).

- `auth.Service.IdentityForUser` checks the active user through `GetUser` and,
  when configured, tenant status through `org.Store.Get`.
- `sharedSecretAuthorityFor` can refresh that identity again.
  `WorkspaceDecisionByID` reads `GetWorkspace`, then, where applicable,
  `orgunit.Store.Get`, `AncestorRoles` and `GetWorkspaceMember`. Identity
  overlays must derive from the callback context so the same reader reaches
  every lookup. Each store retains its own SQL and policy stays with its
  existing resolver.

Use PostgreSQL READ COMMITTED. Run fresh authority statements after the
applicable tenant, secret and workspace locks have been acquired, including
after waits. An earlier precheck cannot authorize the operation. Finish each
query before the next and discard the derived context when the callback
returns. Failed checks, cancellation or transaction errors must prevent
release and roll back pending edits. Never retry a failed transaction read
through the pool. Other contenders proceed under their own contexts after
commit or rollback. Delivery recording uses the original context after the
snapshot commits.

### Exposure and tenant lifecycle

Extend `shared_secret_uses` with an ownership discriminator defaulting to `workspace` for existing rows. Org delivery records store the consuming workspace, not the secret's empty owning workspace, plus a private tenant discriminator. Tenant identity remains available to the existing organization cleanup owner after the credential itself is force-deleted; actor or workspace lookup cannot reliably reconstruct that identity after lifecycle cleanup. Keep the historical discriminator after secret deletion; admission cannot infer deleted ownership from the absent secret. Preserve existing workspace Shared grant/owner exceptions only for workspace-owned records. Use the existing table/indexes and task admission hook, avoiding a parallel ledger or task-access system.

The default-org migration assigns only `owner_kind = org` rows with an empty tenant, after the default org exists and before org-secret serving. Assign unassigned org exposure history to the same default tenant, including history whose source value was already deleted. Use a narrow injected callback/adapter at the existing migration boundary; neither secrets storage nor migration code invents an org. Fresh creation initializes policy and tenant explicitly. Reads and replay never reset existing values. Rebuilt legacy tables must copy every new column; update `requiredstores`, `storeconformance`, and explicit-tag upgrade fixtures/manifests.

Workspace deletion removes its eligibility and existing Shared usage cleanup, preserving central values and org exposure rows. Historical workspace deletion must not erase restrictions on surviving transferred tasks. Audit enrichment authorizes the current task workspace before disclosing its current title/session/run metadata. Org-secret deletion removes value/eligibility, preserving use rows. Tenant deletion must include tenant-owned org values/eligibility/usage through its existing cleanup owner; no new broad tenant cleanup redesign. Do not add a time-based ledger purge. Normal delete retains reference checks; force delete never erases delivered-task protection. Reject copying, moving, or converting org ownership. Keep exported references non-authorizing; do not export values/allowlists. Import must validate target visibility/eligibility and retain disabled/review-required behavior where authorization cannot round-trip. Adding org_id does not implement the draft multi-tenancy spec's per-org encryption keys or per-org profile storage.

## Binding and consumer integration

Reuse `ProfileEnvVar.SecretID`, provider API-key IDs, existing executor selected-auth fields, `MCPSecretBinding`, and repository bindings. Add org-aware metadata validation at each current owner, including `validateGlobalSecretRefs`, provider-key validation, `GetBindableForWorkspace`, and `configureMCPCatalogAuthority`. Repository org-binding changes additionally require `secret.manage`; retain `repository.manage` for normal repository mutation. Unchanged unavailable references survive unrelated edits, while new/changed references must validate. Repository saves retaining Org references use the existing transactional repository-version check so a concurrent removal cannot be resurrected by a stale preservation decision. MCP updates already require their catalog revision. Preserve existing transport restrictions, selected auth modes, destination checks, merge precedence, and duplicate-input conflict vetoes.

| Consumer | Current seam | Planned responsibility |
| --- | --- | --- |
| Task profile/executor env | `environment_resolution.go`, `profile_env.go` | Carry run workspace separately from stored source scope; route org values through runtime authority even when the source has global scope. Update shell/restart paths as well as initial strict resolution. |
| Provider keys | `provider_gateway.go`, automation provider checks | Pass admitted actor/workspace/task context to the same service; preserve URL validation and auth modes. |
| Selected remote auth | `remoteauth/admission.go`, `executor_selected_auth.go`, supported credential delivery | Validate as actor with workspace context; prevent metadata success followed by personal-only reveal failure. Do not widen executor-mode forwarding or compute credentials. |
| MCP | `mcpconfig`, `mcp_secret_resolution.go` | Preserve effective transport filtering before resolution, actual operation actor, and native binding identifiers. |
| Repositories | `service_resources.go`, lifecycle repository definitions | Bind eligible org metadata; deliver only attached repository inputs through runtime authority. |
| Discovery/utility/taskless | `profile_discovery.go`, `utility_environment.go`, standalone gateway | Evaluate context actually available. No-workspace selected policy fails/skips explicitly; taskless does not mean actorless. Preserve supported no-session execution. |
| LLM proxy | `backendapp/llm_proxy_wiring.go`, secret-reference authorizer | Restore current account/tenant identity instead of reconstructing only user/role/synthetic fields; recheck org policy at each existing install/reconnect/stream authorization boundary. Protected handles retain their separate contract. Direct A1 delivery records task exposure before releasing the peer binding; A2 backend egress rechecks policy without recording a task-environment exposure. |

A narrow policy-aware resolution request extends the existing runtime service with actual operation context; do not turn generic storage reveals into implicit policy checks. Keep workspace/source scope and consuming workspace distinct so personal semantics do not change. Confirm launch metadata is installed before consumers resolve credentials, including cold recovery and retained bindings. Provider exclusions during recovery use the native profile resolver: a dynamic logical profile resolves its persisted concrete execution candidate; a missing candidate fails closed. Fixed profiles retain their normal resolution. For authenticated taskless calls, evaluate actor/tenant and omit task delivery records; a workspace-restricted policy still requires an authorized workspace. Per-operation proxy authorization is sufficient for credentials held only in backend egress; do not pretend they were exposed in a task. If a key also enters task env/config, record that release through the task ledger.

## Delivery and subsequent admission

Resolve the effective input set, apply existing selection/transport/merge policy, validate references, then resolve eligible values. An operation that passes credential admission may finish after a subsequent policy, role, or placement change. Later operations recheck current authority. This boundary does not recall delivered values or hold a credential-authority fence across network handoff; proxy owner, archive, and generation fences remain independent. Append conservative org exposure records before returning values to task-controlled consumers. A failed insert aborts release. Cancellation and storage failures propagate; safe diagnostics contain resource/input labels, never values. A new message rejected at pre-persistence prompt authorization carries `FORBIDDEN` plus `details.code = message_not_accepted`, allowing known-unsent UI handling. Replayed persisted messages carry no such marker on later denial, and transport uncertainty is preserved. Existing decryption primitives can produce an internal snapshot before the insert; do not claim SQL recording precedes all decryption. Validation-only org calls return no executable value and record no exposure. Preserve existing readability checks where they verify decryption internally; do not equate internal decryption with runtime release.

Extend `AuthorizeSharedSecretTaskUse` behind its existing task hook to dispatch by recorded ownership. For org uses, load current policy/tenant and check the requesting actor against the current authorized task/environment workspace supplied by task service. Keep the recorded delivery workspace as historical attribution, not current authorization: `task.Service.TransferTask` can preserve a task ID while changing its workspace. A move to a workspace outside the allowlist must not keep permission from its old workspace; moving into an allowed workspace does not require the old workspace to remain allowed. Current workspace roles and all existing transfer/environment permissions still apply. Missing org row denies; no deleted-workspace-owner or granted-use bypass. Surviving Shared rows retain their old exceptions. Removing a binding, switching to a personal override, or changing selections cannot erase exposure from an existing environment. Current task/environment access must still be independently satisfied; do not trust an arbitrary workspace from a request. Preserve `session.control` and existing task reads when credential admission denies prompt/exec.

### Work without a request identity

For `AC-WORKSPACES-ORG-SECRETS-003.6`, `task.Service` resolves the actor of an identity-less operation from durable attribution: `TaskSession.ExecutorActorUserID`, then the task's `executor_actor_user_id`. `ExecutorActorContext` restores the current active account. The restored identity is used only for the org-secret check. It does not change workspace, collaboration, or private-executor decisions for internal callers. A synthetic identity counts as present and is never replaced. Unresolved attribution reaches the policy check without an identity and is denied. Secret resolution keeps its own actor rules. Launch admission passes the session when one is known. The orchestrator runs this admission before a workflow auto-start claims queued input, so a denied prompt is not sent and the session returns to waiting.

For `AC-WORKSPACES-ORG-SECRETS-003.7`, the WebSocket gateway checks `workspace.read` for each caller before `session.git.commits` and `session.cumulative_diff` join a shared computation. That computation is detached from any single caller, so it carries an explicit lifecycle marker for an already authorized history read. The marker selects an existing live execution from the shared task environment or an execution already registered for the requested session, including one whose agent has finished. Retained selection uses serialized cached-workspace admission and never starts compute. When no registered execution serves the history read, each caller requests recovery with its own request context and `session.exec` admission before joining the computation. A caller without that permission receives the existing `ready: false` response and starts nothing. The recorded actor never admits recovery for a caller. Workspace file reads use the same resolver without the marker, because files can contain delivered values. Cumulative diff includes uncommitted changes to tracked files, so it can contain a delivered value that an agent wrote to one. Live Git status events already carry working-tree patches under the same `workspace.read` permission. Limiting either requires one policy for both.

Pre-send credential rejection stays `RequestNotSentError`; settle durable submissions before reporting failure and use the existing correlated initial-failure callback. Never manufacture a successful send or an unknown prompt outcome when no provider call occurred. Supported reconfiguration checks the admitted request actor, preserves prior accepted revision/setup on failure, and advances accepted state only after the provider accepts. Access restoration enables a later explicit supported request; it does not supply an automatic retry trigger.

## Automations

Use saved creator identity restored through the existing active-account resolver. Extend effective-reference validation, current org eligibility projections, and error mapping; avoid projecting org use as a Workspace grant. New tasks include the creation template; reused normal tasks validate actual task/session selections. Keep stale-pointer handling introduced in #5773 and never validate an unused future-template secret.

`SourceSecretID` already fences personal overrides. Preserve its producer/persistence/consumer relationship: changing the profile default ID makes an existing choice fail; explicit creator repair can bind their personal Global replacement to the new direct default on supported env fields. Effective overridden defaults are not delivered or recorded merely because they remain in the profile. Same-ID rotation leaves the source identity intact. Kubernetes executor recovery restores personal choices from the existing protected run snapshot before resolving an org-backed executor default, retaining the same source-ID fence against the current profile. The run identity comes from canonical task metadata because persisted worker metadata intentionally filters automation identifiers. Recovery reads only personal choices; it must not resolve unused repository grants. No new persisted override source is introduced. Provider API-key fields and MCPs gain no new override mode. Legacy personal-choice protected runs, transcript restrictions, supported trigger modes, and copy/export omission stay intact. Existing grants never authorize denied org references.

## Settings and diagnostics

Extend current secrets settings state, rows, editor, API client/types, hooks, and existing profile/MCP/repository selectors. Org management uses existing settings primitives and interlocks; UI capability checks reflect server authority but do not replace it. Maintain one source of metadata truth; components do not fetch directly. Show ownership/policy, an explicit policy-sharing consequence, and reachable selected workspaces; distinguish loading, denied, empty, and missing references. Reuse current usage/reference views with tenant/privacy redaction. Only expand a row/edit control where needed, rather than add a new dashboard.

The [plan previews](../../../plans/org-owned-secrets/plan.md#ascii-ui-preview) define management, picker, phone, and failure composition. Keep `SettingsRow` alignment on desktop; stack label/control/help on phones, with contained long names, keyboard focus, and at least 44px phone action targets. All supported locales must cover added copy. Credential messages must update even when another Tools attention reason exists. Preserve async/deferred provider state wording.

## Verification boundaries

The plan maps reachable producer/writer/consumer histories. Reuse current secrets, catalog, lifecycle, automation, proxy, and browser fixtures. Use synthetic values and isolated databases; live schedules/triggers stay disabled. Policy unit tests alone do not prove that each consumer supplies the right actor/workspace or that an audit row reaches subsequent admission. Verify actual launches/dispatch, restart services over the same fixture DB, and then consume normal admission entry points. Source identifiers above exist on the pinned baseline; exact helper factoring remains an implementation choice.

## Tenant cleanup and concurrent creation

The secret store serializes org-secret creation with tenant-secret cleanup and refreshes the managing account inside that fence. The organization service serializes first-admin provisioning and complete deletion with its existing cancellable mutex primitive; provisioning revalidates the org row after admission and retains ownership through account creation. Native organization deletion removes account authority before secret cleanup. A create admitted before account removal commits ahead of cleanup and is deleted; a request reaching the fence afterward fails current-account validation. A first-admin request admitted before deletion is included in account cleanup; one waiting behind deletion observes the missing org and creates no account. This fence belongs to the native organization-service owner and does not introduce cross-process tenancy coordination. The implicit organization retains its existing creation behavior. No separate tombstone store or cross-owner organization-table lookup is introduced. Selection edits reread retained eligibility after acquiring workspace locks; name/value-only edits leave eligibility untouched.
