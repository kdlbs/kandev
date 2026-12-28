---
id: "01-remote-docker-status"
specification_version: 1
title: "Report Remote Docker container state"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
acceptance_criteria:
  - AC-EXECUTORS-TASK-STATUS-001.7
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
---

# Task 01: Report Remote Docker container state

## Summary

Implement `RemoteStatusProvider` for Remote Docker so task indicators show the
container state instead of the unavailable fallback. Keep the healthy glyph
for running containers only. Fixes #6361.

## In scope

- `RemoteDockerExecutor.GetRemoteStatus` over the held connection, following
  the evidence table in the system design.
- A Remote Docker branch in `getCloudState`.
- Discarding superseded observations, in the provider and the status cache.
- A `running` assertion in the existing Remote Docker lifecycle E2E spec.

## Out of scope

- Dialing the host for status, polling changes and new copy.
- Glyph behavior of other executors.

## Acceptance

- Running and exited containers report their Docker state and name without the
  leading slash. A removed container reports `missing`. Other inspect failures
  return an error.
- A dropped session with a retained target reports `disconnected` with an
  error. An untracked instance reports no status.
- A poll that finishes after a later one, or after its session was dropped or
  replaced or its status was cleared, publishes nothing.
- Only `running` without an error gets the healthy glyph for Remote Docker.

## ASCII UI preview

`UI-01: Remote Docker indicator` ([full preview](plan.md#ascii-ui-preview),
AC-EXECUTORS-TASK-STATUS-001.7):

```text
running       [box, green]  Status  running
exited        [box, grey]   Status  exited
missing       [box, grey]   Status  missing
disconnected  [box, red]    Status  disconnected + Error row
```

The phone drawer shows the same rows.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_status.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_status_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_stop_preserves_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go","apps/backend/internal/agent/docker/client.go","apps/web/components/task/remote-cloud-tooltip.tsx","apps/web/components/task/remote-cloud-tooltip.test.tsx","apps/web/components/task/remote-executor-task-status-summary.tsx","apps/web/e2e/tests/remote-docker/remote-docker-task.spec.ts","apps/backend/internal/agent/runtime/lifecycle/remote_status_ordering_test.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/manager_remote_status_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_backend.go"],"scenarios":[{"id":"container-state","ac":["AC-EXECUTORS-TASK-STATUS-001.7"],"owner":"01-remote-docker-status","setup":"a tracked session against a fake Docker API returning a running, exited, removed or failing container","action":"call GetRemoteStatus","expected":"running or exited with the container name, missing for the removed container, an error for the daemon failure","check":"go test TestRemoteDockerGetRemoteStatusReportsContainerState","surfaces":[]},{"id":"no-connection","ac":["AC-EXECUTORS-TASK-STATUS-001.7"],"owner":"01-remote-docker-status","setup":"an executor without a session, first without and then with a retained target","action":"call GetRemoteStatus","expected":"no status without a target; disconnected with an error once the target is retained; no dial in either case","check":"go test TestRemoteDockerGetRemoteStatusWithoutConnection","surfaces":[]},{"id":"glyph","ac":["AC-EXECUTORS-TASK-STATUS-001.7"],"owner":"01-remote-docker-status","setup":"a Remote Docker indicator with a recent check for running, exited, missing and disconnected states","action":"render it and open the tooltip or drawer","expected":"healthy glyph only for running, neutral for exited and missing, error for disconnected; the state text matches the runtime","check":"vitest remote-cloud-tooltip.test.tsx with pointer and touch modes","surfaces":["desktop/tooltip","phone/drawer"]},{"id":"poll-ordering","ac":["AC-EXECUTORS-TASK-STATUS-001.7"],"owner":"01-remote-docker-status","setup":"a status poll delayed inside its inspect, ending in success or error","action":"drop or replace the session, finish a later poll or clear the status, then release the delayed one","expected":"the delayed observation is discarded and the later state stays","check":"go test -race TestRemoteDockerStatusDiscardsObservationFromSupersededSession, TestRemoteStatusCacheRejectsOutOfOrderPolls, TestRemoteStatusCacheRejectsPollsStartedBeforeClear, TestRemoteStatusCacheDropsObservationWhoseConnectionEnded and TestRemoteDockerStatusReportsOnlyWhileItsConnectionIsHeld","surfaces":[]}]}
```

## Verification

The main risk is a stopped container that looks healthy. The `glyph` scenario
exposes it and must fail for `exited` and `missing` before the web change.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run 'RemoteDocker|RemoteStatus')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/remote-cloud-tooltip.test.tsx)
git diff --check
```

On a host with Docker access, also run:

```bash
(cd apps/web && pnpm run e2e:run --host --project containers tests/remote-docker/remote-docker-task.spec.ts)
```

Otherwise report this check as not run locally and confirm the CI `containers`
result on the PR.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_status.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_status_test.go`
- `apps/web/components/task/remote-cloud-tooltip.tsx`
- `apps/web/components/task/remote-cloud-tooltip.test.tsx`
- `apps/web/e2e/tests/remote-docker/remote-docker-task.spec.ts`

## Dependencies

None

## Risks

- Holding the executor mutex during an inspect would block launches and stops.
  Release it first.

## Parallelism

`parallel-safe`

## Inputs

- [Remote Docker container state](../../specs/executors/system-design/task-status-indicators.md#remote-docker-container-state)
- `SSHExecutor.GetRemoteStatus` and `newRemoteDockerTestExecutor`
- The patch in issue #6361

## Results

Red first: a nil-returning GetRemoteStatus stub failed the state test, and the exited and missing glyph cases failed before the web change. The containers E2E spec lists but was not run: this host cannot access Docker.

```json
[
 {
  "id": "container-state",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8574884b3d597d26d8c4c67e67557e100fe804dd9aa6a759f52b94b033e58e02",
  "observed": "Running and exited containers report state and name, a removed one reports missing, a daemon error is returned.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker.log": "29d2237d6858fe8ec31d5985a73845aecd8bdb39daa55e5c9c3ac60ac8cf69e7"
  },
  "verdict": "pass"
 },
 {
  "id": "no-connection",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8574884b3d597d26d8c4c67e67557e100fe804dd9aa6a759f52b94b033e58e02",
  "observed": "No status without a retained target; disconnected with an error once retained; no dial.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker.log": "29d2237d6858fe8ec31d5985a73845aecd8bdb39daa55e5c9c3ac60ac8cf69e7"
  },
  "verdict": "pass"
 },
 {
  "id": "glyph",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "8574884b3d597d26d8c4c67e67557e100fe804dd9aa6a759f52b94b033e58e02",
  "observed": "Healthy glyph only for running, neutral for exited and missing, error for disconnected. Rendered captures use a substituted task.session.status reply, not a real container.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph.log": "4e4a67dd6853c60e871f8ff475d1387b2a7fed9d4245deea6aa195a428103de7",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log": "0a320cc1306cc5e19ac2b0e484520cfc66372bde9ad25ef64f75938fe276cee8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log": "4b77b57d3e1a139aa89a51b56200b3efe5dfb9a6449df98399e46b3f81682cd3",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png": "10a5ab8b5da986b88dce611ef8ad1912a1a2a4b85eec32745fd03eddd2adb043",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png": "3bb5a2e03bf268b960879ef8d37028fa743a9490a014dcb5ec3c39609868f790",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png": "f1583be0b9b4807bc27dcc939016a82c26130bad0a97c0a55d0d8cca6076b279",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png": "97f74ab638c9ac2b61def8a7ffa57f68c4df7095475d909586ff992935870eba",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png": "9994d65ce23db9aaf7c8648cc301af278e2017f6dc81f2a8cd2b781333a63252",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png": "257e5cb9f532a8360d0a894695852aa34d8e3686c759bb7b810b2c9250b2ffdb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png": "995ba7fb32ad93c65176f79ad4c5bc286f846d53a9bcee916863fc595b673535",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png": "10c441eeb26653e63839db7ea6911072bdc043927bad61734b45f840f553af63"
  },
  "verdict": "pass",
  "review": {
   "desktop/tooltip": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same rows and interaction as other executors",
    "visual_verdict": "pass",
    "visual": "Grey neutral icon and state, no clipping"
   },
   "phone/drawer": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing bottom drawer, no new controls",
    "visual_verdict": "pass",
    "visual": "Red state and error wrap inside the drawer"
   }
  }
 },
 {
  "id": "container-state",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "7a7fc0b1466d919f01887dd56642c0e3ca39ebe99bed61905da406959ebd24c9",
  "observed": "Rerun after the ownership recheck: state, name, missing and error results are unchanged.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log": "49944a33414b6cbc85d5fe3f858b78c4e15c6d78d032f3cad8b7b2eb43dd6390"
  },
  "verdict": "pass",
  "resolution": "Review finding: superseded polls could overwrite newer status. Rerun after the ownership and ordering guards."
 },
 {
  "id": "no-connection",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "7a7fc0b1466d919f01887dd56642c0e3ca39ebe99bed61905da406959ebd24c9",
  "observed": "Rerun after the ownership recheck: results are unchanged.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log": "49944a33414b6cbc85d5fe3f858b78c4e15c6d78d032f3cad8b7b2eb43dd6390"
  },
  "verdict": "pass",
  "resolution": "Review finding: superseded polls could overwrite newer status. Rerun after the ownership and ordering guards."
 },
 {
  "id": "glyph",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "7a7fc0b1466d919f01887dd56642c0e3ca39ebe99bed61905da406959ebd24c9",
  "observed": "Unit tests rerun. Rendered captures are reused from attempt 1 because no web indicator input changed; they use a substituted status reply.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt2.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt2.log": "d448891b6c26dffef2f6338976b0b3e017b9907c262e6e8649f50fe8287a64bf",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log": "0a320cc1306cc5e19ac2b0e484520cfc66372bde9ad25ef64f75938fe276cee8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log": "4b77b57d3e1a139aa89a51b56200b3efe5dfb9a6449df98399e46b3f81682cd3",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png": "10a5ab8b5da986b88dce611ef8ad1912a1a2a4b85eec32745fd03eddd2adb043",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png": "3bb5a2e03bf268b960879ef8d37028fa743a9490a014dcb5ec3c39609868f790",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png": "f1583be0b9b4807bc27dcc939016a82c26130bad0a97c0a55d0d8cca6076b279",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png": "97f74ab638c9ac2b61def8a7ffa57f68c4df7095475d909586ff992935870eba",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png": "9994d65ce23db9aaf7c8648cc301af278e2017f6dc81f2a8cd2b781333a63252",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png": "257e5cb9f532a8360d0a894695852aa34d8e3686c759bb7b810b2c9250b2ffdb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png": "995ba7fb32ad93c65176f79ad4c5bc286f846d53a9bcee916863fc595b673535",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png": "10c441eeb26653e63839db7ea6911072bdc043927bad61734b45f840f553af63"
  },
  "verdict": "pass",
  "review": {
   "desktop/tooltip": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same rows and interaction as other executors",
    "visual_verdict": "pass",
    "visual": "Grey neutral icon and state, no clipping"
   },
   "phone/drawer": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing bottom drawer, no new controls",
    "visual_verdict": "pass",
    "visual": "Red state and error wrap inside the drawer"
   }
  },
  "resolution": "Review finding: superseded polls could overwrite newer status. Rerun after the ownership and ordering guards."
 },
 {
  "id": "poll-ordering",
  "attempt": 1,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "7a7fc0b1466d919f01887dd56642c0e3ca39ebe99bed61905da406959ebd24c9",
  "observed": "Ten cases failed before the guards and pass with them under the race detector: delayed success or error after session loss, replacement or a later poll publishes nothing.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt2.log": "49944a33414b6cbc85d5fe3f858b78c4e15c6d78d032f3cad8b7b2eb43dd6390"
  },
  "verdict": "pass"
 },
 {
  "id": "container-state",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c3b45e1306c492043576944dba5aa8378220ec87e492f4bd5854a5b95841c67e",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log": "c20ebf4d388e816a113730d1f24707788697500d000289c6086c3a325920dd0c"
  },
  "verdict": "pass",
  "resolution": "Recheck finding: a poll started before a clear could restore the cleared status. Rerun after the per-session ordering record."
 },
 {
  "id": "no-connection",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c3b45e1306c492043576944dba5aa8378220ec87e492f4bd5854a5b95841c67e",
  "observed": "Rerun passes.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log": "c20ebf4d388e816a113730d1f24707788697500d000289c6086c3a325920dd0c"
  },
  "verdict": "pass",
  "resolution": "Recheck finding: a poll started before a clear could restore the cleared status. Rerun after the per-session ordering record."
 },
 {
  "id": "glyph",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c3b45e1306c492043576944dba5aa8378220ec87e492f4bd5854a5b95841c67e",
  "observed": "Unit tests rerun. Rendered captures are still those of attempt 1 because no web indicator input changed; they use a substituted status reply.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt3.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt3.log": "573cf26ba29b35ebdb7b0d297eaece13b83b96808124f8d807f54414e1b523d8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log": "0a320cc1306cc5e19ac2b0e484520cfc66372bde9ad25ef64f75938fe276cee8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log": "4b77b57d3e1a139aa89a51b56200b3efe5dfb9a6449df98399e46b3f81682cd3",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png": "10a5ab8b5da986b88dce611ef8ad1912a1a2a4b85eec32745fd03eddd2adb043",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png": "3bb5a2e03bf268b960879ef8d37028fa743a9490a014dcb5ec3c39609868f790",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png": "f1583be0b9b4807bc27dcc939016a82c26130bad0a97c0a55d0d8cca6076b279",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png": "97f74ab638c9ac2b61def8a7ffa57f68c4df7095475d909586ff992935870eba",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png": "9994d65ce23db9aaf7c8648cc301af278e2017f6dc81f2a8cd2b781333a63252",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png": "257e5cb9f532a8360d0a894695852aa34d8e3686c759bb7b810b2c9250b2ffdb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png": "995ba7fb32ad93c65176f79ad4c5bc286f846d53a9bcee916863fc595b673535",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png": "10c441eeb26653e63839db7ea6911072bdc043927bad61734b45f840f553af63"
  },
  "verdict": "pass",
  "review": {
   "desktop/tooltip": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same rows and interaction as other executors",
    "visual_verdict": "pass",
    "visual": "Grey neutral icon and state, no clipping"
   },
   "phone/drawer": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing bottom drawer, no new controls",
    "visual_verdict": "pass",
    "visual": "Red state and error wrap inside the drawer"
   }
  },
  "resolution": "Recheck finding: a poll started before a clear could restore the cleared status. Rerun after the per-session ordering record."
 },
 {
  "id": "poll-ordering",
  "attempt": 2,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "c3b45e1306c492043576944dba5aa8378220ec87e492f4bd5854a5b95841c67e",
  "observed": "The four clear-before-release cases failed first. All ordering cases pass under the race detector.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt3.log": "c20ebf4d388e816a113730d1f24707788697500d000289c6086c3a325920dd0c"
  },
  "verdict": "pass",
  "resolution": "Recheck finding: a poll started before a clear could restore the cleared status. Rerun after the per-session ordering record."
 },
 {
  "id": "container-state",
  "attempt": 4,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "21d44e53c8ab5551e3c2974f972050cf980a364c97af9e79bcba5c2a5efc0f38",
  "observed": "Rerun passes after the publication change.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Review finding: a running result could publish after its connection ended between the inspect and the cache write. Rerun after publication checks the connection."
 },
 {
  "id": "no-connection",
  "attempt": 4,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "21d44e53c8ab5551e3c2974f972050cf980a364c97af9e79bcba5c2a5efc0f38",
  "observed": "Rerun passes after the publication change.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Review finding: a running result could publish after its connection ended between the inspect and the cache write. Rerun after publication checks the connection."
 },
 {
  "id": "poll-ordering",
  "attempt": 3,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "21d44e53c8ab5551e3c2974f972050cf980a364c97af9e79bcba5c2a5efc0f38",
  "observed": "Two new cases failed before the change: a result whose connection ended is cached, and a held connection reports no check. Both pass under -race after it.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Review finding: a running result could publish after its connection ended between the inspect and the cache write. Rerun after publication checks the connection."
 },
 {
  "id": "glyph",
  "attempt": 4,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "21d44e53c8ab5551e3c2974f972050cf980a364c97af9e79bcba5c2a5efc0f38",
  "observed": "Unit tests rerun. Rendered captures are reused from attempt 1 because the web indicator code has not changed.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt4.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt4.log": "5e7c77252ada3135234be24f174c3284e24f7f031d464d633160e95aab1d3665",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log": "0a320cc1306cc5e19ac2b0e484520cfc66372bde9ad25ef64f75938fe276cee8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log": "4b77b57d3e1a139aa89a51b56200b3efe5dfb9a6449df98399e46b3f81682cd3",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png": "10a5ab8b5da986b88dce611ef8ad1912a1a2a4b85eec32745fd03eddd2adb043",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png": "3bb5a2e03bf268b960879ef8d37028fa743a9490a014dcb5ec3c39609868f790",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png": "f1583be0b9b4807bc27dcc939016a82c26130bad0a97c0a55d0d8cca6076b279",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png": "97f74ab638c9ac2b61def8a7ffa57f68c4df7095475d909586ff992935870eba",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png": "9994d65ce23db9aaf7c8648cc301af278e2017f6dc81f2a8cd2b781333a63252",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png": "257e5cb9f532a8360d0a894695852aa34d8e3686c759bb7b810b2c9250b2ffdb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png": "995ba7fb32ad93c65176f79ad4c5bc286f846d53a9bcee916863fc595b673535",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png": "10c441eeb26653e63839db7ea6911072bdc043927bad61734b45f840f553af63"
  },
  "verdict": "pass",
  "review": {
   "desktop/tooltip": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same rows and interaction as other executors",
    "visual_verdict": "pass",
    "visual": "Grey neutral icon and state, no clipping"
   },
   "phone/drawer": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing bottom drawer, no new controls",
    "visual_verdict": "pass",
    "visual": "Red state and error wrap inside the drawer"
   }
  },
  "resolution": "Review finding: a running result could publish after its connection ended between the inspect and the cache write. Rerun after publication checks the connection."
 },
 {
  "id": "container-state",
  "attempt": 5,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "821826ee1ce812f8a9784b5b7abc5b7c4e3340aa0eda22c3d9d52ee7f7e7bf43",
  "observed": "Rerun passes after the publication change.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Scenario inputs now list the RemoteStatus definition, so the earlier digest no longer matches. Same passing runs as attempt 4."
 },
 {
  "id": "no-connection",
  "attempt": 5,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "821826ee1ce812f8a9784b5b7abc5b7c4e3340aa0eda22c3d9d52ee7f7e7bf43",
  "observed": "Rerun passes after the publication change.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Scenario inputs now list the RemoteStatus definition, so the earlier digest no longer matches. Same passing runs as attempt 4."
 },
 {
  "id": "glyph",
  "attempt": 5,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "821826ee1ce812f8a9784b5b7abc5b7c4e3340aa0eda22c3d9d52ee7f7e7bf43",
  "observed": "Unit tests rerun. Rendered captures are reused from attempt 1 because the web indicator code has not changed.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt4.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/vitest-glyph-attempt4.log": "5e7c77252ada3135234be24f174c3284e24f7f031d464d633160e95aab1d3665",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-desktop.log": "0a320cc1306cc5e19ac2b0e484520cfc66372bde9ad25ef64f75938fe276cee8",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/glyph-mobile.log": "4b77b57d3e1a139aa89a51b56200b3efe5dfb9a6449df98399e46b3f81682cd3",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-running.png": "10a5ab8b5da986b88dce611ef8ad1912a1a2a4b85eec32745fd03eddd2adb043",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png": "3bb5a2e03bf268b960879ef8d37028fa743a9490a014dcb5ec3c39609868f790",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-missing.png": "f1583be0b9b4807bc27dcc939016a82c26130bad0a97c0a55d0d8cca6076b279",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-disconnected.png": "97f74ab638c9ac2b61def8a7ffa57f68c4df7095475d909586ff992935870eba",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-running.png": "9994d65ce23db9aaf7c8648cc301af278e2017f6dc81f2a8cd2b781333a63252",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-exited.png": "257e5cb9f532a8360d0a894695852aa34d8e3686c759bb7b810b2c9250b2ffdb",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-missing.png": "995ba7fb32ad93c65176f79ad4c5bc286f846d53a9bcee916863fc595b673535",
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png": "10c441eeb26653e63839db7ea6911072bdc043927bad61734b45f840f553af63"
  },
  "verdict": "pass",
  "review": {
   "desktop/tooltip": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/desktop-exited.png",
    "simplicity_verdict": "pass",
    "simplicity": "Same rows and interaction as other executors",
    "visual_verdict": "pass",
    "visual": "Grey neutral icon and state, no clipping"
   },
   "phone/drawer": {
    "capture": "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/mobile-disconnected.png",
    "simplicity_verdict": "pass",
    "simplicity": "Existing bottom drawer, no new controls",
    "visual_verdict": "pass",
    "visual": "Red state and error wrap inside the drawer"
   }
  },
  "resolution": "Scenario inputs now list the RemoteStatus definition, so the earlier digest no longer matches. Same passing runs as attempt 4."
 },
 {
  "id": "poll-ordering",
  "attempt": 4,
  "revision": "a664b46ef2 plus uncommitted changes",
  "digest": "821826ee1ce812f8a9784b5b7abc5b7c4e3340aa0eda22c3d9d52ee7f7e7bf43",
  "observed": "Two new cases failed before the change: a result whose connection ended is cached, and a held connection reports no check. Both pass under -race after it.",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/remote-status-dynamic-environment/go-remote-docker-attempt4.log": "2ff6c15b715d19fd6931e8549fc600167ee494d724c13a51058dc0d660410f73"
  },
  "verdict": "pass",
  "resolution": "Scenario inputs now list the RemoteStatus definition, so the earlier digest no longer matches. Same passing runs as attempt 4."
 }
]
```
