---
id: "02-auto-resume"
specification_version: 1
title: "Resume after space returns"
status: in_progress
wave: 2
depends_on: ["01-stop-cause"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005
  - REQ-PLATFORM-NOTIFICATIONS-001
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.3
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.4
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.5
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.6
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.7
  - AC-PLATFORM-NOTIFICATIONS-001.19
  - AC-PLATFORM-NOTIFICATIONS-001.20
system_design:
  - ../../specs/platform/system-design/delivery-storage-auto-resume.md
  - ../../specs/platform/system-design/resumable-turn-notifications.md
---

# Task 02: Resume after space returns

## Summary

Store a pending resume for a low-disk stop and send one message after storage stays healthy for 60 seconds. Alert only when automatic recovery stops and the session waits for manual action.

## In scope

- Durable pending record, recovery timer, eligibility checks, message, limit, and restart loading.
- An E2E-only capacity override, unavailable in production profiles.
- Public guidance for automatic resume.

## Out of scope

- New UI, settings, cleanup, and runtime launch.

## Acceptance

- Sustained recovery sends one visible message in the same conversation without advancing the workflow.
- User actions win every race, and uncertain sends are not repeated.
- The three-resume limit and pending state survive restart.
- A stopped automatic recovery that leaves the session waiting for manual action emits one turn-failure alert; a pending automatic resume stays silent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6126.json",
    "apps/backend/internal/agentctl/journal/pressure.go",
    "apps/backend/internal/agentctl/server/process/delivery_pressure.go",
    "apps/backend/internal/agentctl/server/process/delivery_pressure_cause_test.go",
    "apps/backend/internal/agentctl/server/process/e2e_disk_capacity.go",
    "apps/backend/internal/agentctl/server/process/e2e_disk_capacity_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/offline_budget.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/low_disk_resume.go",
    "apps/backend/internal/orchestrator/low_disk_resume_dispatch_test.go",
    "apps/backend/internal/orchestrator/low_disk_resume_settlement.go",
    "apps/backend/internal/orchestrator/low_disk_resume_timer.go",
    "apps/backend/internal/orchestrator/low_disk_resume_test.go",
    "apps/backend/internal/orchestrator/low_disk_resume_qa_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_submission.go",
    "apps/backend/internal/orchestrator/cancel_idle_target_test.go",
    "apps/backend/internal/orchestrator/cancel_turn_test.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go",
    "apps/backend/internal/orchestrator/external_user_follow_up.go",
    "apps/backend/internal/orchestrator/external_user_follow_up_test.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers.go",
    "apps/backend/internal/orchestrator/handlers/queue_handlers_admission_test.go",
    "apps/backend/internal/orchestrator/runtime_recovery_events.go",
    "apps/backend/internal/orchestrator/resume_attempt_interruption_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/turn_failure_notification_test.go",
    "apps/backend/internal/task/models/low_disk_resume.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/metadata_initial_prompt_submission_cas_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/web/e2e/tests/session/low-disk-auto-resume.spec.ts",
    "docs/public/sessions-and-review.md",
    "docs/specs/platform/requirements/delivery-storage-diagnostics.md",
    "docs/specs/platform/requirements/notifications.md",
    "docs/specs/platform/system-design/delivery-storage-auto-resume.md",
    "docs/specs/platform/system-design/resumable-turn-notifications.md"
  ],
  "scenarios": [
    {
      "id": "resume-once",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2",
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.3"
      ],
      "owner": "02-auto-resume",
      "setup": "waiting record and fake clock",
      "action": "report 60 healthy seconds with duplicate events",
      "expected": "one message, same conversation",
      "check": "TestLowDiskResumeWaitsForHealthyWindow|TestLowDiskResumeSendsOneMessage|TestLowDiskResumeRetriesUntilObservationFresh|TestLowDiskResumeDispatchRecoversFailedPromptStream|TestLowDiskResumeStorageChangeAfterSendingCASKeepsQueueLinked",
      "surfaces": []
    },
    {
      "id": "no-advance",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1"
      ],
      "owner": "02-auto-resume",
      "setup": "workflow step with completion transition",
      "action": "settle a low-disk stop in both event orders",
      "expected": "step unchanged",
      "check": "TestLowDiskResumeSkipsWorkflowCompletion|TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers|TestLowDiskCandidateMissingTurnIDSettlesUsingResolvedTurn|TestLowDiskCandidateStillSettlesWhenFailureHandlerDeclines|TestLowDiskFailureFromRotatedExecutionCannotAdoptSuccessorTurn",
      "surfaces": []
    },
    {
      "id": "user-wins",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.4"
      ],
      "owner": "02-auto-resume",
      "setup": "waiting record",
      "action": "race the timer with user message, Stop, question, and step change",
      "expected": "no automatic message",
      "check": "TestLowDiskResumeYieldsToUser|TestLowDiskResumeClearsOnAcceptedUserQueueAdmission|TestLowDiskResumePromptAdmissionClearWaitsForAcceptance|TestLowDiskResumeClearAfterSessionMetadataRewrite|TestLowDiskStorageStopDrainsQueuedUserMessage|TestLowDiskManualActionAlertStaysSilentForQueuedUser|TestLowDiskRetainedTurnFailureDirectPromptWinsBeforeQueueDrain|TestLowDiskStorageStopTurnCloseFailureLeavesManualRecoveryNotice|TestLowDiskRetainedPersistenceFailureNoticeAllowsPrompt|TestLowDiskStorageStopSupersededByStopDoesNotRecordFailureNotice|TestLowDiskResumeSurvivesRefusedSessionDelete|TestLowDiskResumeYieldsToStop|TestOpenCodeStopResume|TestExplicitCancellationOnIdleTargetIsNoop|TestIdleExplicitCancellationAcknowledgesRetainedPromptFailure|TestExternalUserFollowUpClearsLowDiskResume|TestLowDiskResumeYieldsToPendingClarification|TestLowDiskResumeClearsWhenWorkflowStepChanges|TestLowDiskResumeReceiptReplayDoesNotClearRecord|TestLowDiskResumeQueuedMessageRequiresCurrentRecord|TestLowDiskResumeLifecycleRetryUpdatesQueueIdentity|TestLowDiskContinuationDoesNotHoldAdmissionLockDuringProviderAdmission|TestLowDiskContinuationOnTurnStartTransitionDoesNotDeadlock|TestLowDiskResumeClaimRevocationSurvivesPromptClaimRollback|TestLowDiskResumeClearedRecordRevokesUnlinkedQueueRow|TestLowDiskResumeQueueIdentityCASFailureRemovesQueuedEntry|TestRemoveSessionMetadataKeyIfJSONValueSupportsStrings|TestCaptureInterruptedMarkerWithUnrelatedTaskMetadata",
      "surfaces": []
    },
    {
      "id": "limit",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2",
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.5",
        "AC-PLATFORM-NOTIFICATIONS-001.19",
        "AC-PLATFORM-NOTIFICATIONS-001.20"
      ],
      "owner": "02-auto-resume",
      "setup": "resume count at the three-resume limit",
      "action": "attempt another automatic continuation",
      "expected": "no fourth message",
      "check": "TestLowDiskResumeLimit|TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers|TestLowDiskStorageStopTurnCloseFailureLeavesManualRecoveryNotice",
      "surfaces": []
    },
    {
      "id": "queue-refusal",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2"
      ],
      "owner": "02-auto-resume",
      "setup": "queue at its admission limit with a pending low-disk record",
      "action": "attempt automatic continuation",
      "expected": "the waiting record and prior resume count are restored without a continuation row",
      "check": "TestLowDiskResumeQueueRefusalRestoresWaitingRecord",
      "surfaces": []
    },
    {
      "id": "restart",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.6"
      ],
      "owner": "02-auto-resume",
      "setup": "persisted waiting and sending records",
      "action": "restart the service",
      "expected": "waiting resumes after runtime recovery; sending does not",
      "check": "TestLowDiskResumeRestart",
      "surfaces": []
    },
    {
      "id": "eligibility",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.7"
      ],
      "owner": "02-auto-resume",
      "setup": "excluded session kinds and missing cause",
      "action": "report recovery",
      "expected": "existing behavior",
      "check": "TestLowDiskResumeEligibility|TestLowDiskStorageStopExcludesOtherSessionKinds|TestLowDiskResumeAcceptsWritableCapacityWarning",
      "surfaces": []
    },
    {
      "id": "journey",
      "ac": [
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1",
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.2",
        "AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.3"
      ],
      "owner": "02-auto-resume",
      "setup": "mock agent with injected low capacity",
      "action": "restore capacity and wait",
      "expected": "agent continues and message is visible after reload",
      "check": "managed Playwright chromium",
      "surfaces": [
        "desktop"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Use injected readings and never fill a real disk.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure|TestE2EDiskCapacityReader' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite -run 'TestRemoveSessionMetadataKeyIfJSONValue(IgnoresObjectSerializationOrder|SupportsStrings)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'Test(LowDisk|CancelAgent|ExplicitCancellation|IdleExplicitCancellation|OpenCodeStopResume|RetainedFailedDelivery|ExternalUserFollowUp|CaptureInterruptedMarkerWithUnrelatedTaskMetadata)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/orchestrator/handlers -run 'TestWsQueueMessage(ReplaysOrdinaryAdmissionWithoutDuplicatingContent|ReportsReplayAsNotAcceptedToUserAdmission)' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run tests/session/low-disk-auto-resume.spec.ts --project=chromium)
git diff --check
```

## Current validation status

Local formatting and documentation checks pass: `gofmt -l` reports no changed Go files,
`git diff --check` is clean, and the scenario manifest parses as JSON. Go builds, tests,
and Playwright remain pending on PR CI because this VM has 8 GB of memory.

## Files likely touched

- `.changelog/pr-6126.json`
- `apps/backend/internal/agentctl/journal/pressure.go`
- `apps/backend/internal/agentctl/server/process/delivery_pressure.go`
- `apps/backend/internal/agentctl/server/process/delivery_pressure_cause_test.go`
- `apps/backend/internal/agentctl/server/process/e2e_disk_capacity.go`
- `apps/backend/internal/agentctl/server/process/e2e_disk_capacity_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/offline_budget.go`
- `apps/backend/internal/orchestrator/agent_delivery_submission.go`
- `apps/backend/internal/orchestrator/cancel_idle_target_test.go`
- `apps/backend/internal/orchestrator/cancel_turn_test.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/external_user_follow_up.go`
- `apps/backend/internal/orchestrator/external_user_follow_up_test.go`
- `apps/backend/internal/orchestrator/handlers/queue_handlers.go`
- `apps/backend/internal/orchestrator/handlers/queue_handlers_admission_test.go`
- `apps/backend/internal/orchestrator/low_disk_resume.go`
- `apps/backend/internal/orchestrator/low_disk_resume_dispatch_test.go`
- `apps/backend/internal/orchestrator/low_disk_resume_settlement.go`
- `apps/backend/internal/orchestrator/low_disk_resume_timer.go`
- `apps/backend/internal/orchestrator/low_disk_resume_test.go`
- `apps/backend/internal/orchestrator/runtime_recovery_events.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/task/models/low_disk_resume.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/repository/sqlite/metadata_initial_prompt_submission_cas_test.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/web/e2e/tests/session/low-disk-auto-resume.spec.ts`
- `docs/public/sessions-and-review.md`
- `docs/specs/platform/requirements/delivery-storage-diagnostics.md`
- `docs/specs/platform/system-design/delivery-storage-auto-resume.md`

## Dependencies

Task 01.

## Risks

- Handler order can expose the turn to workflow completion before the record exists.

## Parallelism

`sequential`

## Inputs

- [Automatic resume design](../../specs/platform/system-design/delivery-storage-auto-resume.md).

## Results

The implementation and focused regression cases are present. Local verification
was limited to Go formatting, `git diff --check`, docs validation, spec lint,
and plan validation because this VM has 8 GB RAM; no Go tests, pnpm install,
build, or Playwright run was started.
Independent QA passes found SQLite metadata comparison, settlement,
cancellation, retained-failure, queue-drain, failure-handler ordering,
stale-turn binding, queue-identity CAS, and linter-size issues. The implementation
and regression cases now cover those findings. CI remains required.
The exact backend race suites and Playwright journey above remain required in
CI before this order can be marked done.

```json
[]
```

## Resume

```json
{
  "code_complete": true,
  "progress": "Durable low-disk continuation, ordinary and retained terminal handling, user admission and cancellation precedence, restart recovery, capacity injection, docs, focused regression cases, and the managed browser journey are implemented. Review findings are addressed, including durable queue authority checks, failed-stream recovery before dispatch, confirmed refusal rollback, and a cleanup test for queue-identity CAS loss.",
  "files": "See declared inputs, especially orchestrator/low_disk_resume.go, orchestrator/low_disk_resume_dispatch_test.go, orchestrator/event_handlers_agent.go, orchestrator/low_disk_resume_qa_test.go, task/models/low_disk_resume.go, process/e2e_disk_capacity.go, and web/e2e/tests/session/low-disk-auto-resume.spec.ts.",
  "evidence": "gofmt and git diff --check passed for the current changes. plan.py validate reports no errors; Task 02 remains blocked on Task 01 and all current-digest scenario receipts. Earlier list-docs validation and spec lint passed. No Go test, pnpm install, build, or Playwright command was run in this 8 GB VM.",
  "remaining": "Current-digest backend race and managed Playwright CI results; Task 01's stale race receipt. One narrow optional edge remains: a low-disk failure with no live execution and no event TurnID can settle but leave a queued user message waiting for a later trigger.",
  "next": "Run the listed backend race suites and Playwright journey in CI when the PR/CI run is authorized, and refresh both work orders before closing the package. Revisit the optional no-live-execution queue-drain edge if immediate dispatch is required for that case."
}
```
