---
id: "02-missing-turn-rollback"
specification_version: 1
title: "Restore a claim whose turn is missing"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001
acceptance_criteria:
  - AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5
system_design:
  - ../../specs/tasks/system-design/parent-child-message-interrupt.md
---

# Task 02: Restore a claim whose turn is missing

## Summary

Prompt rollback restores the previous session state when its turn disappeared
before provider acceptance and nothing else took ownership.

## In scope

- Claim evidence in `promptClaimRollback` and the guarded restore.

## Out of scope

- Peer-message cleanup, which Task 01 owns.
- Changes to successor-turn protection.

## Acceptance

- A queued claim with a missing turn returns to its previous state.
- An accepted prompt, a successor turn, a changed revision, or a changed
  execution leaves the session `RUNNING`.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/prompt_claim_missing_turn.go","apps/backend/internal/orchestrator/prompt_claim_missing_turn_test.go"],"scenarios":[{"id":"missing-turn","ac":["AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5"],"owner":"02-missing-turn-rollback","setup":"queued claim whose turn was closed before provider acceptance","action":"roll the claim back","expected":"the session returns to its previous state and can be claimed again","check":"go test TestRollbackPromptClaimRestoresMissingTurn","surfaces":[]},{"id":"lost-ownership","ac":["AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5"],"owner":"02-missing-turn-rollback","setup":"the same claim after acceptance, a new revision, a new execution or a successor turn","action":"roll the claim back","expected":"the session stays RUNNING","check":"go test TestRollbackPromptClaimKeepsStateWithoutOwnership","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'RollbackPromptClaim|PromptClaim|ReservedTurn|Queued' ./internal/orchestrator)
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/prompt_claim_missing_turn.go`
- `apps/backend/internal/orchestrator/prompt_claim_missing_turn_test.go`

## Dependencies

None.

## Risks

- An unconditional restore could overwrite a successor prompt.

## Parallelism

`sequential`

## Inputs

- Idle-session prompt races in the
  [system design](../../specs/tasks/system-design/parent-child-message-interrupt.md).

## Results

The regression tests failed before the fix and pass after it.

```json
[{"id": "missing-turn", "attempt": 1, "revision": "3d8db10722 plus uncommitted changes", "digest": "9bf3a8ecfa85432331750059bb5508963360b38ea4d7f0d5a300999279d12a99", "observed": "Queued and lifecycle claims return to WAITING_FOR_INPUT and can be claimed again", "evidence": ["~/.cache/kdev-control/runs/peer-message-turn-ownership/f1.txt", "~/.cache/kdev-control/runs/peer-message-turn-ownership/f3.txt"], "sha256": {"~/.cache/kdev-control/runs/peer-message-turn-ownership/f1.txt": "de9f0de0bf08e0afbdb39ff3edc4bbcb6bbaf39efa155a0e4950ded0287bda19", "~/.cache/kdev-control/runs/peer-message-turn-ownership/f3.txt": "5d1ca2048070ad2c7a7c4da7c4acc3578a111e12860e02f9b19977643539a1a5"}, "verdict": "pass"}, {"id": "lost-ownership", "attempt": 1, "revision": "3d8db10722 plus uncommitted changes", "digest": "9bf3a8ecfa85432331750059bb5508963360b38ea4d7f0d5a300999279d12a99", "observed": "Acceptance, reset, new revision, new execution and new session keep RUNNING; the existing successor test passes", "evidence": ["~/.cache/kdev-control/runs/peer-message-turn-ownership/f1.txt", "~/.cache/kdev-control/runs/peer-message-turn-ownership/f3.txt"], "sha256": {"~/.cache/kdev-control/runs/peer-message-turn-ownership/f1.txt": "de9f0de0bf08e0afbdb39ff3edc4bbcb6bbaf39efa155a0e4950ded0287bda19", "~/.cache/kdev-control/runs/peer-message-turn-ownership/f3.txt": "5d1ca2048070ad2c7a7c4da7c4acc3578a111e12860e02f9b19977643539a1a5"}, "verdict": "pass"}]
```
