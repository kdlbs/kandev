---
status: draft
system: tasks
requirements:
  - REQ-TASKS-QUICK-CHAT-KUBERNETES-001
created: 2026-12-15
owners:
  - kandev
---

# Kubernetes repository Quick Chat design

## Purpose and requirement mapping

Tasks owns creation identity and binding persistence. Runtime owns admission and
remote preparation; Quick Chat must not gain a separate clone or cleanup owner.

| Requirement | Design sections |
| --- | --- |
| REQ-TASKS-QUICK-CHAT-KUBERNETES-001 | Selection and profiles; Lifecycle; Remote preparation; UI and documentation |

## Verified baseline

Inspected origin/main `3b084ac9c7ee7e9937c6a8d5d68815a197dbafa9` on 2026-12-15.
PR #5906 is included as `8eff90c30` (built-in executor profile resolution).
Source inspection is not execution or deployed acceptance.

- `task/handlers/task_http_handlers.go`: `resolveParams` overrides every repository
  request with Worktree. Request has `executor_id`, no executor-profile selector.
- `quick_chat_creation.go`: `quickChatParamsForExisting` also overrides saved
  bindings whenever repositories exist.
- `quick_chat_executor_profile.go`: `applyQuickChatExecutorProfile` skips all
  repositories; missing built-in profiles are tolerated. `prepareExistingQuickChatProfile`
  invokes `persistQuickChatWorktreeBinding`, clearing stored profiles.
- `task/service/service_resources.go`: `ListExecutorProfiles` validates executor
  access and filters visible profiles. Visibility is not proof of cluster readiness.
- `orchestrator/executor/executor_execute.go`: session profile is persisted and
  used for admission; workspace preparation uses `RequiresCloneURL` and
  `repositoryCloneURL`. Resume projects the session's saved profile into metadata.

## Selection and profiles

For NEW tasks only, resolve explicit executor first, otherwise workspace default.
Inspect the owning executor's native type through the existing service, rather
than guessing Kubernetes from an arbitrary ID. If it is Kubernetes, keep it;
otherwise preserve the existing repository Worktree fallback. An explicit host
choice still wins over a Kubernetes workspace default and becomes Worktree.
Do not broaden Docker/SSH/plugin repository support implicitly.

Reuse #5906's profile lookup and typed error envelope. Replace the blanket
repository guard with the effective-executor distinction. Implicit Kubernetes
selection requires exactly one usable profile, including a strict
zero-profile rejection rather than #5906's built-in host fallback. Persist
executor_id and executor_profile_id together in initial task metadata and pass
both into IntentPrepare. Keep the implicit path for clients that omit the optional profile.
Treat a missing or inaccessible selected executor as a definitive request
rejection before task allocation. Keep unexpected executor or profile lookup
failures retryable.
Native admission remains authoritative for enabled policy, profile ownership,
agent compatibility, and credentials. Verify those boundaries rather than
adding a second authorization implementation.

## Lifecycle

1. Resolve/validate a new selection before CreateTask. Failure leaves no new task.
2. Persist creation identity and binding using existing CreateTask metadata.
3. IntentPrepare allocates the session without cloning; only then settle the
   creation receipt, return identity, and dispatch IntentStartCreated.
4. Existing session: reuse its stored binding and recovery path. Do not resolve
   defaults or rewrite metadata merely because repositories exist.
5. Incomplete task without a session: keep saved executor/profile. For a saved
   Kubernetes executor with no profile, resolve exactly one and persist before
   allocation. A failed save must leave the receipt incomplete and launch nothing.
   Only repository tasks with neither recorded executor nor profile receive the
   historical Worktree fallback; do not reinterpret them using today's default.
   Profile-only bindings retain their native parent-executor resolution and ignore
   new request overrides. Existing non-Kubernetes recorded bindings are not an
   invitation to add new executor support.
6. Settled/archived replay remains descriptor-only; CREATED session retry may
   dispatch under existing guards. Backend restart uses durable task/session state.
   Invalidated policy/profile access must block execution, never silently rebind.

A reachable failure history is: accept Kubernetes/profile A, lose response,
change default to Worktree and add profile B, retry, restart, then resume. At
every consumer the task/session must still select Kubernetes/A. Removing access
to A must block; restoring access allows existing explicit recovery, not a new
conversation. Existing Worktree chats remain Worktree even when that is disabled.

## Remote preparation

Reuse ordinary Kubernetes task preparation, clone URL derivation, selected base
branches, credential grants, workspace persistence, failure rollback, and deletion.
Do not clone under a new Quick Chat root or require host worktrees/mounts.
The existing remote-selection integration test exercises a managed HOST Worktree;
it alone cannot establish Kubernetes cloning. Extend a real remote-executor
fixture or the Kubernetes compatibility smoke to cross session persistence,
remote clone, and agent startup. First verify plural-repository handling and
that ephemeral tasks do not bypass it. If this needs new runtime machinery,
reassess scope before implementing a parallel path.

Host-only repositories cannot be copied into the pod by this change. Ordinary
missing-clone-URL behavior must produce a useful retained-session failure. Keep
repository validation and authorization for both plural and legacy inputs.
Remote setup failures after acceptance retain conversation identity and opening
payload under the existing recovery contract; do not promise transactional pod
rollback beyond ordinary task behavior.

## UI and documentation

### Repository destination controls (criteria .6 through .9)

Amended by [setup and environment](quick-chat-setup-environment.md#environment-selection).

Use the workspace default and the same user-visible executor inventory,
policy and agent compatibility data as New Task. Reuse the profile projection
from `task-create-dialog-computed.ts`. Preserve the distinction between loading,
failed and empty inventory. Do not select the host while data is unavailable.
Show retry for lookup failures. The server owns authorization and admission.

The repository picker explains committed changes only. After selection, show
one Worktree choice if enabled and one choice per eligible Kubernetes profile.
Display executor and profile names to distinguish identical labels across
clusters. Use a label for one remote option and hide controls for an ordinary
host-only setup. Use the existing popover and MobilePickerSheet for multiple
options, with keyboard selection, current choice, focus return and touch targets.
Do not pick the first profile for an ambiguous default. Keep an invalidated
choice visible until the user replaces it. If host fallback would replace a
remote default, explain the change beside Send. Removing context clears all
repository rows and the override. Opening New Task preserves the scoped draft
and never starts a task automatically. Localize all messages and actions.

Store the explicit executor/profile pair in the scoped setup draft. Freeze the
displayed IDs alongside the repositories in PendingQuickChatCreation before
POST. Reuse them for lost-response retries. Invalidate choices on workspace or
user change. Never apply repository overrides to a repository-free request or
configuration chat. The ordinary start request sends `executor_id` and an
optional `executor_profile_id` for the selected Kubernetes profile. Explicit
Worktree needs only its executor ID.

For a new creation in `httpStartQuickChat`, require a matching explicit
Kubernetes executor and repository context for a supplied profile. Check the
ID against ListExecutorProfiles for that executor under the current identity
before writing metadata. Reject unsupported pairs, hidden profiles and stale
choices with a generic 400 quick_chat_creation_rejected. Preserve 500 for
storage errors. Never reduce an invalid explicit pair to Worktree. With no
profile field, retain the original implicit resolution. For an existing creation
use recorded bindings before interpreting new choices. Persist through existing
task metadata and session fields. No database migration is needed.

The implementation PR must supersede ADR0038's unconditional host requirement
with a linked decision preserving its source-checkout safety rationale; reconcile
the active repository-context requirement, opening-composer executor-selection
section, and public `use-kandev.md` / `executors.md`. Search README and screenshots
for contradictory promises. Do not label the draft as current behavior.

## Security, persistence and diagnostics

No schema or credentials change. Keep native task-write authorization, profile
visibility, executor-policy admission, and per-creation serialization. No new
metrics or logs are necessary; use existing task/session/startup diagnostics.
Deletion remains owned by the ordinary ephemeral-task lifecycle.

## Related decisions

- [ADR0038](../../../decisions/0038-quick-chat-repository-isolation.md): proposed
  narrow exception for Kubernetes; original host isolation rationale retained.
