---
created: 2026-12-13
status: done
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
  - REQ-EXECUTORS-LOCAL-DOCKER-002
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
legacy_specs: []
---

# Preserve Local Docker work across failed launches

## Overview

[Issue #5862](https://github.com/kdlbs/kandev/issues/5862) reports loss of
unpublished work when a second launch failed. Protect the running container
first. Then allow retirement of a stale execution when the container is
already gone. The [requirements](../../specs/executors/requirements/local-docker-lifecycle.md)
and [design](../../specs/executors/system-design/local-docker-lifecycle.md)
belong to Executors because it controls physical container lifetime.

## Evidence and limits

The [reporter's control](https://github.com/kdlbs/kandev/issues/5862#issuecomment-7672054967)
used a top-level launch with separate containers. The failing subtask's
rollback targeted the parent's container. The log does not include the
effective workspace mode or explain the missing environment row.

On `9e6a848cfb49`, a temporary Go overlay exercised the existing lifecycle
package against HTTP test servers. No real container was touched.

1. Supply an attached Local Docker instance and execution with a different
   launch ID from the owner. Use the Pi adapter and return HTTP 409 from
   project MCP prepare. Pass the resulting failure to `rollbackLaunchExecution`
   as `manager_launch.go` does before registration. The daemon received
   `POST /containers/<owner>/kill?signal=SIGKILL` and
   `DELETE /containers/<owner>?force=1&v=1`. The fresh allocation control passed.
2. Prepare successfully, close the helper and configure Docker inspect to
   report absence. `CleanupStaleExecutionBySessionID` returned
   `release stale project MCP files` with connection refused before inspecting
   Docker. Independently, the wrapped inspect error satisfied
   `errdefs.IsNotFound` for 404 only, even with identical 403 and 500 messages.

The same rollback predicates on the reported revision `ba954d78539` omit
Local Docker. Reconnect sets `ReusedWorkspace` and construction copies it
to `attachedExistingCompute`, but neither retention predicate recognizes
Local Docker. The resulting forced stop explains both daemon requests.
The registered path also assigns a destructive reason to a new session.
Stale cleanup separately treats the helper as a prerequisite for every stop.

## Scope and technical approach

Use the existing attachment evidence and the existing Docker client. No
schema, API, MCP ownership, workspace default or UI changes. All Go paths
below are relative to `apps/backend/internal/agent/runtime/lifecycle/`.

| Boundary | Evidence | Action and verification |
| --- | --- | --- |
| Local Docker, Engine API | Reused instance or attached execution | Preserve via `workspace_retention.go`, `recovery_stop.go` and `manager_launch.go`. Assert zero destructive requests across failure stages. |
| Local Docker, fresh | Newly allocated even on resume | Preserve forced cleanup and archive controls in `executor_docker_test.go`. |
| Stale Local Docker | Exact container inspect after helper failure | In `manager_lifecycle.go` retire only on typed absence. Test present, unavailable and ambiguous identities. |
| Remote Docker over SSH, Kubernetes and standalone | Existing backend-specific ownership | Leave existing transport, Pod and adoption rules intact. Run adjacent rollback controls. Other providers get no Docker absence fallback. |

## Tests and work orders

Run sequentially. Start each order with its failing regression. Exact commands
and lifecycle coverage are in each order.

- [x] [01 Protect attached containers](task-01-protect-attached-containers.md).
  `AC-EXECUTORS-LOCAL-DOCKER-001.1` through `.3` map to
  `TestDockerAttachedLaunchRollback` in `manager_docker_launch_rollback_test.go`,
  the recoverable stop table and fresh/terminal controls.
- [x] [02 Confirm stale container absence](task-02-confirm-absence.md).
  `AC-EXECUTORS-LOCAL-DOCKER-002.1` and `.2` map to
  `TestDockerStaleProjectMCPCleanup` in `manager_docker_stale_cleanup_test.go`.

### End-to-end evidence

Use Playwright project `containers`, `tests/docker/launch-rollback.spec.ts`
for sibling failure and the omitted-mode subtask control (001.1–2).
Run the existing `tests/docker/docker-launch.spec.ts` archive, delete, sharing
and resume checks (001.1 and .3). The stale case needs precise fault injection
at both HTTP boundaries and the lifecycle checkpoint, covered in Go.

## Risks and exclusions

- MCP handler tests confirm [omitted mode selects a new workspace](../../specs/tasks/requirements/mcp-workspace-mode.md).
  `inheritFromSession` copies profile/executor choices. It supplies no container
  ID. Record the actual child binding in the container test. If omitted mode
  shares the parent, isolate that independent selection defect before changing
  policy. Preserve the 409 and never overwrite another owner's files.
- Losing the helper does not establish daemon absence. A stopped container
  may still hold the only checkout. Keep recovery information on uncertainty.
- The post-restart missing row and reported deletion failure need independent
  evidence. The stale cleanup path handles execution inventory, not reconstruction
  of task environments. No silent replacement, unverified data recovery,
  global polling changes or new recovery action is proposed.

## Verification results

The regression cases failed on unchanged code and pass with the fix. The
full lifecycle package, the MCP handler checks and the real-container Docker
suite pass.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'Test(ResolveMCPWorkspacePolicyCompatibility|HandleCreateTask_SubtaskCanRequestNewWorkspaceMode|HandleCreateTask_ExternalTransportReachesBothWorkspaceModes)' -count=1)
(cd apps/backend && GOMEMLIMIT=3GiB GOMAXPROCS=2 GOFLAGS='-trimpath -p=2' golangci-lint run ./internal/agent/runtime/lifecycle --new-from-rev=9e6a848cfb49a024f8104210f4c1bf8c6c881fd7 --timeout=10m --concurrency=2 --allow-parallel-runners)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/docker/launch-rollback.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --no-build --project containers tests/docker/launch-rollback.spec.ts tests/docker/docker-launch.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

The managed runner built the backend and every runtime helper. The lifecycle
package passed in an isolated run in 322.7s; a concurrent run during the
container suite hit a resource-contention failure that did not reproduce in
isolation. The MCP handler checks passed; lint reported 0 issues. The new
Docker spec passed both cases in 1.5m, and the full Docker pair reported 14
passed and 1 pre-existing skip in 5.6m. Both specification validation suites
and `git diff --check` passed.

The new Docker spec held the parent in an active `await_file` turn across the
failing sibling launch, proved the same turn completed after rollback, then
stopped and resumed the original session with `intent: "resume"` and verified a
new response on the same container with the sentinel intact. Its omitted-mode
MCP subtask control verified distinct environment and container IDs.
