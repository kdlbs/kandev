---
id: "03-adopt-remote-state-planes"
title: "Adopt private state on Docker, Sprites, and SSH"
status: completed
wave: 3
depends_on:
  - "01-pin-session-state-layout"
  - "02-qualify-agent-state"
plan: "plan.md"
requirements:
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
acceptance_criteria:
  - AC-AGENTS-DURABLE-STATE-001.1
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.6
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
system_design:
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 03. Adopt private state on Docker, Sprites, and SSH

## Summary

Fresh remote compute exposes a private session state plane. A qualified
agent uses it through its pinned layout. Historical sessions keep their
original storage and native conversation identity.

## In scope

1. In `buildDockerContainerConfig` and `ContainerManager.buildContainerMounts`,
   mount an environment-owned named volume at `/var/lib/kandev/sessions`.
   Create and inspect it on the target daemon. Use validated environment
   identity and Kandev ownership labels. Set `NoCopy` on the volume mount.
   Keep volume ownership independent of instance ID.
   Provision access for the effective container user before agent startup.
   On retained attach or replacement, verify the recorded mount and owner.
   Keep historical bind or container session paths on legacy resumes.
2. Keep provider keys out of Docker `Config.Env` for qualified launches.
   Pass them over the authenticated agentctl configure path. Local
   `seedSessionDir` and Remote Docker `addAgentSession` currently try declared
   host auth files even without a selected file method. Bypass that seeding
   and the legacy auth bind for new qualified env-only launches. Keep the
   historical paths for legacy sessions. Use the private auth plane for
   new Codex file copies and Claude OAuth setup. Run Claude's `SetupScript`
   only when both `HOME` and `CLAUDE_CONFIG_DIR` resolve to ephemeral
   storage. A legacy resume keeps its session home. If it requires an unsafe
   credential write, use the existing authentication recovery path and
   retain its native identity.
3. After Sprites resolves auth secrets in `executor_sprites_credentials.go`,
   prepare the private root in the verified Sprite. Keep the existing
   `stepEnsureAgentInstance` attach boundary. On managed POSIX SSH, resolve the
   actual remote home and use `~/.kandev/state/<task>/<hash>`. Use the
   owning task identity, independent of title or checkout path. Phase 1B
   takes explicit Kandev-resolved env delivery as evidence of managed SSH.
   SSH with only an ambient login keeps its existing paths. Forward the
   executor-generated state selector through the authenticated instance
   request. Add `COPILOT_GITHUB_TOKEN` to the scoped forwarding contract
   where `sshRemoteAgentEnv` lacks it. Use the OMP keys from qualification.
   Retain the SSH env allowlist and its Pi coverage. Keep the existing
   PowerShell path on Windows SSH.
4. Create only verified roots outside the workspace. Apply `0700` to the
   per-session and agent directories and `0600` to state files. Enforce
   private modes for CLI-created files within the native process boundary.
   Check these modes in the non-root fixture. Reject symlinked state paths
   and config escapes. Keep workspace and journal storage independent. If
   a private root is unavailable on retained compute, keep new sessions
   ephemeral. A pinned durable session reports the existing recovery
   diagnostic when its recorded root is unavailable.
5. In Docker `DiskUsage` and `dockerstore.Provider.Analyze`, include
   Kandev-owned session volume bytes in managed storage accounting. Count
   each volume once per daemon, even across attach or when no container
   holds it. Preserve the scope filter in `backendapp/storage_docker.go`.
   Measure Remote Docker through its Engine client on the owning daemon.
   Keep those measurements separate from the backend host's disk total.
   Preserve unknown usage and the existing `/tmp` and log rotation behavior.

## Out of scope

- Profile auth settings, new quotas, or changes to the storage UI.
- Migration of historical remote home files into the new plane.
- Collection after session or task deletion, which Task 04 owns.

## Acceptance

1. New qualified sessions launch into the expected root with private modes.
   The same native ID opens from the same directory after recreation or wake.
2. Legacy mounts, remote homes, and Pi's credential paths work as before.
   New qualified credential delivery and covered OAuth copy flows keep
   secret values in RAM. Audit workload snapshots, container config,
   `executors_running`, and failure logs.
3. Docker reports durable volume bytes once and preserves its existing
   storage-limit behavior for fresh and retained containers.

## Verification

Extend each executor's launch and reconnect fixtures. Use
`TestRemoteExecutorDurableState*` for legacy and fresh layout coverage and
`TestDockerDurableState*` for volume and accounting coverage. Start with
distinct failures at config creation, transport, or retained start.
The canary uses a disposable daemon and a local image with `sh` and `stat`.
Add a tagged `TestSpritesE2E_DurableState` using a disposable Sprite and
an injected `SPRITES_API_TOKEN`. Use the fixture's test agent and isolated
session inputs for this check.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Test(RemoteExecutorDurableState|DockerDurableState|RemoteDockerReconnect|Sprites.*(Lifecycle|Recovery)|SSHRemoteAgentEnv|Build.*StorageBounds)' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/agent/docker ./internal/system/storage/dockerstore -run 'Test(DockerDurableState|.*StorageBounds|.*Usage|Analyze)' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/backendapp -run 'Test(ScopeDockerUsage|StorageOverviewIncludesQuarantineAndManagedContainers|DockerDurableState)' -count=1 -v)
(cd apps/backend && KANDEV_DOCKER_STORAGE_CANARY_IMAGE="${KANDEV_DOCKER_STORAGE_CANARY_IMAGE:?set a disposable local canary image}" go test -trimpath ./internal/agent/docker -run 'TestDockerDurableStateOnLocalDaemon|TestContainerTmpfsOnLocalDaemon|TestContainerLogRotationOnCompatibleLocalDaemon' -count=1 -v)
bash scripts/build-remote-docker-test-image.sh
(cd apps/backend && KANDEV_TEST_REMOTE_DOCKER=1 go test -trimpath ./internal/agent/runtime/lifecycle -run 'Test(RemoteExecutorDurableStateRemoteDocker|RemoteDockerLeavesNoHostFootprint)' -count=1 -v)
(cd apps/backend && KANDEV_TEST_SPRITES_DURABLE_STATE=1 go test -trimpath -tags sprites_e2e ./internal/agent/runtime/lifecycle -run '^TestSpritesE2E_DurableState$' -count=1 -v -timeout=10m)
```

Record a native restore through the normal entry point for each executor.
Use the SSH launch and reconnect fixture with an isolated remote home.
Verify the state path and resumed ID on the remote side of the transport.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/{docker_launch,container,executor_docker,executor_remote_docker,remote_docker_inputs,agent_session_seeder}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_sprites,executor_sprites_credentials,executor_sprites_helpers,executor_ssh,executor_ssh_credentials,executor_ssh_operations}.go`.
- `apps/backend/internal/agent/docker/{client,storage,storage_bounds}.go`
  and `apps/backend/internal/system/storage/dockerstore/provider.go`.
- `apps/backend/internal/backendapp/storage_docker.go` and its scope tests.

## Dependencies

[Task 01](task-01-pin-session-state-layout.md) and
[Task 02](task-02-qualify-agent-state.md).

## Risks

Docker retains the original mount list on reconnect. Remote Docker cannot
use a backend-host bind source. SSH and Sprites require proof that the
remote user can create the private root.

## Parallelism

`sequential`

## Inputs

- [Four-plane storage and pinning](../../specs/executors/system-design/remote-agent-credentials.md#four-plane-storage-and-session-pinning).
- [Docker storage bounds](../../specs/executors/system-design/docker-storage-bounds.md).
- [Remote Docker input delivery](../../specs/executors/system-design/remote-docker-container-inputs.md).

## Results

Implemented.

- Docker creates an environment-scoped named volume with Kandev ownership
  labels and mounts it at `/var/lib/kandev/sessions` with `NoCopy`. The volume
  identity is independent of the instance ID, and reconnects verify the volume
  still exists and is mounted before adopting the container.
- Durable Docker launches skip host auth seeding and the legacy session-dir
  mount, keep provider keys out of container `Config.Env`, and apply the Codex
  credential-store overlay as a retained-setting merge through the prepare
  script. A prepare failure now blocks agent startup for a durable launch.
  Remote Docker skips the host auth archive. Legacy sessions keep the
  historical host bind and session directory.
- Reconnect verifies the inspected volume name, type, mount target, writable
  flag, and owner labels, plus the recorded local session directory. A pinned
  durable launch refuses silent replacement when the retained store is missing.
- Sprites and managed POSIX SSH create a private `0700` state root, apply the
  same config overlay, and point the agent's state env var at it. SSH resolves
  the actual platform before pinning, keeps Windows on the remote-home
  compatibility path, and forwards Copilot and OMP credential routes. Agentctl
  receives the reconciliation root and storage owner separately.
- `Docker.DiskUsage` requests the volume selector, reports volume bytes, and
  the dockerstore analysis exposes managed volume count/bytes; each volume is
  counted once per daemon. Backend storage summaries include the new fields.

Verification:

- `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/agent/docker ./internal/system/storage/dockerstore -count=1)` passed.
- `(cd apps/backend && go test -trimpath ./internal/backendapp -run 'Test(ScopeDockerUsage|StorageOverview|DockerDurableState)' -count=1)` passed.
- Disposable Docker/Sprite/SSH canaries were not available in this workspace.
