---
created: 2026-12-28
status: implemented
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-008
  - REQ-WORKSPACES-TASK-ENV-MANAGER-009
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
  - ../../specs/workspaces/system-design/task-environment-focus.md
legacy_specs: []
---

# Implementation Plan: Remote Docker status and dynamic profile environment checks

## Overview

Fixes [#6361](https://github.com/kdlbs/kandev/issues/6361) and
[#6362](https://github.com/kdlbs/kandev/issues/6362). Both reports include a
patch against `2b72100f9` that applies cleanly to `a664b46ef`. The defects are
independent, so each has its own work order and either can ship first.

Confirmed root causes:

1. **#6361.** `pollOneRemoteStatus` skips runtimes that do not implement
   `RemoteStatusProvider`. `RemoteDockerExecutor` does not, so `remote_state`
   stays empty and the sidebar shows its unavailable fallback.
2. **#6362.** `taskEnvironmentInputs` resolves only `AgentProfileID`. For a
   dynamic profile that is a routing profile, which `ResolveProfile` rejects
   with `ErrVirtualProfile`. Every conflict and pending check then fails.

The reported patches need two additions:

- `getCloudState` treats any recent non-SSH check without an error as
  connected. Once Remote Docker reports state, an exited or missing container
  would get the green glyph.
- The Environment panel loads its inventory and subscribes to profile updates
  by `agent_profile_id` alone. For a dynamic session it lists the wrong
  profile and misses edits to the profile that runs.

## Scope

### In scope

- Remote Docker container state in task indicators, with a correct glyph.
- Conflict and pending checks, inventory and refresh for dynamic sessions.

### Out of scope

- Status for a container before Kandev attaches to it. That needs a new SSH
  connection and stays unavailable.
- Which profile a fixed or Office session compares. The existing rule stays.
- The top bar executor popover, which already inspects the container.

Publication is deferred to the assigned PR step.

## Technical approach

**Task 01.** Add `executor_remote_docker_status.go` with `GetRemoteStatus`.
Reuse `docker.Client.GetContainerInfo` and `errdefs.IsNotFound`. Discard an
inspect whose session is no longer held, and number observations so the status
cache never publishes one older than its current result. The DTO and sanitizer
need no change. Add one Remote Docker branch to `getCloudState`.

**Task 02.** Extract the fallback in `kubernetesRecoveryAgent` into
`Manager.resolveSessionProfile`. Add `ExecutionProfileID` to
`TaskEnvironmentConflictRequest`, set it in `sessionEnvironmentRequest` and
`loadPendingSlotTrust`, and use the shared function in `taskEnvironmentInputs`.
In the web app, `RefreshTargets` carries the session's agent profile IDs, and
`loadAgentProfileSource` follows `DYNAMIC_AGENT_NAME` to the execution profile.

This is the simplest sufficient approach: it reuses an optional capability and
an existing fallback, with no schema, wire or configuration change.

| Runtime | Status source after this change |
| --- | --- |
| SSH, Kubernetes, Sprites | Unchanged |
| Remote Docker | Container inspect over the held connection |
| Other runtimes | No provider, unchanged |

## ASCII UI preview

No layout, copy or control changes. Only values and the glyph color change.

`UI-01: Remote Docker indicator`, opened from the sidebar executor icon
(AC-EXECUTORS-TASK-STATUS-001.7):

```text
Before, container running       After, container running
[box, grey]                     [box, green]
Remote Docker                   Remote Docker
  build-box                       kandev-agent-1
  Status  Executor environment    Status      running
          is unavailable.         Last check  5s ago

After, container stopped        After, connection lost
[box, grey]                     [box, red]
  Status      exited              Status      disconnected
  Last check  5s ago              Last check  5s ago
                                  Error       <safe error text>
```

`UI-02: Environment panel, dynamic profile session`
(AC-WORKSPACES-TASK-ENV-MANAGER-008.1, 010.1):

```text
Before                          After
Status is unknown     [Retry]   1 change pending: LOG_LEVEL
Agent profile: <dynamic>        Agent profile: <selected profile>
  (no variables)                  LOG_LEVEL   ******
```

The phone uses the same rows: UI-01 in the existing bottom drawer and UI-02 in
the existing Views entry. Spacing and sample names are illustrative.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC-EXECUTORS-TASK-STATUS-001.7 | `executor_remote_docker_status_test.go`: `TestRemoteDockerGetRemoteStatusReportsContainerState`, `TestRemoteDockerGetRemoteStatusWithoutConnection` |
| AC-EXECUTORS-TASK-STATUS-001.7 ordering | `remote_status_ordering_test.go` |
| AC-EXECUTORS-TASK-STATUS-001.7 glyph | `remote-cloud-tooltip.test.tsx`: Remote Docker cases, pointer and touch |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.1, 010.3 | `environment_dynamic_profile_test.go`: `TestTaskEnvironmentPendingUsesTheProfileADynamicProfileSelected` |
| AC-WORKSPACES-TASK-ENV-MANAGER-009.4 | `environment_dynamic_profile_test.go`: `TestTaskEnvironmentConflictsUsesTheProfileADynamicProfileSelected` |
| AC-WORKSPACES-TASK-ENV-MANAGER-010.4 | `environment-live-refresh.test.ts`, `task-environment-freshness.test.ts` |
| AC-WORKSPACES-TASK-ENV-MANAGER-008.1 | `environment-profiles.test.ts` |

## E2E tests

- AC-WORKSPACES-TASK-ENV-MANAGER-008.1, 010.1 and 010.4: one shared
  dynamic-profile journey in `task-environment-panel.spec.ts` (`chromium`) and
  `mobile-task-environment-panel.spec.ts` (`mobile-chrome`).
- AC-EXECUTORS-TASK-STATUS-001.7: extend
  `remote-docker/remote-docker-task.spec.ts` (`containers`) to read `running`
  for the live session. The planning host cannot access a Docker daemon, so
  this check depends on CI.

## Work orders

- [x] [Task 01: Report Remote Docker container state](task-01-remote-docker-status.md)
- [x] [Task 02: Check environments of dynamic profile sessions](task-02-dynamic-profile-environment.md)

## Verification results

Planning evidence at `a664b46ef`, using the reported patches temporarily and
then reverting them:

- With the #6362 test and request field but the original resolver call, the
  `unchanged` and `selected profile changed` cases fail with
  `agent profile belongs to a virtual execution family`.
- With both patches, tests matching
  `TaskEnvironment|RemoteDocker|KubernetesRecovery|RemoteStatus` pass in
  `internal/agent/runtime/lifecycle` and `internal/agent/handlers`.

Implementation results:

- `go test ./internal/agent/runtime/... ./internal/agent/handlers`: pass.
- Web unit tests for the indicator and `components/task/environment`: 124 pass.
- Typecheck and Oxlint on changed files: pass.
- Dynamic profile journey, `chromium` and `mobile-chrome`: 1 pass each.
- After review: the ordering tests failed first (10 cases), then passed with
  `-race`; the lifecycle, runtime and handler tests, both web suites,
  typecheck and both dynamic journeys passed again.
- After the recheck: four clear-before-release cases failed first, then
  passed with `-race`; the lifecycle package and tooltip tests passed again.
- After the review fixes: a running result whose connection ended before its cache
  write is dropped; tests failed first, then pass under `-race`. The journey
  waits for the initial check before updating, and passes on desktop and phone.
- Not run locally: the Remote Docker `containers` spec (no Docker access) and
  Go lint (`golangci-lint` not installed). Both are left to CI.

## Risks

- `GetContainerInfo` logs an error on each failed inspect. A container removed
  outside Kandev adds one line per poll while its execution stays tracked.
- A connection lost during an inspect publishes nothing for that poll, so the
  previous state stays until the next poll reports `disconnected`.
- The reported patches come from the issue author. Credit them in the PR.
