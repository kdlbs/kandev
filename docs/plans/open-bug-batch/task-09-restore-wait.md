---
id: "09-restore-wait"
specification_version: 1
title: "Wait for the restart restore before claiming an answer"
status: done
wave: 9
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001
acceptance_criteria:
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6
  - AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.7
system_design:
  - ../../specs/tasks/system-design/clarification-response-reliability.md
---





# Task 09: Wait for the restart restore before claiming an answer

## Summary

An affirmative answer without a live waiter waits up to 20 seconds for the
session's restart restore before it claims the question. Today the answer fails with
HTTP 500 during that restore. If the session is still
not ready, the endpoint returns a typed 503 and the question stays pending.

## In scope

- Write the failing resolver and orchestrator regressions first.
- Add the wait method, its two sentinel errors and the 503 codes.
- Keep the pre-claim budget at five seconds of work, excluding the wait.
- Extend the connection write deadline for the respond endpoint.
- Log the `restore_wait` phase.

## Out of scope

- Web changes.
- Changes to the recovery block, the restore worker or its limits.
- MCP and plugin error mapping.

## Acceptance

1. An answer submitted during the restore is claimed only after the block closes,
   and the agent gets one prompt.
2. An unfinished or failed restore returns its own 503 code without a claim.
3. Rejections, live waiters and sessions without a block do not wait.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/clarification/answer_attachments_test.go",
    "apps/backend/internal/clarification/canceller_test.go",
    "apps/backend/internal/clarification/handlers.go",
    "apps/backend/internal/clarification/handlers_conflict_test.go",
    "apps/backend/internal/clarification/metrics.go",
    "apps/backend/internal/clarification/resolver.go",
    "apps/backend/internal/clarification/resolver_restore_wait_test.go",
    "apps/backend/internal/mcp/handlers/handlers_ask_retry_test.go",
    "apps/backend/internal/mcp/handlers/question_handlers_test.go",
    "apps/backend/internal/orchestrator/clarification_restore_wait.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/orchestrator/restart_recovery_clarification_test.go",
    "apps/backend/internal/orchestrator/restart_restore_focus.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/service.go",
    "docs/decisions/2027-01-01-clarification-restore-wait.md",
    "docs/plans/inbox-triage/plan.md",
    "docs/plans/runtime-control-rollout/task-01-inbox.md"
  ],
  "scenarios": [
    {
      "id": "wait-before-claim",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Resolver with a detached question and a resumer whose wait is held by a channel.",
      "action": "Submit an answer and a concurrent duplicate, check both are unresolved, then release the wait.",
      "expected": "No claim and no answered result while waiting. Afterwards one claim and one resume call.",
      "check": "go test TestResolverWaitsForRestoreBeforeClaim in internal/clarification. It must fail before the fix.",
      "surfaces": []
    },
    {
      "id": "join-restore",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "setup": "The restart clarification fixture with a mocked restore launch that is held open.",
      "action": "Wait for the detached resume, complete the restore, then resume with the answer.",
      "expected": "One launch is shared with the restore worker, the block closes, the wait returns and one prompt is accepted.",
      "check": "go test TestWaitForDetachedResumeJoinsRestartRestore in internal/orchestrator.",
      "surfaces": []
    },
    {
      "id": "not-ready",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.7"
      ],
      "setup": "A wait that expires, a restore that fails, and a blocked session that the queue cannot restore.",
      "action": "Submit an answer in each case. Then make the session ready and submit it again.",
      "expected": "503 session_resuming for the first case and session_recovery_required for the others. The bundle stays pending with no claim or prompt. The retry is delivered once.",
      "check": "go test TestResolverRestoreNotReadyLeavesBundlePending, TestWriteResolutionResultRestoreCodes and TestWaitForDetachedResumeReportsRecoveryRequired.",
      "surfaces": []
    },
    {
      "id": "no-wait",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "setup": "A rejection, a question with a live waiter, and a session without a recovery block.",
      "action": "Resolve each one.",
      "expected": "The first two never call the wait. The last returns from it at once and submits no restore job.",
      "check": "go test TestResolverSkipsRestoreWait and TestWaitForDetachedResumeWithoutBlock.",
      "surfaces": []
    },
    {
      "id": "same-readiness",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "An open block that prompt admission closes through loaded native evidence, and a readiness lookup that fails.",
      "action": "Wait for the detached resume in each case.",
      "expected": "The first wait succeeds. The second returns the lookup error, not the recovery-required result.",
      "check": "go test TestWaitForDetachedResumeUsesPromptAdmission and TestWaitForDetachedResumeKeepsLookupErrors.",
      "surfaces": []
    },
    {
      "id": "write-deadline",
      "owner": "09-restore-wait",
      "ac": [
        "AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6"
      ],
      "setup": "A real HTTP test server with a write timeout shorter than the held wait.",
      "action": "Submit an answer and release the wait after the server write timeout.",
      "expected": "The client receives the 200 response body.",
      "check": "go test TestRespondOutlivesServerWriteTimeout in internal/clarification.",
      "surfaces": []
    }
  ]
}
```

## Verification

The most consequential failure is an answer reported as delivered while nothing
was sent. `wait-before-claim` exposes it with the concurrent duplicate.

```bash
set -e
unset KANDEV_TASK_ARTIFACTS_DIR $(env | sed -n 's/^\(KANDEV_FEATURES_[A-Z0-9_]*\)=.*/\1/p')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/clarification)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run 'TestWaitForDetachedResume|TestRestartSynthesized|TestSilentRestore' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Question|Ask|Clarification' ./internal/mcp/handlers)
git diff --check
```

CI owns the full backend suite and lint.

## Files likely touched

- `apps/backend/internal/clarification/resolver.go`, `handlers.go`
- `apps/backend/internal/clarification/resolver_restore_wait_test.go` (new), `handlers_conflict_test.go`
- `apps/backend/internal/orchestrator/clarification_restore_wait.go` (new), tested in `restart_recovery_clarification_test.go`
- Test stubs of `DetachedClarificationResumer` in `clarification` and `mcp/handlers`

## Dependencies

None.

## Risks

- Waiting after the claim loses answers when the restore fails. Keep the wait
  before the claim.
- The interface change breaks every test stub until each one has the method.
- The wait must end when the caller disconnects, without cancelling the restore.

## Parallelism

Independent of orders 01 to 08. Order 10 needs its codes. Run Go test builds one at a time on a memory-limited host.

## Inputs

- [Restart restore wait](../../specs/tasks/system-design/clarification-response-reliability.md#restart-restore-wait)
  and [Bounded response flow](../../specs/tasks/system-design/clarification-response-reliability.md#bounded-response-flow).
- `clarification/resolver.go`: `resolveBundle` is the call site, before
  `claimAndDeliver`. `clarificationPreClaimContext` owns the five-second budget.
- `clarification/store.go`: `GetRequest` reports a live waiter.
- `clarification/handlers.go`: `DetachedClarificationResumer`, `httpRespond`,
  `writeResolutionResult`.
- `orchestrator/restart_restore_focus.go`: `prioritizeRestartRestore` and
  `focusedRestartCandidate`. A nil candidate also covers sessions that are
  blocked but cannot be restored, so read the open block separately.
- `orchestrator/restart_restore_queue.go`: `submit` returns the existing job, and
  `done` closes when it ends.
- `orchestrator/restart_recovery_clarification_test.go`:
  `newRestartSynthesizedClarificationFixture` and
  `TestRestartSynthesizedBlockRunsSilentRestoreLaunchWithoutPrompt` show the
  mocked restore. `TestRestartSynthesizedBlockRestoresPendingClarificationWithoutPromptReplay`
  must pass unchanged.
- `clarification/resolver_preclaim_test.go`: pattern for channel-held phases.
- `task/handlers/task_http_handlers.go`: `archiveResponseWriteGrace`, the write
  deadline pattern.

## Results

```json
[
  {
    "id": "wait-before-claim",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "A held restore wait left the answer unclaimed; after readiness, one claimant resumed the session.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "join-restore",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "The answer joined the in-flight restart restore, and one prompt was accepted after the shared launch completed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "not-ready",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "Timeout and failed recovery returned the specified 503 codes with the answer pending; retry delivered once after readiness.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "no-wait",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "Rejections and live waiters skipped the restore wait; an unblocked session returned immediately without a restore job.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "same-readiness",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "Prompt-admission readiness closed the wait successfully, while a readiness lookup error remained the original error.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "write-deadline",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "15db66819973e80461542a9040362176162cbb57b386296807df43025e8b633f",
    "observed": "The held answer request returned its 200 body after the test server write timeout elapsed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass"
  },
  {
    "id": "wait-before-claim",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "A held restore wait left the answer unclaimed; after readiness, one claimant resumed the session.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "join-restore",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "The answer joined the in-flight restart restore, and one prompt was accepted after the shared launch completed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "not-ready",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "Timeout and failed recovery returned the specified 503 codes with the answer pending; retry delivered once after readiness.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "no-wait",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "Rejections and live waiters skipped the restore wait; an unblocked session returned immediately without a restore job.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "same-readiness",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "Prompt-admission readiness closed the wait successfully, while a readiness lookup error remained the original error.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "write-deadline",
    "attempt": 2,
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "2b74331994d64c47683e4c04103e9d00db99aabc46c26deb6cf61421982778a7",
    "observed": "The held answer request returned its 200 body after the test server write timeout elapsed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-restore-wait.log": "c0f5ccb7d2b6b48c4749e178f9b4b931c7072cca23ff82f7c7785ac7fb1c15da"
    },
    "verdict": "pass",
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order."
  },
  {
    "id": "wait-before-claim",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The complete clarification package passed under the race detector; the detached answer remains unclaimed until readiness, then resumes once.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "join-restore",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The orchestrator restore-wait and silent-restore regressions passed under the race detector, including joining an in-flight restore.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "not-ready",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Failed restore and unavailable-route cases remained recovery-required; caller deadline remained session-resuming and did not cancel the owner job.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "no-wait",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Rejections, live waiters and unblocked sessions kept their existing no-wait behavior; the full clarification package passed under the race detector.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "same-readiness",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Loaded native evidence made the wait succeed like prompt admission; a canceled readiness lookup preserved context.Canceled.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "write-deadline",
    "attempt": 3,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The full clarification package passed under the race detector, including the response surviving the server write deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "wait-before-claim",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The complete clarification package passed under the race detector; the detached answer remains unclaimed until readiness, then resumes once.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "join-restore",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The orchestrator restore-wait and silent-restore regressions passed under the race detector, including joining an in-flight restore.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "not-ready",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Failed restore and unavailable-route cases remained recovery-required; caller deadline remained session-resuming and did not cancel the owner job.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "no-wait",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Rejections, live waiters and unblocked sessions kept their existing no-wait behavior; the full clarification package passed under the race detector.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "same-readiness",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "Loaded native evidence made the wait succeed like prompt admission; a canceled readiness lookup preserved context.Canceled.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "write-deadline",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the listed corrections present.",
    "digest": "6fb916493f63e9bdf3e24140f14d8898497a8a65216deba42c9235ea6b3eaea9",
    "observed": "The full clarification package passed under the race detector, including the response surviving the server write deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-09-final-2027-01-02.log": "e148bd05122bd0b2695ab68a13d01360297442c5c0af23454901dc97879e6f1e"
    },
    "verdict": "pass",
    "resolution": "The previous receipt was stale after the wait readiness path changed. The new tests failed against the prior source via overlay, then the clarification, orchestrator and MCP focused checks passed on the corrected source."
  },
  {
    "id": "wait-before-claim",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "The answer stayed unclaimed until readiness, then resumed once, under the race detector.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "join-restore",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "The restore-wait and silent-restore regressions passed under the race detector, including joining a restore in progress.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "not-ready",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "Failed restore stayed recovery-required and the caller deadline stayed session-resuming without canceling the owner job.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "no-wait",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "Rejections, live waiters and unblocked sessions kept their no-wait behavior.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "same-readiness",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "The wait and prompt admission agreed on readiness, and a canceled lookup preserved context.Canceled.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "write-deadline",
    "attempt": 5,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "b423bec011aad1249c0299ffa73de5ecac065293c95b9c1360074ddf0a750192",
    "observed": "The response survived the server write deadline.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-task-09.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-task-09.log": "d0824ffab4822811afbd3841cf704018a5ee0ed78f29a0589dd1b33acf3fa2b1"
    },
    "verdict": "pass",
    "resolution": "The linked design gained text about the retained form only. The race-enabled checks were rerun on unchanged Go code."
  },
  {
    "id": "wait-before-claim",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestResolverWaitsForRestoreBeforeClaim in internal/clarification. It must fail before the fix.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "Resolver waits before claiming a detached question; concurrent answers remain unresolved until restore completion, then one delivery is accepted.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "join-restore",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestWaitForDetachedResumeJoinsRestartRestore in internal/orchestrator.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "Detached resume joined the in-flight restart restore and delivered one prompt.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "not-ready",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestResolverRestoreNotReadyLeavesBundlePending, TestWriteResolutionResultRestoreCodes and TestWaitForDetachedResumeReportsRecoveryRequired.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "Restore failure/not-ready paths return the recovery-required result without claiming the bundle; caller wait timeout leaves the shared restore job running.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "no-wait",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestResolverSkipsRestoreWait and TestWaitForDetachedResumeWithoutBlock.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "Rejection, a live waiter and a session without a recovery block skip unnecessary restore waits.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "same-readiness",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestWaitForDetachedResumeUsesPromptAdmission and TestWaitForDetachedResumeKeepsLookupErrors.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "Detached-answer wait uses prompt admission readiness; loaded-native evidence closes the block and lookup errors are returned unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "write-deadline",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "go test TestRespondOutlivesServerWriteTimeout in internal/clarification.",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "9aeebbd6e5a2afc9c53460e5a20ee65d4762d61332ccd98f36fdd9b9f39284ef",
    "observed": "The HTTP response outlives the write timeout test passed. TestResolverAcceptedResumeFailureRemainsTerminal proves retry returns the established outcome without a second delivery.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  }
]
```
