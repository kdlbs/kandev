---
id: "01-provisional-turn"
specification_version: 1
title: "Release only an unused provisional turn"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001
acceptance_criteria:
  - AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4
system_design:
  - ../../specs/tasks/system-design/parent-child-message-interrupt.md
---

# Task 01: Release only an unused provisional turn

## Summary

A refused peer message removes only its own unused turn. A message that loses
the race to another prompt is queued instead of failing.

## In scope

- `ReleaseProvisionalTurn` in the repository and the task service.
- Handler cleanup and queue admission on contention.

## Out of scope

- Orchestrator rollback, which Task 02 owns.

## Acceptance

- A turn that a running prompt adopted stays active, with or without a message.
- The losing message is queued once, and the sender receives `queued`.
- Other prompt failures still leave no open provisional turn on an idle session.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/mcp/handlers/handlers.go","apps/backend/internal/mcp/handlers/message_task_prompt_race_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/provisional_turn.go","apps/backend/internal/task/repository/sqlite/provisional_turn_test.go","apps/backend/internal/task/service/service_turns.go","apps/backend/internal/task/models/provisional_turn.go","apps/backend/internal/task/handlers/process_handlers_test.go"],"scenarios":[{"id":"adopted-turn","ac":["AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4"],"owner":"01-provisional-turn","setup":"idle session where another prompt claims and adopts the provisional turn during PromptTask","action":"refuse the direct prompt as busy","expected":"the adopted turn stays active and the message is queued once","check":"go test TestPeerMessage_LosingPromptRaceKeepsAdoptedTurnAndQueues","surfaces":[]},{"id":"release-states","ac":["AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4"],"owner":"01-provisional-turn","setup":"turns on idle, running, starting, referenced and completed rows","action":"release each provisional turn","expected":"only unused turns are removed or closed","check":"go test TestReleaseProvisionalTurn on SQLite and PostgreSQL","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestPeerMessage|TestHandleMessageTask|TestMessageTask' ./internal/mcp/handlers)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestReleaseProvisionalTurn|TestDeleteTurnIfUnreferenced' ./internal/task/repository/sqlite)
```

Run the repository command again with `KANDEV_TEST_POSTGRES_DSN` set.

## Files likely touched

- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/message_task_prompt_race_test.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/provisional_turn.go`
- `apps/backend/internal/task/repository/sqlite/provisional_turn_test.go`
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/models/provisional_turn.go`
- `apps/backend/internal/task/handlers/process_handlers_test.go`

## Dependencies

None.

## Risks

- A lock order that differs from turn creation could deadlock on PostgreSQL.

## Parallelism

`sequential`

## Inputs

- Idle-session prompt races in the
  [system design](../../specs/tasks/system-design/parent-child-message-interrupt.md).

## Results

The regression tests failed before the fix and pass after it.

```json
[{"id": "adopted-turn", "attempt": 1, "revision": "3d8db10722 plus uncommitted changes", "digest": "11239b09496e7cee60f391f35ad8f25736fbf7199e5c1598b09a51666195c47c", "observed": "The adopted turn stays active and the losing message has one queue entry, with and without a winner message", "evidence": ["~/.cache/kdev-control/runs/peer-message-turn-ownership/f2.txt", "~/.cache/kdev-control/runs/peer-message-turn-ownership/handlers.txt"], "sha256": {"~/.cache/kdev-control/runs/peer-message-turn-ownership/f2.txt": "943eac74c9d6e29b29cccf65de4044e012292f2cac1c0a4b5b864393435b420d", "~/.cache/kdev-control/runs/peer-message-turn-ownership/handlers.txt": "aa8a02e16f373c63e82e2c72f9f82c18eb6ddefd0ce4cafcd40293dcfe99ed67"}, "verdict": "pass"}, {"id": "release-states", "attempt": 1, "revision": "3d8db10722 plus uncommitted changes", "digest": "11239b09496e7cee60f391f35ad8f25736fbf7199e5c1598b09a51666195c47c", "observed": "Idle turns are removed or closed; running, starting and completed turns are kept, and PostgreSQL waits for the claim", "evidence": ["~/.cache/kdev-control/runs/peer-message-turn-ownership/repo.txt", "~/.cache/kdev-control/runs/peer-message-turn-ownership/pg.txt"], "sha256": {"~/.cache/kdev-control/runs/peer-message-turn-ownership/repo.txt": "e9b5d7753ef026075e5ab41c7ede04d36074cd23172fc73e5839a81716488719", "~/.cache/kdev-control/runs/peer-message-turn-ownership/pg.txt": "fbbb79a1d85fb7feb8f4c150ea17f288789cf8e005e0495e6b258fdbf6165d62"}, "verdict": "pass"}]
```
