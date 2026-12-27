---
created: 2026-12-26
status: implemented
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
  - REQ-EXECUTORS-REMOTE-DOCKER-001
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
  - ../../specs/executors/system-design/remote-docker-executor.md
legacy_specs: []
---

# Implementation Plan: Retry after a failed first Docker agent start

## Overview

[Issue #6285](https://github.com/kdlbs/kandev/issues/6285) reports that
**Retry runtime** can never succeed when the first agent start in a new Docker
container fails. Keep the container once the task environment owns it. One work
order delivers the correction for Local Docker and Remote Docker because both
use the same lifecycle rule.

## Root cause

1. `persistTaskEnvironment` stores the environment as `ready` with its
   container ID before the agent process starts.
2. When the start fails, `stopFailedStartExecution` stops the execution with
   `StopReasonAgentBootstrapFailed` and force enabled.
3. `shouldPreserveDockerRuntime` and `shouldPreserveRemoteDockerRuntime` keep
   the container only when `attachedExistingCompute` is true. It is false for
   a first launch, so the container is removed.
4. Retry must attach to the recorded container, which no longer exists.

A temporary Go test on `8b8ef74eb8` reproduced step 3 for both executors. After
a failed `StartAgentProcess`, the bootstrap-failed stop used `force=true`.
The Playwright journey later reproduced the complete failure on unmodified
production code, ending in `existing Docker workspace could not be attached`.

## Scope

### In scope

- Preserve a new container after handoff when the start fails or is cancelled.
- Prove same-container retry through the real Local Docker journey.

### Out of scope

- Failures between environment publication and `StartAgentProcess`. They still
  remove the container and can leave the same unusable environment record.
- Repair of environments whose container was already removed.
- Other executors, schema, API, npm retry policy and UI changes.

Publication is deferred to the assigned PR step.

## Technical approach

Paths are relative to `apps/backend/internal/agent/runtime/lifecycle/`.

- `types.go`: add an `atomic.Bool` named `workspaceHandedOff` beside
  `attachedExistingCompute` on `AgentExecution`.
- `manager_startup.go`: in `StartAgentProcess`, set it after the execution
  lookup and before admission checks when `SessionID` is not empty.
- `recovery_stop.go`: both Docker predicates preserve on
  `rollsBackOwnAllocation(reason)` when the execution attached to existing
  compute or was handed off.

An in-memory marker is sufficient because the failed-start cleanup uses the
same tracked execution. Changing `attachedExistingCompute` would corrupt its
provenance meaning. Delaying environment publication would change the recovery
contract for every executor.

| Boundary | Before handoff | After handoff | Evidence |
| --- | --- | --- | --- |
| Local Docker, Engine API | Remove new container | Preserve | Go and Playwright |
| Remote Docker, SSH | Remove new container | Preserve | Go |
| Execution without a session | Unchanged | Unchanged | Go |
| Kubernetes, Sprites, SSH, local PC | Unchanged | Unchanged | Predicates not edited |

## Tests

| Criterion | Evidence |
| --- | --- |
| `AC-EXECUTORS-LOCAL-DOCKER-001.4` | `TestDockerFailedStartPreservesHandedOffContainer/docker` in `manager_docker_recoverable_failure_test.go` |
| `AC-EXECUTORS-REMOTE-DOCKER-001.19` | `TestDockerFailedStartPreservesHandedOffContainer/remote_docker` in the same file |
| `AC-EXECUTORS-LOCAL-DOCKER-001.3` | Existing fresh rows in `TestDockerRecoverableFailureRetainsEstablishedContainer` and `TestDockerFreshLaunchRollbackRemainsDestructive` |

## E2E tests

`AC-EXECUTORS-LOCAL-DOCKER-001.4`: add one case to
`apps/web/e2e/tests/docker/managed-runtime-npm-recovery.spec.ts` in the
`containers` project. The first npm start fails, then **Retry runtime** succeeds
in the same session and container. No separate phone case is needed because no
rendered UI changes.

## Work orders

- [x] [Task 01: Preserve handed-off Docker containers](task-01-preserve-handed-off-containers.md)

## Verification results

- Go: the new regression failed for both executors before the fix and passes
  now. The related lifecycle selection passes with 142 top-level tests.
- Playwright `managed-runtime-npm-recovery.spec.ts`: 4 passed, including the
  new retry journey.
- Playwright `launch-rollback.spec.ts`: 1 passed and 1 failed. The case
  `failed sibling bootstrap preserves the attached container and its work`
  fails with the same continuity error without this fix.
- Full CI has not run.

Details are in [Task 01](task-01-preserve-handed-off-containers.md#results).

## Risks

- An unconfirmed agent stop now keeps a first-launch execution tracked and
  blocks retry until cleanup succeeds, as it already does for attached
  containers.
- A failed first start leaves its container running until retry, reset, archive
  or delete.
- [PR #5709](https://github.com/kdlbs/kandev/pull/5709) changes the same
  recovery journey in the orchestrator. Recheck it before implementation.
- Remote Docker has no new browser journey. Its evidence is the Go boundary
  test and existing Remote Docker recovery coverage.
