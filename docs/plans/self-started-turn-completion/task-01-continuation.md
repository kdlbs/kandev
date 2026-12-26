---
id: "01-continuation"
specification_version: 1
title: "Continue the owner's endpoint in self-started turns"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.3
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-self-started-completion.md
---

# Task 01: Continue the owner's endpoint in self-started turns

## Summary

Record which prompted turn a self-started turn continues, then use that record to admit its completion signal or wait. The task advances once without a user message.

## In scope

- Owner epoch and continuation stamps in both turn creation paths.
- Admission for completion and waits.
- Regression tests, starting with the case from the issue.

## Out of scope

- Endpoint replacement, schema changes, backfill, UI and refusal wording.

## Acceptance

- The owner's self-started turn can signal or wait through its existing endpoint, for each way the turn can open.
- Retired endpoints, other visits, replaced owners and peers are still refused without changing stored signals.
- An accepted signal moves the task once, including after replay.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/models/self_started_turn.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/self_started_turn.go",
    "apps/backend/internal/task/repository/sqlite/self_started_turn_test.go",
    "apps/backend/internal/task/repository/sqlite/self_started_turn_postgres_test.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/self_started_owner_test.go",
    "apps/backend/internal/orchestrator/turn_lifecycle_test.go",
    "apps/backend/internal/orchestrator/stuck_signal_watchdog.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/step_complete_self_started_test.go"
  ],
  "scenarios": [
    {
      "id": "accepted",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.3"],
      "owner": "01-continuation",
      "risk": "high",
      "cadence": "early",
      "setup": "Commit a session route, complete the prompted turn, then open self-started turns with text, reasoning and a tool call. Include two consecutive self-started turns.",
      "action": "Signal, and separately register a wait, with the prompted turn's invocation ID.",
      "expected": "Each call is accepted with the self-started turn as its source and the route's owner epoch.",
      "check": "TestSelfStartedOwnerCompletion, TestSelfStartedTurnContinuationStamp and TestPostgresSelfStartedTurnContinuationStamp",
      "surfaces": []
    },
    {
      "id": "refused",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.3"],
      "owner": "01-continuation",
      "setup": "Start a newer prompted turn followed by a self-started turn. Separately leave and revisit the step, replace the owner epoch, use a peer session, and remove the continuation stamp.",
      "action": "Signal and register a wait with the old invocation ID in each state.",
      "expected": "Every call is refused. Pending signals, receipts and waits are unchanged.",
      "check": "TestSelfStartedOwnerRefusals, TestSelfStartedOwnerReceiptAfterNewerPrompt and the negative cases of both continuation stamp tests",
      "surfaces": []
    },
    {
      "id": "movement",
      "ac": ["AC-TASKS-STEP-AUTHORITY-001.3"],
      "owner": "01-continuation",
      "setup": "Use a routed step that requires a signal and moves on turn completion. Open the self-started turn with text, then separately with a tool call.",
      "action": "Signal, settle the turn, and for the tool call run the signal watchdog. Then replay the terminal event, the signal event and the watchdog.",
      "expected": "One transition to the next step, one handoff and a committed receipt.",
      "check": "TestSelfStartedOwnerAdvancesOnce",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the reporter's second case first and confirm it fails with "no verified completion owner yet". The highest risk is an accepted signal that the commit guard then drops, so check the transition ledger rather than the tool response. Set `KANDEV_TEST_POSTGRES_DSN` to an isolated local instance for the PostgreSQL case.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'SelfStarted|StepComplete|DeliveryFallback|WorkflowOwner|WorkflowWait|NativeAsync|CanonicalDeliveryTurn' ./internal/mcp/handlers ./internal/orchestrator ./internal/task/repository/sqlite ./internal/task/service)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

## Files likely touched

- The files listed in the scenario inputs.
- Test doubles for the orchestrator turn service if its interface changes.

## Dependencies

None.

## Risks

- A signal can arrive before the event that creates its turn. Record how the tool-call case behaves in Results.
- The new read runs inside the projection transaction. Do not add a blocking task lock.

## Parallelism

`sequential`

## Inputs

- Turn continuation in `workflow-self-started-completion.md`.
- `step_complete_delivery_turn_test.go` and `native_async_step_completion_test.go` fixtures.

## Results

Before the change, all eight completion cases, both movement cases and both stamp tests failed. Signals failed with "no verified completion owner yet" and waits returned `stale`. The six refusal cases already passed and guard against an over-broad fix. The two consecutive cases also had a fixture defect, a gap in the stream sequence, which was corrected with the implementation.

The first movement run for a tool-call turn expected the idle terminal to move the task. The existing settlement contract reserves that for canonical output turns, as `TestNativeAsyncStepCompletionPreservesOrdinaryReadiness` asserts. The test now runs the signal watchdog, which moves the task once the signal is 10 minutes old. Settlement code is unchanged.

A temporary test sent the signal before its turn was recorded. It was refused without storing anything, and the same call was accepted after the turn existed. An early wait returned `stale`. The refusal text still says that retrying cannot recover.

The Verification commands passed with an isolated PostgreSQL instance. `TestWorkflowOwnerClients` was skipped by its own guard. The full `mcp/handlers`, `orchestrator`, `task/models` and `task/repository/sqlite` packages passed. The full `task/service` package fails the same 89 worktree, archive and discovery tests on an unmodified `HEAD` on this machine.

Review corrections: a self-started turn with no recorded continuation could be named as the prompted turn, and a retry through a retired endpoint could not read the receipt of the self-started turn that had signaled. The new cases for both failed first and now pass. The Verification commands were rerun; the full package runs above predate these corrections.

PR review corrections: an ordinary prompted turn that later received a plan event was treated as self-started, and an accepted prompt that was not yet published was skipped when picking the predecessor. Every self-started turn now records the continuation field, empty when it continues nothing, predecessor selection counts accepted prompts, and plan events pass the delivery origin at creation. The new cases failed first and now pass.

```json
[
  {
    "id": "accepted",
    "attempt": 1,
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "67db1c6c8cc3047e36b5b90e059494bdf5a600ab8bfce1ca29ca81dce722b571",
    "observed": "Text, reasoning, tool-call and consecutive self-started turns accepted a signal and a wait through the prompted turn's invocation ID. The self-started turn was the source with owner epoch 1. SQLite and PostgreSQL wrote the same continuation, skipped a lifecycle-only turn and dropped a forged value.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log": "a527c5e17f13ecc3b04cebdc3eec900ec20f816866e3af56ca72e61794cf1957"
    },
    "verdict": "pass"
  },
  {
    "id": "refused",
    "attempt": 1,
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "67db1c6c8cc3047e36b5b90e059494bdf5a600ab8bfce1ca29ca81dce722b571",
    "observed": "A newer prompt, a revisited step, an owner epoch replaced before or after the wake, a missing stamp and a peer session were all refused. Pending signals, receipts and waits were unchanged.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log": "a527c5e17f13ecc3b04cebdc3eec900ec20f816866e3af56ca72e61794cf1957"
    },
    "verdict": "pass"
  },
  {
    "id": "movement",
    "attempt": 1,
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "67db1c6c8cc3047e36b5b90e059494bdf5a600ab8bfce1ca29ca81dce722b571",
    "observed": "A text-opened turn moved the task at its idle terminal. A tool-call-opened turn kept its signal at the terminal and the watchdog moved the task. Each left one committed receipt, and replay added no transition.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green.log": "a527c5e17f13ecc3b04cebdc3eec900ec20f816866e3af56ca72e61794cf1957"
    },
    "verdict": "pass"
  },
  {
    "id": "accepted",
    "attempt": 2,
    "resolution": "Reran after the review corrections described above.",
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "307a58aac4469a110e0801e1e635a8d965cfd1a13ddb08a4bf854f8129fd2c7f",
    "observed": "All four ways of opening the turn still accepted a signal and a wait after the review fixes, on the same source and epoch.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log": "16252e4118143d58015f1945f0739ce9363c2d48f5c575f85edc63aa88154ef2"
    },
    "verdict": "pass"
  },
  {
    "id": "refused",
    "attempt": 2,
    "resolution": "Reran after the review corrections described above.",
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "307a58aac4469a110e0801e1e635a8d965cfd1a13ddb08a4bf854f8129fd2c7f",
    "observed": "All refusals held. A peer with its own prompt and self-started turn got no owner stamps and both calls were refused. An unrecorded self-started predecessor, another step, entry or epoch gave no continuation on SQLite and PostgreSQL. After a newer prompt, a retry read the original receipt and a wait was stale.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log": "16252e4118143d58015f1945f0739ce9363c2d48f5c575f85edc63aa88154ef2"
    },
    "verdict": "pass"
  },
  {
    "id": "movement",
    "attempt": 2,
    "resolution": "Reran after the review corrections described above.",
    "revision": "eca6555c7b8353ef6c4e2cc4936ffa7c1255dfc2 + working tree",
    "digest": "307a58aac4469a110e0801e1e635a8d965cfd1a13ddb08a4bf854f8129fd2c7f",
    "observed": "Text moved the task at the idle terminal and the tool-call turn through the watchdog, once each, with no transition on replay.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/green2.log": "16252e4118143d58015f1945f0739ce9363c2d48f5c575f85edc63aa88154ef2"
    },
    "verdict": "pass"
  },
  {
    "id": "accepted",
    "attempt": 3,
    "resolution": "Reran after the PR review corrections described above.",
    "revision": "bb14cc4b76250fe072e2d50a3e5b9f8bffea42f2 + working tree",
    "digest": "779e7bd0040aba299155178a16b50357a2f43f02a1ed1ca347f24535694e5350",
    "observed": "All ways of opening the turn still accepted a signal and a wait, including after a prompted turn that received a plan event, for both tool-call and plan-opened turns. SQLite and PostgreSQL wrote the same continuation.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log": "f40439e2b29e197d25964c5cd493d6f6cf380ba5a932110ee0f9600e32d5a1b2"
    },
    "verdict": "pass"
  },
  {
    "id": "refused",
    "attempt": 3,
    "resolution": "Reran after the PR review corrections described above.",
    "revision": "bb14cc4b76250fe072e2d50a3e5b9f8bffea42f2 + working tree",
    "digest": "779e7bd0040aba299155178a16b50357a2f43f02a1ed1ca347f24535694e5350",
    "observed": "All refusals held. An accepted unpublished prompt now refuses the older invocation, an unattempted reservation is ignored, and a self-started turn with an empty continuation or a canonical turn without one is not named.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log": "f40439e2b29e197d25964c5cd493d6f6cf380ba5a932110ee0f9600e32d5a1b2"
    },
    "verdict": "pass"
  },
  {
    "id": "movement",
    "attempt": 3,
    "resolution": "Reran after the PR review corrections described above.",
    "revision": "bb14cc4b76250fe072e2d50a3e5b9f8bffea42f2 + working tree",
    "digest": "779e7bd0040aba299155178a16b50357a2f43f02a1ed1ca347f24535694e5350",
    "observed": "Text moved the task at the idle terminal and the tool-call turn through the watchdog, once each, with no transition on replay.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/self-started/fixup-green.log": "f40439e2b29e197d25964c5cd493d6f6cf380ba5a932110ee0f9600e32d5a1b2"
    },
    "verdict": "pass"
  }
]
```
