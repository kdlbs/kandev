---
id: "03-remote-provisioning"
title: "Remote credential provisioning"
status: complete
wave: 3
depends_on:
  - "02-credential-resolution"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 03 — Remote credential provisioning

## Summary

Use the resolved mode at the start of each transport's credential delivery.
In executor mode, the destination owns the login store. Managed mode
continues to use the transport's existing credential delivery.

## In scope

- **SSH.** Gate the auth work reached from `maybeUploadCredentials` and
  `uploadCredentials`. Keep SFTP copies, legacy auth-target home overrides,
  and catalog `SetupScript` calls off the executor-mode branch. Keep
  POSIX and Windows bootstrap, tunnel, and remote env rules. The controller
  does not supply the remote user's `HOME`.
- **Sprites.** Apply the mode before `uploadCredentials`,
  `runAuthSetupScripts`, and the credential target-home lookup. Keep Sprite
  API token, agentctl startup, and required repository commands.
- **Local Docker.** Make `DockerExecutor.seedSessionDir` and
  `ContainerManager.buildContainerMounts` agree. A fresh executor-mode
  container uses the image's home. A generated seed mount must not hide an
  image-owned login directory. Keep every mount unrelated to auth delivery.
- **Remote Docker.** In `remoteContainerInputs.DeliverLaunchInputs`, keep
  helper delivery. Gate `addAgentSession` and `seedAgentSessionArchive` so
  the launch tar contains no controller auth files in executor mode. Both
  Docker paths have no separate catalog auth script runner to add.
- **Kubernetes.** Gate `materializeKubernetesCredentials` on bootstrap and
  the shared-control path. In `kubernetesAuthEnvironment` and
  `kubernetesSessionEnvironment`, retain the Pod's `HOME` in executor mode.
  Keep the shared control process on its native home even if its first
  session uses a managed home. Set a managed home on the session instance.
  Keep the private control env file and nonce that start agentctl. Exclude
  provider data from the serialized env. Preserve the journal and cache paths.
  For a new executor-mode session, skip the Codex auth-store overlay and
  generated `CODEX_HOME` from #5610. Keep managed Codex behavior.
- Keep ordinary repository and executor prepare scripts. Keep explicitly
  selected, non-auth portable bundles through the existing uploader and
  conflict rules. Use the actual destination path in executor mode. A bundle
  must not replace the destination's authentication store or relocate its home.
- In `Manager.provisionOpenCodeCredentials`, apply the mode before checking
  `opencode-credential-bootstrap.v1`, inspecting the store, or running export.
  Executor mode takes the same no-copy path as destination status `present`.
  Leave XDG paths and store status untouched. Managed v2 keeps its
  `empty` / `present` / `pending` behavior and v1 keeps its file method.
- On cold resume or Pod replacement, reuse the mode policy at the existing
  launch boundary. Keep native-state ownership. If the requested mode would
  change a recorded native path or reuse a now-incompatible auth store,
  return the existing compatibility or recovery error before mutation.
  Keep the native conversation ID and the existing explicit recovery path.

## Out of scope

New state layouts, additional `AgentStateSpec` declarations, auth file
cleanup, and credential migrations between storage planes.

## Acceptance

1. With selected file and script methods available, executor mode does
   neither auth operation across all five executor types. The fake transport
   sees the destination's login files and home where the transport owns a home.
2. The same managed fixture reaches its existing auth delivery. Kubernetes
   retains its pinned state behavior and a mode conflict fails before
   overwriting any state.
3. Executor-mode OpenCode v2 reaches start with zero credential status,
   import, or export calls. The managed `present` case still skips export.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v \
  ./internal/agent/runtime/lifecycle \
  -run '^Test(ExecutorModeRemoteProvisioning|ExecutorModeNativeResumeCompatibility|ExecutorModeRemoteInputsDeliverBundlesWithoutAuth|SSHExecutorUploadCredentials|RemoteInputsDeliverHelperAndCredentials|RemoteInputsRedeliverOnlyHelpersOnResume|SeedAgentSessionDir_OnlyCopiesAuthFiles|KubernetesBootstrapOwnsControlEnvironmentAndPreservesOfficeEnvironment|KubernetesSessionStateStaysPinnedAcrossCredentialChange|KubernetesRefreshRemoteInstanceRehandshakesActiveRestart|ConfigureAndStartAgentProvisionsOpenCodeBeforeStart|OpenCodeCredentialRestartWithoutSource)$')
```

- Add `TestExecutorModeRemoteProvisioning` in
  `executor_auth_mode_provisioning_test.go`. Use the SSH integration fake,
  Sprites HTTP fake, local Docker session directory, remote Docker archive
  writer, and Kubernetes exec recorders. Observe files, commands, env, and
  mounts at the relevant transport boundary. Include a managed control
  and non-auth bootstrap evidence for each transport.
- Add `TestExecutorModeNativeResumeCompatibility` alongside the provisioning
  tests. Check a compatible resume and an incompatible mode change on
  retained compute. Assert that rejection leaves native identity and files intact.
  Cover an executor-mode sibling after a managed session uses shared control.
- Extend `opencode_credentials_test.go:TestConfigureAndStartAgentProvisionsOpenCodeBeforeStart`.
  Make the exporter and import endpoint observable and enable the managed
  method that would otherwise use them.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/{executor_ssh,executor_ssh_credentials,executor_sprites_credentials}.go`
- `apps/backend/internal/agent/runtime/lifecycle/{executor_docker,docker_launch,container,agent_session_seeder,remote_docker_inputs}.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_{bootstrap,session_env,files,agent_state,refresh}.go`
- `apps/backend/internal/agent/runtime/lifecycle/{opencode_credentials,manager_kubernetes_refresh}.go`
- Existing transport tests and the focused cases above

## Dependencies

Task 02 carries the effective mode and resolves managed provider bindings.

## Risks

- Kubernetes needs its control env even when provider auth delivery is off.
  Check data contents and readiness before removing any file write.
- Local Docker's session bind mount can hide existing login data even with
  zero copied credentials. Check the actual mount configuration.
- A retained runtime can have prior managed credentials in its home.
  Reattaching cannot treat that home as proof of destination ownership.

## Parallelism

`sequential`

## Inputs

- [Agent durable state contract](../../specs/agents/system-design/agent-durable-state-contract.md#per-agent-contract-matrix)
- [OpenCode v2 credential contract](../../specs/executors/system-design/opencode-v2-credentials.md)
- `executor_ssh_credentials_remote_test.go`, `executor_sprites_remote_test.go`,
  `remote_docker_inputs_test.go`, and `executor_kubernetes_bootstrap_test.go`
  in the lifecycle package

## Results

Implemented.

- SSH and Sprites skip auth files, auth setup scripts, auth home probing, and
  method-secret reveals in executor mode while keeping bootstrap, helper
  delivery, and non-auth portable bundles.
- Local Docker skips the managed session seed and its bind mount in executor
  mode so the image login store stays visible, then delivers selected
  non-auth bundles through the daemon archive. Remote Docker keeps helper
  delivery, omits auth files, and still delivers selected bundles.
- Kubernetes skips credential materialization and the agent state config
  overlay, retains the Pod `HOME` (and skips generated agent-state env), keeps
  the control env file and nonce, and keeps the shared-control process on its
  native home.
- OpenCode credential provisioning returns before capability, status, import,
  or export calls in executor mode.
- Tests: `TestExecutorModeRemoteProvisioning`, `TestExecutorModeNativeResumeCompatibility`,
  `TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth`, and the existing
  credential/bootstrap/OpenCode regressions pass.

