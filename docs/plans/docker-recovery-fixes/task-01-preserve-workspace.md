---
id: 01-preserve-workspace
specification_version: 1
title: Preserve Docker workspaces during agent replacement
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-003.3
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Preserve Docker workspaces during agent replacement

## Summary

Fix [issue #6271](https://github.com/kdlbs/kandev/issues/6271).

## Evidence and root cause

`stopDynamicRelaunchPredecessor` passes dynamic route fallback with force=true. The preservation predicates accept only recoverable failure or attached bootstrap failure, so this path removes compute. After preservation is corrected, `prepareRemoteDockerReconnectJournal` unconditionally initializes a discovered volume journal when PreviousExecutionID is empty. A same-session successor therefore collides with its existing journal.

Read-only source trace confirms the reported branch conditions. The issue's
patched runs are reporter evidence, not locally executed results. Begin implementation
by extending the existing named test fixtures below and observing the expected failure.

## In scope

Share named internal stop reasons through runtime/facade.go and update all corresponding orchestration callers. Extend both Docker preservation predicates and unconfirmed-stop protection. Treat cancelled resume as allocation rollback: preserve attached compute but remove newly allocated compute. After existing volume ownership validation, inspect the canonical session journal through the Docker API and request reopen only when present. Distinguish an absent path from transport/authentication errors; journal validation remains agentctl-owned. Do not copy the issue patch without checking error handling.

The resumed investigation confirms that detached replacement holds the session cancel guard, but launch-failure settlement recognizes only workflow-switch ownership and reacquires the same guard. Reuse the existing session-specific replacement ownership marker during launch-failure settlement; preserve acquisition for other sessions. Add a focused guard regression before changing that branch. This exposes the underlying Local Docker launch error instead of deadlocking its report. The live reproduction then confirmed that Local Docker also initializes an existing same-session journal. Probe the canonical path on the verified retained container before inferring initialization, preserving explicit reopen decisions and failing closed on inspection errors.

Docker account replacement revokes the outgoing managed proxy binding while retaining the workspace.

## Out of scope

New retry policy, Kubernetes behavior, ACP version rollout, UI layout or copy,
and recovery after provider deletion. Publication is deferred to the assigned PR step.

## Acceptance

- The success journey preserves the original workspace or execution as applicable.
- Cancellation, stale ownership and explicit cleanup pass their negative controls.
- Existing restart recovery and journal validation retain their semantics.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6278.json",
    "apps/backend/internal/agent/runtime/lifecycle/llm_proxy_broker.go",
    "apps/backend/internal/agent/runtime/lifecycle/llm_proxy_docker_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/recovery_stop.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/local_docker_journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker_reconnect_creation_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_docker_recoverable_failure_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_remote_docker_recoverable_failure_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go",
    "apps/backend/internal/agent/docker/client.go",
    "docs/public/executors.md",
    "apps/backend/internal/agent/runtime/facade.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/launch_failure_replacement_guard_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/copilot_grant_recovery.go",
    "apps/backend/internal/orchestrator/resume_attempt.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/agent/docker/container_path_test.go",
    "apps/web/e2e/tests/remote-docker/remote-docker-live-recovery.spec.ts",
    "apps/web/e2e/fixtures/remote-docker-test-base.ts",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/helpers/http-git-server.ts",
    "apps/web/e2e/helpers/remote-docker.ts"
  ],
  "scenarios": [
    {
      "id": "01-preserve-workspace-retention",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-003.3"
      ],
      "owner": "01-preserve-workspace",
      "setup": "Existing task container with uncommitted sentinel; exercise every internal replacement reason and fresh/attached cancellation",
      "action": "Stop the predecessor and start its successor",
      "expected": "Same container and file bytes, successor credentials only; explicit delete and fresh rollback remain destructive",
      "check": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestDockerRecoverableFailure|TestRemoteDockerRecoverableFailure|TestRemoteContinuity|TestDockerReplacement|TestDockerReconnectSelectsExistingJournal|TestDockerUnconfirmedBootstrapStopRetainsTracking|TestDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure|TestRemoteDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "01-preserve-workspace-journal",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-003.3"
      ],
      "owner": "01-preserve-workspace",
      "setup": "Owned retained volume with existing, absent, foreign and unreadable session journal",
      "action": "Attach same-session successor without PreviousExecutionID",
      "expected": "Existing journal reopens; absent journal initializes; foreign or unreadable storage blocks without deletion",
      "check": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestDockerRecoverableFailure|TestRemoteDockerRecoverableFailure|TestRemoteContinuity|TestDockerReplacement|TestDockerReconnectSelectsExistingJournal|TestDockerUnconfirmedBootstrapStopRetainsTracking|TestDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure|TestRemoteDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "01-preserve-workspace-journey",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-003.3"
      ],
      "owner": "01-preserve-workspace",
      "setup": "Two-candidate dynamic profile on each Docker runtime; sentinel from previous successful turn",
      "action": "Trigger effect-safe account fallback, then read sentinel and delete task",
      "expected": "Second account completes using same container; sentinel survives and final delete removes container",
      "check": "Run isolated mock-agent journey described in Verification; retain container ID, file hash, dispatch count and persisted transcript readback.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestDockerRecoverableFailure|TestRemoteDockerRecoverableFailure|TestRemoteContinuity|TestDockerReplacement|TestDockerReconnectSelectsExistingJournal|TestDockerUnconfirmedBootstrapStopRetainsTracking|TestDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure|TestRemoteDockerCreateInstanceBlocksFreshFallbackAfterJournalFailure)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run '^(TestLaunchFailure|TestStartCreatedSessionLaunchFailure|TestHandleLaunchFailed|TestRegisterExecutionReplacement)' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/docker -run '^TestContainerPathExists' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^(TestDockerReplacementRevokesProxyBinding|TestRemoteDockerProxyRedialsPublishedClient)' -count=1)
# On an ARM64 Docker daemon, build the matching helper first.
make -C apps/backend build-agentctl-linux-arm64
# Set TMPDIR to a short directory shared with the Docker VM on macOS.
KANDEV_E2E_CONTAINERS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/remote-docker/remote-docker-live-recovery.spec.ts
python3 scripts/plan.py handoff docs/plans/docker-recovery-fixes --phase implement --base "$(git merge-base HEAD origin/main)" --check-format --summary
```

Extend the existing recovery fixtures before implementation. For #6271 reuse
TestDockerRecoverableFailureRetainsEstablishedContainer and
TestRemoteDockerRecoverableFailurePreservesRuntime plus remote_continuity_docker_test.go.
For #6272 add TestRemoteDockerReconnectsDeliveryAfterTransportLoss in the new
executor_remote_docker_delivery_recovery_test.go and extend delivery budget tests.
Keep tests out of already oversized files. Verify missing/foreign resources and
unconfirmed stop, not merely a successful predicate result.

Run the journey on an isolated test instance using the repository's dev-isolated
procedure, a disposable Docker daemon and, for Remote Docker, a disposable SSH host.
Use mock-agent credentials and capture independent persisted transcript/file readback.
For delivery test normal disconnect, 60-second outage, controller restart, and
restart plus disconnect. Test supported v1 and negotiated v2 without enabling a
new production capability. Missing infrastructure blocks implementation completion;
no external evidence is claimed here. The highest-risk failure is data loss or
publication after Stop. Exercise Stop between connection staging and publication.
No rendered layout changes: desktop and phone consume the unchanged transcript API.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/recovery_stop.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_docker_recoverable_failure_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_remote_docker_recoverable_failure_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go`
- `apps/backend/internal/agent/docker/client.go`
- `apps/backend/internal/agent/runtime/facade.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/event_handlers_transient.go`
- `apps/backend/internal/orchestrator/copilot_grant_recovery.go`
- `apps/backend/internal/orchestrator/resume_attempt.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`

## Dependencies

None. Execute sequentially with the other order to avoid shared lifecycle conflicts.

## Risks

Container-not-found must not be confused with journal-path-not-found. A stale
transport must not replace a successor. Do not weaken existing ownership checks.

## Parallelism

sequential

## Inputs

- [Requirements](../../specs/platform/requirements/remote-executor-continuity.md)
- [System design](../../specs/platform/system-design/remote-executor-continuity.md)
- Current lifecycle source and recovery fixtures listed above.

## Results

Production corrections and focused regression coverage are implemented. The baseline
regressions failed before production changes; focused lifecycle and Docker path
checks now pass, including the expanded lifecycle selection with -race.

The live matrix passed Remote Docker account fallback and four interruption cases:
disconnect, a fixed 60-second outage, backend restart, and restart plus disconnect.
Each recovery kept its execution/container and rendered one answer after reload.
The current runtime capability rollout was preserved; no Remote Docker v2
capability was enabled for this work.

Historical Local Docker runs retained the container but stalled during successor
launch. The first failures and the goroutine dump remain in the receipts below.
After fixing session guard ownership and journal reopening, both Docker account
fallback journeys passed end to end. The earlier Remote Docker runs did not
independently prove SSH loss or that disconnect followed restart. The corrected
journey checks both before accepting the answer.

The log paths below identify private local captures. On another machine, rerun
the Verification commands and record new attempts for evidence you cannot open.

```json
[
  {
    "id": "01-preserve-workspace-retention",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "85922db60dce28fdb168ddffd95709f022b70a5b256796f809787617fc930e23",
    "observed": "Focused lifecycle race checks verify internal replacement retention, allocation rollback and explicit cleanup.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "verdict": "pass"
  },
  {
    "id": "01-preserve-workspace-journal",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "85922db60dce28fdb168ddffd95709f022b70a5b256796f809787617fc930e23",
    "observed": "Lifecycle journal and Docker API path checks pass. Existing journals reopen; absent paths initialize; missing containers and inspection errors fail closed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/final-path.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/final-path.log": "9f1b3ff47dc6a9e59d1dfdf4e5c9e76f54e94bfa94b035fbe97b9f21faac89ac",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-final-race.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "verdict": "pass"
  },
  {
    "id": "01-preserve-workspace-journey",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "85922db60dce28fdb168ddffd95709f022b70a5b256796f809787617fc930e23",
    "observed": "Remote Docker fallback passed. Local Docker retained its container but successor output never arrived in three runs, including the established Docker fixture. The launch-failure lock wait remains unresolved.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.z8D86yER.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-goroutines.txt"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.z8D86yER.log": "711ed6b925082d2c497450efacc92a588d99ef603c1d371aa6691645547c264f",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-goroutines.txt": "89b6d91426fe49eb3d63005345793b13870464665d3a508caf6a357cdeb1e858"
    },
    "verdict": "fail"
  },
  {
    "id": "01-preserve-workspace-retention",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "6629c4d207c4f45b72d394cb589fc6827dabfa143196bfeaccece00801dcd5be",
    "observed": "Internal replacement retention, allocation rollback and explicit cleanup pass focused race checks. Replacement launch failure reuses only the owning session guard.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log": "8aa30c11c55d8a8cbf6c6304a401718aa5f3ba7422511233528e67287c6889e2"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-journal",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "6629c4d207c4f45b72d394cb589fc6827dabfa143196bfeaccece00801dcd5be",
    "observed": "Local and Remote Docker existing journals reopen; new sibling paths initialize. Docker API path errors fail closed. Local regression failed before the fix and passes with race detection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log": "b9184f626f49bb980a3a96e92c6db2af12104359d0b182936b7bb9cc1a115248",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log": "6bec8b187309600601344348cc8673194b2341b93b2a21552963e6083a40fc0d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-journey",
    "attempt": 2,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 (dirty inputs)",
    "digest": "6629c4d207c4f45b72d394cb589fc6827dabfa143196bfeaccece00801dcd5be",
    "observed": "Final six-case managed matrix passed, including Local and Remote Docker account fallback. Successor output persists after reload, the same container and sentinel survive, and explicit task deletion removes the container.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-retention",
    "attempt": 3,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "a14b77e403cbfae8c881a008c9a707d033f40aeb2c390801fe38e63ba22795ed",
    "observed": "Internal replacement retention, allocation rollback and explicit cleanup pass focused race checks. Replacement launch failure reuses only the owning session guard.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log": "8aa30c11c55d8a8cbf6c6304a401718aa5f3ba7422511233528e67287c6889e2"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-journal",
    "attempt": 3,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "a14b77e403cbfae8c881a008c9a707d033f40aeb2c390801fe38e63ba22795ed",
    "observed": "Local and Remote Docker existing journals reopen; new sibling paths initialize. Docker API path errors fail closed. Local regression failed before the fix and passes with race detection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log": "b9184f626f49bb980a3a96e92c6db2af12104359d0b182936b7bb9cc1a115248",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log": "6bec8b187309600601344348cc8673194b2341b93b2a21552963e6083a40fc0d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-journey",
    "attempt": 3,
    "revision": "be01b8d1bfb90eaf66b4225341ef96c9cd9de95c (dirty inputs)",
    "digest": "a14b77e403cbfae8c881a008c9a707d033f40aeb2c390801fe38e63ba22795ed",
    "observed": "Final six-case managed matrix passed, including Local and Remote Docker account fallback. Successor output persists after reload, the same container and sentinel survive, and explicit task deletion removes the container.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496"
    },
    "verdict": "pass",
    "resolution": "Fixed replacement guard ownership and Local Docker retained journal initialization; refreshed focused race and full live matrix evidence on the final inputs."
  },
  {
    "id": "01-preserve-workspace-retention",
    "attempt": 4,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "375870e81c71366a58fe48c2baca7e62a063aa1179a1f70543958157e6a70103",
    "observed": "Internal replacement retention, allocation rollback and explicit cleanup pass focused race checks. Replacement launch failure reuses only the owning session guard.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log": "8aa30c11c55d8a8cbf6c6304a401718aa5f3ba7422511233528e67287c6889e2",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "01-preserve-workspace-journal",
    "attempt": 4,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "375870e81c71366a58fe48c2baca7e62a063aa1179a1f70543958157e6a70103",
    "observed": "Local and Remote Docker existing journals reopen; new sibling paths initialize. Docker API path errors fail closed. Local regression failed before the fix and passes with race detection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log": "b9184f626f49bb980a3a96e92c6db2af12104359d0b182936b7bb9cc1a115248",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log": "6bec8b187309600601344348cc8673194b2341b93b2a21552963e6083a40fc0d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "01-preserve-workspace-journey",
    "attempt": 4,
    "revision": "7fba9e8ad294dd730ad882f11326b8e080de03a7 (review fixes)",
    "digest": "375870e81c71366a58fe48c2baca7e62a063aa1179a1f70543958157e6a70103",
    "observed": "Final six-case managed matrix passed, including Local and Remote Docker account fallback. Successor output persists after reload, the same container and sentinel survive, and explicit task deletion removes the container.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.4dXNEuAp.log": "edfac945f6261deaf53f40da11275e94f87de0819de4bff46e529f036824e496",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the managed credential review fixes. The prior container journeys used the mock agent without managed proxy bindings. The focused race check verifies the new authenticated proxy behavior and adjacent recovery paths."
  },
  {
    "id": "01-preserve-workspace-retention",
    "attempt": 5,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "0da0a56ec3c9d5eb35e1438ed3010993893515583a1c0ab8951cf68d05d7ae1d",
    "observed": "Internal replacement retention, allocation rollback and explicit cleanup pass focused race checks. Replacement launch failure reuses only the owning session guard.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-replacement-guard-red.log": "8aa30c11c55d8a8cbf6c6304a401718aa5f3ba7422511233528e67287c6889e2",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log": "d4840b4130659b1e6f8a1193dff36683c8617e29d4f67e7c0de8cc96b9f0c54b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after review. The live test now requires observed transport loss and asserts restart adoption before interrupting the replacement transport."
  },
  {
    "id": "01-preserve-workspace-journal",
    "attempt": 5,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "0da0a56ec3c9d5eb35e1438ed3010993893515583a1c0ab8951cf68d05d7ae1d",
    "observed": "Local and Remote Docker existing journals reopen; new sibling paths initialize. Docker API path errors fail closed. Local regression failed before the fix and passes with race detection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-red.log": "b9184f626f49bb980a3a96e92c6db2af12104359d0b182936b7bb9cc1a115248",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/local-journal-green.log": "6bec8b187309600601344348cc8673194b2341b93b2a21552963e6083a40fc0d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/docker-recovery-resumed-race.log": "5c09a897d17de7ba3e20d6eafcd0eb50ae8fe7012dcccc6a9bc391fc5168c57d",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-proxy-green.log": "ff97dc3f0160b3db78134d360993905467b82fed740f51e68e8add22fb3e7997",
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/6278-negative-race.log": "d4840b4130659b1e6f8a1193dff36683c8617e29d4f67e7c0de8cc96b9f0c54b"
    },
    "verdict": "pass",
    "resolution": "Refreshed after review. The live test now requires observed transport loss and asserts restart adoption before interrupting the replacement transport."
  },
  {
    "id": "01-preserve-workspace-journey",
    "attempt": 5,
    "revision": "641a112717bee5e3a2a391a47009c8f281497237 (live test review corrections)",
    "digest": "0da0a56ec3c9d5eb35e1438ed3010993893515583a1c0ab8951cf68d05d7ae1d",
    "observed": "Both Local and Remote Docker account fallback cases retained their containers and sentinel files, persisted the successor output, and removed the containers on task deletion.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/docker-recovery/tmp/kandev-run.e2e.3AL7SxIl.log": "fe0eff935d0f6b4e71152353eb5045e79bec73e8b4ebb70adbfe2fd44ad34f82"
    },
    "verdict": "pass",
    "resolution": "Refreshed after review. The live test now requires observed transport loss and asserts restart adoption before interrupting the replacement transport."
  }
]
```

## Resume

```json
{
  "progress": "Implementation and final focused race/live verification passed.",
  "files": "Scenario inputs and current task diff.",
  "evidence": "Final versioned Results above; six-case container matrix and focused race logs.",
  "remaining": "Refresh hosted PR review and CI for the verified corrections.",
  "next": "Use the PR review and CI results for the current candidate."
}
```
