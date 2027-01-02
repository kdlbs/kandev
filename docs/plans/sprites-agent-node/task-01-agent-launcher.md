---
id: "01-agent-launcher"
specification_version: 1
title: "Start agents with the sandbox's Node.js"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.13
  - AC-EXECUTORS-SPRITE-RUNTIME-001.14
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 01: Start agents with the sandbox's Node.js

## Summary

agentctl gets an `agent-launch` subcommand that starts a managed npm agent with the Node.js
found outside the workspace. The `isolate_agent_node` instance field selects it. Nothing sets
the field yet.

## In scope

- The subcommand, its fallback and its unpinned `npx -y` form.
- The instance field and its path to the process configuration.
- Sessions, one-shot prompts and terminal agents, with and without a launch wrapper.
- A check of every reader of the agent's command line, such as orphan cleanup and startup evidence.

## Out of scope

- Setting the field for Sprites, which task 02 owns.
- Windows, where no Sprite runs. The subcommand reports that it is unsupported.

## Acceptance

- With a `node` and `npx` that fail inside the workspace, the agent starts with the one found from `$HOME`, in the workspace.
- The agent's environment, including `PATH`, equals the composed agent environment.
- Without the field, every launch command is unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/agentctl/agent_launch.go",
    "apps/backend/cmd/agentctl/agent_launch_test.go",
    "apps/backend/cmd/agentctl/agent_launch_unix.go",
    "apps/backend/cmd/agentctl/agent_launch_windows.go",
    "apps/backend/cmd/agentctl/main.go",
    "apps/backend/internal/agent/managedruntime/cache_inventory.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/process/agent_node.go",
    "apps/backend/internal/agentctl/server/process/agent_node_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
    "apps/backend/internal/agentctl/server/process/launch_wrapper.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_temp_test.go",
    "apps/backend/internal/agentctl/server/process/passthrough.go",
    "apps/backend/internal/common/agentlaunch/command.go",
    "apps/backend/internal/common/agentlaunch/command_test.go"
  ],
  "scenarios": [
    {
      "id": "workspace-toolchain-ignored",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.13"
      ],
      "owner": "01-agent-launcher",
      "setup": "fake node and npx shims that exit 1 when the working directory is the workspace, a real script runtime outside it, and a package in an npx cache",
      "action": "run agent-launch in the workspace",
      "expected": "the package script runs in the workspace with its arguments, and its stdout contains no npm output",
      "check": "TestAgentLaunchIgnoresWorkspaceToolchain",
      "surfaces": []
    },
    {
      "id": "agent-path-kept",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.14"
      ],
      "owner": "01-agent-launcher",
      "setup": "the same fixture with a marker PATH, then an unpinned npx -y command",
      "action": "run agent-launch and read the environment of the started script",
      "expected": "the managed agent sees the received PATH; the unpinned agent sees the real directory first",
      "check": "TestAgentLaunchKeepsAgentPath",
      "surfaces": []
    },
    {
      "id": "launcher-falls-back",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.13"
      ],
      "owner": "01-agent-launcher",
      "setup": "no Node.js outside the workspace, then a package without a Node.js script, then a failed install",
      "action": "run agent-launch",
      "expected": "the first two run the received npx command; the third exits with the npm status and keeps its stderr",
      "check": "TestAgentLaunchFallsBackToNpx",
      "surfaces": []
    },
    {
      "id": "field-selects-launcher",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.13",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.14"
      ],
      "owner": "01-agent-launcher",
      "setup": "session, one-shot, terminal and wrapped configurations, with the field set and unset, and a native binary",
      "action": "build the final command",
      "expected": "only npx commands with the field use agent-launch; a wrapper stays outermost; the reported command stays npx; a private repair cache is passed on",
      "check": "TestBuildFinalCommandIsolatesAgentNode and TestPassthroughStartIsolatesAgentNode",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is npm output on stdout, which breaks the agent protocol. The first
scenario makes the fake npm write to stdout. Write each test first and see it fail.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/agentctl -run '^TestAgentLaunch' -count=1 -timeout=120s)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'BuildFinalCommand|IsolatesAgentNode|ManagedRuntime|PreparedRuntime|LaunchWrapper' -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/instance ./internal/agentctl/server/config ./internal/agent/managedruntime -count=1 -timeout=180s)
(cd apps/backend && GOOS=windows go build ./cmd/agentctl)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/passthrough.go`
- `apps/backend/internal/agentctl/server/process/agent_node_test.go`
- `apps/backend/internal/agentctl/server/process/agent_node.go`
- `apps/backend/internal/common/agentlaunch/command_test.go`
- `apps/backend/internal/common/agentlaunch/command.go`
- `apps/backend/cmd/agentctl/agent_launch_windows.go`
- `apps/backend/cmd/agentctl/agent_launch_unix.go`
- `apps/backend/cmd/agentctl/main.go`
- `apps/backend/cmd/agentctl/agent_launch.go`
- `apps/backend/cmd/agentctl/agent_launch_test.go`
- `apps/backend/internal/agent/managedruntime/cache_inventory.go`
- `apps/backend/internal/agent/runtime/agentctl/control.go`
- `apps/backend/internal/agentctl/server/config/config.go`
- `apps/backend/internal/agentctl/server/instance/instance.go`
- `apps/backend/internal/agentctl/server/instance/manager.go`
- `apps/backend/internal/agentctl/server/process/launch_wrapper.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/manager_temp_test.go`

## Dependencies

None

## Risks

- The install step must not read stdin, which carries the agent protocol.
- Cache repair compares the logical npx command. Keep `managedRuntimeCommand` unchanged.
- The managed GitHub CLI shim directory must stay first in the agent's `PATH`.

## Parallelism

`sequential`

## Inputs

- [Agent Node.js](../../specs/executors/system-design/sprite-runtime.md#agent-nodejs)
- `cmd/agentctl/main.go`: the `ssh-reconcile` and `tcpstdio` dispatch, the pattern to follow.
- `internal/agentctl/server/process/launch_wrapper.go`: `prepareSessionArgs` and `prepareOneShotArgs`.
- `internal/agentctl/server/process/manager.go`: `buildFinalCommand` and `prepareManagedRuntimeCommand`.
- `internal/agentctl/server/process/interactive_lifecycle.go`: `startProcess`.
- `internal/agentctl/server/process/managed_runtime_cache_evidence.go`: `exactManagedRuntimePackage`.
- `internal/agent/managedruntime/cache_inventory.go`: `InspectNpxExecutionTree` and `NpxExecutionRoot`.
- `internal/agent/managedruntime/prepared_runtime.go`: `allocateOwnedRuntime`, an npm install without a start.
- `internal/agentctl/server/instance/instance.go`: `RequiresProcessKill`, the field pattern to follow.
- `internal/agentctl/server/process/manager_temp_test.go`: `TestManager_BuildFinalCommandPreparesManagedNpmPrefixOutsideAgentHome`, the test to extend.

## Results

```json
[
  {
    "id": "workspace-toolchain-ignored",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "40cf96e63901dd2b291f3df059c19bf6046209737cdb132c1ff8cc40bcda32ce",
    "command": "TMPDIR=/private/tmp go test -trimpath ./cmd/agentctl -run '^TestAgentLaunch'",
    "observed": "Passed: the package script ran in the workspace and npm output went to stderr only.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log": "43056cec11fe879064e7d3fc45db52fd1f3fa29afd7b90e44ac3e2d4c1442360"
    },
    "verdict": "pass"
  },
  {
    "id": "agent-path-kept",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "40cf96e63901dd2b291f3df059c19bf6046209737cdb132c1ff8cc40bcda32ce",
    "command": "TMPDIR=/private/tmp go test -trimpath ./cmd/agentctl -run '^TestAgentLaunch'",
    "observed": "Passed: a pinned agent kept the received PATH; an unpinned one got the real Node.js directory first.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log": "43056cec11fe879064e7d3fc45db52fd1f3fa29afd7b90e44ac3e2d4c1442360"
    },
    "verdict": "pass"
  },
  {
    "id": "launcher-falls-back",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "40cf96e63901dd2b291f3df059c19bf6046209737cdb132c1ff8cc40bcda32ce",
    "command": "TMPDIR=/private/tmp go test -trimpath ./cmd/agentctl -run '^TestAgentLaunch'",
    "observed": "Passed: both fallbacks ran npx unchanged and a failed install returned npm's status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/launcher.log": "43056cec11fe879064e7d3fc45db52fd1f3fa29afd7b90e44ac3e2d4c1442360"
    },
    "verdict": "pass"
  },
  {
    "id": "field-selects-launcher",
    "attempt": 1,
    "revision": "8722177f1571cf9c5e7c45e3892ed5563f6aeaf6+dirty-worktree",
    "digest": "40cf96e63901dd2b291f3df059c19bf6046209737cdb132c1ff8cc40bcda32ce",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'BuildFinalCommand|IsolatesAgentNode|ManagedRuntime|PreparedRuntime|LaunchWrapper|Passthrough'; instance, config, managedruntime and agentlaunch packages; GOOS=windows go build ./cmd/agentctl",
    "observed": "Passed. Without TMPDIR=/private/tmp five existing cache tests fail on the macOS temp symlink.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/process.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/other.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/process.log": "db5b8fa113260a9d5b4ae7108f3dc093d1100ba36f7c57b89ec4efc3f139a0e0",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-agent-node-20270101/other.log": "d5ffc3e85dc6bccdf6ca4297bbf1272d9cb468ac5320a2494a734e48ccd47722"
    },
    "verdict": "pass"
  }
]
```
