---
status: draft
system: workspaces
requirements:
  - REQ-WORKSPACES-PROFILE-SLOTS-001
  - REQ-WORKSPACES-PROFILE-SLOTS-002
  - REQ-WORKSPACES-PROFILE-SLOTS-003
  - REQ-WORKSPACES-PROFILE-SLOTS-004
---

# Workspace profile slots system design

## Boundary and verified baseline

Research baseline: upstream `main` at `5c18330381830036a14a210ee56fe023c228f400`, December 9, 2026. #5773 and #5781 are merged. This document proposes step 3; it does not claim execution evidence.

The workspace system owns the binding contract. Native Agent settings and task Executor settings own profile declarations. Existing [org-secret](org-owned-secrets.md), [Shared-secret](shared-secrets.md), and [automation](automation-credentials.md) designs retain authority over eligibility, exposure, and creator-specific access.

| Requirement | Design section |
| --- | --- |
| REQ-WORKSPACES-PROFILE-SLOTS-001 | Native sources and binding API |
| REQ-WORKSPACES-PROFILE-SLOTS-002 | Effective resolution and admission |
| REQ-WORKSPACES-PROFILE-SLOTS-003 | Automation and recovery |
| REQ-WORKSPACES-PROFILE-SLOTS-004 | Persistence and portability; Settings |

## Native sources and binding API

Extend `task/models.ProfileEnvVar` (also aliased by Agent settings models) with an optional server-owned `workspace_secret_slot_id`. Extend the Agent profile/provider DTO, launch contract, store, and `lifecycle.AgentProfileInfo` with the corresponding provider-key slot field. A write requests `workspace_provided: true` plus the prior ID when editing; the response supplies the assigned ID. Final request/response naming follows native DTO conventions, but request intent and stored identity remain distinct. An omitted new field means legacy source; ordinary PATCH omission preserves existing stored state. When a stored input is already a slot, reject an older client's marker-free replacement unless it expresses an explicit supported source conversion/removal. Old payload compatibility does not authorize silently clearing a new source. A replacement that omits a saved env-slot row must list its prior ID in `removed_workspace_secret_slot_ids`. Native ordinary Agent and Executor updates carry a transient expected credential-source snapshot to storage; the existing profile mutation fence rejects a changed source snapshot before writing. Unrelated name/selection races retain their native behavior; there is no broad updated-at fence.

Validate source exclusivity in both profile owners before persistence. A new workspace input has no literal/direct secret fallback. Duplicate keys, arbitrary slot IDs, source combinations, and unsupported provider kinds are invalid. Retain controller-only excluded inputs such as `KANDEV_COPILOT_APP_GRANT` under their existing contract; do not allow converting them to generic workspace slots. Profile cloning and import mint IDs through the same owner, including any native external management adapters. Persisted slot identity is never derived from a secret ID.

Use one task-repository relation, provisionally `workspace_profile_secret_bindings`: `workspace_id`, `slot_id`, immutable owning profile kind/ID, `secret_id` (empty when unbound), monotonically increasing binding revision, timestamps; unique `(workspace_id, slot_id)`. The declaration remains the authority for input identity. The server derives and verifies immutable owner kind/profile ID on creation solely for authorized enumeration and deletion cleanup; they cannot be reassigned. Do not duplicate mutable input key, recipient, or destination contract in binding rows. A removed declaration's rows never match a new slot ID and do not count as active references that block secret deletion or disclose its metadata.

Proposed native `/api/v1/workspaces/:id/profile-secret-bindings` read/patch operations live beside `WorkspaceHandlers`. Each read row carries slot ID, bound/unbound/unavailable state, and current binding revision. A never-bound row has revision 0; unbinding retains a tombstone row and increments its revision. A patch contains only changed entries with expected slot ID and binding revision, including revision 0 for first binding. Apply a batch atomically. Successful PATCH responses acknowledge changed slots from the committed rows and already-authorized declaration metadata, without a fallible post-commit catalog query. The client merges acknowledgements and refreshes its view/catalog separately. Authorized field failures carry only the affected slot ID, never rejected secret metadata. Existing Executor parent ownership admission serializes first binding with both guarded and plain hard profile deletion before the workspace binding lock. Deleting then recreating a binding must not reset its revision and let an old update pass: retain the revision-bearing unbound row. Omission means no change; explicit removal means unbind. Do not resend the whole workspace or unrelated secret policy.

The task service checks workspace reach and `secret.manage`, target profile visibility/current declaration, and metadata eligibility. Select only local Shared ownership or same-tenant Org ownership; `GetBindableForWorkspace` alone is insufficient if it also permits personal records. The binding service must reject that broader result. Existing secrets policy owns eligibility; binding cannot authorize values. Use one current-account/workspace policy snapshot for the relevant decision. Validate secret eligibility before acquiring the binding writer: the existing coherent Org policy read needs its own SQLite transaction. After waiting on the native binding writer, revalidate the current manager and declaration, and compare expected binding state in the repository transaction. Runtime always rechecks secret eligibility before release, so a concurrent secret-policy change can leave only an unavailable binding, not new authority. Lock order must follow the native workspace/secret-authority owners to avoid inversion.

Cross-store deletion/policy changes need no distributed transaction: a binding is metadata and runtime always rechecks. A deletion racing a save may leave a visibly unavailable inert binding. A slot replacement committing before binding write completion must be detected or leave only an old-ID inert row, never a binding for the replacement. Define this commit boundary in the store tests before runtime integration.

Reads use dedicated authorized projections. Managers see eligible metadata and safe unavailable markers; ordinary task callers receive only required availability diagnostics. No API response reveals values or inaccessible secret names/IDs. Missing settings authority is a denied state, not an empty catalog.

## Effective resolution and admission

Resolve the actual concrete profile and consuming workspace first, then carry slot intent as a typed secret-backed source through native definitions and effective-input filtering without revealing values. Preserve input provenance as slot-backed through all existing transformations. The workspace comes from authorized task/session/environment state, or an already-authorized taskless workspace context; a client-supplied workspace ID alone grants nothing.

The environment's existing `Definition`/`Validate`/`Preflight`/`Resolve` owns composition. Extend `appendProfileDefinitions`, which currently drops fields without literal/secret IDs, and every `ProfileEnvVar` conversion/copy/filter helper to preserve typed slot intent. Native proxy, Executor-auth, managed-provider precedence, transport filtering, and controller-only selector exclusion must run before a suppressed slot can cause a missing-binding or eligibility failure. Runtimeenv must recognize pending slots as secret-backed for its existing selection/conflict rules; bind metadata and validate eligibility only for the effective selected inputs. A native typed slot marker/provenance is required; fake SecretIDs are not a substitute. Never represent a pending slot as an empty literal. Keep provenance sufficient to prevent `partial=true` personal compatibility behavior or fill-missing helpers from silently dropping a failed required slot. Resolve effective selected inputs, validate structural/source/merge conflicts and current selected-reference eligibility without executable values, and only then release selected values. Value-dependent Git parsing may fail after selected values resolve; preserve exposure then and still prevent dispatch. Do not promise an all-values release transaction. No new env tier or shadowing rule.

`ResolveWorkspaceValue` already dispatches Org references and records Shared releases before returning values; reuse it for both allowed ownership kinds. Agent env strict launch, restart/fill-missing, Executor env preparation and `ExecutorProfileEnvForSession`, Kubernetes recovery, utility environment, and provider gateway need the same metadata-selection operation. Extend the existing profile/runtime seam narrowly; no parallel secret store or general resolver framework.

Workspace-only terminal preparation and first agent launch resolve workspace slots separately. Recreate the agentctl instance if the prepared helper received a workspace slot or the launch selects one, including when launch joins workspace preparation. Record only whether the helper received slot credentials. The environment resolution flag also covers ordinary launches, which can retain their helper. The runtime environment overlay cannot remove a credential from the instance base or install provider gateway authentication. Preserve workspace files and sibling Docker commands during replacement. Refuse replacement of a helper owned by another session.

Provider-key slots use the existing `resolveProviderGatewayAuth` and supported inference authorizers. Executor Config proxy bindings remain separate and do not accept profile slots. Credentialed base-URL validation must depend on either direct key or slot intent BEFORE resolving a value; the current direct-ID-only condition must not let a slot use cleartext remote HTTP. Existing backend-only Config proxy egress retains its per-operation authority; when a native provider key enters child env/config, record that delivery through the native exposure path. Preserve A1/A2 and protected-handle contracts.

`runtimeenv.Preflight` already supports `(value, known, err)` so unknown values remain non-executable, including `GIT_CONFIG_COUNT` and indexed keys. Use validation-only Shared/Org checks; preserve existing internal readability verification without claiming zero internal decryption. Do not call delivery APIs, write use rows, or supply fake/empty executable values for validation. Value-sensitive validation runs during strict runtime composition before process/provider dispatch.

Task exposure remains under combined `SetTaskSecretUseChecker` / `AuthorizeTaskSecretUse` and Org admission. Use the single task-history snapshot and already-authorized task workspace established by #5781. Do not add slot exposure or a second per-task binding ledger. Historical use survives unbind/rebind and provider failure; current Shared/Org policies determine subsequent control. Binding changes affect future resolution only; no hot refresh or cancellation of admitted calls.

A missing workspace for a required slot is explicit unavailable input. Optional discovery in `agent/settings/controller/profile_discovery.go` returns safe not-configured status without probing or caching another workspace's credentials. Executable utility/gateway calls fail. Taskless requests that already possess authorized workspace context need no fabricated task/session; no-workspace profiles with direct references keep existing behavior. Workspace-sensitive probe caches must either include authorized workspace+slot/binding revision or skip the slot probe; the simpler default is skip host discovery.

## Automation and recovery

Carry typed slot intent from the actual target into existing automation personal-choice matching; reject an incompatible effective choice rather than overriding it. Resolve bindings only after the native effective-input filters, then preflight selected references. If a personal choice targets a slot-backed input, return the native unavailable-credential category and instruct its creator to remove the choice. Do not silently apply it or the slot. Include slot identity/mode in effective-source validation so removing a direct `SecretID` does not hide the incompatible choice. Direct-reference source-ID fences stay intact.

`ValidateAutomationCredentialEnvironment` and orchestrator launch checks use creator identity and existing failure/cadence recording. Continued tasks validate their actual task/session selections; creation templates do not replace persisted targets. Dynamic profiles resolve the concrete execution candidate, and recovery validates persisted candidate identity rather than an arbitrary logical default.

Cold start/retry and `org_secret_kubernetes_recovery.go` restore canonical task/run/creator metadata and protected personal choices before effective-reference selection. Never persist a resolved workspace slot value or an authoritative slot choice inside worker metadata. Retained environments may still contain old values: reauthorize their exposure history before prompts/shells, and use current bindings only at supported fresh resolution boundaries. A changed binding does not erase the old environment's exposure.

Pre-send rejection remains `RequestNotSentError` where applicable. Settle durable submission state before correlated failure callbacks. A denied live configuration leaves last accepted setup/revision intact. Authority restoration enables an explicit later operation; the implementation adds no retry trigger.

## Persistence and portability

The task repository owns workspace binding storage and deletion cleanup. Agent settings owns provider-slot schema and env JSON in its existing database; Executor env already lives in task storage. Register required schema, conformance adapters, legacy upgrades, and SQLite/PostgreSQL coverage under existing persistence owners. Table rebuilds preserve newly added fields and timestamps. Round-trip stored timestamps instead of comparing pre-insert precision.

Fresh/legacy stores have no bindings and no new slot declarations until an explicit write. Existing secret rows, grants, IDs, policy, schedules, and auth-disabled behavior remain unchanged. Profile hard deletion and workspace deletion remove owned binding rows through current cleanup paths; soft deletion preserves diagnosable inert configuration according to the profile owner's existing lifecycle. Never cascade into `shared_secret_uses`.

Profile copies/imports create new declaration IDs. Workspace copies/exports omit binding authority and secret values; imported slot declarations remain explicitly unbound/review-required. Verify native export/import owners, external DTOs, plugin projections, and backup round-trips before marking compatibility complete. Downgrade needs pre-feature backup restore or explicit slot removal/reconfiguration before running an older binary; old readers may otherwise ignore source markers. No automatic conversion to direct keys.

## Settings

Use existing profile env editor and provider-key controls for the workspace-source choice. Use `workspace-settings-shell.tsx`, existing settings tabs, `SettingsSection`/`SettingsRow`, and domain hooks/state for a Profile credentials section. Server projections own declared slots and availability; components never fetch directly. Show concrete profiles, not speculative virtual-profile declarations. Add a workspace-settings navigation entry using existing data-driven tab ownership if needed; no separate dashboard.

The combined [plan previews](../../../plans/workspace-profile-slots/plan.md#ascii-ui-preview) define desktop/phone composition. Workspace managers select Org or local Shared metadata through existing pickers. A profile manager can create a slot before any workspace binds it; the profile remains saveable with explicit unbound status rather than requiring successful global model discovery.

On phones use inline grouped rows and a compact bottom picker for temporary credential selection, following the automation credential selector and `mobile-menu-sheet.tsx`. Share draft and business logic with desktop. Keep one page scroll owner, one drawer scroll body, safe-area-aware actions, 44px touch controls, and contained long names. Loading, denial, no eligible secrets, missing reference, and conflict must be distinct. On error preserve draft and focus the input; a delayed initial catalog must not erase existing or newly saved choices. All new copy uses i18next/all supported locales.

## Observability and checks

Use existing safe credential errors, run history, and Tools attention state. Identify authorized profile/input labels and bounded error categories; never log values or private catalog metadata. A new credential failure must still surface when another attention reason exists. No new metrics service, poller, runtime, dependency, deployment configuration, or scheduling mechanism is proposed.

The plan maps producer/commit/consumer histories and describes checks not yet executed. In particular, require a child receiver to verify the correct workspace value and a wrong-value failure control; an API readback or policy unit test alone cannot establish delivery. Kubernetes is a separate bounded live acceptance condition, not implied by local mocked execution.

## Related decisions

- [Slot identity](../../../decisions/2026-12-09-workspace-profile-slot-identity.md)
- [Org-secret authority](../../../decisions/2026-12-08-org-owned-secret-authority.md)
- [Automation authority](../../../decisions/2026-11-26-automation-credential-authority.md)

## Review follow-up recovery provenance

Healthy Kubernetes reattachment does not resolve current slot bindings or record new delivery. Session-Pod auth-volume reconstruction selects current authorized definitions, suppresses retired legacy references, and records exposure before releasing selected values to that write. A task-owned controller auth file contains only control credentials, so its reconstruction does not resolve session inputs or record their delivery; those inputs belong to per-instance creation. A later write failure retains conservative exposure history. Native inventory retains a nonsecret set of required environment keys; it contains no secret IDs, binding IDs, values, or grants and cannot authorize a selection. A deleted required profile therefore cannot fall back to recorded credentials, while legacy no-slot inventory can still recover.

When reconstruction first introduces a required key into older inventory, persist the union through the existing inventory checkpoint or an exact identity/version metadata update on the native ExecutorRunning owner before releasing values. Preserve unrelated lifecycle columns and metadata. A failed checkpoint or rotated row prevents auth-file delivery. Same-execution completion/adoption snapshots retain the committed key union; the marker cannot be erased by a stale snapshot. Explicit conversion/removal uses the current declaration and never replays a retired reference.
