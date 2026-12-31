---
id: "02-recover-after-drop"
specification_version: 1
title: "Recover the stream after any drop"
status: done
wave: 2
depends_on: ["01-late-replies"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.1
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.3
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.5
  - AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.2
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
---

# Task 02: Recover the stream after any drop

## Summary

A processing failure currently skips re-attachment, and the disconnect handler ignores the drop when the last turn has settled. Recover these drops and limit repeated failures of one event.

## In scope

- Send processing failures to `scheduleStreamReattach`.
- Record consecutive failures per projected cursor and block at three.
- Publish the existing recovery error for a blocked idle execution.
- Admit one re-attach worker per execution.
- Prove first that two replayed wakes stay in separate turns.

## Out of scope

- The periodic check, event times, and legacy delivery.

## Acceptance

- An idle session resumes output after a processing failure without a prompt.
- A permanently failing event stops after three failures and shows the recovery error once.
- A stopped, retired or superseded execution is not dialed.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_scope_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_recovery_test.go",
    "apps/backend/internal/orchestrator/replayed_wakes_test.go"
  ],
  "scenarios": [
    {
      "id": "two-wakes-two-turns",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-002.2"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Create an idle session on SQLite with the real stream processor, event bus and orchestrator handlers.",
      "action": "Replay two delayed agent-started turns, each with text, a tool call and a synthetic terminal.",
      "expected": "Two completed turns exist and each owns only its own rows.",
      "check": "TestReplayKeepsAgentStartedTurnsSeparate.",
      "owner": "02-recover-after-drop",
      "surfaces": []
    },
    {
      "id": "idle-processing-failure-recovers",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "Attach a durable stream to an execution whose last prompt has settled.",
      "action": "Make one event fail processing, then make later events valid.",
      "expected": "The stream re-attaches from the projected cursor and each later event is projected once. No prompt is sent.",
      "check": "TestIdleStreamRecoversAfterProcessingFailure fails before the change because no second dial occurs.",
      "owner": "02-recover-after-drop",
      "surfaces": []
    },
    {
      "id": "poison-event-stops",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.3"
      ],
      "setup": "Attach an idle durable stream with an event that always fails.",
      "action": "Let recovery run, then repeat with progress between failures.",
      "expected": "Three failures at one cursor stop recovery, publish one recovery error and leave the cursor unchanged. Progress resets the count.",
      "check": "TestStreamRecoveryStopsAfterRepeatedEventFailure.",
      "owner": "02-recover-after-drop",
      "surfaces": []
    },
    {
      "id": "ineligible-drop-not-dialed",
      "ac": [
        "AC-PLATFORM-AGENT-STREAM-CONTINUITY-001.5"
      ],
      "setup": "Create stopped, retired, superseded and legacy executions.",
      "action": "Drop each stream, and start two recoveries for one live execution.",
      "expected": "No ineligible execution is dialed and the live one has one worker and one socket.",
      "check": "TestStreamRecoverySkipsIneligibleExecutions and the existing re-attach tests.",
      "owner": "02-recover-after-drop",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'Reattach|Stream(Drop|Disconnect|Recover)|IdleStream|Disconnect' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'ReplayKeepsAgentStartedTurnsSeparate' -count=1)
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

01-late-replies

## Risks

- If two replayed wakes merge into one turn, stop and revise the design before any other change. This test can pass before the change, because it proves an assumption.
- An uncertain active prompt must still use `reconcileDisconnectedSubmission` first.
- `TestStreamDropReattachSkipsNonTransportCauses` asserts the old rule. Update only the processing-failure cases.

## Parallelism

`sequential`

## Inputs

- [Recovery after a drop](../../specs/platform/system-design/agent-stream-continuity.md#recovery-after-a-drop)
- `apps/backend/internal/agent/runtime/lifecycle/streams.go`: `handleUpdatesStreamDrop`, the `processErr == nil` guard.
- `apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go`: `scheduleStreamReattach`, `streamDropIsReattachable`, `reattachUpdatesStream`.
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`: `handleStreamDisconnectWithAttempt`, the settled-turn return.
- `apps/backend/internal/agent/runtime/lifecycle/streams_reattach_test.go`: `newReattachTestExecution`.

## Results

```json
[
  {
    "id": "two-wakes-two-turns",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "observed": "TestReplayKeepsAgentStartedTurnsSeparate passed before the Task 02 production changes with real SQLite, the stream processor, MemoryEventBus and orchestrator handlers: two completed agent-started turns exist and each owns only its own text and tool rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/orchestrator-pass.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/orchestrator-pass.log": "e11fca0c97b520e130fa8dc18720c26e4919f94007eabc7b687826d63dffcefc"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "observed": "Before the change TestIdleStreamRecoversAfterProcessingFailure failed because the processing-failure drop did not start a second dial or recover from the projected cursor.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log": "f2008f155e191b3e681f34d870943d075807ee4d5c864e672159d164fdeb8a0a"
    },
    "verdict": "fail"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "resolution": "Recoverable durable processing failures now schedule the bounded exclusive re-attach worker from the projected cursor, while the disconnect callback reports the original processing error if recovery cannot attach. The worker is admitted once per execution and eligibility reads status under the execution store lock. Exhausted transport retries in an idle session publish no error, and conclusive adoption identity mismatches remain immediately reportable.",
    "observed": "Verification passed: TestIdleStreamRecoversAfterProcessingFailure re-attached after one transient projection failure, projected each event once from the projected cursor and sent no prompt; TestExhaustedTransportRetriesInIdleDoNotPublishError passed. The new lifecycle tests passed with -race five times, the targeted lifecycle race command passed, the whole lifecycle package passed once, changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/diff-check.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log": "b575bf2bf7a5777d264debc00ee806d7045ea14ce8113e2bc13785cac00c08cd",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log": "986e1069e80500650c86ff00be73886ec1fbbd2a008657612e505b23d37c8382",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log": "4119d884568508435e0561972b81894cd8f1f753dbc183a9981512c9080e7862",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/diff-check.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "poison-event-stops",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "observed": "Before the change both subtests of TestStreamRecoveryStopsAfterRepeatedEventFailure failed: the third failure at one cursor did not block recovery or publish one recovery error, and cursor progress did not reset the failure count before the new cursor reached its own limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log": "f2008f155e191b3e681f34d870943d075807ee4d5c864e672159d164fdeb8a0a"
    },
    "verdict": "fail"
  },
  {
    "id": "poison-event-stops",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "resolution": "Consecutive processing failures are counted per startup generation and projected cursor, reset on cursor progress, and block automatic recovery on the third failure at one cursor. A blocked idle execution bypasses the settled-turn guard to publish the existing recovery error once; the failing event is never acknowledged, skipped, or projected.",
    "observed": "Verification passed: TestStreamRecoveryStopsAfterRepeatedEventFailure blocked after three failures at one cursor with the cursor unchanged, no ACK past the previous cursor, one recovery error and failed status; cursor progress reset the count before the second event's third failure blocked. The new tests passed with -race five times, the targeted lifecycle race command passed and the whole lifecycle package passed once.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log": "b575bf2bf7a5777d264debc00ee806d7045ea14ce8113e2bc13785cac00c08cd",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log": "986e1069e80500650c86ff00be73886ec1fbbd2a008657612e505b23d37c8382",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log": "4119d884568508435e0561972b81894cd8f1f753dbc183a9981512c9080e7862"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "observed": "Before the change TestStreamRecoverySkipsIneligibleExecutions failed: a second recovery started another worker for a live execution, and stopped, retired, and superseded executions were not all rejected before dialing (legacy delivery already passed).",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-red.log": "f2008f155e191b3e681f34d870943d075807ee4d5c864e672159d164fdeb8a0a"
    },
    "verdict": "fail"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "1d98fe5104a5e6e63c41f0330ce5ebcb64a49ea0588f56a4a6babe265a99aeec",
    "resolution": "Eligibility is checked before scheduling and again before every status probe or dial: durable delivery, current startup generation, current runtime, and ready/running or empty status, with status read under the execution store lock. One mutex-guarded worker per execution covers startup, panic, cancellation and replaced dials; stopped, retired, superseded and legacy executions are not dialed. Existing reattach tests are unchanged except the required processing-failure assertion.",
    "observed": "Verification passed: TestStreamRecoverySkipsIneligibleExecutions admitted one worker and one socket for a live execution and did not probe or dial stopped, retired, superseded, or legacy executions; existing reattach and scope tests passed with -race.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/lifecycle-pass.log": "b575bf2bf7a5777d264debc00ee806d7045ea14ce8113e2bc13785cac00c08cd",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5.log": "986e1069e80500650c86ff00be73886ec1fbbd2a008657612e505b23d37c8382",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle.log": "4119d884568508435e0561972b81894cd8f1f753dbc183a9981512c9080e7862"
    },
    "verdict": "pass"
  },
  {
    "id": "two-wakes-two-turns",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "cc7dbaeaa3d433e1311fc887b566bf5ede0e3b2429054f731228d50e5cfb8961",
    "resolution": "Re-ran the two-wakes replay proof on the final code after the Task 02 corrections and Task 03 stream check integration.",
    "observed": "TestReplayKeepsAgentStartedTurnsSeparate passed with real SQLite, the stream processor, MemoryEventBus and orchestrator handlers; two completed agent-started turns still own only their own text and tool rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-final.log": "75382b74e873f804d2aab66d88fda162db13675f223b42f4277a47a024a0e3fc",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "cc7dbaeaa3d433e1311fc887b566bf5ede0e3b2429054f731228d50e5cfb8961",
    "resolution": "Corrected the Task 02 review findings: a blocked startup generation reports once even while a retry worker is active, exhausted processing-failure retries wrap the transport-exhaustion sentinel so idle sessions stay ready and silent for generation 0 and 5, the ineligible zero-call assertion is non-vacuous, the starter argument is explicit, and the dead transport branch is removed. Task 03 reuses the same single-worker re-attach path.",
    "observed": "Verification passed on the final code: TestIdleStreamRecoversAfterProcessingFailure, TestStreamRetryExhaustionOnProcessingFailureStaysSilentWhenIdle (generation 0, generation 5 and active prompt), TestStreamRecoveryBlockedDuringActiveRetryReportsOnce and TestExhaustedTransportRetriesInIdleDoNotPublishError passed; both Part A regression tests failed before their fixes (blocked-dedup-red.log). New lifecycle and stream-check tests passed with -race five times, the Task 02 lifecycle race command passed, the orchestrator replay test passed, the whole lifecycle package passed once, changed-file Go lint reported 0 issues and git diff --check was clean.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/blocked-dedup-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/blocked-dedup-red.log": "4d9393e2d62dda59d8b06c9112000b6b8137f71d22cf57c76073894b7e3e7961",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log": "e99536272e79b06998a3022e2fc52d6428b94e7c0b209ac5576fd8514e2233d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log": "e66c149aeb9e949d7563a220935ec490cfb65e5912f6de83f1eda2c6e59e63aa",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-final.log": "75382b74e873f804d2aab66d88fda162db13675f223b42f4277a47a024a0e3fc",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/diff-check-final.log": "ac41b4acfeb31c5fcf10ce4f2bf40fbc5fde7b563d6d6f236ec8667b1494c463"
    },
    "verdict": "pass"
  },
  {
    "id": "poison-event-stops",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "cc7dbaeaa3d433e1311fc887b566bf5ede0e3b2429054f731228d50e5cfb8961",
    "resolution": "Corrected the Task 02 review findings: a blocked startup generation reports once even while a retry worker is active, exhausted processing-failure retries wrap the transport-exhaustion sentinel so idle sessions stay ready and silent for generation 0 and 5, the ineligible zero-call assertion is non-vacuous, the starter argument is explicit, and the dead transport branch is removed. Task 03 reuses the same single-worker re-attach path.",
    "observed": "Verification passed on the final code: TestStreamRecoveryStopsAfterRepeatedEventFailure blocked after three failures at one cursor with the cursor unchanged, no ACK past the previous cursor, one recovery error and failed status; cursor progress reset the count before the second event reached its limit. TestStreamRecoveryBlockedDuringActiveRetryReportsOnce confirmed the blocked error is published exactly once while a retry worker is active.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/blocked-dedup-red.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/blocked-dedup-red.log": "4d9393e2d62dda59d8b06c9112000b6b8137f71d22cf57c76073894b7e3e7961",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log": "e99536272e79b06998a3022e2fc52d6428b94e7c0b209ac5576fd8514e2233d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log": "e66c149aeb9e949d7563a220935ec490cfb65e5912f6de83f1eda2c6e59e63aa",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "cc7dbaeaa3d433e1311fc887b566bf5ede0e3b2429054f731228d50e5cfb8961",
    "resolution": "Corrected the Task 02 review findings: a blocked startup generation reports once even while a retry worker is active, exhausted processing-failure retries wrap the transport-exhaustion sentinel so idle sessions stay ready and silent for generation 0 and 5, the ineligible zero-call assertion is non-vacuous, the starter argument is explicit, and the dead transport branch is removed. Task 03 reuses the same single-worker re-attach path.",
    "observed": "Verification passed on the final code: TestStreamRecoverySkipsIneligibleExecutions admitted one worker and one socket for a live execution, never probed or dialed stopped, retired, superseded or legacy executions (with a non-vacuous never assertion), and TestStreamCheckSkipsIneligibleExecutions also confirmed attached, dialing, stopping, rebinding, suspended, blocked and transport-owned executions are skipped.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/recovery-race-count5-final.log": "e99536272e79b06998a3022e2fc52d6428b94e7c0b209ac5576fd8514e2233d5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-final.log": "e66c149aeb9e949d7563a220935ec490cfb65e5912f6de83f1eda2c6e59e63aa",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/whole-lifecycle-final.log": "397a5e54c17bb6564b2ec078d926d449ebaa0934a72ea46ff2e565da66e87fca",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-final.log": "bfecbae41060e843cfc56f57f255d52a3f5d732a914e827b41c546cdf1761f0b"
    },
    "verdict": "pass"
  },
  {
    "id": "two-wakes-two-turns",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "06a57874e6b72b34d9b381a75218b4eeb20237f4a9f58141bfe2ed2e3fd22ead",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "TestReplayKeepsAgentStartedTurnsSeparate passed on the final code with real SQLite, the stream processor, MemoryEventBus and orchestrator handlers; two completed agent-started turns still own only their own rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-task04-final.log": "4a9b04cbe19eca4169569e53656970f8037846ce4ba16d8d1ddd8a082d7e13f9",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log": "0ebbf638c2c4037eb62be561fda2e73fab663d92e2bbf7d61f4332dbd5753ba7"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "06a57874e6b72b34d9b381a75218b4eeb20237f4a9f58141bfe2ed2e3fd22ead",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command passed on the final code, including idle processing-failure recovery from the projected cursor without sending a prompt and the exhausted-retry idle silence checks.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log": "0ebbf638c2c4037eb62be561fda2e73fab663d92e2bbf7d61f4332dbd5753ba7"
    },
    "verdict": "pass"
  },
  {
    "id": "poison-event-stops",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "06a57874e6b72b34d9b381a75218b4eeb20237f4a9f58141bfe2ed2e3fd22ead",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command passed on the final code, including blocking after three failures at one cursor, one recovery error, unchanged cursor and reset on cursor progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log": "0ebbf638c2c4037eb62be561fda2e73fab663d92e2bbf7d61f4332dbd5753ba7"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "06a57874e6b72b34d9b381a75218b4eeb20237f4a9f58141bfe2ed2e3fd22ead",
    "resolution": "Reran this scenario on the final code after Task 04 added event-time fields and updated shared stream lifecycle inputs; behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command and Task 03 stream-check race command passed on the final code: ineligible executions were not probed or dialed and the live execution admitted one worker and one socket.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task04-final.log": "0ebbf638c2c4037eb62be561fda2e73fab663d92e2bbf7d61f4332dbd5753ba7",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task04-final.log": "0d93d5ac1a00d6914c2b1d0d2131e1fde9451b329c4f16849c0830157cc402af"
    },
    "verdict": "pass"
  },
  {
    "id": "two-wakes-two-turns",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "fdb4c04206a8160c223f896b5bd89b70812bf30750eb460ec25de63927dac290",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; Task 02 recovery behavior is unchanged.",
    "observed": "TestReplayKeepsAgentStartedTurnsSeparate passed on the final code with real SQLite, the stream processor, MemoryEventBus and orchestrator handlers; two completed agent-started turns own only their own rows.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-orchestrator-pass-task05-final.log": "c5dee5e3d7088022e51b164ae3db7f1b583140b663eab60f96af8bb0aebd79b3",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 5,
    "revision": "9d1780ff19+dirty",
    "digest": "fdb4c04206a8160c223f896b5bd89b70812bf30750eb460ec25de63927dac290",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; Task 02 recovery behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command passed on the final code, including recovery after a processing failure from the projected cursor without sending a prompt and the exhausted-retry idle silence checks.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log": "c2798783994d1a3fc2afb46f29a886198e2c510dd4a658cc7d8aecc0abd0979a",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "poison-event-stops",
    "attempt": 5,
    "revision": "9d1780ff19+dirty",
    "digest": "fdb4c04206a8160c223f896b5bd89b70812bf30750eb460ec25de63927dac290",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; Task 02 recovery behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command passed on the final code, including blocking after three failures at one cursor, one recovery error, unchanged cursor and reset on cursor progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log": "c2798783994d1a3fc2afb46f29a886198e2c510dd4a658cc7d8aecc0abd0979a",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 5,
    "revision": "9d1780ff19+dirty",
    "digest": "fdb4c04206a8160c223f896b5bd89b70812bf30750eb460ec25de63927dac290",
    "resolution": "Re-ran this scenario on the final code after Task 05 added bounded catch-up and the shared E2E stream hold; Task 02 recovery behavior is unchanged.",
    "observed": "The Task 02 lifecycle race command and Task 03 stream-check race command passed on the final code: ineligible executions were not probed or dialed and the live execution admitted one worker and one socket.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task02/task02-lifecycle-pass-task05-final.log": "c2798783994d1a3fc2afb46f29a886198e2c510dd4a658cc7d8aecc0abd0979a",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task03/stream-check-pass-task05-final.log": "d44163a2180e97343bf13b524eb2d4150826ac375d1a24444184bce196555574",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/diff-check-final.log": "7676199b5c1053b6eb1616a03e84e739a3cecc5c963d0aa16286f97407279566",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/go-lint-final.log": "da77b02ddc57d11bbc0a1d8c9945c487dcf9b9a534469b81fb88da1927b37e46"
    },
    "verdict": "pass"
  },
  {
    "id": "two-wakes-two-turns",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "5021f5fa36d54687f0222ddcce166bfbe399304390ea2eed16245bbc73ceeaed",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-processing-failure-recovers",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "5021f5fa36d54687f0222ddcce166bfbe399304390ea2eed16245bbc73ceeaed",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "poison-event-stops",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "5021f5fa36d54687f0222ddcce166bfbe399304390ea2eed16245bbc73ceeaed",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  },
  {
    "id": "ineligible-drop-not-dialed",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "5021f5fa36d54687f0222ddcce166bfbe399304390ea2eed16245bbc73ceeaed",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Affected backend packages passed, and task/service on its own. backendapp had two HTTP server tests fail in the full run on a goroutine leaked by another test; they passed alone three times.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go.log": "8aab5534252e9cfc27b6d7c2a9f38888aaf3b0bb22e559479400945bd7bdcb8e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/go-service.log": "e4d1a55f8e1ef5b2014beeb445e68fb696831a7b1644bcffb836a46f10bd4978"
    },
    "verdict": "pass"
  }
]
```
