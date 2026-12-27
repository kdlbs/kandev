---
created: 2026-12-26
status: implemented
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-003
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Remove Local Docker containers after an unclean exit

## Overview

[Issue #6292](https://github.com/kdlbs/kandev/issues/6292): after the backend
is killed, deleting a Local Docker task leaves its container running and the
cleanup job in `retry_wait`. One work order adds the missing fallback with a
guard for shared containers.

## Root cause

A killed backend leaves the `executors_running` row active (`ready`).
`DockerExecutor.RecoverInstances` restores nothing, so the execution is absent
from the in-memory store. `StopAgentWithReason` has persisted-row fallbacks for
Kubernetes, SSH and standalone, but none for Local Docker. It ends in
`missingExecutionStopError`, which returns `ErrExecutionAbsenceUnconfirmed` for
an active row. `captureAndPersistTaskSourceManifest` then defers all cleanup,
including the environment teardown that would remove the container.

A graceful exit writes `stopped`. The stop then counts as complete and the
environment teardown removes the container.

A temporary Go test on `2d278ae43b33` called `StopAgentWithReason` with reason
`task deleted` for an untracked Docker row:

| Row status | Result |
| --- | --- |
| `ready` | `persisted docker runtime is ready: execution not found: execution absence unconfirmed` |
| `starting` | the same error with `starting` |
| `stopped`, `failed` | `execution not found` (treated as complete) |

[PR #6291](https://github.com/kdlbs/kandev/pull/6291) does not change this
path. It keeps a new container after a failed first agent start. The task
environment owns that container, and the existing teardown removes it on
delete. A backend killed during that start leaves a `starting` row, which this
fix also covers.

## Scope

### In scope

- Task delete and archive, including cascades, for an untracked active Local
  Docker row.
- Protection of a container that another task still uses.

### Out of scope

- Session-only deletion, plain stops and Remote Docker.
- Restoring executions at startup. A restart must not start or resume agents.
- Shared containers when the execution is tracked. That path has no borrower
  check today and needs its own investigation.

Publication is deferred to the assigned PR step.

## Technical approach

Paths are relative to `apps/backend/internal/agent/runtime/lifecycle/`.

- Add `manager_docker_restart_cleanup.go` with `stopPersistedDockerExecution`,
  modelled on `manager_standalone_restart_cleanup.go`.
- Call it from `StopAgentWithReason` in `manager_interaction.go`, after the
  standalone fallback.

The issue includes a patch with this structure. Reuse it with one correction.
The patch force-removes the container named by the row without checking other
tasks. A subtask created with `inherit_parent` can share its parent's
container, so deleting either task after a crash could destroy the other
task's only checkout. The graceful path avoids this in
`cleanupDestructiveTaskResources` through
`HasActiveTaskSessionsByTaskEnvironmentExcludingTask`. That query sees only
active sessions, so the fallback also requires that no other task owns the
environment. It changes nothing when either answer is yes or unknown.

Marking stale rows `stopped` at startup is smaller, but it would claim that
agents in running containers have stopped. The fallback avoids that claim and
needs no new state.

## Tests

`manager_docker_restart_cleanup_test.go`,
`TestStopAgentWithReasonForPersistedDockerRow`:

| Criterion | Cases |
| --- | --- |
| 003.1 | task deleted, task archived, `starting` row, removal fails |
| 003.2 | owned by another task, active borrower, query error, missing environment ID |
| 003.3 | plain stop, Remote Docker row, both without a provider call |

## E2E tests

Playwright project `containers`, `tests/docker/runtime-boundary.spec.ts`:

- 003.1: finish a turn, kill the backend with `SIGKILL`, restart, delete the
  task without opening it, and wait for the container to disappear.
- 003.2: repeat with an `inherit_parent` subtask on the same container. Delete
  the subtask. The parent's container and a sentinel file must remain.

There is no rendered UI change.

## Work orders

- [x] [Task 01: Remove untracked Local Docker containers](task-01-remove-untracked-container.md)

## Verification results

Passed. See the [work order results](task-01-remove-untracked-container.md#results).

## Risks

- While another task uses the environment, cleanup of the removed task stays
  retryable, as it does today. Non-cascade jobs stop after eight attempts. The
  removed session's agent process can remain in the shared container until that
  container is removed. No work is lost.
- The borrower query covers `CREATED`, `STARTING`, `RUNNING` and
  `WAITING_FOR_INPUT` sessions, the same limit as the graceful path.
