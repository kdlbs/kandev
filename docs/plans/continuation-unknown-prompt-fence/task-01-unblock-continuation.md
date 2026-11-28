---
id: "01-unblock-continuation"
title: "Let continue from history clear its blocks"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-UNDELIVERED-PROMPT-001
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-UNDELIVERED-PROMPT-001.3
  - AC-PLATFORM-UNDELIVERED-PROMPT-001.4
  - AC-PLATFORM-UNDELIVERED-PROMPT-001.5
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.2
system_design:
  - ../../specs/platform/system-design/undelivered-prompt-recovery.md
  - ../../specs/agents/system-design/harness-session-continuity.md
---

# Task 01: Let continue from history clear its blocks

## Summary and scope

Changes stay within `apps/backend/internal/orchestrator`, plus this work order.

1. `agent_delivery_submission.go`, `prepareAgentDeliverySubmission`: run
   `checkUnknownPromptAdmission` only when
   `options.recoveryAction != sessionRecoveryActionContinueFromHistory`.
2. `session_launch.go`, `resolveSessionRecoveryBlock`: list open recovery blocks
   once and resolve each supported reason in list order, skipping unsupported
   reasons. For a sent continuation, capture that list before prompt admission
   so a later delivery callback remains fenced.
3. `queue_send_now_claim.go`: keep pending Send Now claims parked while an open
   block unsupported by history continuation remains for the current generation.
   Resume and other actions keep the single-block resolution path.

## Out of scope

Native Resume across generations, the lifecycle restore policy, and the
interrupted submission, which stays `interrupted_unknown`.

## Acceptance

- A continuation prompt is admitted while an `unknown_prompt_outcome` block is
  open. A user prompt is still refused.
- The continuation resolves open `unknown_prompt_outcome` and
  `unresolved_durable_work` blocks that existed before prompt admission. A block
  created during prompt delivery, or with an unsupported reason, stays open.
- A mixed set of supported and unsupported blocks cannot release a pending Send
  Now claim while an unsupported block remains open.

## Regression tests (write first, both fail on main)

- Extend `TestBlockedPromptAdmission` in `undelivered_prompt_test.go`. After the
  existing refusal assertions, prepare `"continuation"` with
  `recoveryAction: sessionRecoveryActionContinueFromHistory`. Assert no error
  and an unchanged block.
- Add `TestContinuationResolvesSupportedRecoveryBlocks` in
  `continuation_recovery_blocks_test.go`. Seed an earliest `builtin_mcp_binding`
  block followed by `unknown_prompt_outcome` and `unresolved_durable_work`; assert
  explicit expected states for all three.
- Add `TestContinuationResolvesOnlyCapturedRecoveryBlocks` to prove a block
  created after the snapshot stays open.
- Extend `TestSessionRecoveryKeepsUnsupportedSendNowClaimParked` with a supported
  block that resolves alongside the unsupported Send Now block.

## Verification

From `apps/backend`:

```bash
go test -trimpath -race ./internal/orchestrator -run 'TestBlockedPromptAdmission|TestContinuationResolvesSupportedRecoveryBlocks|TestContinuationResolvesOnlyCapturedRecoveryBlocks|TestSessionRecoveryKeepsUnsupportedSendNowClaimParked|TestUndeliveredPrompt|TestRecoverSession_Context|TestSessionRecovery' -count=1
```

From the repository root:
`bash scripts/lint-go-changed <changed Go files>`.

## Files likely touched

- `apps/backend/internal/orchestrator/agent_delivery_submission.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/queue_send_now_claim.go`
- `apps/backend/internal/orchestrator/undelivered_prompt_test.go`
- `apps/backend/internal/orchestrator/continuation_recovery_blocks_test.go`
- `apps/backend/internal/orchestrator/queue_send_now_recovery_test.go`

## Results

Implemented the exact `continue_from_history` admission exemption while keeping
ordinary prompt admission blocked. The manual continuation captures open blocks
for its committed generation before prompt admission, then resolves only that
snapshot in list order. Unsupported reasons and blocks created during delivery
remain open. Recovery finishing runs only when at least one captured block was
resolved. The original interrupted submission remains `interrupted_unknown`.

The regression fixture places `builtin_mcp_binding` before the supported blocks
and asserts each expected state independently. The snapshot test covers a block
created during delivery. The mixed-block Send Now test confirms that an open
`unknown_send_now_outcome` keeps its claim parked even when continuation resolves
another block. The recovery-path fixtures provide their SQLite repositories so
the claim guard can confirm there are no open unsupported blocks before it
releases an unrecoverable claim. The startup fallback test leaves its
repository unset so it continues to exercise the no-recovery-store path.

Verification passed:

- The mixed-block Send Now regression failed before the claim guard and passed after it.
- The focused race selection passed with `TestSendNowRecoveryUnrecoverableClaimMarksNotDelivered` included.
- `go test -trimpath -race ./internal/orchestrator -run 'TestBlockedPromptAdmission|TestContinuationResolvesSupportedRecoveryBlocks|TestContinuationResolvesOnlyCapturedRecoveryBlocks|TestSessionRecoveryKeepsUnsupportedSendNowClaimParked|TestUndeliveredPrompt|TestRecoverSession_Context|TestSessionRecovery' -count=1`
- `go build -trimpath ./...`
- `GOMAXPROCS=4 GOMEMLIMIT=4GiB bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_delivery_submission.go apps/backend/internal/orchestrator/session_launch.go apps/backend/internal/orchestrator/undelivered_prompt_test.go apps/backend/internal/orchestrator/continuation_recovery_blocks_test.go apps/backend/internal/orchestrator/queue_send_now_claim.go apps/backend/internal/orchestrator/queue_send_now_recovery_test.go apps/backend/internal/orchestrator/queue_send_now_unrecoverable_test.go apps/backend/internal/orchestrator/e2e_send_now_not_delivered_fixture_test.go`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check`
