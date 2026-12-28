---
id: "01-latest-turn"
specification_version: 1
title: "Ignore lifecycle-only turns in completion checks"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.2
  - AC-TASKS-STEP-AUTHORITY-001.3
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
---

# Task 01: Ignore lifecycle-only turns in completion checks

## Summary

Let a resumed step owner signal completion or register a wait when startup output was stored after its prompt. Admission and the database transactions use the same rule for the latest turn.

## In scope

- The shared `LatestAgentTurn` helper and its five callers.
- The lifecycle exclusion in `latestTurnIDForClaimTx`.
- Regression tests, starting with the reported case.

## Out of scope

- Lifecycle turn creation, turn history, schema, backfill, UI and refusal wording.

## Acceptance

- The owner can signal or wait through its endpoint when a lifecycle-only turn follows its prompted or self-started turn.
- A lifecycle-only turn created between the claim and the move does not block the move.
- An endpoint retired by a newer prompt is still refused when a lifecycle-only turn is the newest row.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/latest_agent_turn.go",
    "apps/backend/internal/task/models/latest_agent_turn_test.go",
    "apps/backend/internal/task/service/step_approval.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_outcomes_test.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_outcomes_postgres_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/step_complete_self_started_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_lifecycle_turn_test.go"
  ],
  "scenarios": [
    {
      "id": "accepted",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2", "AC-TASKS-STEP-AUTHORITY-001.3"],
      "owner": "01-latest-turn",
      "risk": "high",
      "cadence": "early",
      "setup": "Commit a session route and open a prompted turn, then store a lifecycle message through Service.CreateMessage with CompletedTurn. Repeat with a self-started turn, and with the lifecycle turn before the prompt.",
      "action": "Signal, and separately register a wait, with the prompted turn's invocation ID.",
      "expected": "Each call is accepted. The stored source is the prompted or self-started turn, never the lifecycle turn. A repeated signal returns already_signaled.",
      "check": "TestResumedOwnerLifecycleTurn",
      "surfaces": []
    },
    {
      "id": "refused",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-latest-turn",
      "setup": "Start a newer prompted turn, then store a lifecycle message.",
      "action": "Signal and register a wait with the older invocation ID.",
      "expected": "Both calls are refused. Pending signals, receipts and waits are unchanged.",
      "check": "TestResumedOwnerLifecycleTurnRefusals and TestSelfStartedOwnerRefusals",
      "surfaces": []
    },
    {
      "id": "movement",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.2"],
      "owner": "01-latest-turn",
      "setup": "Claim a signal for the current turn, then create a completed turn marked lifecycle_only.",
      "action": "Apply the guarded move with the source turn as the expected turn.",
      "expected": "The task moves once and the receipt is committed. A newer agent turn still rejects the move.",
      "check": "TestStepCompletionOutcome_LifecycleTurnKeepsSource and TestStepCompletionOutcome_NewerTurnRejectsAsyncCommit",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the reported case first and confirm that it fails with "no verified completion owner yet". The most likely mistake is fixing admission only. The accepted case exposes it because it goes through the real claim. Cover the four marker values and look-alikes such as `"false"` in the helper test.

Run the commands sequentially, in the order listed. They compile overlapping backend packages, so running them concurrently is not safe.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'ResumedOwner|SelfStarted|StepComplet|WorkflowOwner|WorkflowWait' ./internal/mcp/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'StepCompletion|SelfStarted|WorkflowWait' ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'LatestAgentTurn|StepApproval|Approval|SelfStarted|StepComplet|WorkflowOwner|NativeAsync' ./internal/task/models ./internal/task/service ./internal/orchestrator)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

`TestPostgresStepCompletionOutcome_LifecycleTurnKeepsSource` needs `KANDEV_TEST_POSTGRES_DSN`. Without a local instance, the Backend Tests CI job runs it. Record that it was not run locally.

## Files likely touched

- The files listed in the scenario inputs.

## Dependencies

None.

## Risks

- `latestTurnIDForClaimTx` serves four guards. Keep its ordering and its published-turn filter unchanged.

## Parallelism

`sequential`

## Inputs

- "Source correlation and late delivery" in `workflow-completion.md`.
- `newSelfStartedFixture` and its `signal`, `wait` and `requireUntouched` helpers.
- `exerciseStepCompletionOutcomeNewerTurnRejectsAsyncCommit` for the shared SQLite and PostgreSQL pattern.

## Results

Before the change, signals failed with "no verified completion owner yet" and waits returned `stale` when a lifecycle-only turn followed either the prompted or the self-started turn. The call without an invocation picked the lifecycle turn, and the guarded move was rejected. The refusal case and the case with the lifecycle turn before the prompt already passed and guard against an over-broad fix.

After the change every Verification command passed on SQLite. `TestPostgresStepCompletionOutcome_LifecycleTurnKeepsSource` and the other PostgreSQL cases were skipped without a local instance. `TestWorkflowOwnerClients` was skipped by its own guard.

```json
[
  {
    "id": "accepted",
    "attempt": 1,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "12bb7ee5594fb95c22e72ae90d9a358ae936b38945c9d1f5c39b0964e6df4747",
    "observed": "A signal and a wait were accepted with a lifecycle-only turn after the prompt, before the prompt and after a self-started turn. The stored source was the prompted or self-started turn. A repeated signal returned already_signaled.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-handlers.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-repo.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-other.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-handlers.log": "83cd6ae0ab46130f4b18704a35fe68f288ce56f1f35faf5bb9cd7a35994d33b4",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-repo.log": "0462df8e186b44a3f532bb898c4fb357a04becf6c6b68c4c6d0ab6b82dded420",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-other.log": "88070999921b111f1fe27d1945bd5a93795e5edd61559f1829b4c3457b471bb1"
    },
    "verdict": "pass"
  },
  {
    "id": "refused",
    "attempt": 1,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "12bb7ee5594fb95c22e72ae90d9a358ae936b38945c9d1f5c39b0964e6df4747",
    "observed": "A retired invocation was refused for both calls when a lifecycle-only turn was the newest row. Pending signals, receipts and waits were unchanged. All existing self-started refusals held.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-handlers.log": "83cd6ae0ab46130f4b18704a35fe68f288ce56f1f35faf5bb9cd7a35994d33b4"
    },
    "verdict": "pass"
  },
  {
    "id": "movement",
    "attempt": 1,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "12bb7ee5594fb95c22e72ae90d9a358ae936b38945c9d1f5c39b0964e6df4747",
    "observed": "On SQLite the task moved once to the next step with an applied receipt after a lifecycle-only turn arrived between claim and move. A newer agent turn still rejected the move. PostgreSQL was not run.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-repo.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green-repo.log": "0462df8e186b44a3f532bb898c4fb357a04becf6c6b68c4c6d0ab6b82dded420"
    },
    "verdict": "pass"
  },
  {
    "id": "accepted",
    "attempt": 2,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "ceb69ac0c3d0c30c7520420d19d6655259110ad609e5420d342235f00f894345",
    "observed": "A signal and a wait were accepted with a lifecycle-only turn after the prompt, before the prompt and after a self-started turn. The stored source was the prompted or self-started turn. A repeated signal returned already_signaled.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-handlers.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-repo.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-other.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-handlers.log": "1d8c5072ae1c73219747340f196cad526da45d20a2c014c315005a7275e73527",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-repo.log": "9001e30a5c706903bd579dc0e88134501b4df78dea5c4f1d409701cb0125ac13",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-other.log": "3953f82d5d2219491d5f3d16263dfd255efc64aaf48d31cc45834d2a600c2238"
    },
    "verdict": "pass",
    "resolution": "Reran all checks after rewrapping a comment in step_completion_entry.go."
  },
  {
    "id": "refused",
    "attempt": 2,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "ceb69ac0c3d0c30c7520420d19d6655259110ad609e5420d342235f00f894345",
    "observed": "A retired invocation was refused for both calls when a lifecycle-only turn was the newest row. Pending signals, receipts and waits were unchanged. All existing self-started refusals held.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-handlers.log": "1d8c5072ae1c73219747340f196cad526da45d20a2c014c315005a7275e73527"
    },
    "verdict": "pass",
    "resolution": "Reran all checks after rewrapping a comment in step_completion_entry.go."
  },
  {
    "id": "movement",
    "attempt": 2,
    "revision": "54634b9a5260fe437c326025fc08a8fb5cdcfbef + working tree",
    "digest": "ceb69ac0c3d0c30c7520420d19d6655259110ad609e5420d342235f00f894345",
    "observed": "On SQLite the task moved once to the next step with an applied receipt after a lifecycle-only turn arrived between claim and move. A newer agent turn still rejected the move. PostgreSQL was not run.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-repo.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green2-repo.log": "9001e30a5c706903bd579dc0e88134501b4df78dea5c4f1d409701cb0125ac13"
    },
    "verdict": "pass",
    "resolution": "Reran all checks after rewrapping a comment in step_completion_entry.go."
  },
  {
    "id": "accepted",
    "attempt": 3,
    "resolution": "Reran all checks sequentially in the listed order after reworded verification text in this work order changed the digest.",
    "revision": "d60765a9b180812b9905090a254d65d8e2e3c96f + working tree",
    "digest": "73a60d2622e8bb931fc056a8f74f16423825b730a8d961960a379da814f38328",
    "observed": "A signal and a wait were accepted with a lifecycle-only turn after the prompt, before the prompt and after a self-started turn. The stored source was the prompted or self-started turn. A repeated signal returned already_signaled.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-handlers.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-repo.log",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-other.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-handlers.log": "74b7a37ea82b793b50555581c4e605e7ff3fef37a27b75d49c631244bc6f34ad",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-repo.log": "c2a42fcac3044eec130b0f887d4d1bafec86233c887b573e96f3a43fc64199b3",
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-other.log": "d31068aa71f16d2224d0d372852bcd610407c227cc3d6c01b1711f0bbc60c5f8"
    },
    "verdict": "pass"
  },
  {
    "id": "refused",
    "attempt": 3,
    "resolution": "Reran all checks sequentially in the listed order after reworded verification text in this work order changed the digest.",
    "revision": "d60765a9b180812b9905090a254d65d8e2e3c96f + working tree",
    "digest": "73a60d2622e8bb931fc056a8f74f16423825b730a8d961960a379da814f38328",
    "observed": "A retired invocation was refused for both calls when a lifecycle-only turn was the newest row. Pending signals, receipts and waits were unchanged. All existing self-started refusals held.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-handlers.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-handlers.log": "74b7a37ea82b793b50555581c4e605e7ff3fef37a27b75d49c631244bc6f34ad"
    },
    "verdict": "pass"
  },
  {
    "id": "movement",
    "attempt": 3,
    "resolution": "Reran all checks sequentially in the listed order after reworded verification text in this work order changed the digest.",
    "revision": "d60765a9b180812b9905090a254d65d8e2e3c96f + working tree",
    "digest": "73a60d2622e8bb931fc056a8f74f16423825b730a8d961960a379da814f38328",
    "observed": "On SQLite the task moved once to the next step with an applied receipt after a lifecycle-only turn arrived between claim and move. A newer agent turn still rejected the move. PostgreSQL was not run.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-repo.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/resumed-owner/green3-repo.log": "c2a42fcac3044eec130b0f887d4d1bafec86233c887b573e96f3a43fc64199b3"
    },
    "verdict": "pass"
  }
]
```
