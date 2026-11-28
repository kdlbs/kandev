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
---

# Task 01: Let continue from history clear its blocks

## Summary and scope

Two small edits in `apps/backend/internal/orchestrator`. No new types or files
except the test.

1. `agent_delivery_submission.go`, `prepareAgentDeliverySubmission`: run
   `checkUnknownPromptAdmission` only when
   `options.recoveryAction != sessionRecoveryActionContinueFromHistory`.
2. `session_launch.go`, `resolveSessionRecoveryBlock`: for
   `continue_from_history`, keep resolving with the existing
   `GetOpenSessionRecoveryBlock` and `ResolveSessionRecoveryBlock` calls. Stop
   when no block is left or the next block's reason fails
   `supportsHistoryContinuationReason`. Then call `finishSessionRecovery` once.
   Resume and other actions keep the single-block path.

## Out of scope

Native Resume across generations, the lifecycle restore policy, and the
interrupted submission, which stays `interrupted_unknown`.

## Acceptance

- A continuation prompt is admitted while an `unknown_prompt_outcome` block is
  open. A user prompt is still refused.
- The continuation resolves open `unknown_prompt_outcome` and
  `unresolved_durable_work` blocks. A block with an unsupported reason stays open.

## Regression tests (write first, both fail on main)

- Extend `TestBlockedPromptAdmission` in `undelivered_prompt_test.go`. After the
  existing refusal assertions, prepare `"continuation"` with
  `recoveryAction: sessionRecoveryActionContinueFromHistory`. Assert no error
  and an unchanged block.
- Add `TestContinuationResolvesSupportedRecoveryBlocks` in a new
  `continuation_recovery_blocks_test.go`. Seed open `unknown_prompt_outcome`,
  `unresolved_durable_work`, and `builtin_mcp_binding` blocks, then call
  `resolveSessionRecoveryBlock` with the continuation action. Assert that the
  first two are resolved and the third is open.

## Verification

From `apps/backend`:

```bash
go test -trimpath -race ./internal/orchestrator -run 'TestBlockedPromptAdmission|TestContinuationResolvesSupportedRecoveryBlocks|TestUndeliveredPrompt|TestRecoverSession_Context|TestSessionRecovery' -count=1
```

From the repository root:
`bash scripts/lint-go-changed <changed Go files>`.

## Files likely touched

- `apps/backend/internal/orchestrator/agent_delivery_submission.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/undelivered_prompt_test.go`
- `apps/backend/internal/orchestrator/continuation_recovery_blocks_test.go` (new)

## Results

Implemented the exact `continue_from_history` admission exemption while keeping
ordinary prompt admission blocked. History continuation loads open blocks once,
resolves every supported reason in list order, and leaves unsupported reasons
open. Recovery finishing runs only when at least one block was resolved. The
original interrupted submission remains `interrupted_unknown`.

The regression fixture places `builtin_mcp_binding` before the supported blocks.
The Send Now recovery test confirms that an unsupported `unknown_send_now_outcome`
block keeps its claim parked when continuation resolves no block.

Verification passed:

- The new regression tests failed before the implementation and passed after it.
- `go test -trimpath -race ./internal/orchestrator -run 'TestBlockedPromptAdmission|TestContinuationResolvesSupportedRecoveryBlocks|TestUndeliveredPrompt|TestRecoverSession_Context|TestSessionRecovery' -count=1`
- `go build -trimpath ./...`
- `bash scripts/lint-go-changed apps/backend/internal/orchestrator/agent_delivery_submission.go apps/backend/internal/orchestrator/session_launch.go apps/backend/internal/orchestrator/undelivered_prompt_test.go apps/backend/internal/orchestrator/continuation_recovery_blocks_test.go apps/backend/internal/orchestrator/queue_send_now_recovery_test.go`
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check`
