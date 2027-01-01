---
created: 2026-12-22
status: in_progress
requirements:
  - REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005
  - REQ-PLATFORM-NOTIFICATIONS-001
system_design:
  - ../../specs/platform/system-design/delivery-storage-auto-resume.md
  - ../../specs/platform/system-design/resumable-turn-notifications.md
legacy_specs: []
---

# Implementation Plan: Low disk space automatic resume

## Overview

Resume agents that Kandev stopped for low disk space, using one short message in the same conversation.
Task 01 makes the stop identifiable. Task 02 uses that evidence to resume.
Source: [issue 6026](https://github.com/kdlbs/kandev/issues/6026), narrowed by the user on 2026-12-22.

## Root cause

The disk guard cancels the turn but records no cause, so the backend sees an ordinary cancellation.
Recovery observations only refresh the UI. Nothing sends another prompt when space returns.
This comes from source inspection. The original incident was not reproduced.

## Scope

### In scope

- A typed cause on turns stopped by physical disk pressure.
- One automatic message after 60 seconds of recovered storage, limited to three consecutive resumes.
- Restart persistence, user precedence, and public documentation.

### Out of scope

- Disk cleanup, new thresholds, settings, or controls.
- Resume after journal or stream limits, or for Office, automation, dynamic, and passthrough sessions.
- Launching a runtime that existing recovery has not restored.

## Technical approach

- `internal/agentctl/server/process`: capture the cause at pressure cancellation and attach it to the matching terminal.
- `internal/orchestrator`: add `low_disk_resume.go`, called from ready/completion handling and `handleRuntimeStorageRecoveryChanged`.
- `internal/task/models`: add the metadata key and typed record.
- Reuse the message queue, session guard, storage observation, and prompt admission.

This avoids a new table, scheduler, or provider-specific continuation policy.
The provider continuation path is unsuitable because it requires every tool outcome to be known.

| Runtime | Behavior | Evidence |
| --- | --- | --- |
| Current durable local, SSH, Docker, Kubernetes | Resume from that runtime's own observation | Process and orchestrator tests |
| Older agentctl or nondurable runtime | No cause, so existing manual behavior | Missing-cause test |

## Tests

| Criteria | Evidence |
| --- | --- |
| 005.1 | `delivery_pressure_cause_test.go`: `TestLowDiskStopCause*`; `low_disk_resume_test.go`: `TestLowDiskResumeSkipsWorkflowCompletion`, `TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers`; `low_disk_resume_qa_test.go`: `TestLowDiskCandidateMissingTurnIDSettlesUsingResolvedTurn`, `TestLowDiskCandidateStillSettlesWhenFailureHandlerDeclines`, `TestLowDiskFailureFromRotatedExecutionCannotAdoptSuccessorTurn` |
| 005.2-005.3 | `low_disk_resume_test.go`: `TestLowDiskResumeSendsOneMessage`, `TestLowDiskResumeWaitsForHealthyWindow`, `TestLowDiskResumeRetriesUntilObservationFresh` |
| 005.4 | `low_disk_resume_test.go`: user admission, accepted prompt, metadata rewrite, a direct prompt racing retained-failure acknowledgement, refused deletion, Stop, question, and step-change cases; `low_disk_resume_dispatch_test.go`: `TestLowDiskContinuationDoesNotHoldAdmissionLockDuringProviderAdmission`, `TestLowDiskContinuationOnTurnStartTransitionDoesNotDeadlock`, `TestLowDiskResumeClaimRevocationSurvivesPromptClaimRollback`; `low_disk_resume_qa_test.go`: `TestIdleExplicitCancellationAcknowledgesRetainedPromptFailure`; `cancel_turn_test.go`: `TestOpenCodeStopResume`; `cancel_idle_target_test.go`: `TestExplicitCancellationOnIdleTargetIsNoop`; `external_user_follow_up_test.go`: `TestExternalUserFollowUpClearsLowDiskResume`; SQLite string CAS and interrupted-recovery marker tests |
| 005.5 | `low_disk_resume_test.go`: `TestLowDiskResumeLimit`, `TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers` verifies the visible manual-recovery notice and turn-failure alert at the limit while pending resumes stay silent, `TestLowDiskStorageStopTurnCloseFailureLeavesManualRecoveryNotice` covers both ordinary and retained settlement failures, `TestLowDiskStorageStopSupersededByStopDoesNotRecordFailureNotice`, and `TestLowDiskResumePromptAdmissionClearWaitsForAcceptance`; `low_disk_resume_qa_test.go`: `TestLowDiskRetainedPersistenceFailureNoticeAllowsPrompt`; accepted queue and external follow-ups clear the prior count |
| 001.19-001.20 | `low_disk_resume_test.go`: `TestLowDiskStorageStopSettlesAndPersistsAcrossTerminalHandlers` verifies a single failure alert only when the automatic-resume limit is reached, and verifies pending automatic resume stays silent; `TestLowDiskStorageStopTurnCloseFailureLeavesManualRecoveryNotice` verifies alerts after ordinary and retained low-disk settlement failures |
| 005.6-005.7 | `low_disk_resume_test.go`: `TestLowDiskResumeRestart`, `TestLowDiskResumeEligibility` |

## E2E tests

`apps/web/e2e/tests/session/low-disk-auto-resume.spec.ts` in `chromium` covers 005.1 through 005.3 with injected capacity.
It uses existing message rendering. No markup or layout changes, so no ASCII preview or separate phone flow is needed.

## Work orders

- [ ] [Task 01: Identify low-disk stops](task-01-stop-cause.md) (implementation present; current receipt stale, CI rerun pending)
- [ ] [Task 02: Resume after space returns](task-02-auto-resume.md)

## Verification results

Task 01's previous focused race receipt is stale after `manager.go` changed for
the E2E capacity fixture. Task 02's backend race suites and Playwright journey
are deferred to CI because this VM has 8 GB RAM. The latest reviewer correction
adds admission-lock and turn-failure notification regressions; they are included
in the existing focused orchestrator race command. Do not mark the package
implemented until the current input digests pass in CI.

## Risks

- The ready event can arrive before the completion event. Both must see the cause before workflow handling.
- Several sessions can resume together and fill the disk again. The settling time and limit bound this.
- An interrupted command may have partly finished. The message asks the agent to check first.
