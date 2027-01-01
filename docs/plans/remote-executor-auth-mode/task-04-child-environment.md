---
id: "04-child-environment"
title: "Agent subprocess environment"
status: complete
wave: 4
depends_on:
  - "03-remote-provisioning"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/integrations/system-design/github-authentication-02.md
---

# Task 04 — Agent subprocess environment

## Summary

Enforce the provider policy at child spawn, where agentctl merges the
destination's environment with the backend request. Keep the task Git
environment available to workspace operations. Keep its credentials
separate from Copilot login.

## In scope

- Carry the resolved mode, agent-declared provider keys, and Git token
  provenance through the existing authenticated agentctl control requests.
  Reuse `CreateInstanceRequest` and the configure path shared by
  `configureAndStartAgent` and `prepareRestartedKubernetesAgentctl`.
  Cover Docker reconnect, SSH and Sprites, the shared Kubernetes control
  path, and promotion of a workspace-only helper.
- Use one bounded, private policy on instance creation and configure.
  It carries key names and policy only. The existing env payload carries
  resolved values. Validate names and mode before committing configuration.
  If a retained helper cannot enforce a required policy, use the existing
  replacement or upgrade path before starting a child.
- In `config.CollectInstanceAgentEnvWithError` and
  `process.Manager.configure`, preserve source information for the auth
  keys from Task 02. If the managed credential block is active, clear
  the declared conflicting provider keys from the inherited layer.
  Then apply the resolved block, including selected env credentials.
  An env key that is absent must stay absent. Do not use blanket
  `StripEnv` after the overlay, which also removes managed values.
- In executor mode, use the destination's provider environment. Check
  any later configure or adapter overlay that can reintroduce a controller
  value. A reused helper must not treat a previous managed overlay as
  destination env. Keep the original destination inputs for the affected
  keys or replace an incompatible helper through the existing recovery path.
- In executor mode for `copilot-acp`, omit Git token aliases that came
  from Kandev's managed Git setup. This includes the legacy selected Git
  alias when present. Keep that alias separate from destination env before
  `buildEnvVars` or `sshRemoteAgentEnv` feeds the worker bootstrap.
  Remove the Kandev `gh` shim from this child's
  `PATH` and restore the parent's Bash hook. Use the existing managed tool
  deactivation helper. A child `gh auth` can then use the destination CLI.
  Keep the original remote `GH_TOKEN` or `GITHUB_TOKEN` if it belongs to
  the destination. Use provenance to distinguish the sources.
- Keep the managed Git broker and its indexed helper for authorized Git
  operations. Scope Copilot filtering to its subprocess env. Preserve the
  canonical env for tracker, shell, and other agents. The primary broker
  sends leases. `cmd/agentctl/github_cli_shim.go` adds a repo token only
  when the shim calls the real `gh`. Test that actual command boundary.
- Keep the remote Antigravity path free of the local-personal auth policy.
  Preserve inherited `GEMINI_API_KEY`, `GOOGLE_API_KEY`,
  `GOOGLE_APPLICATION_CREDENTIALS`, and `GOOGLE_CLOUD_*` on the executor.
  Keep the established local stripping and unrelated agents' `StripEnv`.
- Apply the final env to the adapter's real subprocess and the selected
  agent's passthrough spawn. Keep control credentials isolated. Verify
  that fresh, reused, and resumed helpers apply the same policy.

## Out of scope

Host utility login, task Git policy changes, a new credential broker,
and new credential endpoints.

## Acceptance

1. A managed subprocess receives the resolved managed value. Competing
   ambient aliases are absent. An ordinary variable and a non-auth
   `StripEnv` policy still behave as before.
2. With the Git shim and a repo-scoped token available, an executor-mode
   Copilot process and its `gh auth` invocation see only the destination's
   auth. A paired Git operation still uses the task Git policy. Antigravity
   keeps its destination env while the local policy still strips it.
3. Reconfigure and resume cannot restore a previous managed provider value
   or shim in an executor-mode child. A rejected or unsupported policy
   leaves prior configuration intact and does not start a child.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v \
  ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl \
  ./internal/agentctl/server/config ./internal/agentctl/server/api \
  ./internal/agentctl/server/process ./cmd/agentctl \
  -run '^Test(InstanceAgentEnvAuthPolicy|RemoteAuthModeConfigureAtomic|RemoteAuthModeConfigureRecomposesBothTransitions|RemoteAuthModeConfigureIsolatesCopilotChildGit|ExecutorModeCopilotChildUsesRemoteGh|RemoteAuthModeConfigureCapability|ConfigureAndStartAgentSendsComposedRuntimeEnvironmentAsOverlay|AntigravityCommandLocality|AntigravityLocalLaunchPolicy|ManagerConfiguredManagedGitToolsSubprocess|GitHubCLIShimRefreshesAndIsolatesEachInvocation)$')
```

- `config/agent_auth_policy_test.go:TestInstanceAgentEnvAuthPolicy` covers
  managed/executor composition and shared instance Git tools.
- `process/remote_auth_environment_test.go` covers the configure overlay,
  both mode transitions, Copilot child Git isolation, and the real `gh`
  executable resolved by the isolated child versus the canonical shell env.
- The lifecycle client requires `agent-auth-policy-v1` before sending a
  non-empty policy; an older helper fails closed with
  `ErrExecutorRuntimeMismatch` instead of silently keeping the prior policy.
  `TestRemoteAuthModeConfigureCapability` covers an old and a supported peer.

## Files likely touched

- `apps/backend/internal/agent/runtime/agentctl/{control,client}.go`
- `apps/backend/internal/agentctl/{types,server/instance,server/config,server/api,server/process}/`
- `apps/backend/internal/agent/runtime/lifecycle/{manager_launch,manager_kubernetes_refresh,manager_passthrough,executor_ssh_operations,executor_sprites_operations,executor_docker,container}.go`

## Dependencies

Tasks 02 and 03 provide source-aware inputs and transport policy.

## Risks

- Agentctl can inherit container or remote shell env before configure.
  Build the boot and child overlays from the same authorized sources.
- The shim can replace `GH_CONFIG_DIR` and set a token even when the
  Copilot process itself starts without one. Check executable resolution.
- If an old helper already replaced native auth inputs, its current
  environment cannot recover the original values.

## Parallelism

`sequential`

## Inputs

- [Managed Git and the configure boundary](../../specs/integrations/system-design/github-authentication-02.md#managed-tools-at-the-configure-boundary)
- [Agentctl environment stripping](../../../apps/backend/internal/agentctl/ENV-STRIPPING.md)
- `internal/agentctl/server/process/manager_managed_git_tools_test.go`
- `internal/agent/runtime/lifecycle/antigravity_command_test.go`

## Results

Implemented.

- `CreateInstanceRequest` and the agentctl instance request carry a bounded
  `agent_auth_mode` and `agent_provider_env_keys` policy through standalone,
  Docker, remote Docker, SSH, Sprites, and Kubernetes shared-control creation.
- Agentctl instance creation clears inherited provider keys before applying
  the resolved managed block. Executor mode preserves the destination's
  inherited environment and removes controller-supplied values identified
  by create-time provenance. Configure recomposes from the captured
  destination environment under the new policy, so both transition
  directions are correct on a reused worker.
- Copilot executor mode drops Kandev Git token aliases from the child overlay
  and removes the managed `gh` shim from only that child while keeping the
  credential broker and canonical shim for task Git and shell operations.
- Retained prepared environments filter provider keys in executor mode.
- Tests: `TestInstanceAgentEnvAuthPolicy`,
  `TestRemoteAuthModeConfigureAtomic`,
  `TestRemoteAuthModeConfigureRecomposesBothTransitions`,
  `TestRemoteAuthModeConfigureIsolatesCopilotChildGit`,
  `TestExecutorModeCopilotChildUsesRemoteGh`, and the existing agentctl
  process/config suites pass.

