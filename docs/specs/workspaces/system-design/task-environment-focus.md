---
status: current
system: workspaces
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-009
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
---

# Task Environment Panel System Design

## Purpose and boundaries

Workspaces owns the binding and visibility contract. Reuse [repository secrets](repository-secrets.md), [shared secret policy](shared-secrets.md) and [organization secret ownership](org-owned-secrets.md). The task view projects settings and compares provisioned inputs. It has no reason to open a filesystem or activate compute.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-WORKSPACES-TASK-ENV-MANAGER-008 | [Inventory](#inventory) |
| REQ-WORKSPACES-TASK-ENV-MANAGER-009 | [Binding writes](#binding-writes) |
| REQ-WORKSPACES-TASK-ENV-MANAGER-010 | [Provisioning identity](#provisioning-identity) and [Refresh](#refresh) |

## Inventory

Keep the desktop dock entry and phone Views entry. EnvironmentPanel takes the active session ID. Key the subtree by this ID so switching tabs discards sensitive form state. In useTaskEnvironmentSources join attached repository roots by repository ID, selected profiles by ID and authorized secret metadata by ID. Include configured profile slots as references. Never infer a slot's secret from a matching name. Use the existing eligible catalogue only inside the picker. Do not fetch secret values to build rows. Keep missing references distinct from denied or incomplete reads. Unknown references use a generic unavailable label without disclosing identity.

Remove the entire dedicated env file route chain from web to WebSocket to agentctl, including parser, Git checks, discovery and promotion. Leave generic Files and workspace path authorization alone. Preserve the existing Reset Environment entry in its original location. Exclude the contributor's changes to reset, detach, executor access, terminal notices and resume from this feature.

Use the current repository and profile rows, with masked values, origin text and accessible state labels. Group by attached repository, then selected profiles. Show status above the scrolling list. Use Settings for managing existing secrets. EditorSurface uses a desktop Dialog or mobile Drawer with fixed actions, a single scrolling form and safe-area clearance. Restore focus to the trigger. Keep the primary action visible at narrow widths. Localize every state, including failures.

## Binding writes

The server derives session, task, workspace and profiles through caller-scoped TaskEnvironmentHandlers. Limit a draft to an attached repository. Retain the Settings service authorization checks for secret creation and repository updates. Independently gate these two actions in the UI. A user with binding permission alone can select an eligible existing secret. Never elevate scope on failure.

Keep task.environment.conflicts as the preview. Resolve provider policy from the same authorized launch inputs as strictEnvironmentDefinitions. Factor the pure selection step so launch, runtimeenv.Conflicts and Fingerprint share provider exclusion, secret veto and tier precedence. Include source dispositions for displayed keys in the preview response (key, origin and selected, excluded, overridden or conflicting status only). Map origins to the same attached sources as the request. Do not return literals, secret identifiers or revisions in these responses. If policy cannot be established, report unavailable. Keep launch validation authoritative.

In useBindingEditor capture the original key and secret ID on open. Before a write, read the current repository. Require the original pair for edit or removal and an unoccupied destination for add or rename. Merge the single change into the latest set, preview the actual draft and require explicit conflict acknowledgement for that draft. Pass its updated_at as expected_updated_at to the HTTP update. On repository_version_conflict or changed target keep the draft, refresh and require review. Never silently retry a full-set write.

For a new Workspace secret, show the selected ownership and reach before creation. Validate permissions, key and initial preview first. Reuse existing create then bind APIs. After creation discard plaintext and transition to the existing-secret path with the returned ID. Disable duplicate submits. Re-read after ambiguous writes. If the binding landed, finish. Otherwise retain the created secret and offer retry of binding only. If creation itself is uncertain, reconcile through the eligible list or Settings before another attempt. Never delete a possibly shared secret as compensation. Keep raw values out of Zustand, URLs, telemetry and error details.

## Provisioning identity

Keep task_session_launch_environments and the nonce-derived revision reader. Store the environment ID and registered execution ID in a new version of the JSON record alongside the salt, provider policy and per-key digests. No table change is necessary. Retain the pre-resolution revision read for direct references. Capture slot evidence during delivery as described below. Both paths avoid certifying a later, unapplied rotation. A direct read can conservatively flag a write during resolution, while slot evidence tracks the exact delivery. Persist only for the execution that wins registration. Compare against the session's current AgentExecutionID from executors_running and the effective environment from GetSessionTaskEnvironment, including inherited environments. Guard against late writes by a superseded execution. Never update the baseline on a Settings save or browser refresh. A resume that reattaches the retained agent process carries the previous record to the new execution. A Local or Worktree resume that starts a new process delivers the resolved values, so it captures and persists a new record like a fresh launch. Other runtimes can resume inside a retained container, so their resumes capture nothing and stay unverified.

A failed write may leave an older row. Reject mismatched identities, absent identities, old formats and failed reads. Log operational failures by session and operation only. If execution identity cannot be verified after recovery, return unknown until a valid comparison is available. Preserve normal launch on comparison failure. Session deletion cascades. Environment identity checks make reset-specific cleanup unnecessary.

Keep task.environment.pending scoped by session. No environment means the next fresh launch will read settings. An existing environment without a trustworthy record yields recorded=false. Compare the selected definitions with and without secret revisions to classify added, removed, changed definition and rotated value. A changed provider mode or missing policy context that prevents a reliable comparison yields unknown. Only a verified empty diff means current.

### Effective workspace slots

For REQ-WORKSPACES-TASK-ENV-MANAGER-010, keep [workspace profile slot](workspace-profile-slots.md) selection separate from comparison. Keep `definitionIdentity` stable for grouping, conflicts and precedence. Apply the same provider exclusions, source selection and launch transformations on both sides. Only inspect effective user-manageable environment keys. A filtered provider input, losing source or unused slot contributes no evidence and cannot invalidate a comparison. Preserve the existing conflict path without releasing conflicting secrets.

During `resolveStrictEnvironment`, collect evidence in the launch call, keyed by environment key and selected slot. Use the actual workspace from `workspaceSlotContext` and the target returned by `ResolveWorkspaceProfileSecret` for that delivery. The profile definition can lack a workspace. Preflight proves no delivery. Carry the nonce-derived revision from the same authorized Shared or Org snapshot that provided the value through the existing release path. Keep the existing use checks, exposure accounting and errors. Do not fetch a second value, repeat the binding lookup for capture or sample a revision after release. Finalize only after successful resolution. Unsupported evidence disables recording without changing launch admission or delivery.

Use version 4 of `LaunchRecord`. In the per-record HMAC input for each winning slot include a distinctly tagged, length-delimited tuple of source identity, actual workspace, slot and target in both digests. Include the revision only in the full digest. Retain origin and direct-reference semantics. A target change yields `definition` even with equal values. A write to the same target yields `secret_value` even if it restores the prior value. A binding revision alone has no effect. Discard transient evidence after hashing. Never serialize it, log it or include it in diagnostics or client payloads. Leave required restricted exposure accounting intact.

For `TaskEnvironmentPending`, preserve caller admission, provider comparison and execution checks around the read. Derive the task workspace and execution principal from trusted session state. Keep session admission mandatory. For an admitted viewer require both the viewer's eligibility for the current target and the original execution principal's current eligibility before reading revision metadata. A different viewer can compare when both checks pass. Reconstruct the launch account and any automation run, creator and grant from trusted execution state. Never substitute the viewer for a missing principal. If either check fails or the context cannot be proven, return unknown without reading a revision or disclosing which check failed. Resolve current bindings through the same declaration and eligibility checks. Read only authorized revision metadata, without revealing values or recording use. Revalidate binding and authorization around separate reads and discard inconsistent results. Never use the unscoped revision reader as permission. A removed definition remains a removed key. A still-declared unbound slot, denied or missing target, absent revision, incomplete capture or legacy record yields unverified status for the session. Unbinding leaves a required declaration that would fail admission. The resolver also hides denied bindings behind the same failure, so there is no authorized replacement definition to compare. Never equate two missing proofs. A verified fresh launch replaces the baseline.

## Refresh

Use one session-scoped pending query shared by the task chat and panel. Mount it above panel visibility, independent of catalogue loads. Keep status and key changes in the existing session-keyed UI state. ComposerStatusNotices shows a generic warning and opens the existing Environment view. Only the panel names keys. Explain that the agent needs a fresh environment, warm resume can retain old values and reset may discard work. No implicit restart or one-click reset. The explicit Reload environment action, its eligibility field on `task.environment.pending`, and its result event belong to the [session environment reload design](../../executors/system-design/session-environment-reload.md); a reload result forces this refresh.

Coalesce repository binding changes, matching profile events and secret.changed. Route personal events only to the owner's identity and shared changes only to authorized workspace readers. Refresh on initial session selection, identity changes, reconnection, visibility return and explicit retry. The active session owns subscriptions and the request generation. Discard outdated results and cancel timers on unmount. Closing a panel must not cancel an active chat check. Keep a last known warning qualified as unverified on transient failure for the same identity. Clear it on identity change, no environment or a verified match. Never show another session's result.

After a successful nonempty `PatchWorkspaceProfileSecretBindings` commit, including unbind, publish one `events.SecretChanged` through the task service's existing `eventBus` supplied by `NewService`. Use a workspace-only payload such as `{"workspace_id":"ws-1"}`. Rejected writes publish nothing. Publish failures leave the committed result intact. In `secretChangePublisher` log only the operation and a safe failure category. Exclude target IDs and raw errors.

For Shared rotations publish once to the owning workspace. For Org rotations resolve distinct same-tenant workspaces referencing the target through slot bindings before publishing. Emit one workspace-only event per affected workspace, even when a different manager performed the write. Never send a workspace list. Keep the existing actor notification for direct Global consumers. Resolve routing inside the backend before constructing redacted change events. On lookup failure never widen the audience.

In `routeSecretChanged` validate the audience instead of requiring a secret ID. Route workspace events through `BroadcastToWorkspaceOrDrop`. Personal changes use the internal personal flag and owner identity even for a workspace secret. Strip those routing fields on the wire. Retain the single-user fallback only when scope enforcement is off. Drop unroutable authenticated events. A workspace-less WebSocket payload `{}` remains valid for identity-routed Global or single-user changes. In `forSecret` refresh on that payload or a matching workspace and ignore malformed or foreign workspace IDs. Reuse `subscribeEnvironmentRefresh` and the session request generation. Notifications trigger comparison and never assert freshness.

[Slot freshness follow-up](../../../plans/workspace-slot-freshness/plan.md) · [Implementation plan](../../../plans/task-environment-focus/plan.md)
