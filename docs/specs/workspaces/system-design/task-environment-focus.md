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

Keep task_session_launch_environments and the nonce-derived revision reader. Store the environment ID and registered execution ID in a new version of the JSON record alongside the salt, provider policy and per-key digests. No table change is necessary. Capture revisions before resolving values and persist only for the execution that wins registration. Compare against the session's current AgentExecutionID from executors_running and the effective environment from GetSessionTaskEnvironment, including inherited environments. Guard against late writes by a superseded execution. Never update the baseline on a warm resume, Settings save or browser refresh.

A failed write may leave an older row. Reject mismatched identities, absent identities, old formats and failed reads. Log operational failures by session and operation only. If execution identity cannot be verified after recovery, return unknown until a valid comparison is available. Preserve normal launch on comparison failure. Session deletion cascades. Environment identity checks make reset-specific cleanup unnecessary.

Keep task.environment.pending scoped by session. No environment means the next fresh launch will read settings. An existing environment without a trustworthy record yields recorded=false. Compare the selected definitions with and without secret revisions to classify added, removed, changed definition and rotated value. A changed provider mode or missing policy context that prevents a reliable comparison yields unknown. Only a verified empty diff means current.

## Refresh

Use one session-scoped pending query shared by the task chat and panel. Mount it above panel visibility, independent of catalogue loads. Keep status and key changes in the existing session-keyed UI state. ComposerStatusNotices shows a generic warning and opens the existing Environment view. Only the panel names keys. Explain that the agent needs a fresh environment, warm resume can retain old values and reset may discard work. No implicit restart or one-click reset.

Coalesce repository binding changes, matching profile events and secret.changed. Route personal events only to the owner's identity and shared changes only to authorized workspace readers. Refresh on initial session selection, identity changes, reconnection, visibility return and explicit retry. The active session owns subscriptions and the request generation. Discard outdated results and cancel timers on unmount. Closing a panel must not cancel an active chat check. Keep a last known warning qualified as unverified on transient failure for the same identity. Clear it on identity change, no environment or a verified match. Never show another session's result.

[Implementation plan](../../../plans/task-environment-focus/plan.md)
