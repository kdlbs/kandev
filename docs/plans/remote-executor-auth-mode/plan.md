---
created: 2026-12-01
status: implemented
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/remote-auth-admission.md
  - ../../specs/executors/system-design/resume-remote-auth.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/integrations/system-design/github-authentication-02.md
legacy_specs: []
---

# Remote executor agent auth mode implementation plan

## Overview

This package is Wave 2, Phase 2 backend, initiative Task 03. The source baseline
is `main` at `3ca28cd416b3`, which includes #5610 at `aed7d1e115c2`.
Start with the profile API and authorization. Next, resolve one mode for
admission and launch. Apply that mode to transport provisioning and the final
agent subprocess.

The [executor requirements](../../specs/executors/requirements/remote-agent-credentials.md#req-executors-remote-agent-credentials-002-unified-managed-vs-executor-auth-mode-binding-scopes-and-settings-ui)
define the outcome. The [architecture decision](../../decisions/2026-11-30-agent-remote-credential-architecture.md)
owns the distinction between agent auth mode and secret scope.

## Scope

- AC-002.1 covers provider credential delivery for SSH, Sprites, both Docker
  transports, and Kubernetes.
- AC-002.2 covers scoped reads of existing secret bindings and refusal of
  profile-supplied proxy upstream URLs.
- AC-002.3 covers explicit mode validation, API round trips, and implicit
  defaults for new and existing profiles.
- AC-002.4 covers agent auth admission and launch after credential revocation.

The sibling Phase 1B package owns new `AgentStateSpec` declarations, durable
layout pinning on Docker, Sprites, and SSH, and orphan GC. Wave 3 owns Settings,
localization, Playwright, and public docs. The proxy and enterprise packages
own `llm_proxy.v1`, server route registration, and admin-only secret-use handles.
The existing initiative manifest and its Phase 1A work order have separate owners.

## Technical approach

- **Profile contract.** Store the choice in `ExecutorProfile.Config` and expose
  it as `config.auth_mode` on the existing profile DTO. The JSON column handles
  old and new rows. Keep missing keys implicit until admission or launch can
  see the selected agent and its profile. Use the same resolver for both.
- **Trust boundary.** Validate the final profile at save and launch with the
  established actor. Reserve `proxy_upstream_url` for refusal. The server
  owns upstream selection. Use a typed agent auth value inside the backend.
  Kubernetes also uses the name `auth_mode` for its cluster connection.
- **Provider inputs.** Preserve source provenance through the launch resolver.
  Apply agent-profile precedence for provider literals. Keep the existing
  secret-conflict veto and general environment tiers. Scope a selected method
  secret with the task's authorized workspace and the user-visible store.
- **Provisioning.** Use the resolved mode before file copies, auth scripts,
  home changes, and OpenCode export. Preserve the existing native-state
  compatibility checks on resume. Non-auth bootstrap still brings up
  agentctl, repository preparation, and the delivery journal.
- **Child process.** Filter inherited provider keys before applying managed
  values. In executor mode, preserve the destination's environment. For
  Copilot, isolate Kandev's managed Git tokens and `gh` shim from the child.
  Keep task Git operations on their existing policy.

### Transport and agent coverage

| Target | Current boundary | Expected evidence and fallback |
| --- | --- | --- |
| SSH, POSIX and Windows | `maybeUploadCredentials`, SFTP, and `sshRemoteAgentEnv` | Owner HOME and login remain visible. Auth sources are gated before assembly. Keep Windows transport and its existing POSIX script restrictions. |
| Sprites | `uploadCredentials`, command and file APIs | Suppress auth scripts and file delivery while retaining Sprite API authentication and helper startup. |
| Local Docker | `DockerExecutor.seedSessionDir` and `buildContainerMounts` | Observe seed files and actual mount targets. A fresh executor-mode container sees the image's login store. |
| Remote Docker | `remoteContainerInputs.DeliverLaunchInputs` | Inspect the tar payload and Docker configuration. Keep helper delivery and the existing retained-container checks. |
| Kubernetes | Bootstrap, shared control CreateInstance, Pod replacement | Observe real serialized env and file writes. Preserve #5610's managed Codex qualification and pinned state. Refuse an incompatible native resume. |
| Copilot, Antigravity, OpenCode v2 | Child spawn and credential bootstrap | Verify Git token origin and native `gh`, Antigravity's remote provider env, and OpenCode's destination ownership. Managed OpenCode keeps its existing capability checks. |
| Local, Worktree, mock, and provider plugins | Existing admission and launch policies | Keep their runtime behavior. The profile upstream check prevents a Kandev routing override. |

## Work orders

The numbers belong to this package. Follow the dependency order below.

- [x] [Task 01 — Profile mode and upstream authorization](task-01-profile-mode.md)
- [x] [Task 02 — Admission and managed credential resolution](task-02-credential-resolution.md)
- [x] [Task 03 — Remote credential provisioning](task-03-remote-provisioning.md)
- [x] [Task 04 — Agent subprocess environment](task-04-child-environment.md)

## Tests

Each work order names the exact commands. Run the new or extended regression
before the code change and again after it. Use the existing transport fakes and
local subprocess tests with synthetic values.

| Criterion | Planned proof |
| --- | --- |
| AC-002.1 | `executor_auth_mode_provisioning_test.go:TestExecutorModeRemoteProvisioning` covers SSH, Kubernetes, and local Docker; `remote_docker_inputs_test.go:TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth` covers remote Docker bundle delivery. Extend `opencode_credentials_test.go:TestConfigureAndStartAgentProvisionsOpenCodeBeforeStart` for destination ownership. `agent_auth_policy_test.go:TestInstanceAgentEnvAuthPolicy` and `remote_auth_environment_test.go:TestExecutorModeCopilotChildUsesRemoteGh` check the final child environment. |
| AC-002.2 | `executor_profile_auth_mode_test.go:TestHTTPExecutorProfileAuthMode` and `executor_profile_upstream_test.go:TestExecutorProfileProxyUpstreamLaunch` cover save and launch. `admission_test.go:TestRemoteAuthAdmissionBindingScopes` and `remote_auth_mode_test.go:TestSelectedProviderBindingFailures` cover permitted, denied, revoked, and conflicting bindings. |
| AC-002.3 | `mode_test.go:TestResolveExecutorProfileAuthMode` covers the default matrix and explicit overrides. Extend `executor_profile_test.go:TestCreateExecutorProfileRoundTripsEveryField` for JSON persistence. |
| AC-002.4 | `admission_test.go:TestRemoteAuthAdmissionAuthMode`, `task_agent_executor_compatibility_test.go:TestTaskAgentExecutorCompatibilityAuthMode`, and `remote_auth_mode_test.go:TestRemoteAuthLaunchEnvironment` cover authorization, proof, and launch after a binding changes. |

After implementation, run `bash scripts/lint-go-changed` with the changed
Go paths. Rerun the documentation checks below and record the results.

## Risks

- A saved mode can conflict with the home or auth store of a retained native
  session. The existing compatibility error must occur before any copy or
  process start that would hide the session's state.
- Git token ownership must survive bootstrap and configure on reused compute.
  Test a remote native token separately from a Kandev-selected Git token.
- An agentctl peer can ignore a new optional field. Require evidence that a
  peer supports the subprocess policy before a launch depends on it.
- The default for an implicit SSH profile depends on the selected agent. The
  profile DTO can report the saved choice without an agent-specific inference.
- If an implicit SSH profile has only ACP gateway fields, the default is
  `executor`. The user must select `managed` for controller gateway delivery.

## Verification results

- `python3 scripts/list-docs.py validate` passed for 475 decisions and 2172
  specifications.
- `python3 scripts/lint-spec-files.py --all` and `git diff --check` passed.
  A separate whitespace check included the new, untracked work orders.
- The repository PR documentation validator exempted the actual docs-only
  diff. With the planned Go entry points, it accepted all four work orders.
  The package's Markdown links and shell syntax checks also passed.
- `go build ./internal/... ./cmd/agentctl/...` passed.
- Full suites pass for `agent/runtime/lifecycle`,
  `orchestrator/executor`, `backendapp`, `task/handlers`, `task/service`,
  `task/repository/sqlite`, `agentctl/server/config`,
  `agentctl/server/instance`, `agentctl/server/process`,
  `agentctl/server/api`, `agent/runtime/agentctl`, and `cmd/agentctl`.
- `executors/authmode`, `agent/remoteauth`, and
  `agent/runtime/environment` pass their focused suites.
- `golangci-lint` reported zero issues for the changed packages.
- Review fixes: resolved mode ignores recorded metadata when an authorized
  profile supplied an empty config; selected provider methods resolve once
  in lifecycle from the authorized profile with scope checks and preserved
  origin; configure carries the policy with a capability gate
  (`TestRemoteAuthModeConfigureCapability`) and recomposes from the
  destination environment with create-time provenance; Git `gh_cli_env` stays
  selected and the isolated Copilot child resolves the real destination `gh`
  (`TestExecutorModeCopilotChildUsesRemoteGh`); retained
  Docker/Kubernetes native layouts reject incompatible mode switches;
  Kubernetes resume refreshes and clears both selections; repository omission
  survives service-to-repository races; Docker/Kubernetes still deliver
  selected non-auth bundles; Antigravity prefixes apply consistently and
  local precedence is untouched.

Each work order records its own results below.
