---
id: "02-credential-resolution"
title: "Admission and managed credential resolution"
status: complete
wave: 2
depends_on:
  - "01-profile-mode"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/remote-auth-admission.md
  - ../../specs/executors/system-design/resume-remote-auth.md
---

# Task 02 — Admission and managed credential resolution

## Summary

Use the same mode for compatibility checks and the concrete launch.
Resolve selected provider credentials in one place. Keep the workspace
and source information needed to authorize each binding.

## In scope

- Read mode inputs from the authorized executor profile and concrete
  agent profile. In `backendapp.taskAgentExecutorCompatibilityValidator`,
  pass the executor type and authorized Workspace ID to remote auth.
  At launch, resolve dynamic candidates first. Use the resulting agent's
  declarations and its selected execution profile.
- Reuse `RemoteAuth()` env methods and `RuntimeConfig.RequiredEnv` to identify
  provider keys. Include the auth-related aliases the affected agents
  declare, including endpoint selectors and Copilot's provider token.
  Keep this declaration separate from durable state. Scope it to the
  selected agent. Read declarations without probing host files for the
  mode decision. Ordinary env, repository Git credentials, and
  `SPRITES_API_TOKEN` do not establish agent-profile managed intent.
- Pass the host-owned profile input through `executorConfig`,
  `LaunchAgentRequest`, `buildLifecycleLaunchRequest`, and `LaunchRequest`.
  Resolve the mode before environment preparation. Carry the result through
  `ExecutorCreateRequest` and the in-memory execution. Use a distinct
  server-owned inventory key only for recovery evidence that must survive a
  restart. Exclude resolved secrets from inventory and workload snapshots.
- Wire the path through `launchInternal`, workspace promotion, and
  `environmentForPreparedLaunch`. In `executor_resume_kubernetes_env.go`,
  refresh from the current row of the recorded profile. Clear the old
  selection after an empty edit or removal. Keep the recorded executor and
  workload. A retained request can supply restart evidence for its own
  authenticated runtime. Caller task metadata cannot select auth mode.
- In `remoteauth.ValidateCredentialAdmission`, check cancellation before
  the mode branch. Executor mode satisfies the auth proof before catalog
  entry lookup or secret reads. Keep executor ownership and profile eligibility
  checks in Tasks. Use `models.WithExecutorWorkspace` to carry the
  already-authorized workspace for create overrides, workflow changes,
  and quick-chat restart.
- Use the existing `remote_auth_secrets` map of method IDs to secret IDs.
  Reuse `secrets.SecretScope` and the user-visible scoped store. A Global
  reference must resolve through `RevealGlobal`. When the stored scope is
  Workspace, match the task's Workspace ID and use the scoped read and
  reveal methods. Reject invalid scope, absent authority, internal IDs,
  or a missing, empty, or unreadable value. Preserve cancellation identity
  and redact store errors. Generic `ProfileEnvVar` references stay Global.
  Reuse `lifecycleSecretStores.credentials` for this path. Lifecycle still
  needs its internal runtime store for agentctl control credentials.
- For managed provider literals, give `OriginAgentProfile` precedence over
  `OriginExecutorProfile` for the selected agent's declared credential keys.
  Use the same rule for admission and launch. Keep both origins for the
  secret veto. Identical identities merge. A different secret or mixed
  secret and literal fails before reveal. Preserve other tiers and indexed
  Git composition in `internal/agent/runtime/environment`.
- Assemble provider method selections as source-aware inputs before either
  resolver flattens them. Replace the selected provider branch of
  orchestrator `applyContainerCredentials` and the duplicate reveals in SSH
  and Sprites. Their delivery code must consume the resolved env. Keep the
  optional `gh_cli_env` path at its existing pre-Git-policy boundary. Its
  Git token provenance must reach the subprocess policy in Task 04.
- In executor mode, suppress the controller's provider env inputs before
  revealing their secrets. Include profile env, explicit method bindings,
  managed runtime defaults, `RequiredEnv` credential lookup, and the ACP
  gateway key and auth parameters. Apply the same rule to the strict,
  legacy, and retained-environment paths. Keep unrelated task env and Git
  helper entries. If repository preparation needs a same-name binding,
  keep its existing authority and exclude its value from the agent child.
- In managed mode, validate all selected bindings for the active agent
  even after an earlier readiness check. Keep the existing route proof
  and methods-less behavior. A selected unusable binding must fail before
  provisioning. Preserve existing fallback for launches with no selected
  binding on paths that already support it, such as a managed Codex key
  from the credential manager. That value alone supplies no admission proof.

## Out of scope

New secret wire formats, organization scope, shared-secret use grants, new
provider auth methods, and provider network validation. Tasks 03 and 04
own auth file delivery and child environment composition.

## Acceptance

1. A concrete executor-mode selection passes compatibility without secret
   reads, including for Copilot with no catalog entry. An implicit SSH
   selection with a provider env declaration resolves to managed.
2. Managed proof and launch use the same source order. Distinct secret
   identities, missing authority, wrong workspace, deleted bindings, and
   canceled reads fail with sanitized errors.
3. Fresh launch, prepared start, and cold resume use the same provider
   inputs. The prepared or retained path cannot restore a previous managed
   value after an executor-mode choice or binding removal. The agent's
   ordinary auth error surfaces if the destination login is absent.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v \
  ./internal/agent/remoteauth ./internal/agent/runtime/environment \
  ./internal/backendapp ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle \
  -run '^Test(RemoteAuthAdmission.*|TaskAgentExecutorCompatibility.*|ManagedRemoteCredentialProfilePrecedence|RemoteAuthLaunchEnvironment|SelectedProviderBindingFailures|PreferAgentProviderLiterals|Resolve_Migration.*|KubernetesResume.*RemoteCredential.*|ResumeRemoteCredentialsRespectSecretVisibility|RemoteAuthPreparedWorkspacePolicy)$')
```

- Extend `admission_test.go` with `TestRemoteAuthAdmissionAuthMode` and
  `TestRemoteAuthAdmissionBindingScopes`. Use a scoped store with an
  established actor. Check matching scope, foreign Workspace ID, wrong
  owner, and an unavailable scope-aware reader. Verify zero provider reads
  with a selected stale secret in executor mode.
- Extend `task_agent_executor_compatibility_test.go` with
  `TestTaskAgentExecutorCompatibilityAuthMode`. Check the selected
  concrete agent and executor type. Keep local, virtual, and dynamic
  behavior covered.
- Use `remote_auth_mode_test.go` in lifecycle for
  `TestManagedRemoteCredentialProfilePrecedence` and
  `TestRemoteAuthLaunchEnvironment`. Test a provider key and an unrelated
  key that collide. Keep `Resolve_Migration` coverage for the generic
  resolver. Check the transmitted values and the absence of secret reads
  for suppressed bindings. Use a fake agent auth error to check that
  delegated auth reaches the agent and keeps its normal error class.
- In orchestrator, use `executor_resume_remote_credentials_test.go` and
  `TestRemoteAuthPreparedWorkspacePolicy` for the fresh, prepared, and
  retained request boundaries. Check the existing Git alias and visibility
  behavior. Check that a current selection cannot be replaced by old metadata.

## Files likely touched

- `apps/backend/internal/agent/remoteauth/{admission,catalog}.go`
- `apps/backend/internal/agent/agents/` for provider env declarations
- `apps/backend/internal/backendapp/{task_agent_executor_compatibility,adapters,agents}.go`
- `apps/backend/internal/task/service/{workflow_change,workflow_agent_overrides,config_chat_restart}.go`
- `apps/backend/internal/orchestrator/executor/{executor,executor_state,executor_execute,executor_credentials,executor_resume,executor_resume_kubernetes_env,task_environment}.go`
- `apps/backend/internal/agent/runtime/lifecycle/{types,executor_backend,manager_launch,manager_startup,environment_resolution}.go`
- `apps/backend/internal/agent/runtime/environment/` and tests alongside the
  affected entry points

## Dependencies

Task 01 provides the resolver and validates the authorized profile.

## Risks

- Generic env precedence already gives executor literals priority.
  A global tier reversal would change unrelated launch and recovery paths.
- An old SSH profile with only ACP gateway fields follows the specified
  SSH default. Controller gateway delivery requires a managed selection.
- Personal Workspace visibility and Shared secret-use authority differ.
  Use only the existing actor-scoped reveal path for this phase.

## Parallelism

`sequential`

## Inputs

- [Admission design](../../specs/agents/system-design/remote-auth-admission.md)
- [Resume credential design](../../specs/executors/system-design/resume-remote-auth.md)
- [General environment precedence](../../specs/executors/system-design/executor-profile-env-precedence-01.md)
- `internal/secrets/{models,store,user_visible_store}.go`

## Results

Implemented.

- `remoteauth.AdmissionInput` now carries the resolved mode, workspace ID,
  and provider env keys. Executor mode returns after cancellation handling,
  before catalog lookup or any secret read. Selected method secrets honor
  `ScopeGlobal` and `ScopeWorkspace` through the user-visible scoped store.
- Added agent provider-key declarations from `RemoteAuth`, `RequiredEnv`, and
  provider aliases (Claude, Codex, Copilot, Antigravity, Pi). Workspace context
  is threaded through workflow-change, override, and quick-chat restart
  validation.
- Launch resolves a provisional mode from the authorized executor profile,
  carries it through `LaunchAgentRequest` -> `LaunchRequest` ->
  `ExecutorCreateRequest` -> `AgentExecution`, and re-resolves the final mode
  with the selected agent's declarations in lifecycle.
- Executor mode suppresses profile provider definitions, `RequiredEnv`
  credential lookup, provider gateway auth, remote auth method reveals, and
  retained-environment provider overlays. Managed mode resolves selected
  provider methods once in lifecycle from the authorized profile, with
  workspace scope checks and managed-credential origin so conflicts and
  revoked bindings fail closed before provisioning. `gh_cli_env` remains the
  separate Git selection. Agent-profile literal precedence over
  executor-profile literals applies only to managed remote launches.
- Tests: `TestRemoteAuthAdmissionAuthMode`,
  `TestRemoteAuthAdmissionBindingScopes`,
  `TestTaskAgentExecutorCompatibilityAuthMode`,
  `TestManagedRemoteCredentialProfilePrecedence`,
  `TestRemoteAuthLaunchEnvironment`, `TestSelectedProviderBindingFailures`,
  and `TestPreferAgentProviderLiterals` pass.

