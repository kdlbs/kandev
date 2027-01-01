---
id: "01-keep-active-turn"
specification_version: 1
title: "Keep the active turn and queue the step prompt"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-005
  - REQ-TASKS-WORKFLOW-PR-EVENTS-001
acceptance_criteria:
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.1
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2
  - AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.3
  - AC-TASKS-WORKFLOW-PR-EVENTS-001.10
system_design:
  - ../../specs/tasks/system-design/subtask-completion-busy-parent-wake.md
  - ../../specs/tasks/system-design/workflow-pr-lifecycle-events.md
---

# Task 01: Keep the Active Turn and Queue the Step Prompt

## Summary

Stop external-trigger moves from marking a mid-turn session as waiting when the
destination auto-starts the agent. The step prompt is then queued and delivered
once after the turn.

## In scope

- The settlement condition in `applyEngineTransitionWithCommitResultMode`.
- `drainIfTurnEnded` as a `Service` method, also called after an `on_enter`
  auto-start.
- Recording the kept turn and skipping the destination's `on_turn_complete`
  when it ends.
- Correcting the nearby comments that describe the inline flip.

## Out of scope

- WIP-deferred moves, destinations without `auto_start_agent`, and passthrough
  sessions.
- Readiness timeout and force-stop behavior.

## Acceptance

1. A mid-turn session moved by any external trigger to an auto-start step stays
   `RUNNING`, is not stopped or prompted, and has one queued prompt.
2. The prompt is delivered exactly once after the turn, including when the turn
   ends during queueing. The earlier turn never completes the destination step.
3. Sessions without an active turn, and the out-of-scope cases, settle as before.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/orchestrator/event_handlers_workflow.go",
  "apps/backend/internal/orchestrator/workflow_callbacks.go",
  "apps/backend/internal/orchestrator/service.go",
  ".changelog/pr-6194.json",
  "apps/web/e2e/tests/plugins/sidebar-plugin-grouping.spec.ts",
  "apps/backend/internal/orchestrator/event_handlers_external_move_busy_test.go",
  "apps/backend/internal/orchestrator/event_handlers_children_completed_busy_test.go"
 ],
 "scenarios": [
  {
   "id": "external-move-keeps-turn",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.1",
    "AC-TASKS-WORKFLOW-PR-EVENTS-001.10"
   ],
   "owner": "01-keep-active-turn",
   "setup": "running session with an active turn and an auto-start destination",
   "action": "apply each external trigger's move",
   "expected": "task moved, session RUNNING, one queued prompt, no direct prompt or agent stop",
   "check": "go test TestExternalTriggerMove_KeepsActiveTurnAndQueuesPrompt",
   "surfaces": []
  },
  {
   "id": "prompt-once-after-turn",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2",
    "AC-TASKS-WORKFLOW-PR-EVENTS-001.10"
   ],
   "owner": "01-keep-active-turn",
   "setup": "busy parent, and a Report step with an on_turn_complete move",
   "action": "deliver the completion twice, then agent.ready",
   "expected": "one prompt delivered and the task still on Report",
   "check": "go test TestChildrenCompletedMove_DeliversPromptOnceAfterTurn",
   "surfaces": []
  },
  {
   "id": "turn-ends-while-queueing",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2"
   ],
   "owner": "01-keep-active-turn",
   "setup": "busy parent whose turn ends after the active-turn check and before queue insertion",
   "action": "complete the last child",
   "expected": "one prompt delivered and an empty queue",
   "check": "go test TestChildrenCompletedMove_DeliversPromptWhenTurnEndsWhileQueueing",
   "surfaces": []
  },
  {
   "id": "stale-running",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.3"
   ],
   "owner": "01-keep-active-turn",
   "setup": "RUNNING row without an active turn",
   "action": "complete the last child",
   "expected": "prompt sent directly, nothing queued",
   "check": "go test TestChildrenCompletedMove_StaleRunningPromptsDirectly",
   "surfaces": []
  },
  {
   "id": "earlier-turn-cannot-complete",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.2",
    "AC-TASKS-WORKFLOW-PR-EVENTS-001.10"
   ],
   "owner": "01-keep-active-turn",
   "setup": "busy parent with a stamped turn, and a Report step with an on_turn_complete move",
   "action": "end the turn before on_enter, during queueing, and with queue auto-run off",
   "expected": "task stays on Report; a later turn that starts on Report completes it",
   "check": "go test TestExternalTriggerMove_EarlierTurnDoesNotCompleteDestinationStep",
   "surfaces": []
  },
  {
   "id": "unchanged-settlement",
   "ac": [
    "AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.1"
   ],
   "owner": "01-keep-active-turn",
   "setup": "active turn with a WIP-full destination, a destination without auto-start, or a passthrough session",
   "action": "apply the move",
   "expected": "session settled to WAITING_FOR_INPUT as before",
   "check": "go test TestExternalTriggerMove_SettlesSessionWhenNothingIsQueued",
   "surfaces": []
  }
 ]
}
```

## Verification

The most consequential failure is a prompt that is queued but never delivered, or
an earlier turn that completes Report. `prompt-once-after-turn` exposes both by
driving `handleAgentReady`, not by draining the queue directly. Assert the queued
state right after `on_enter` completes instead of waiting out the 30 s timeout.
CI runs the full backend suite with the race detector.

```bash
(cd apps/backend && go test -race -count=1 ./internal/orchestrator/ -run 'ExternalTriggerMove|ChildrenCompleted|AutoStartAgentCallback|TaskPRWorkflow|WIPDeferral|HandleTaskMoved')
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/workflow_callbacks.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_external_move_busy_test.go`

## Dependencies

None.

## Risks

- `drainIfTurnEnded` takes the session guard. Keep its held-guard check so a
  synchronous caller that owns the guard cannot deadlock.

## Parallelism

`sequential`

## Inputs

- System design: Move during an active turn; Turn ending while queueing.
- Test setup: `setupBusyParentChildrenCompleted` in
  `event_handlers_children_completed_busy_test.go`. Register the turn with
  `svc.activeTurns.Store` so the session counts as mid-turn.

## Results

Red run before the production change: `go test ./internal/orchestrator/ -run
'ExternalTriggerMove|ChildrenCompletedMove'` failed the keeps-turn (all three
triggers), once-after-turn and turn-ends-while-queueing tests. After the change
the Verification block passed (140 passing cases, race detector on), and
`scripts/lint-go-changed` reported 0 issues on the changed files.

A review then showed that a kept turn ending before `on_enter` recorded the
destination owner could still complete that step; the carried-turn record closes
it. The Verification block passed again (144 passing cases, race detector on),
as did the full `internal/orchestrator/...` tree without it. The
sidebar grouping browser spec, hardened during PR fixup, passed 8 of 8 with
retries off.

```json
[
 {
  "id": "external-move-keeps-turn",
  "attempt": 1,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "0ee16148bbde62b93af401e6cc3f57022be36ceadbe358394b2cf99c27babf6c",
  "observed": "All three triggers left the session RUNNING with one queued prompt and no direct prompt or stop. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log": "6bcb2860954e840e2d3b84b5e3bd177d3ff27dc77a176d672d5bfdccd1df7903"
  },
  "verdict": "pass"
 },
 {
  "id": "prompt-once-after-turn",
  "attempt": 1,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "0ee16148bbde62b93af401e6cc3f57022be36ceadbe358394b2cf99c27babf6c",
  "observed": "A duplicate completion and agent.ready delivered one prompt and left the task on Report. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log": "6bcb2860954e840e2d3b84b5e3bd177d3ff27dc77a176d672d5bfdccd1df7903"
  },
  "verdict": "pass"
 },
 {
  "id": "turn-ends-while-queueing",
  "attempt": 1,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "0ee16148bbde62b93af401e6cc3f57022be36ceadbe358394b2cf99c27babf6c",
  "observed": "A turn ending before queue insertion still delivered one prompt and emptied the queue. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log": "6bcb2860954e840e2d3b84b5e3bd177d3ff27dc77a176d672d5bfdccd1df7903"
  },
  "verdict": "pass"
 },
 {
  "id": "stale-running",
  "attempt": 1,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "0ee16148bbde62b93af401e6cc3f57022be36ceadbe358394b2cf99c27babf6c",
  "observed": "A RUNNING row without an active turn was prompted directly with nothing queued.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log": "6bcb2860954e840e2d3b84b5e3bd177d3ff27dc77a176d672d5bfdccd1df7903"
  },
  "verdict": "pass"
 },
 {
  "id": "unchanged-settlement",
  "attempt": 1,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "0ee16148bbde62b93af401e6cc3f57022be36ceadbe358394b2cf99c27babf6c",
  "observed": "No auto-start, WIP-full and passthrough cases settled to WAITING_FOR_INPUT.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race.log": "6bcb2860954e840e2d3b84b5e3bd177d3ff27dc77a176d672d5bfdccd1df7903"
  },
  "verdict": "pass"
 },
 {
  "id": "external-move-keeps-turn",
  "attempt": 2,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "79e26c3bfe791f0c9e8eeb162583e89d3aba714a6fca9082e0397278635830cb",
  "observed": "All three triggers left the session RUNNING with one queued prompt and no direct prompt or stop. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log": "0554208e13d6a2e9627ea30203facd5b867bbecf322763f7dbaef14885526865"
  },
  "verdict": "pass",
  "resolution": "Added service.go to the declared inputs and reran on unchanged code."
 },
 {
  "id": "prompt-once-after-turn",
  "attempt": 2,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "79e26c3bfe791f0c9e8eeb162583e89d3aba714a6fca9082e0397278635830cb",
  "observed": "A duplicate completion and agent.ready delivered one prompt and left the task on Report. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log": "0554208e13d6a2e9627ea30203facd5b867bbecf322763f7dbaef14885526865"
  },
  "verdict": "pass",
  "resolution": "Added service.go to the declared inputs and reran on unchanged code."
 },
 {
  "id": "turn-ends-while-queueing",
  "attempt": 2,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "79e26c3bfe791f0c9e8eeb162583e89d3aba714a6fca9082e0397278635830cb",
  "observed": "A turn ending before queue insertion still delivered one prompt and emptied the queue. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log": "0554208e13d6a2e9627ea30203facd5b867bbecf322763f7dbaef14885526865"
  },
  "verdict": "pass",
  "resolution": "Added service.go to the declared inputs and reran on unchanged code."
 },
 {
  "id": "stale-running",
  "attempt": 2,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "79e26c3bfe791f0c9e8eeb162583e89d3aba714a6fca9082e0397278635830cb",
  "observed": "A RUNNING row without an active turn was prompted directly with nothing queued.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log": "0554208e13d6a2e9627ea30203facd5b867bbecf322763f7dbaef14885526865"
  },
  "verdict": "pass",
  "resolution": "Added service.go to the declared inputs and reran on unchanged code."
 },
 {
  "id": "unchanged-settlement",
  "attempt": 2,
  "revision": "53e9dccbfb plus uncommitted fix",
  "digest": "79e26c3bfe791f0c9e8eeb162583e89d3aba714a6fca9082e0397278635830cb",
  "observed": "No auto-start, WIP-full and passthrough cases settled to WAITING_FOR_INPUT.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-2.log": "0554208e13d6a2e9627ea30203facd5b867bbecf322763f7dbaef14885526865"
  },
  "verdict": "pass",
  "resolution": "Added service.go to the declared inputs and reran on unchanged code."
 },
 {
  "id": "external-move-keeps-turn",
  "attempt": 3,
  "revision": "d1638058c2 plus release highlight",
  "digest": "a03a0de242606ae1e54116fc109e3f673a468c77ef2dbc97f7aae1d18c413eb6",
  "observed": "All three triggers left the session RUNNING with one queued prompt and no direct prompt or stop. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log": "f5ace513889f420f105da6c7bb6cf0d3d0852d16f3cd2886987fe944e497a88e"
  },
  "verdict": "pass",
  "resolution": "Added the release highlight to the declared inputs and reran on unchanged code."
 },
 {
  "id": "prompt-once-after-turn",
  "attempt": 3,
  "revision": "d1638058c2 plus release highlight",
  "digest": "a03a0de242606ae1e54116fc109e3f673a468c77ef2dbc97f7aae1d18c413eb6",
  "observed": "A duplicate completion and agent.ready delivered one prompt and left the task on Report. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log": "f5ace513889f420f105da6c7bb6cf0d3d0852d16f3cd2886987fe944e497a88e"
  },
  "verdict": "pass",
  "resolution": "Added the release highlight to the declared inputs and reran on unchanged code."
 },
 {
  "id": "turn-ends-while-queueing",
  "attempt": 3,
  "revision": "d1638058c2 plus release highlight",
  "digest": "a03a0de242606ae1e54116fc109e3f673a468c77ef2dbc97f7aae1d18c413eb6",
  "observed": "A turn ending before queue insertion still delivered one prompt and emptied the queue. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log": "f5ace513889f420f105da6c7bb6cf0d3d0852d16f3cd2886987fe944e497a88e"
  },
  "verdict": "pass",
  "resolution": "Added the release highlight to the declared inputs and reran on unchanged code."
 },
 {
  "id": "stale-running",
  "attempt": 3,
  "revision": "d1638058c2 plus release highlight",
  "digest": "a03a0de242606ae1e54116fc109e3f673a468c77ef2dbc97f7aae1d18c413eb6",
  "observed": "A RUNNING row without an active turn was prompted directly with nothing queued.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log": "f5ace513889f420f105da6c7bb6cf0d3d0852d16f3cd2886987fe944e497a88e"
  },
  "verdict": "pass",
  "resolution": "Added the release highlight to the declared inputs and reran on unchanged code."
 },
 {
  "id": "unchanged-settlement",
  "attempt": 3,
  "revision": "d1638058c2 plus release highlight",
  "digest": "a03a0de242606ae1e54116fc109e3f673a468c77ef2dbc97f7aae1d18c413eb6",
  "observed": "No auto-start, WIP-full and passthrough cases settled to WAITING_FOR_INPUT.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-3.log": "f5ace513889f420f105da6c7bb6cf0d3d0852d16f3cd2886987fe944e497a88e"
  },
  "verdict": "pass",
  "resolution": "Added the release highlight to the declared inputs and reran on unchanged code."
 },
 {
  "id": "external-move-keeps-turn",
  "attempt": 4,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "All three triggers left the session RUNNING with one queued prompt and no direct prompt or stop.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass",
  "resolution": "Review found the carried turn could complete the destination step; added the fix and reran."
 },
 {
  "id": "prompt-once-after-turn",
  "attempt": 4,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "A duplicate completion and agent.ready delivered one prompt and left the task on Report.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass",
  "resolution": "Review found the carried turn could complete the destination step; added the fix and reran."
 },
 {
  "id": "turn-ends-while-queueing",
  "attempt": 4,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "A turn ending before queue insertion still delivered one prompt and emptied the queue.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass",
  "resolution": "Review found the carried turn could complete the destination step; added the fix and reran."
 },
 {
  "id": "stale-running",
  "attempt": 4,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "A RUNNING row without an active turn was prompted directly with nothing queued.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass",
  "resolution": "Review found the carried turn could complete the destination step; added the fix and reran."
 },
 {
  "id": "earlier-turn-cannot-complete",
  "attempt": 1,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "The carried turn left the task on Report in all three timings; a turn started on Report completed it. The before-on_enter case reached step_done before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass"
 },
 {
  "id": "unchanged-settlement",
  "attempt": 4,
  "revision": "1dc3afcb88 plus carried-turn fix",
  "digest": "783f4565f90bbbfdfd4225167d50bed85877bb8738d595d69900ff3bf05a3753",
  "observed": "No auto-start, WIP-full and passthrough cases settled to WAITING_FOR_INPUT.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-5.log": "473dd76cf47ed1d46b2f6b65f0a31ccdd0b4df32b369cacdc0d19f1946c492e8"
  },
  "verdict": "pass",
  "resolution": "Review found the carried turn could complete the destination step; added the fix and reran."
 },
 {
  "id": "external-move-keeps-turn",
  "attempt": 5,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "All three triggers left the session RUNNING with one queued prompt and no direct prompt or stop.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 },
 {
  "id": "prompt-once-after-turn",
  "attempt": 5,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "A duplicate completion and agent.ready delivered one prompt and left the task on Report.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 },
 {
  "id": "turn-ends-while-queueing",
  "attempt": 5,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "A turn ending before queue insertion still delivered one prompt and emptied the queue.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 },
 {
  "id": "stale-running",
  "attempt": 5,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "A RUNNING row without an active turn was prompted directly with nothing queued.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 },
 {
  "id": "unchanged-settlement",
  "attempt": 5,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "No auto-start, WIP-full and passthrough cases settled to WAITING_FOR_INPUT.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 },
 {
  "id": "earlier-turn-cannot-complete",
  "attempt": 2,
  "revision": "rebased onto a259c5fe30",
  "digest": "e668f1339ced86dbaf62b4f48ef932e80956d791cdb272199d11fbe91aa93854",
  "observed": "The carried turn left the task on Report in all three timings; a turn started on Report completed it. The before-on_enter case reached step_done before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/issue-6189/focused-race-6.log": "dfa2d36b447af609a7a47b0f8985c8fbea286b004c2c4c705ffbf3a943a59d89"
  },
  "verdict": "pass",
  "resolution": "Rebased onto main, renumbered the PR-events criterion to 001.10, and reran."
 }
]
```
