---
id: "02-prepared-start-actor"
specification_version: 1
title: "Require a launch actor when starting a prepared session"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-OWNERSHIP-004
acceptance_criteria:
  - AC-EXECUTORS-OWNERSHIP-004.1
  - AC-EXECUTORS-OWNERSHIP-004.3
  - AC-EXECUTORS-OWNERSHIP-004.4
system_design:
  - ../../specs/executors/system-design/per-user-ownership.md
---





# Task 02: Require a launch actor when starting a prepared session

## Summary

A cold resume of a prepared session starts its agent without checking who requested it. Apply the rule that an ordinary resume already uses ([#5181](https://github.com/kdlbs/kandev/issues/5181)).

## In scope

Follow [admission and execution](../../specs/executors/system-design/per-user-ownership.md#admission-and-execution).
Add `RequireExecutorActor` to `LaunchOptions`. Set it in `startAgentOnPreparedWorkspace`.
In `launchPreparedSession` and `ResumeSessionWithOptions`, return `ErrExecutorActorUnavailable` when the identity is missing or a real identity has no user ID.

## Out of scope

The shared-secret feature in draft PR #5184, other launch callers, and ownership policy changes.

## Acceptance

- Starting a prepared session without an actor fails before credentials, compute, or prompt delivery.
- An attributed user and the synthetic identity can still start the session.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/cold_resume_admission_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_actor_test.go",
    "apps/backend/internal/orchestrator/task_operations.go"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-EXECUTORS-OWNERSHIP-004.1",
        "AC-EXECUTORS-OWNERSHIP-004.3",
        "AC-EXECUTORS-OWNERSHIP-004.4"
      ],
      "owner": "orchestrator cold resume tests",
      "setup": "A CREATED session with an existing running-executor row and no recorded actor",
      "action": "Deliver work that triggers the cold resume",
      "expected": "ErrExecutorActorUnavailable and no agent launch",
      "check": "(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-EXECUTORS-OWNERSHIP-004.1",
        "AC-EXECUTORS-OWNERSHIP-004.4"
      ],
      "owner": "orchestrator cold resume tests",
      "setup": "The same session with an attributed user, then with authentication disabled",
      "action": "Trigger the cold resume",
      "expected": "One launch under the expected identity",
      "check": "(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)",
      "surfaces": []
    },
    {
      "id": "S3",
      "ac": [
        "AC-EXECUTORS-OWNERSHIP-004.1",
        "AC-EXECUTORS-OWNERSHIP-004.4"
      ],
      "owner": "executor actor tests",
      "setup": "A real identity without a user ID and RequireExecutorActor enabled",
      "action": "Resume the prepared session",
      "expected": "ErrExecutorActorUnavailable before LaunchAgent",
      "check": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'TestResumeSessionWithOptionsRequires' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)
(cd apps/backend && go test ./internal/orchestrator/executor -run 'TestResumeSessionWithOptionsRequires' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/cold_resume_admission_test.go`
- `apps/backend/internal/orchestrator/executor/executor_resume_actor_test.go` (a real identity without a user ID)

## Dependencies

None.

## Risks

Setting the requirement on other callers could stop valid internal starts. Keep it limited to the deferred start.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

`buildColdResumeScenario` in the cold resume tests and `RequireExecutorActor` in `ResumeOptions`, including the identity guard in `ResumeSessionWithOptions`.

The prepared fixture must model a backend restart: the running-executor row exists, but the mock reports no execution in memory until `LaunchAgent` runs.
Otherwise the start reuses the old execution, the ready simulator has no session ID, and the test waits for the full launch timeout.
Assert that no runtime call of any kind happened, because the reuse path starts the agent without `LaunchAgent`.

## Results


```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "6a1ffb5839a3be360f91a082dd36e0cc3af9115e8fe67a45dfbd12e5ffaf0904",
    "observed": "A cold resume without an actor failed before any runtime call or prompt delivery.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor.log": "4f7bfa402d9bb7b2acaca79c56285ce0d40b043df43e2de117b2a134e9fe7126"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "6a1ffb5839a3be360f91a082dd36e0cc3af9115e8fe67a45dfbd12e5ffaf0904",
    "observed": "Attributed-user and synthetic identities both started the prepared session under the expected identity.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor.log": "4f7bfa402d9bb7b2acaca79c56285ce0d40b043df43e2de117b2a134e9fe7126"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 2,
    "revision": "Implementation candidate at local HEAD 3f28f6184d with the Task02 actor fix in the working tree.",
    "digest": "5ce3c9c310c31580dcfc6497004bc3b1075119ad080d7d921051a2bf1f54acec",
    "observed": "A cold resume without an actor failed before any runtime call or prompt delivery.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log": "bd3cdbc6b264b712c1470f4d61a5a901461672dabda945b7b207b84d45ca2d98"
    },
    "verdict": "pass",
    "resolution": "Refresh proof after the actor guard and its implementation input were added."
  },
  {
    "id": "S2",
    "attempt": 2,
    "revision": "Implementation candidate at local HEAD 3f28f6184d with the Task02 actor fix in the working tree.",
    "digest": "5ce3c9c310c31580dcfc6497004bc3b1075119ad080d7d921051a2bf1f54acec",
    "observed": "Attributed-user and synthetic prepared starts passed, and the corrected executor test filter included the missing-user-ID case.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log": "bd3cdbc6b264b712c1470f4d61a5a901461672dabda945b7b207b84d45ca2d98"
    },
    "verdict": "pass",
    "resolution": "Correct the verification filter to include the executor resume guard and its regression test."
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "Implementation candidate at local HEAD 3f28f6184d with the Task02 actor fix in the working tree.",
    "digest": "5ce3c9c310c31580dcfc6497004bc3b1075119ad080d7d921051a2bf1f54acec",
    "observed": "A real identity without a user ID was rejected before LaunchAgent; the baseline test failed and passed after the guard was added.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-02-prepared-start-actor-attempt-2.log": "bd3cdbc6b264b712c1470f4d61a5a901461672dabda945b7b207b84d45ca2d98"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "5e6fe2ce4dcead98d4f6a4864ebb4d82725b3ed5a7a39a0fc6d8d516a3c8ee9b",
    "observed": "Prepared-session admission tests passed; missing actor identity is rejected before runtime work.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "5e6fe2ce4dcead98d4f6a4864ebb4d82725b3ed5a7a39a0fc6d8d516a3c8ee9b",
    "observed": "Executor resume actor tests passed, including a real identity with an empty user ID.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 2,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'TestResumeSessionWithOptionsRequires' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "5e6fe2ce4dcead98d4f6a4864ebb4d82725b3ed5a7a39a0fc6d8d516a3c8ee9b",
    "observed": "User, executor and synthetic identity paths passed; the fixture models a backend restart with no in-memory execution.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "resolution": "Correct the earlier S2/S3 observations so each receipt matches its check command.",
    "command": "(cd apps/backend && go test ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 with the Task 02 actor fix.",
    "digest": "5e6fe2ce4dcead98d4f6a4864ebb4d82725b3ed5a7a39a0fc6d8d516a3c8ee9b",
    "observed": "The attributed-user and authentication-disabled synthetic identity cases passed, each starting once under the expected identity.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-02-orchestrator.log"
    ],
    "verdict": "pass",
    "attempt": 4,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/task-02-orchestrator.log": "9d5ebc8484350cc889f047227516bda54c08eb662f746ab860be9161c8ddaa04"
    }
  },
  {
    "id": "S3",
    "resolution": "Correct the earlier S2/S3 observations so each receipt matches its check command.",
    "command": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'TestResumeSessionWithOptionsRequires' -count=1)",
    "revision": "Current checkout at 10aa084f4d98ad2ee562c0f7b8d1dfc99f88a777 with the Task 02 actor fix.",
    "digest": "5e6fe2ce4dcead98d4f6a4864ebb4d82725b3ed5a7a39a0fc6d8d516a3c8ee9b",
    "observed": "A real identity without a user ID was rejected with ErrExecutorActorUnavailable before LaunchAgent.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/task-02-executor.log"
    ],
    "verdict": "pass",
    "attempt": 3,
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/task-02-executor.log": "f6091764c141beb8dcfd73b409b86052743bacae5abbecc960ae058d100c709a"
    }
  }
]
```
