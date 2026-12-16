---
id: "02-ownership"
specification_version: 1
title: "Confirm stop and protect deletion"
status: done
wave: 2
depends_on: ["01-reap"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
---

# Task 02: Confirm stop and protect deletion

## Summary

Return a verified interactive stop result. Serialize deletion with competing launches, check inventory, and distinguish confirmed absence from cleanup errors across executor, service and WebSocket boundaries.

## In scope

Cover session.stop and session.delete, recovery entry points, guarded launch, explicit absence, interrupted requests and replacement safety. Keep legacy asynchronous stop callers intact. Verify the restart caller receives a completed stop before launching.

## Out of scope

Changes to task deletion, authorization scope or the durable cleanup worker.

## Acceptance

- Only verified shutdown settles stop or permits deletion.
- Concurrent or interrupted operations preserve ownership and successor work.
- Fault classification preserves actionable errors and authorization.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/errors.go",
    "apps/backend/internal/agent/runtime/facade.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_absence.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_absence_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/orchestrator/dto/dto.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_stop_completion.go",
    "apps/backend/internal/orchestrator/executor/executor_stop_diagnostics_test.go",
    "apps/backend/internal/orchestrator/handlers/handlers.go",
    "apps/backend/internal/orchestrator/handlers/session_cleanup_failure_test.go",
    "apps/backend/internal/orchestrator/handlers/session_shutdown.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_delete_contract_test.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/session_shutdown.go",
    "apps/backend/internal/orchestrator/session_shutdown_delete_test.go",
    "apps/backend/internal/orchestrator/session_shutdown_recovery_test.go",
    "apps/backend/internal/orchestrator/session_stop_settle.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/pkg/websocket/actions.go"
  ],
  "scenarios": [
    {
      "id": "stop-result",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"
      ],
      "owner": "02-ownership",
      "setup": "Use authorized session.stop with a blocked teardown, a late failure and an absent idle target",
      "action": "Observe response before and after releasing each owner, including a disconnected waiter",
      "expected": "No early success or blocked cleanup, failure remains retryable, absent idle stop settles only its turn and retains history",
      "check": "handlers/session_cleanup_failure_test.go TestSessionShutdownStopResult with race detector and observed ownership assertions",
      "surfaces": []
    },
    {
      "id": "delete-once",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2"
      ],
      "owner": "02-ownership",
      "setup": "Two sessions share dirty files, target cleanup is delayed or already confirmed absent",
      "action": "Delete the idle target, then reread sessions, events, queue and workspace",
      "expected": "One committed removal, no leftover target work, unchanged sibling and files",
      "check": "session_delete_contract_test.go TestSessionShutdownDeleteOnce with race detector and observed ownership assertions",
      "surfaces": []
    },
    {
      "id": "launch-race",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3"
      ],
      "owner": "02-ownership",
      "setup": "Pause deletion at admission and again before commit",
      "action": "Race duplicate delete, queue dispatch, recovery and manual resume, then deliver stale completion after replacement",
      "expected": "One owner, no revival during deletion, no mutation of replacement, other sessions progress",
      "check": "session_delete_contract_test.go TestSessionShutdownLaunchRace with race detector and observed ownership assertions",
      "surfaces": []
    },
    {
      "id": "interrupted",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"
      ],
      "owner": "02-ownership",
      "setup": "Seed persisted execution without a registry match, interrupted delete and failed inventory reads",
      "action": "Restart services, retry with unresolved evidence then establish absence and retry",
      "expected": "No replay or premature removal, confirmed retry succeeds, no stuck claim",
      "check": "session_delete_contract_test.go TestSessionShutdownInterrupted with race detector and observed ownership assertions",
      "surfaces": []
    },
    {
      "id": "classification",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"
      ],
      "owner": "02-ownership",
      "setup": "Inject denied, starting, running, transport, joined cleanup and exact missing errors",
      "action": "Request deletion for each and inspect stop count and returned category",
      "expected": "Refusals start no cleanup, ordinary faults preserve cause and session, only proven absence permits removal",
      "check": "executor/executor_interaction_test.go TestSessionShutdownErrors and handlers/session_cleanup_failure_test.go TestSessionShutdownRefusal with race detector and observed ownership assertions",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. The scenarios above specify the setup, action, check and observable outcome for each criterion. A stale owner could delete a replacement. Pause at commit and inspect both identities and removal events. Nonvisual boundary. Retain the focused test output, observed ordering and cleanup state.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/handlers ./internal/agent/runtime/lifecycle -run 'Test(SessionShutdown|DeleteSession|StopSession|StopExecution|StopAgentWithReason)' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction_test.go`
- `apps/backend/internal/orchestrator/handlers/handlers.go`
- `apps/backend/internal/orchestrator/handlers/session_cleanup_failure_test.go`
- `apps/backend/internal/orchestrator/session_delete_contract_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`

## Dependencies

01-reap

## Risks

A stale owner could delete a replacement. Pause at commit and inspect both identities and removal events.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/session-shutdown-recovery.md) and [design](../../specs/tasks/system-design/session-shutdown-recovery.md). Extend the listed fixtures and existing regression cases first. Update scenario inputs to match actual changes before recording evidence.

## Results

```json
[
  {
    "id": "stop-result",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2031423baf2da79fb58f541f5a027b1cb352a49fcd43b05f7d73056e446ff61e",
    "observed": "TestSessionShutdownStopResult passed all four subtests under -race: blocked teardown did not acknowledge until release, then succeeded once on the captured execution and retained CANCELLED history; late failure returned SESSION_SHUTDOWN_UNCONFIRMED with details.kind=shutdown_unconfirmed without internal text and allowed authorized retry; disconnected waiter released while single cleanup owner finished and pending cleared; absent idle target returned success with 0 stop calls and retained history.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "f53f2f58be744633c647f2e9b03f17fda0e6db5e52f856a0e6e8db34baeb1f78",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "e951aea78419eea3539c57386800e83e0e0f05f98fd5c3ad6faff25f5e432a17"
    },
    "verdict": "pass"
  },
  {
    "id": "delete-once",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2031423baf2da79fb58f541f5a027b1cb352a49fcd43b05f7d73056e446ff61e",
    "observed": "TestSessionShutdownDeleteOnce passed under -race: delayed cleanup kept the row until release then committed one removal and one event, purged only target queue/ephemeral state, left sibling session, queue, workspace ownership and dirty file intact; already confirmed absent target deleted without stopping and with zero cleanup jobs.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "f53f2f58be744633c647f2e9b03f17fda0e6db5e52f856a0e6e8db34baeb1f78",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "e951aea78419eea3539c57386800e83e0e0f05f98fd5c3ad6faff25f5e432a17"
    },
    "verdict": "pass"
  },
  {
    "id": "launch-race",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2031423baf2da79fb58f541f5a027b1cb352a49fcd43b05f7d73056e446ff61e",
    "observed": "TestSessionShutdownLaunchRace passed under -race: deletion claim paused at admission rejected duplicate delete, manual resume, automatic recovery and queued dispatch as ErrSessionOperationBusy with zero stop/launch/start calls; paused before commit still rejected duplicates; one removal event published; stale stop completion could not settle a replacement incarnation.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "f53f2f58be744633c647f2e9b03f17fda0e6db5e52f856a0e6e8db34baeb1f78",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "e951aea78419eea3539c57386800e83e0e0f05f98fd5c3ad6faff25f5e432a17"
    },
    "verdict": "pass"
  },
  {
    "id": "interrupted",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2031423baf2da79fb58f541f5a027b1cb352a49fcd43b05f7d73056e446ff61e",
    "observed": "TestSessionShutdownInterrupted passed under -race: persisted running execution absent from registry failed closed when inventory read failed and retained the session; fresh service after restart did not replay; retry with unreachable inventory failed closed; after persisted status became stopped, retry deleted the row without replaying stop. Lifecycle TestStopAgentWithReasonVerifiesPersistedAbsence subtests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "f53f2f58be744633c647f2e9b03f17fda0e6db5e52f856a0e6e8db34baeb1f78",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "e951aea78419eea3539c57386800e83e0e0f05f98fd5c3ad6faff25f5e432a17"
    },
    "verdict": "pass"
  },
  {
    "id": "classification",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2031423baf2da79fb58f541f5a027b1cb352a49fcd43b05f7d73056e446ff61e",
    "observed": "TestSessionShutdownErrors and TestSessionShutdownRefusal passed under -race: transport and joined causes preserved, unconfirmed absence stayed unconfirmed while exact registry/runtime not-found mapped to confirmed absence; handlers returned immediate FORBIDDEN, CONFLICT/ineligible, and SESSION_SHUTDOWN_UNCONFIRMED without secret leaks; only proven absence permitted deletion once.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "f53f2f58be744633c647f2e9b03f17fda0e6db5e52f856a0e6e8db34baeb1f78",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "e951aea78419eea3539c57386800e83e0e0f05f98fd5c3ad6faff25f5e432a17"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-result",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "acab4b44ca7e9962eac8a45579b9edbcaac72254421561f89438f3bf90c05353",
    "observed": "Refreshed race run passed TestSessionShutdownStopResult (blocked teardown waits then settles once on captured execution retaining CANCELLED history; late failure returns SESSION_SHUTDOWN_UNCONFIRMED without internal text and permits retry; disconnected waiter releases without duplicate cleanup; absent idle target settles turn with 0 stops) and handler TestSessionShutdownPersistedStopAbsence (active persisted RUNNING execution with empty registry returns SESSION_SHUTDOWN_UNCONFIRMED, retains WAITING_FOR_INPUT row and 0 stops; fresh retry succeeds after persisted STOPPED status). Handler TestSessionShutdownIdentityRefusal also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "1def91f88f4c7e01cd168d347624a7425001e2f9ad8197bda9d8d79a883ad12b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "68a430894feaa0760eaf74ab9317affb0a71170bd885ee6dc8172e0e53ccefa7"
    },
    "verdict": "pass",
    "resolution": "Independent review found stale retry could target a successor execution and StopSessionAndWait could settle on an empty registry without checking persisted inventory. Added expected queue-incarnation/execution validation under stop/delete admission claims and persisted runtime absence checks before execution-less settlement; refreshed race suites pass."
  },
  {
    "id": "delete-once",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "acab4b44ca7e9962eac8a45579b9edbcaac72254421561f89438f3bf90c05353",
    "observed": "Refreshed race run passed TestSessionShutdownDeleteOnce (delayed cleanup retains row until release then commits one removal/event, preserves sibling queue/workspace dirty file; already-absent deletion starts no cleanup) and TestSessionShutdownIdentityGuard delete subtests: stale eligible delete with unchanged queue incarnation and replaced execution returned ErrSessionTargetChanged with 0 stops and retained successor; same-owner eligible delete retry with captured identity stopped only the original execution and deleted only the target.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "1def91f88f4c7e01cd168d347624a7425001e2f9ad8197bda9d8d79a883ad12b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "68a430894feaa0760eaf74ab9317affb0a71170bd885ee6dc8172e0e53ccefa7"
    },
    "verdict": "pass",
    "resolution": "Stale delete retries now carry and validate execution identity under the deletion claim; same-owner retry remains valid and only one deletion commits. Refreshed race suites pass."
  },
  {
    "id": "launch-race",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "acab4b44ca7e9962eac8a45579b9edbcaac72254421561f89438f3bf90c05353",
    "observed": "Refreshed race run passed TestSessionShutdownLaunchRace: duplicate delete, manual resume, automatic recovery and queued dispatch refused with ErrSessionOperationBusy and 0 runtime calls while paused at admission and before commit; one removal event; stale stop completion did not settle a replacement incarnation. Identity guard also rejected stale stop/delete before cleanup under admission protection.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "1def91f88f4c7e01cd168d347624a7425001e2f9ad8197bda9d8d79a883ad12b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "68a430894feaa0760eaf74ab9317affb0a71170bd885ee6dc8172e0e53ccefa7"
    },
    "verdict": "pass",
    "resolution": "Execution identity validation runs under the admission claim in addition to the queue incarnation check, preventing stale retries from acting on a replacement. Refreshed race suites pass."
  },
  {
    "id": "interrupted",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "acab4b44ca7e9962eac8a45579b9edbcaac72254421561f89438f3bf90c05353",
    "observed": "Refreshed race run passed TestSessionShutdownInterrupted (persisted running execution without registry match failed closed on inventory error and unreachable manager, retained session, fresh service did not replay, persisted STOPPED retry deleted without stop replay) and new TestSessionShutdownStopRequiresPersistedAbsence: WAITING_FOR_INPUT + persisted RUNNING execution + open turn + empty registry failed closed with ErrSessionShutdownUnconfirmed/ErrExecutionAbsenceUnconfirmed for inventory read errors, active row, and unreachable runtime lookup; retained session, turn, runtime row and 0 stops until persisted STOPPED, then fresh retry succeeded and settled turn with 0 stops. Lifecycle TestStopAgentWithReasonVerifiesPersistedAbsence passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "1def91f88f4c7e01cd168d347624a7425001e2f9ad8197bda9d8d79a883ad12b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "68a430894feaa0760eaf74ab9317affb0a71170bd885ee6dc8172e0e53ccefa7"
    },
    "verdict": "pass",
    "resolution": "Added persisted inventory verification to execution-less stop settlement so an empty registry cannot settle active persisted work or inventory errors before absence is proven. Refreshed race suites pass."
  },
  {
    "id": "classification",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "acab4b44ca7e9962eac8a45579b9edbcaac72254421561f89438f3bf90c05353",
    "observed": "Refreshed race run passed TestSessionShutdownErrors and TestSessionShutdownRefusal (cause preservation, unconfirmed absence, exact confirmed absence, FORBIDDEN/ineligible/unconfirmed handler responses without secret leaks) plus handler TestSessionShutdownIdentityRefusal: stale stop/delete returned CONFLICT details.kind=changed with 0 stops and retained successor; same-owner current identity succeeded on the current execution.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "1def91f88f4c7e01cd168d347624a7425001e2f9ad8197bda9d8d79a883ad12b",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "68a430894feaa0760eaf74ab9317affb0a71170bd885ee6dc8172e0e53ccefa7"
    },
    "verdict": "pass",
    "resolution": "Added a distinct changed-target category under the existing CONFLICT code and validated expected identity in handlers before cleanup. Refreshed race suites pass."
  },
  {
    "id": "stop-result",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5ffe3fd866c027d2c6cf2b8eaeffbf723b6bd2b5607145b9efb815666580a156",
    "observed": "Refreshed race run passed TestSessionShutdownStopResult and handler shutdown stop/identity tests: blocked teardown waited then settled once retaining history; late failure and persisted-active empty-registry cases returned SESSION_SHUTDOWN_UNCONFIRMED retaining rows and 0 stops until persisted absence was proven, then authorized fresh retry succeeded without internal text.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "355a4fbed463e653360e0c84720a29b38d4100707cbf85ae2a374e2cdd9f4de3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "4cbf403d1717fc497f829c5d49930938181abb0f595be20da3cd9169ad3258cc"
    },
    "verdict": "pass",
    "resolution": "Second review recheck was web-scoped; backend stop-result behavior unchanged and race evidence refreshed against the clarified linked design."
  },
  {
    "id": "delete-once",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5ffe3fd866c027d2c6cf2b8eaeffbf723b6bd2b5607145b9efb815666580a156",
    "observed": "Refreshed race run passed TestSessionShutdownDeleteOnce and delete identity guards: delayed cleanup removed only the target once and preserved sibling/workspace state; stale eligible delete returned ErrSessionTargetChanged with 0 stops and retained successor; same-owner delete retry removed only the target.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "355a4fbed463e653360e0c84720a29b38d4100707cbf85ae2a374e2cdd9f4de3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "4cbf403d1717fc497f829c5d49930938181abb0f595be20da3cd9169ad3258cc"
    },
    "verdict": "pass",
    "resolution": "Second review recheck was web-scoped; backend delete-once behavior unchanged and race evidence refreshed."
  },
  {
    "id": "launch-race",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5ffe3fd866c027d2c6cf2b8eaeffbf723b6bd2b5607145b9efb815666580a156",
    "observed": "Refreshed race run passed TestSessionShutdownLaunchRace: duplicate delete, manual resume, automatic recovery and queued dispatch refused with ErrSessionOperationBusy and 0 runtime calls under admission/commit pauses, one removal event; stale stop completion did not settle replacement incarnation.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "355a4fbed463e653360e0c84720a29b38d4100707cbf85ae2a374e2cdd9f4de3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "4cbf403d1717fc497f829c5d49930938181abb0f595be20da3cd9169ad3258cc"
    },
    "verdict": "pass",
    "resolution": "Second review recheck was web-scoped; backend admission exclusion unchanged and race evidence refreshed."
  },
  {
    "id": "interrupted",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5ffe3fd866c027d2c6cf2b8eaeffbf723b6bd2b5607145b9efb815666580a156",
    "observed": "Refreshed race run passed TestSessionShutdownInterrupted, TestSessionShutdownStopRequiresPersistedAbsence and lifecycle persisted-absence tests: inventory errors, active persisted rows and unreachable runtime lookup failed closed retaining session/turn/runtime row with 0 stops; fresh retry succeeded once persisted STOPPED was proven without replaying stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "355a4fbed463e653360e0c84720a29b38d4100707cbf85ae2a374e2cdd9f4de3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "4cbf403d1717fc497f829c5d49930938181abb0f595be20da3cd9169ad3258cc"
    },
    "verdict": "pass",
    "resolution": "Second review recheck was web-scoped; backend persisted absence checks unchanged and race evidence refreshed."
  },
  {
    "id": "classification",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "5ffe3fd866c027d2c6cf2b8eaeffbf723b6bd2b5607145b9efb815666580a156",
    "observed": "Refreshed race run passed TestSessionShutdownErrors, TestSessionShutdownRefusal and handler TestSessionShutdownIdentityRefusal: cause chains preserved, refused/denied/uncertain/identity-changed responses remained distinct without secret leaks, stale stop/delete returned CONFLICT kind=changed with 0 stops while same-owner identity succeeded.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "355a4fbed463e653360e0c84720a29b38d4100707cbf85ae2a374e2cdd9f4de3",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "4cbf403d1717fc497f829c5d49930938181abb0f595be20da3cd9169ad3258cc"
    },
    "verdict": "pass",
    "resolution": "Second review recheck was web-scoped; backend refusal classification unchanged and race evidence refreshed."
  },
  {
    "id": "stop-result",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2c09593aff38c65b0e40bb63ddb59fd05926bd9e3e8411471fd0b1050c4a45e8",
    "observed": "Refreshed race run passed TestSessionShutdownStopResult and handler shutdown/identity tests: blocked teardown waited then settled once retaining history; late failure and persisted-active empty-registry cases returned SESSION_SHUTDOWN_UNCONFIRMED retaining rows and 0 stops until persisted absence was proven, then authorized fresh retry succeeded without leaks.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "b6061927772b98f375d9092dcd61d0b9a41612e7291cc6a672c4119649ca80a1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "b4473bbee4f217ea52ae11ac7987576731729dc67762d6c59b2da02ca685960f"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck was web-scoped; backend stop-result behavior unchanged and race evidence refreshed against the clarified linked design."
  },
  {
    "id": "delete-once",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2c09593aff38c65b0e40bb63ddb59fd05926bd9e3e8411471fd0b1050c4a45e8",
    "observed": "Refreshed race run passed TestSessionShutdownDeleteOnce and delete identity guards: delayed cleanup removed only the target once preserving sibling/workspace state; stale eligible delete returned ErrSessionTargetChanged with 0 stops and retained successor; same-owner delete retry removed only the target.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "b6061927772b98f375d9092dcd61d0b9a41612e7291cc6a672c4119649ca80a1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "b4473bbee4f217ea52ae11ac7987576731729dc67762d6c59b2da02ca685960f"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck was web-scoped; backend delete-once behavior unchanged and race evidence refreshed."
  },
  {
    "id": "launch-race",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2c09593aff38c65b0e40bb63ddb59fd05926bd9e3e8411471fd0b1050c4a45e8",
    "observed": "Refreshed race run passed TestSessionShutdownLaunchRace: duplicate delete, manual resume, automatic recovery and queued dispatch refused with ErrSessionOperationBusy and 0 runtime calls under admission/commit pauses with one removal event; stale stop completion did not settle replacement.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "b6061927772b98f375d9092dcd61d0b9a41612e7291cc6a672c4119649ca80a1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "b4473bbee4f217ea52ae11ac7987576731729dc67762d6c59b2da02ca685960f"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck was web-scoped; backend admission exclusion unchanged and race evidence refreshed."
  },
  {
    "id": "interrupted",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2c09593aff38c65b0e40bb63ddb59fd05926bd9e3e8411471fd0b1050c4a45e8",
    "observed": "Refreshed race run passed TestSessionShutdownInterrupted, TestSessionShutdownStopRequiresPersistedAbsence and lifecycle persisted-absence tests: inventory errors, active persisted rows and unreachable runtime lookup failed closed retaining session/turn/runtime row with 0 stops; fresh retry succeeded after persisted STOPPED without replaying stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "b6061927772b98f375d9092dcd61d0b9a41612e7291cc6a672c4119649ca80a1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "b4473bbee4f217ea52ae11ac7987576731729dc67762d6c59b2da02ca685960f"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck was web-scoped; backend persisted absence checks unchanged and race evidence refreshed."
  },
  {
    "id": "classification",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "2c09593aff38c65b0e40bb63ddb59fd05926bd9e3e8411471fd0b1050c4a45e8",
    "observed": "Refreshed race run passed TestSessionShutdownErrors, TestSessionShutdownRefusal and handler TestSessionShutdownIdentityRefusal: cause chains preserved, denied/ineligible/uncertain/changed responses distinct without secret leaks, stale stop/delete returned CONFLICT kind=changed with 0 stops while same-owner identity succeeded.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "b6061927772b98f375d9092dcd61d0b9a41612e7291cc6a672c4119649ca80a1",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "b4473bbee4f217ea52ae11ac7987576731729dc67762d6c59b2da02ca685960f"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck was web-scoped; backend refusal classification unchanged and race evidence refreshed."
  },
  {
    "id": "stop-result",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "8356cd4652b9af07cae1aa8948fc1659395aa16ea44efcee9620cfd5a456be64",
    "observed": "Refreshed race run after lint refactor passed TestSessionShutdownStopResult, handler shutdown/identity tests and lifecycle persisted-absence tests: blocked teardown waited then settled once retaining history; late failure and persisted-active empty-registry cases returned SESSION_SHUTDOWN_UNCONFIRMED retaining rows and 0 stops until persisted absence was proven, then authorized fresh retry succeeded without leaks.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "0e2fcc479489477c817c697ed1480354219075fe30bf1ab6a268f339c2d5c0a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "bf38d4f62be2698350c00d5b86360dedb62667919c9b6e55e3fcf0f51d61c435"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase and hook-driven lint refactor (runtime facade alias, complexity helper extraction, dead helper removal, test file split); behavior unchanged and race evidence rerun."
  },
  {
    "id": "delete-once",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "8356cd4652b9af07cae1aa8948fc1659395aa16ea44efcee9620cfd5a456be64",
    "observed": "Refreshed race run passed TestSessionShutdownDeleteOnce and delete identity guards: delayed cleanup removed only target once preserving sibling/workspace state; stale eligible delete returned ErrSessionTargetChanged with 0 stops and retained successor; same-owner delete retry removed only target.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "0e2fcc479489477c817c697ed1480354219075fe30bf1ab6a268f339c2d5c0a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "bf38d4f62be2698350c00d5b86360dedb62667919c9b6e55e3fcf0f51d61c435"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase and non-behavioral lint/test-structure refactor; race evidence rerun."
  },
  {
    "id": "launch-race",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "8356cd4652b9af07cae1aa8948fc1659395aa16ea44efcee9620cfd5a456be64",
    "observed": "Refreshed race run passed TestSessionShutdownLaunchRace: duplicate delete, manual resume, automatic recovery and queued dispatch refused with ErrSessionOperationBusy and 0 runtime calls under admission/commit pauses with one removal event; stale stop completion did not settle replacement.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "0e2fcc479489477c817c697ed1480354219075fe30bf1ab6a268f339c2d5c0a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "bf38d4f62be2698350c00d5b86360dedb62667919c9b6e55e3fcf0f51d61c435"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase and non-behavioral lint/test-structure refactor; race evidence rerun."
  },
  {
    "id": "interrupted",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "8356cd4652b9af07cae1aa8948fc1659395aa16ea44efcee9620cfd5a456be64",
    "observed": "Refreshed race run passed TestSessionShutdownInterrupted and TestSessionShutdownStopRequiresPersistedAbsence: inventory errors, active persisted rows and unreachable runtime lookup failed closed retaining session/turn/runtime row with 0 stops; fresh retry succeeded after persisted STOPPED without replaying stop.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "0e2fcc479489477c817c697ed1480354219075fe30bf1ab6a268f339c2d5c0a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "bf38d4f62be2698350c00d5b86360dedb62667919c9b6e55e3fcf0f51d61c435"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase and non-behavioral lint/test-structure refactor; race evidence rerun."
  },
  {
    "id": "classification",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "8356cd4652b9af07cae1aa8948fc1659395aa16ea44efcee9620cfd5a456be64",
    "observed": "Refreshed race run passed TestSessionShutdownErrors, TestSessionShutdownRefusal and handler TestSessionShutdownIdentityRefusal: cause chains preserved, denied/ineligible/uncertain/changed responses distinct without secret leaks, stale stop/delete returned CONFLICT kind=changed with 0 stops while same-owner identity succeeded.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-ownership-tests.log": "0e2fcc479489477c817c697ed1480354219075fe30bf1ab6a268f339c2d5c0a7",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-02-observed.md": "bf38d4f62be2698350c00d5b86360dedb62667919c9b6e55e3fcf0f51d61c435"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase and non-behavioral lint/test-structure refactor; race evidence rerun."
  }
]
```
