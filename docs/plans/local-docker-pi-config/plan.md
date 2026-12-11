---
created: 2026-12-11
status: complete
requirements:
  - REQ-AGENTS-PI-REMOTE-AUTH-001
  - REQ-AGENTS-PI-REMOTE-AUTH-002
  - REQ-EXECUTORS-REMOTE-DOCKER-002
system_design:
  - ../../specs/agents/system-design/pi-remote-auth.md
  - ../../specs/executors/system-design/remote-docker-container-inputs.md
legacy_specs: []
---

# Deliver Pi configuration to Local Docker

## Overview

With **Copy auth files** and **Copy Pi settings and models** selected, a fresh
Local Docker task needs `auth.json`, `settings.json`, and `models.json` in
`/root/.pi/agent/` before ACP session creation. In the reported case, Pi has no
models and `session/new` fails with `authentication_required`.
[GitHub issue #5838](https://github.com/kdlbs/kandev/issues/5838). This is the
Local Docker counterpart of
[the Remote Docker fix](../remote-docker-pi-config/plan.md).

## Root cause and evidence

`PiACP.Runtime()` sets `SessionDirTemplate` to `{home}/.pi` and leaves
`SessionDirTarget` empty. Pi is the only built-in agent with a
`PortableConfig` bundle and no session-directory target. Codex, Codex App
Server, Claude, OpenCode, and the mock agent all declare one.

In Local Docker managed mode, `DockerExecutor.seedSessionDir` writes Pi's
`auth.json` and the selected `pi.config` files to
`<kandev-home>/agent-sessions/<instance>/.pi/agent/` on the host. The only
path from that directory into the container is the session bind mount built by
`ContainerManager.expandMounts`. That mount requires both a source and a
target, so the files are dropped without a log entry. `NewContainerManager`
installs no `seedCreatedContainer` hook for Local Docker, so no other delivery
path exists. Executor mode already works because `deliverExecutorModeBundles`
falls back to `/root` for an empty target.

Pi has no `StateSpec`, so it always uses the legacy layout, where the session
mount is not filtered out.

## Requirement conformance

This is a conformance bug, so no requirement changes. Local Docker violates
`AC-AGENTS-PI-REMOTE-AUTH-002.1` and `AC-AGENTS-PI-REMOTE-AUTH-002.3` for the
bundle, and `AC-AGENTS-PI-REMOTE-AUTH-001.1` for `auth.json`. Remote Docker
managed mode also violates `AC-AGENTS-PI-REMOTE-AUTH-001.1` today, because
the empty target bypasses credential seeding. Declaring the target fixes both
executors and still satisfies `AC-EXECUTORS-REMOTE-DOCKER-002.4` and
`AC-EXECUTORS-REMOTE-DOCKER-002.5`.

The [Pi system design](../../specs/agents/system-design/pi-remote-auth.md)
now records the `/root/.pi` target, and the
[Remote Docker design](../../specs/executors/system-design/remote-docker-container-inputs.md)
no longer uses Pi as the empty-target example.

## Scope and design

Declare `SessionDirTarget: "/root/.pi"` on Pi. This one declarative change uses
the existing per-agent mechanism and adds no executor code.

| Launch | Before | After |
|---|---|---|
| Local Docker, managed | Files seeded on the host but never mounted | `<instance>/.pi` bind-mounted at `/root/.pi`, with `agent/auth.json` and the selected bundle |
| Local Docker, executor mode | Bundle copied to `/root/.pi/agent/` | Unchanged; home resolved from the target as `/root` |
| Remote Docker, managed | Bundle only under `/root/.pi/agent/` | Session dir created, `auth.json` merged, and the bundle under `/root/.pi/agent/` |
| Remote Docker, executor mode | Bundle only | Unchanged |
| SSH, Sprites, Kubernetes | Do not read `SessionDirTarget` | Unchanged |

The empty-target branches in `remote_docker_inputs.go` and
`deliverExecutorModeBundles` stay as general behavior for agents without a
target. Their regression test moves to a test-only agent with an empty
target, so coverage does not depend on Pi.

## Verification

| Acceptance criteria | Evidence |
|---|---|
| `AC-AGENTS-PI-REMOTE-AUTH-001.1`, `AC-AGENTS-PI-REMOTE-AUTH-002.1`, `AC-AGENTS-PI-REMOTE-AUTH-002.3` (Local Docker) | New `TestLocalDockerPiSessionMountCarriesSeededFiles` fails before the fix because no target is returned |
| `AC-EXECUTORS-REMOTE-DOCKER-002.4`, `AC-EXECUTORS-REMOTE-DOCKER-002.5`, `AC-AGENTS-PI-REMOTE-AUTH-001.1` (Remote Docker) | Updated `TestRemoteInputsDeliverPiConfig` covers managed and executor-mode archive entries; `TestRemoteInputsDeliverBundlesWithoutSessionTarget` keeps empty-target coverage |
| Pi declaration | `pi_acp_test.go` pins the template and target |

## Work orders

- [x] [Task 01. Declare Pi's container session target](task-01-declare-pi-session-target.md) (done)

## Risks and exclusions

- The `/root/.pi` target assumes the default root-run image, like every other
  agent target. Custom image users and `PI_CODING_AGENT_DIR` are out of scope.
- Pi sessions and the `pi-acp` session map now live in the Kandev-managed
  per-instance session dir on Local Docker, as Claude and Codex sessions do.
  Destructive stops already remove that dir through `CleanupAgentSessionDir`.
- Remote Docker managed mode now copies `auth.json` for Pi. The requirement
  already calls for this, but users will see a behavior change.
- An explicit managed Docker profile now copies only its selected file methods.
  A profile that stored no file selection keeps the legacy automatic seeding,
  so existing profiles continue to authenticate.
- The durable-state layout drops the session mount for every agent. Pi has no
  `StateSpec`, so this does not affect Pi, and the gap for other agents is out
  of scope.
