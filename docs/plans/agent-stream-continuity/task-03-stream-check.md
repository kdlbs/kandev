---
id: "03-stream-check"
specification_version: 1
title: "Check for agents without a stream"
status: done
wave: 3
depends_on: ["02-recover-after-drop"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.4
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.5
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
---

# Task 03: Check for agents without a stream

## Summary

Add one periodic check that restores a missing stream for a running agent. It covers exhausted retries and any drop path that does not schedule recovery.

## In scope

- Add the 30 second manager loop and the eligibility rule.
- Reuse the re-attach worker from Task 02.
- Stop the loop with the manager.

## Out of scope

- Requests to agents that have a stream, and new configuration.

## Acceptance

- A detached running agent is recovered within 60 seconds, also after earlier retries were exhausted.
- Attached and ineligible executions cause no request.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_dispatched_stall.go"
  ],
  "scenarios": [
    {
      "id": "check-restores-stream",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.4"
      ],
      "setup": "Use a fake clock and a detached idle execution whose retries are exhausted while agentctl is unreachable.",
      "action": "Make agentctl reachable and advance two check intervals.",
      "expected": "The stream attaches and replay starts at the projected cursor.",
      "check": "TestStreamCheckRestoresDetachedAgent.",
      "owner": "03-stream-check",
      "surfaces": []
    },
    {
      "id": "check-skips-ineligible",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.5"
      ],
      "setup": "Create attached, dialing, launching, stopping, rebinding, suspended, passthrough, legacy, blocked and transport-owned executions.",
      "action": "Run one check, then stop the manager.",
      "expected": "No status request or dial occurs, and the loop ends.",
      "check": "TestStreamCheckSkipsIneligibleExecutions.",
      "owner": "03-stream-check",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'StreamCheck|Reattach|StreamRecover' -count=1)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

02-recover-after-drop

## Risks

- SSH, remote Docker and Kubernetes restore transport themselves. Skip an execution while its owner does so.

## Parallelism

`sequential`

## Inputs

- [Stream check](../../specs/platform/system-design/agent-stream-continuity.md#stream-check)
- `apps/backend/internal/agent/runtime/lifecycle/manager_dispatched_stall.go`: `dispatchedPromptStallLoop`, the loop pattern.
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`: `List`.
- `apps/backend/internal/agent/runtime/lifecycle/streams.go`: `isRemoteDockerPendingStreamLoss`.
- `apps/backend/internal/agent/runtime/lifecycle/manager_ssh_delivery_recovery.go`: `restoreSSHDeliveryPeer`.

## Results

```json
[
  {
    "id": "check-restores-stream",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1bc1a0a8fb450b010f1cec97c43357f90532c7020c68ab6df5a7c0c7414f055a",
    "observed": "Before implementation, the new stream-check tests failed to build because the manager stream-check loop, fake-tick seam and missing-stream check did not exist.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-red.log": "6415fcc13768a321ad06dd56f397f562a9d660520d1dd9c1474449674e6b598c"
    },
    "verdict": "fail"
  },
  {
    "id": "check-restores-stream",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "1bc1a0a8fb450b010f1cec97c43357f90532c7020c68ab6df5a7c0c7414f055a",
    "resolution": "Added one manager-owned 30-second stream check loop started once through the manager and drained by manager Stop. It lists executions, reads shared eligibility state under the execution store lock, skips attached, dialing, scheduled, launching, stopping, rebinding, suspended, blocked, legacy, passthrough, unavailable-client and transport-owned executions, and calls the existing single-worker re-attach path with starter check. The regression test exhausts retries while unreachable, advances two fake-clock intervals, and confirms replay starts at the projected cursor.",
    "observed": "Verification passed on the final code: TestStreamCheckRestoresDetachedAgent passed with -race, the Task 03 race command passed, the new lifecycle and stream-check tests passed with -race five times, the whole lifecycle package passed once, changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log": "bfecbae41060e843cfc56f57f255d52a3f5d732a914e827b41c546cdf1761f0b",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log": "e99536272e79b06998a3022e2fc52d6428b94e7c0b209ac5576fd8514e2233d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/diff-check-final.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "check-skips-ineligible",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1bc1a0a8fb450b010f1cec97c43357f90532c7020c68ab6df5a7c0c7414f055a",
    "observed": "Before implementation, the new stream-check tests failed to build because the manager stream-check loop, fake-tick seam and missing-stream check did not exist.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-red.log": "6415fcc13768a321ad06dd56f397f562a9d660520d1dd9c1474449674e6b598c"
    },
    "verdict": "fail"
  },
  {
    "id": "check-skips-ineligible",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "1bc1a0a8fb450b010f1cec97c43357f90532c7020c68ab6df5a7c0c7414f055a",
    "resolution": "Eligibility checks attached and pending-dial state in memory without requests, scheduled re-attach, blocked recovery, workspace rebind, stop, suspension, session initialization, current runtime, available client, active delivery reconciliation, and transport-owning SSH, remote Docker pending-loss and Kubernetes executions. The test covers every excluded class and verifies the loop starts idempotently and ends with the manager.",
    "observed": "Verification passed on the final code: TestStreamCheckSkipsIneligibleExecutions confirmed no status request or dial for attached, dialing, launching, stopping, rebinding, suspended, passthrough, legacy, blocked and transport-owned executions, and confirmed the loop exits with the manager. The Task 03 race command passed, the new lifecycle and stream-check tests passed with -race five times, the whole lifecycle package passed once, changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log": "bfecbae41060e843cfc56f57f255d52a3f5d732a914e827b41c546cdf1761f0b",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log": "e99536272e79b06998a3022e2fc52d6428b94e7c0b209ac5576fd8514e2233d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/diff-check-final.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "check-restores-stream",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "45273fb5fbae3f30f9c330e6d6ebfed18d2d922d35e30d1c77dc4b4181c4b0a0",
    "resolution": "Re-ran the restored-stream scenario on the final code after the Task 03 review corrections: per-connection draining markers, transport-restore eligibility, one shared eligibility snapshot implementation, and the final shared Task 04 inputs.",
    "observed": "The Task 03 lifecycle race command passed on the final code: TestStreamCheckRestoresDetachedAgent restored a detached idle execution after exhausted retries and replay started at the projected cursor.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log": "0d93d5ac1a00d6914c2b1d0d2131e1fde9451b329c4f16849c0830157cc402af",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log": "8c83a0dcfebc4bf532bca09474cc581378ddfd5f8589b4f2abf8dcc91ec9e6e7"
    },
    "verdict": "pass"
  },
  {
    "id": "check-skips-ineligible",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "45273fb5fbae3f30f9c330e6d6ebfed18d2d922d35e30d1c77dc4b4181c4b0a0",
    "resolution": "Re-ran the ineligible-execution scenario on the final code after the Task 03 review corrections: a draining connection blocks a second check stream, idle SSH, Kubernetes and Remote Docker executions remain eligible after failed dials, and executions whose owner is actively restoring transport are skipped.",
    "observed": "The Task 03 lifecycle race command passed on the final code, including TestStreamCheckWaitsForDrainingConnection, TestStreamCheckRecoversIdleTransportRuntimes and TestStreamCheckSkipsIneligibleExecutions with no status request or dial for ineligible executions.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log": "0d93d5ac1a00d6914c2b1d0d2131e1fde9451b329c4f16849c0830157cc402af",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task04/diff-check-final.log": "8c83a0dcfebc4bf532bca09474cc581378ddfd5f8589b4f2abf8dcc91ec9e6e7"
    },
    "verdict": "pass"
  },
  {
    "id": "check-restores-stream",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "bbdc785961a8f50c4a42bb33adf479200d0b427ee58d816c3962e2633e136e59",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; periodic stream check behavior is unchanged.",
    "observed": "The Task 03 lifecycle race command passed on the final code, including TestStreamCheckRestoresDetachedAgent restoring a detached idle execution after exhausted retries with replay starting at the projected cursor.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log": "d44163a2180e97343bf13b524eb2d4150826ac375d1a24444184bce196555574",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "check-skips-ineligible",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "bbdc785961a8f50c4a42bb33adf479200d0b427ee58d816c3962e2633e136e59",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; periodic stream check behavior is unchanged.",
    "observed": "The Task 03 lifecycle race command passed on the final code, including TestStreamCheckSkipsIneligibleExecutions with no status request or dial for ineligible executions and draining/transport-owner cases covered.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log": "d44163a2180e97343bf13b524eb2d4150826ac375d1a24444184bce196555574",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "check-restores-stream",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "e4f833da4e3d9b0416b452dc2d929e188c91bc323afa00adea9c646fc389cdb0",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "check-skips-ineligible",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "e4f833da4e3d9b0416b452dc2d929e188c91bc323afa00adea9c646fc389cdb0",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  }
]
```
