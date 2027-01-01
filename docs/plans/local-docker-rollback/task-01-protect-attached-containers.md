---
id: "01-protect-attached-containers"
title: "Preserve attached Local Docker containers on launch failure"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-001.1
  - AC-EXECUTORS-LOCAL-DOCKER-001.2
  - AC-EXECUTORS-LOCAL-DOCKER-001.3
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
---

# Task 01: Preserve attached containers

## Summary

Exercise failure from an attached launch through the Local Docker adapter.
Use allocation ownership consistently before registration, during rollback,
and on asynchronous bootstrap failure.

## In scope

- First add `TestDockerAttachedLaunchRollback`. Reuse the recording daemon
  pattern and `newRemoteProjectMCPHelper` with `prepareCode=409` and Pi.
  Drive the actual preparation error into rollback. Record a live parent and
  failed child using the same container with distinct sessions and IDs.
  Confirm the existing kill and delete requests make the regression fail.
- Extend `rollbackPreservesRuntime` and `retainsRuntimeOnLaunchRollback`.
  In both rollback paths keep attached Local Docker out of destructive
  `StopInstance` and inventory release, including a preset rollback reason.
  Keep client and claim cleanup scoped to the failed attempt. Cover pre-build,
  duplicate registration, registered retry and resume with the same table.
- Extend `shouldPreserveRecoverableRuntime` for attached bootstrap failures.
  Extend `TestDockerRecoverableFailureRetainsEstablishedContainer` to distinguish
  fresh, attached and unconfirmed stops. Check the real adapter too.
- In the Docker fixture, keep a parent active with an uncommitted sentinel.
  Launch a sibling using the same environment and a profile with a valid
  command prefix naming a missing executable. Require proof of attachment
  before bootstrap fails. Check the original container ID, running state,
  sentinel, parent prompt completion and subsequent resume. Separately use
  the mock MCP scenario from `tests/task/subtask.spec.ts` with `parent_id=self`
  and omitted mode/start. Assert distinct environment and container IDs.

## Out of scope

Stale execution recovery, policy changes, a new agentctl protocol and UI changes.

## Acceptance

1. Across all attachment stages no Docker stop, kill, removal or volume deletion
   occurs. The parent stays usable and the original preparation failure surfaces.
2. Failed registration releases its own slot and preserves durable ownership.
   Unconfirmed bootstrap stop keeps retry ownership without escalating.
3. Fresh failed allocation and authorized archive/delete still reclaim compute.

## Verification

Run from the repository root with a disposable Docker daemon for Playwright.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestDockerAttachedLaunchRollback$' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'Test(DockerAttachedLaunchRollback|DockerRecoverableFailure|DockerStopInstance|RollbackLaunchExecutionForceKills|RegisteredLaunchRollback|RemoteDockerPostAttachment|RemoteDockerResumeRollback|KubernetesPreExecutionRollback)' -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'Test(ResolveMCPWorkspacePolicyCompatibility|HandleCreateTask_SubtaskCanRequestNewWorkspaceMode|HandleCreateTask_ExternalTransportReachesBothWorkspaceModes)' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --project containers tests/docker/launch-rollback.spec.ts tests/docker/docker-launch.spec.ts)
git diff --check
```

## Files likely touched

Under `apps/backend/internal/agent/runtime/lifecycle/`:

- `workspace_retention.go`, `recovery_stop.go`, `manager_launch.go`
- `manager_docker_launch_rollback_test.go` (new), `manager_docker_recoverable_failure_test.go`

Also `apps/web/e2e/tests/docker/launch-rollback.spec.ts` (new).

## Dependencies

None.

## Risks

A non-forced destructive reason still removes the container. A new helper
does not establish fresh container ownership. An admission failure before
attachment cannot prove rollback safety.

## Parallelism

Sequential.

## Inputs

[Requirement 001](../../specs/executors/requirements/local-docker-lifecycle.md)
and [launch rollback design](../../specs/executors/system-design/local-docker-lifecycle.md).
Compare `manager_remote_docker_launch_rollback_test.go`, `executor_docker_test.go`,
`project_mcp_files_test.go` and the existing Docker multi-session scenario.

## Results

Implemented. `TestDockerAttachedLaunchRollback` aligns the Pi helper's instance
and session identity before its client, asserts the injected preparation error
is `agentctl.ErrProjectMCPConflict`, and covers pre-build, duplicate
registration, registered retry with a preset destructive reason and resume.
Every case asserts zero Docker mutation for the shared container.
`TestDockerRecoverableFailureRetainsEstablishedContainer` distinguishes fresh,
attached and unconfirmed stops.
`TestDockerAttachedBootstrapFailurePreservesRealContainer` and
`TestDockerUnconfirmedBootstrapStopRetainsTracking` run the real adapter, and
`TestDockerFreshLaunchRollbackRemainsDestructive` keeps the fresh control.

`TestDockerReconnectHelperOwnershipControlsRollbackCleanup` covers the reconnect
create boundary for pre-registration and registered rollback. A newly created
helper is removed through authenticated control; an adopted helper with
`reusingProcess=false` is preserved. Both cases assert no Docker kill, stop or
removal.

Verification: the regression failed on unchanged code and passes with the fix;
the full lifecycle package, lint and the Playwright pair pass as recorded in
the [plan verification results](plan.md#verification-results). The new Docker
spec held the parent's original turn active across the failing sibling launch
using `e2e:await_file`, proved that same turn completed after rollback, then
stopped and resumed the original session with `intent: "resume"` and verified a
new response on the same container with the sentinel intact.
