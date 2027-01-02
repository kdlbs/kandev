---
created: 2027-01-01
status: implemented
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
legacy_specs: []
---

# Implementation Plan: Sprites agent Node.js

## Overview

Agents start in a Sprite whatever toolchain configuration the repository has. Task 01
adds the launcher to agentctl. Task 02 turns it on for Sprites and checks it on a real
sandbox. Both ship in one pull request.

## Root cause

Sprites 2 provides Node.js through mise shims. Kandev runs the agent's `npx` command in
`/workspace`, so the shim reads the repository's `mise.toml`. mise refuses an untrusted
file, and the agent exits with status 1. Setup passes because `AgentInstallProvider`
installs agents from `$HOME`. Any repository with a mise configuration that needs trust
is affected. PR 6599 did not cause this.

## Evidence

The failed task's preparation output contains `Reshimming mise 26.10.0...`, and its
startup cause is `mise_config_untrusted`.

Measured on 2027-01-01 on macOS with mise 2026.12.21, an isolated mise directory and
Node.js 22 as the default outside the workspace. Each result is one run:

| Agent and repository | `npx` through the shim | Real Node.js, same `PATH` |
| --- | --- | --- |
| codex-acp 2.18.0, this repository's `mise.toml` | Not trusted, exits | Initializes |
| codex-acp 2.18.0, `.tool-versions` with Node.js 14 | Node.js install fails, exits | Initializes |
| claude-agent-acp 0.120.1, this repository's `mise.toml` | Not trusted, exits | Initializes, opens a session |
| claude-agent-acp 0.120.1, `.tool-versions` with Node.js 14 | Node.js install fails, exits | Initializes, opens a session |

Codex stopped at `Authentication required` when opening a session, because the test had
no login. With Node.js first in `PATH`, commands of a test agent found that Node.js
instead of the shim. With the direct launch they found the shim.

Not tested: a real Sprite, a complete prompt, and the launcher subcommand itself. Task
02 starts with the real Sprite.

## Scope

### In scope

- Managed npm agents in Sprites: sessions, one-shot prompts and terminal agents.
- Every other `npx` agent command in Sprites, with the `PATH` exception in the design.
- Public documentation of the behavior.

### Out of scope

- Running `mise trust`, or changing saved prepare scripts.
- Commands that the agent runs, including MCP servers started with `npx`. They obey the
  repository configuration and can still report the trust error.
- Agent probes and utility prompts, which do not run in the task's repository.
- Local, worktree, Docker, Kubernetes and SSH launches.
- Publication is deferred to the assigned PR step.

## Technical approach

The [Agent Node.js](../../specs/executors/system-design/sprite-runtime.md#agent-nodejs)
design owns the contract. The launcher reuses `InspectNpxExecutionTree`,
`MatchBuiltinManagedNPMRuntime` and `PrepareNPMProjectPrefix`, and follows the existing
`agentctl` subcommands. It needs no new dependency, setting or provider call.

| Launch | Behavior | Evidence |
| --- | --- | --- |
| Managed npm agent, pinned version | Direct start with the real Node.js | Task 01 tests, task 02 live check |
| Unpinned `npx -y` agent | Real Node.js first in `PATH` | Task 01 test |
| Native binary or custom command | Unchanged | Task 01 test |
| Older controller in a kept sandbox | Field ignored, launch unchanged | Optional JSON field |
| Other executors | Unchanged | Task 02 test |

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.13 | `TestAgentLaunchIgnoresWorkspaceToolchain`, `TestAgentLaunchFallsBackToNpx`, `TestSpritesE2EAgentStartsInUntrustedMiseRepository` |
| 001.14 | `TestAgentLaunchKeepsAgentPath`, `TestBuildFinalCommandIsolatesAgentNode` |

## E2E tests

No rendered UI changes, so there is no Playwright test. The live Sprite check in task 02
covers the user's journey.

## Work orders

- [x] [Task 01: Start agents with the sandbox's Node.js](task-01-agent-launcher.md)
- [x] [Task 02: Turn it on for Sprites](task-02-enable-sprites.md)

## Verification results

All scenarios pass; each work order holds its commands and evidence. The live check
ran on a temporary Sprite 2 on 2027-01-01. Prompts were not sent, because the sandbox
had no agent login. Broad suites are left to CI.

## Risks

- The agent process becomes `node` instead of `npx`. Cleanup, orphan checks or startup
  evidence that reads the command line could miss it. Task 01 checks these readers.
- An agent that starts `node` by name still meets the shim. Codex and Claude did not when
  they initialized. The live check covers a start on a real sandbox.
- The live check needs a token that the user supplies.
- Kept sandboxes work only after their controller is replaced.
