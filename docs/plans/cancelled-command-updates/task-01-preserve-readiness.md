---
id: "01-preserve-readiness"
specification_version: 1
title: "Preserve readiness after cancelled command output"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.6
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.9
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.10
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Task 01: Preserve readiness after cancelled command output

## Summary

Reproduce the false wake through real delivery projection. Correct the
earliest point that mistakes historical output for fresh agent activity,
then prove the next prompt can use the same execution.

## In scope

1. Extend TestIncrementalShellCommittedProjectionCallback with a cancelled
   turn and two distinct shell records for one command. Drive generation-zero
   running patches before final success and error updates. Feed the committed
   callbacks through the real lifecycle handler. Require a red Running event
   or extra turn before editing production. The native transcript and logs
   establish the sequence but raw ACP frames were unavailable. Exercise plain
   tool updates to those same records too. If the patch path stays green,
   trace the ordinary update path before choosing the guard.
2. Check ShellOutput at committedShellProjectionEvent and before recordActivity.
   Keep current-generation work live. Use proven original ownership for
   ordinary updates. Check maybeScheduleAsyncTurnComplete and
   resolveToolUpdateTarget for independent starts. Change only paths the
   regression demonstrates. Preserve output delivery, ACKs and terminal cleanup.
3. Exercise PromptTask after replay on an initialized connected execution.
   On failure capture status, stream presence, initialization and submission
   settlement separately. Never force Ready. Keep the order open if healthy
   admission still waits. Verify the uncertain branch separately.

## Out of scope

No new wire protocol, retry policy, cancellation semantics or transcript filters.

## Acceptance

- Historical progress and final output persist once with one cancellation and no new turn.
- Real new activity starts normally and stale updates cannot affect a replacement.
- A healthy follow-up dispatches once without recovery. Uncertain delivery retains safeguards.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/incremental_shell_projection.go",
    "apps/backend/internal/agent/runtime/lifecycle/incremental_shell_projection_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/wakeup_statusless_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/turn_activity.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/prompt_idle_session_test.go",
    "apps/backend/internal/orchestrator/late_cancelled_shell_history_test.go",
    "apps/backend/internal/orchestrator/prompt_cancelled_shell_output_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/async_complete_status_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/web/e2e/helpers/automatic-restart-recovery.ts"
  ],
  "scenarios": [
    {
      "id": "history",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.9"
      ],
      "owner": "01-preserve-readiness",
      "setup": "Cancel one foreground command with two stored shell IDs",
      "action": "Deliver repeated active snapshots then terminal results, replay the sequence and reopen from storage",
      "expected": "Original rows hold final output, one cancellation, no extra turn, Running event, task transition or synthetic completion; durable tool receipts keep their wire submission identity and identical admitted payloads across turn settlement, including derived turn attribution when the wire event omits it",
      "check": "TestIncrementalShellCancelledOutput, TestIncrementalShellReceiptStableAcrossSettlement and TestLateCancelledShellHistory",
      "surfaces": []
    },
    {
      "id": "successor",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.6",
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.9"
      ],
      "owner": "01-preserve-readiness",
      "setup": "Keep old history and a ready execution",
      "action": "Start a fresh active tool and interleave late output during a numbered successor, including replacement with a reused local ID",
      "expected": "Genuine work wakes once, old output neither refreshes nor completes the successor, retired adapter evidence stays scoped to its native binding, and historical terminal cleanup requires positive matching workload evidence, preserving same-execution successor registrations and ownership across different work IDs, contradictory monitor task identities, ambiguous plain output, foreground-only ownership, and replay; settled history keeps original turn attribution without replacing a successor live submission",
      "check": "TestWakeup_TurnContentStillFlipsToRunning, TestIncrementalShellCancelledOutput, TestSettledToolUpdateDoesNotReplaceSuccessorLiveSubmission, TestHandleACPUpdate_FreshUntrackedActiveToolRetainsGenerationAndFinalizer, TestHandleACPUpdate_RetiredToolEvidenceIsBindingScopedAndClearedOnReuse, and TestSettledToolUpdateBackgroundAccounting",
      "surfaces": []
    },
    {
      "id": "dispatch",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.10"
      ],
      "owner": "01-preserve-readiness",
      "setup": "Connected initialized agent after history scenario",
      "action": "Send one follow-up through PromptTask",
      "expected": "One dispatch on the original execution, zero recovery, teardown and resume attempts, one response",
      "check": "TestPromptTask_AfterCancelledShellOutput",
      "surfaces": []
    },
    {
      "id": "uncertain",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.10"
      ],
      "owner": "01-preserve-readiness",
      "setup": "Disconnected execution with unresolved prior submission",
      "action": "Send and interrupt recovery before settlement, then restore confirmed readiness",
      "expected": "Interrupted recovery makes no duplicate send, settles no prior uncertain submission and starts no replacement or teardown; bounded recovery restores readiness and the follow-up dispatches once on the original execution",
      "check": "TestPromptTask_InterruptedUncertainRecoveryDoesNotDuplicateOrReplace, TestPromptTask_AfterCancelledShellOutput and TestPromptTask_StalePromptStreamRecoversBeforeTimeout",
      "surfaces": []
    }
  ]
}
```

## Verification

Capture the failing and passing event order, stored row and turn counts,
dispatch identity and call counts for each scenario. The highest risk is
settling a live replacement from an old command. Hold its completion behind
a barrier, replay old output and verify the replacement remains active until
its own completion. Use a fresh repository read after replay. Exercise the
shared session entry point without browser automation. No pause or queue
policy changes. Repeat the historical check after reopening the repository.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle -run '^Test(IncrementalShell|Wakeup_|IsAgentReadyForPrompt|RecoverAgentPromptStream)')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator -run '^Test(LateCancelledShellHistory|LateTerminalToolUpdate|LateSubagentDelivery|StatuslessToolUpdate|SettledToolUpdateBackgroundAccounting|PromptTask_(AfterCancelledShellOutput|InterruptedUncertainRecoveryDoesNotDuplicateOrReplace|StalePromptStream|ReapsPromptDead)|EnsureSessionRunning_CancelledContext)')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp -run '^Test(AsyncTurn(Complete|Finalizer)_|HandleACPUpdate_(FreshUntrackedActiveToolRetainsGenerationAndFinalizer|RetiredToolEvidenceIsBindingScopedAndClearedOnReuse|StatuslessToolUpdateKeepsPromptGeneration|StatuslessMetadataDoesNotReactivateCompletedTool))')
git diff --check
```

Confirm each named regression actually ran. Run bash scripts/lint-go-changed
with the changed Go paths from the list below. Record the exact invocation.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/incremental_shell_projection.go`
- `apps/backend/internal/agent/runtime/lifecycle/incremental_shell_projection_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/streams_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/wakeup_statusless_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming_test.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/prompt_idle_session_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/async_complete_status_test.go`
- `apps/web/e2e/helpers/automatic-restart-recovery.ts`

## Dependencies

None.

## Risks

Do not infer ownership by parsing provider IDs. A fake that starts ready
without replaying historical events can hide the original defect.

## Parallelism

sequential

## Inputs

[Session turn settlement](../../specs/tasks/system-design/session-turn-settlement.md),
ADR 0035, existing projection fixture and prompt recovery controls listed above.

## Results

```json
[{"id":"history","attempt":1,"revision":"dce838035e-dirty","digest":"e70543d82d9542b15f7b535b22f87bf07e162d66ddfbf3a625f3284de5b81d86","observed":"Cancelled shell history with two stored shell IDs replayed repeated running and terminal updates through real durable projection and lifecycle handling. Original rows kept final stdout and complete/error status, the single cancellation notice remained on the cancelled turn, no turn or Running event was added, and replay plus a fresh repository read preserved the same history. Plain tool updates to the same records stayed history-only. Durable tool receipts kept immutable wire submission IDs and byte-identical admitted payloads across replay after turn closure for explicit and derived turn IDs; the reviewer receipt probe replayed without conflict while open and after settlement.","evidence":["~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log"],"sha256":{"~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log":"f434e9a0987b0fc636f5f52365c9cd84173cae4d0d6db7215821070274653a46","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log":"42c89898b4657923b3ecc188cd207b26730cccbba49e15ef1dcab8aa98aea3d6","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"},{"id":"successor","attempt":1,"revision":"dce838035e-dirty","digest":"e70543d82d9542b15f7b535b22f87bf07e162d66ddfbf3a625f3284de5b81d86","observed":"A genuine fresh tool woke the ready execution once. Late cancelled output did not refresh activity, clear the successor active tool, borrow the successor turn or submission, or complete a reused-local-ID replacement. A genuine numbered successor terminal update still cleaned up its own reused ID. Retired adapter shell updates stayed history-only; a fresh untracked active update retained its generation and gen-0 finalizer, while positive retired-call evidence remained scoped to the retiring native binding and cleared on ID reuse. Historical terminal background updates retired only positively matched workloads under one activity lock, preserved same-execution successor registrations, foreground/background ownership, contradictory monitor task identities across replay, and ambiguous plain-shell output across replay, recorded explicit workload observations under the original turn without foreground wake, and retained late subagent context observations (TestLateSubagentDelivery). Settled history retained original turn attribution and did not replace a successor live submission (TestSettledToolUpdateDoesNotReplaceSuccessorLiveSubmission). Reviewer repros TestReviewFreshActive, TestReviewReceiptAcrossSettlement, TestReviewMonitorAfterSettlement, TestReviewSameExecution, TestReviewLatePlainShell, and TestReviewMonitorReplayAfterReuse passed; corrected matching monitor cleanup uses task-1 on both sides.","evidence":["~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator-subagent.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/acp-focused.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/reviewer-repro.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log"],"sha256":{"~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log":"f434e9a0987b0fc636f5f52365c9cd84173cae4d0d6db7215821070274653a46","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log":"42c89898b4657923b3ecc188cd207b26730cccbba49e15ef1dcab8aa98aea3d6","~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator-subagent.log":"326e9f689e009fd4d8001cf33c67bc2ef9cdf9fa6040a2e785b9bf4d1c083aa9","~/.cache/kdev-control/runs/cancelled-command-updates-review/acp-focused.log":"d33c32390a33b2037ad5f40038641fad5da209829558d13c0726d2f9516c34cf","~/.cache/kdev-control/runs/cancelled-command-updates-review/reviewer-repro.log":"122c6e9eb8eec2abaa9afc7468a1fc64429e141f7779920832d96a986dde7019","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"},{"id":"dispatch","attempt":1,"revision":"dce838035e-dirty","digest":"e70543d82d9542b15f7b535b22f87bf07e162d66ddfbf3a625f3284de5b81d86","observed":"After replayed cancelled shell output on an initialized connected execution, one follow-up PromptTask dispatched once to the original execution with zero recovery launches and zero teardown or stop attempts while the execution remained ready and the stream stayed connected.","evidence":["~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log"],"sha256":{"~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log":"42c89898b4657923b3ecc188cd207b26730cccbba49e15ef1dcab8aa98aea3d6","~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log":"f434e9a0987b0fc636f5f52365c9cd84173cae4d0d6db7215821070274653a46","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"},{"id":"uncertain","attempt":1,"revision":"dce838035e-dirty","digest":"e70543d82d9542b15f7b535b22f87bf07e162d66ddfbf3a625f3284de5b81d86","observed":"Deterministic interrupted-recovery control started PromptTask against a disconnected execution with an unresolved InterruptedUnknown prior submission, blocked in bounded recovery, and interrupted the active recovery attempt before settlement: zero dispatches, zero launches, zero teardown/stop attempts, and the prior submission stayed InterruptedUnknown. A restored send used bounded recovery again, became ready, and dispatched exactly once on the original execution without duplicate send or premature replacement. Stale-stream, already-cancelled-context, historical-output, receipt identity and payload stability across settlement, same-execution workload-mismatch, ambiguous plain-shell foreground/background preservation, monitor identity replay preservation, historical subagent-observation, explicit workload-exit, and corrected matching monitor controls also passed.","evidence":["~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/acp-focused.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/reviewer-repro.log","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log"],"sha256":{"~/.cache/kdev-control/runs/cancelled-command-updates-review/orchestrator.log":"42c89898b4657923b3ecc188cd207b26730cccbba49e15ef1dcab8aa98aea3d6","~/.cache/kdev-control/runs/cancelled-command-updates-review/lifecycle.log":"f434e9a0987b0fc636f5f52365c9cd84173cae4d0d6db7215821070274653a46","~/.cache/kdev-control/runs/cancelled-command-updates-review/acp-focused.log":"d33c32390a33b2037ad5f40038641fad5da209829558d13c0726d2f9516c34cf","~/.cache/kdev-control/runs/cancelled-command-updates-review/reviewer-repro.log":"122c6e9eb8eec2abaa9afc7468a1fc64429e141f7779920832d96a986dde7019","~/.cache/kdev-control/runs/cancelled-command-updates-review/lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},"verdict":"pass"}]
```

- Focused commands (from `apps/backend`): lifecycle `go test -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/lifecycle -run '^Test(IncrementalShell|SettledToolUpdateDoesNotReplaceSuccessorLiveSubmission|Wakeup_|IsAgentReadyForPrompt|RecoverAgentPromptStream)'`; orchestrator `go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator -run '^Test(LateCancelledShellHistory|LateTerminalToolUpdate|LateSubagentDelivery|StatuslessToolUpdate|SettledToolUpdateBackgroundAccounting|PromptTask_(AfterCancelledShellOutput|InterruptedUncertainRecoveryDoesNotDuplicateOrReplace|StalePromptStream|ReapsPromptDead)|EnsureSessionRunning_CancelledContext)'`; ACP `go test -trimpath -tags fts5 -count=1 -v ./internal/agentctl/server/adapter/transport/acp -run '^Test(AsyncTurn(Complete|Finalizer)_|HandleACPUpdate_(FreshUntrackedActiveToolRetainsGenerationAndFinalizer|RetiredToolEvidenceIsBindingScopedAndClearedOnReuse|StatuslessToolUpdateKeepsPromptGeneration|StatuslessMetadataDoesNotReactivateCompletedTool))'`. All named regressions ran and passed.
- Exact review reproductions `TestReviewFreshActive`, `TestReviewReceiptAcrossSettlement`, `TestReviewMonitorAfterSettlement`, `TestReviewSameExecution`, `TestReviewLatePlainShell` and `TestReviewMonitorReplayAfterReuse` passed from the reviewer's overlay files; added regressions cover fresh untracked active updates, binding-scoped retired evidence, reused IDs, transport receipt identity and payload stability across turn settlement with explicit and derived turn IDs, successor live-submission protection, corrected matching monitor cleanup using the normalized task ID, contradictory monitor replay identity preservation, matching background cleanup, successor preservation including same-execution mismatched workload identity, ambiguous plain shell output for foreground/background ownership across replay, historical observation, and interrupted uncertain recovery. Historical updates also retain late subagent context observation and explicit workload exits under their resolved origin without waking the foreground.
- Full `./internal/agentctl/server/adapter/transport/acp` package suite passed after the retired-output and binding-scoped tracking fixes.
- E2E restart-recovery fixture hardening closes the initial task page before stopping the session so in-flight workspace requests cannot renew the journal owner during interrupted-prompt seeding. Local managed-runner replay `pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/archive-task-redirect.spec.ts tests/task/claude-background-terminal-exit.spec.ts` passed 3/3; hosted E2E remains the delivery gate.
- Changed-Go lint from repository root: `GOMAXPROCS=4 bash scripts/lint-go-changed <changed Go paths>` passed with `0 issues.`
- `git diff --check`, verification formatting, and documentation validation passed.
- Publication is deferred to the assigned Draft PR step; hosted CI remains pending.
