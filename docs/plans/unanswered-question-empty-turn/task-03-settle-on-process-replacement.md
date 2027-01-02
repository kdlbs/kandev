---
id: "03-settle-on-process-replacement"
specification_version: 1
title: "End background work when the agent process is replaced"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.1
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Task 03: End background work when the agent process is replaced

## Summary

A restart ends every job of the old process. Record that, so no job stays
running after a context reset.

## In scope

- Publish `agent.process_replaced` from `RestartAgentProcess` after a successful
  stop, on both the fresh and the preserved-conversation paths.
- Subscribe in the watcher. Settle only this session's rows created before the
  event time, without the liveness probe, and publish the committed observations.
- Take no session lifecycle lock: the publisher can hold it, and the cutoff
  already protects new work.

## Out of scope

- In-place session reset, the subagent ledger and any backfill.

## Acceptance

- After a restart, jobs of the old process are `ended` and the indicator clears.
- Jobs created by the new process and jobs of other sessions are unchanged.
- A failed stop publishes nothing.
- Ended jobs keep an unknown outcome: settlement records no exit code.

## Risks

- A late handler must not end new work. The event-time cutoff covers this.


## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go", "apps/backend/internal/events/types.go", "apps/backend/internal/orchestrator/watcher/watcher.go", "apps/backend/internal/orchestrator/service.go", "apps/backend/internal/orchestrator/event_handlers_background_work.go", "apps/backend/internal/task/service/background_work.go", "apps/backend/internal/task/repository/sqlite/background_work_settlement.go", "apps/backend/internal/agent/runtime/lifecycle/events.go", "apps/backend/internal/task/repository/interface.go", "apps/backend/internal/task/handlers/background_work_handlers_test.go", "apps/backend/internal/agent/runtime/lifecycle/manager_process_replaced_test.go", "apps/backend/internal/orchestrator/background_work_process_replaced_test.go", "apps/backend/internal/task/service/background_work_replaced_test.go"], "scenarios": [{"id": "replacement-settles", "ac": ["AC-AGENTS-BACKGROUND-WORK-010.1"], "owner": "03-settle-on-process-replacement", "setup": "a session with a running subagent and shell, work created after the event, and another session", "action": "restart the agent process and deliver the event, also while the lifecycle lock is held", "expected": "only the old process rows become ended and are published; a failed stop settles nothing", "check": "lifecycle, orchestrator and repository Go tests", "surfaces": []}]}
```

## Verification

Write the tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run 'BackgroundWork|ProcessReplaced|Settle' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'Restart|ContextReset' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'BackgroundWork' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_background_work.go`
- `apps/backend/internal/task/service/background_work.go`
- `apps/backend/internal/task/repository/sqlite/background_work_settlement.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/handlers/background_work_handlers_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_process_replaced_test.go`
- `apps/backend/internal/orchestrator/background_work_process_replaced_test.go`
- `apps/backend/internal/task/service/background_work_replaced_test.go`

## Dependencies

None.

## Inputs

- [Process end](../../specs/agents/system-design/background-work.md)
- `apps/backend/internal/orchestrator/event_handlers_background_work.go`: `settleBackgroundWorkLocked` and the settle worker.

## Results

Passed on 2027-01-02. The lifecycle, orchestrator, service and repository tests
were written with the change and pass, as does `sqlguard`. The settlement runs
without the session lifecycle lock.

```json
[
 {
  "id": "replacement-settles",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: restart publishes only after a confirmed stop; only earlier rows of the session end; sqlguard passes",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "3b8c30951d8d1681f83b51c5327c8565cb062706d01827a34b6d86ea5debfacb",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-settle.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-settle.log": "6b150314c472f5674616258e05bccefc70a65b2e79188fa95d481b527e804c84"
  }
 },
 {
  "id": "replacement-settles",
  "attempt": 2,
  "observed": "2027-01-02: fixup rerun: orchestrator, lifecycle and sqlite background-work suites pass; service settlement asserts no exit code",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "3b8c30951d8d1681f83b51c5327c8565cb062706d01827a34b6d86ea5debfacb",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-settle-attempt2.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-lifecycle-attempt2.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sqlite-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-settle-attempt2.log": "bebfe97cbe2650aafc9f40b69e7556f977686c79d7c160f2349d8c894d12c47f",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-lifecycle-attempt2.log": "629ab487d386cb44e2ee70315b48cc46869ec13ab8cc6ffd6ed2c5081382ffa6",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sqlite-attempt2.log": "b904195f381b8f86f740f26dada017ec6b48522d5b847f666a5d9d48cb2c79ac"
  },
  "resolution": "Rerun after the refreshCommands call on replacement, the ordering assertion, and the unknown-outcome assertion."
 }
]
```
