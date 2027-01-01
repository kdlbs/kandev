---
created: 2026-11-28
status: done
requirements:
  - REQ-PLATFORM-UNDELIVERED-PROMPT-001
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-002
system_design:
  - ../../specs/platform/system-design/undelivered-prompt-recovery.md
  - ../../specs/agents/system-design/session-recovery-guidance.md
  - ../../specs/agents/system-design/harness-session-continuity.md
legacy_specs: []
---

# Fix plan: Continue from history clears its own unknown-prompt fence

Source: [kdlbs/kandev#5565](https://github.com/kdlbs/kandev/issues/5565).

## Defect

After an `agentctl` OOM kill, a session has an open `unknown_prompt_outcome`
block and an open `unresolved_durable_work` block. Kandev tells the operator to
use `continue_from_history`. Every attempt then fails with the same
`session_restore_required` conflict, while it still commits a new harness
generation, records an `uncertain` continuation snapshot, and leaves both blocks
open. The operator can only recover by editing the database. That violates
AC-PLATFORM-UNDELIVERED-PROMPT-001.3 ("supported recovery shall remain
available"), .4 (no duplicate effects from repeated recovery), and .5 (no
database editing).

## Confirmed root cause

1. `RecoverSession` (`apps/backend/internal/orchestrator/session_launch.go`)
   launches the candidate, commits generation N+1, and
   `moveOpenRecoveryBlocksWithGenerationTx` moves the open blocks onto N+1 as the
   admission fence. It then sends the continuation prompt with
   `promptTaskOptions.recoveryAction = "continue_from_history"`.
2. `promptTask` and `prepareLaunchIntent` skip the recovery-block check when a
   recovery action is set. `prepareAgentDeliverySubmission`
   (`agent_delivery_submission.go:214`) calls `checkUnknownPromptAdmission`
   unconditionally, though. That guard was added by #5322 on 2026-11-15. It finds the moved
   `unknown_prompt_outcome` block and returns `sessionRecoveryRequiredError`.
   `restoreRequiredRecoveryResponse` maps this to the
   "requires explicit history continuation" conflict.
3. The prompt failure settles the snapshot as `uncertain` and returns before
   `resolveSessionRecoveryBlock`. The committed generation remains, so each retry
   adds one generation and one native session.
4. Even with the prompt admitted, `resolveSessionRecoveryBlock` resolves only the
   first open block (`GetOpenSessionRecoveryBlock ... LIMIT 1`). The remaining
   `unresolved_durable_work` block keeps the session blocked.

Reproduction: a temporary test extending `TestBlockedPromptAdmission` with a second
preparation carrying `recoveryAction: continue_from_history` failed with
`session recovery required: unknown_prompt_outcome`. With a temporary
`options.recoveryAction == ""` guard around the check, the test passed, and
`TestBlockedPromptAdmission` and
`TestRecoverSession_ContextContinuationCommitsBeforePromptAdmission` still
passed. The guard was then reverted.

## Classification

Implementation violates active acceptance criteria (class 1). No requirement
change. The platform system design now states the continuation exemption and
the resolution of all supported blocks (`Admission and presentation`).

## Excluded hypotheses and scope

- `DecideRestore`/`allowsContextContinuation` handles only lifecycle native
  restore failures. The `agent_delivery` reasons are orchestrator-owned, and the
  continuation path does not consult that policy for them. No change.
- The native-resume `incident_blocks` generation mismatch is not reached once
  continuation succeeds. A Resume redesign across generations is out of scope.
- The interrupted submission stays `interrupted_unknown`. It is not cancelled
  or resent, as AC-PLATFORM-UNDELIVERED-PROMPT-001.4 and
  `resolvedContextContinuationNoticeQuery` require.
- The issue's additional observations are separate defects and are not part of
  this fix: missing `complete` event, `agentctl` RSS growth, clarification-inbox
  latency, and retention deadlines.

## Work orders

One work order covers continuation admission, recovery-block resolution, and
parked Send Now claim handling. No delegation is authorized.

- [x] [Task 01: Let continue from history clear its blocks](task-01-unblock-continuation.md)

## Verification

From `apps/backend`:

```bash
go test -trimpath -race ./internal/orchestrator -run 'TestBlockedPromptAdmission|TestContinuationResolvesSupportedRecoveryBlocks|TestContinuationResolvesOnlyCapturedRecoveryBlocks|TestSessionRecoveryKeepsUnsupportedSendNowClaimParked|TestRecoverSession_Context|TestSessionRecovery|TestUndeliveredPrompt' -count=1
```

From the repository root:

```bash
bash scripts/lint-go-changed <changed Go files>
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Risks

- A recovery-tagged prompt bypassing the guard is safe only because
  `RecoverSession` is the sole caller that sets `promptTaskOptions.recoveryAction`.
  The guard checks for the exact continuation action, not just any recovery action.
- Resolving several blocks is not atomic across blocks. A partial failure
  returns an error and leaves the remaining blocks open. A retry resolves the
  rest without creating another generation, because no prompt is blocked.
