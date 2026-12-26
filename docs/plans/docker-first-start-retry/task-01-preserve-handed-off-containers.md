---
id: "01-preserve-handed-off-containers"
specification_version: 1
title: "Preserve handed-off Docker containers"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-001
  - REQ-EXECUTORS-REMOTE-DOCKER-001
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-001.3
  - AC-EXECUTORS-LOCAL-DOCKER-001.4
  - AC-EXECUTORS-REMOTE-DOCKER-001.19
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
  - ../../specs/executors/system-design/remote-docker-executor.md
---

# Task 01: Preserve handed-off Docker containers

## Summary

Keep a new Local Docker or Remote Docker container when its first agent start
fails after handoff. **Retry runtime** can then attach to the recorded container.

## In scope

- First add `TestDockerFailedStartPreservesHandedOffContainer` to
  `manager_docker_recoverable_failure_test.go`, with `docker` and
  `remote_docker` cases. Start an execution that has no agent command, then stop
  it with `StopReasonAgentBootstrapFailed` and force enabled. Expect one
  non-forced stop. Unchanged code sends a forced stop.
- In the same test, cover cancelled resume after handoff, and an execution
  without a session, which must keep the forced stop.
- Add the handoff marker and use it in both Docker predicates as described in
  the [technical approach](plan.md#technical-approach).
- Add a `permanent-once` mode to the npx fixture and its TypeScript type.
  It reports `E401` on the first attempt and succeeds afterwards. The attempt
  counter lives in the container, so a replacement container would fail again.
- Add the Playwright case. After the failure card appears, record the container
  ID and write an unpublished file in the workspace. Click
  `managed-runtime-npm-retry-button`. Retry does not replay the first prompt,
  so send a new message once the agent accepts input. Check the response,
  session ID, container ID, file content and an attempt count of 2.

## Out of scope

The exclusions in the [plan](plan.md#out-of-scope).

## Acceptance

1. After handoff, failed and cancelled starts stop both Docker executors without
   force and leave the container available.
2. Retry succeeds in the original session and container with its files intact.
3. Failure before handoff and authorized cleanup still remove the container.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/manager_startup.go","apps/backend/internal/agent/runtime/lifecycle/recovery_stop.go","apps/backend/internal/agent/runtime/lifecycle/manager_docker_recoverable_failure_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_remote_docker_recoverable_failure_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_docker_launch_rollback_test.go","apps/web/e2e/fixtures/managed-runtime-npx.sh","apps/web/e2e/helpers/managed-runtime-recovery.ts","apps/web/e2e/tests/docker/managed-runtime-npm-recovery.spec.ts"],"scenarios":[{"id":"failed-start-preserves","ac":["AC-EXECUTORS-LOCAL-DOCKER-001.4","AC-EXECUTORS-REMOTE-DOCKER-001.19"],"owner":"01-preserve-handed-off-containers","setup":"track a new execution for each Docker executor","action":"fail or cancel its start after handoff, then stop with force","expected":"one non-forced provider stop","check":"Go lifecycle boundary test","surfaces":[]},{"id":"pre-handoff-rollback","ac":["AC-EXECUTORS-LOCAL-DOCKER-001.3"],"owner":"01-preserve-handed-off-containers","setup":"track a new execution whose start was never requested","action":"stop after bootstrap failure or roll back the launch","expected":"the new container is removed","check":"existing Go lifecycle tests","surfaces":[]},{"id":"retry-same-container","ac":["AC-EXECUTORS-LOCAL-DOCKER-001.4"],"owner":"01-preserve-handed-off-containers","setup":"fail the first npm start in a new container and write an unpublished file","action":"click Retry runtime, then send a message","expected":"the session responds in the same container with the file intact","check":"managed Playwright containers project; no rendered layout changes","surfaces":[]}]}
```

## Verification

The highest-risk journey is `retry-same-container`. A likely failure is that
the container survives but the retry cannot reattach the same session. The
Playwright case exposes this through the missing agent response.

Run from the repository root with a disposable Docker daemon.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestDockerFailedStartPreservesHandedOffContainer$' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'Test(Docker|RemoteDocker|StartAgentProcess|RegisteredLaunchRollback|RollbackLaunch)' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/docker/managed-runtime-npm-recovery.spec.ts tests/docker/launch-rollback.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

CI owns broad Go lint and suites, and the full `e2e-containers` matrix.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_startup.go`
- `apps/backend/internal/agent/runtime/lifecycle/recovery_stop.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_docker_recoverable_failure_test.go`
- `apps/web/e2e/fixtures/managed-runtime-npx.sh`
- `apps/web/e2e/helpers/managed-runtime-recovery.ts`
- `apps/web/e2e/tests/docker/managed-runtime-npm-recovery.spec.ts`

## Dependencies

None.

## Risks

Setting the marker after admission checks would miss starts that fail those
checks. Setting it at registration would retain containers that were never
handed off.

## Parallelism

`sequential`

## Inputs

- [Local Docker requirement](../../specs/executors/requirements/local-docker-lifecycle.md)
  and [design](../../specs/executors/system-design/local-docker-lifecycle.md).
- [Remote Docker requirement](../../specs/executors/requirements/remote-docker-executor.md)
  and [design](../../specs/executors/system-design/remote-docker-executor.md).
- `stopTrackingExecutor` and the existing recoverable-failure tests.
- `apps/web/e2e/tests/session/mobile-managed-runtime-startup-retry.spec.ts`
  for the retry button pattern.

## Results

Implemented. Test-first record: `TestDockerFailedStartPreservesHandedOffContainer`
failed on unmodified code because all four handoff cases sent a forced stop
(`go-red.log`). The Playwright case failed because the container was removed
(`e2e-red3-full.log`). Both pass with the fix.

The first Playwright run with the fix failed because the case expected Retry
to replay the first prompt within 30 seconds. Kandev does not replay it, so
the case now waits for the agent and sends a message.

The local runs used Colima, with `DOCKER_HOST` set to its socket and `TMPDIR`
under the home directory. The sibling-bootstrap case in `launch-rollback.spec.ts`
fails with and without the fix (`e2e-sibling-baseline-full.log`).

```json
[{"id": "failed-start-preserves", "attempt": 1, "revision": "8b8ef74eb8 with uncommitted changes", "digest": "5f3251beaae06d892713b6c06c9cc39b3c09c84c64cd6492b8f3a96e68e1f2be", "observed": "Failed and cancelled starts sent one non-forced stop for both Docker executors", "evidence": ["~/.cache/kdev-control/runs/docker-first-start-retry/go-final.log"], "sha256": {"~/.cache/kdev-control/runs/docker-first-start-retry/go-final.log": "876d81f61836f8c5c66ef02fc5d85c44a38def42ee6ba76e3a8d2b358a608f98"}, "verdict": "pass"}, {"id": "pre-handoff-rollback", "attempt": 1, "revision": "8b8ef74eb8 with uncommitted changes", "digest": "5f3251beaae06d892713b6c06c9cc39b3c09c84c64cd6492b8f3a96e68e1f2be", "observed": "Existing fresh-allocation tests still remove the container", "evidence": ["~/.cache/kdev-control/runs/docker-first-start-retry/go-final.log"], "sha256": {"~/.cache/kdev-control/runs/docker-first-start-retry/go-final.log": "876d81f61836f8c5c66ef02fc5d85c44a38def42ee6ba76e3a8d2b358a608f98"}, "verdict": "pass"}, {"id": "retry-same-container", "attempt": 1, "revision": "8b8ef74eb8 with uncommitted changes", "digest": "5f3251beaae06d892713b6c06c9cc39b3c09c84c64cd6492b8f3a96e68e1f2be", "observed": "Retry reused the container, kept the unpublished file and answered a new message in the same session", "evidence": ["~/.cache/kdev-control/runs/docker-first-start-retry/e2e-green2-full.log"], "sha256": {"~/.cache/kdev-control/runs/docker-first-start-retry/e2e-green2-full.log": "a7d5dc1edd095489943c3ce5f6b4cf1f9a3d8bbb686ca95709d4ee3f75e6952c"}, "verdict": "pass"}]
```
