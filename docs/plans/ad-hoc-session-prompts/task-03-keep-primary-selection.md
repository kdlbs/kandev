---
id: "03-keep-primary-selection"
title: "Keep the chosen primary session and restore helper launch defaults"
status: done
wave: 3
depends_on: ["02-managed-delivery"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-001
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-002
system_design:
  - ../../specs/tasks/system-design/ad-hoc-session-prompts.md
acceptance_criteria:
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-001.6
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.3
  - AC-TASKS-AD-HOC-SESSION-PROMPTS-002.6
---

# Task 03 - Keep the chosen primary session and restore helper launch defaults

## Summary

Fix two regressions from the direct-launch work. A promptless step entry moved
primary away from an ad hoc session. A helper launch without a profile no
longer resolved the step or workflow default.

## In scope

- Record the managed recipient without changing an ad hoc primary when the
  entered step has no automatic start.
- Resolve the launch default when a helper launch names no profile.
- Keep the Office recovery guidance in the helper launch error.

## Out of scope

Steps that start an agent or create a session for a different profile still
make that session primary.

## Acceptance

- A move to a promptless step leaves the ad hoc session primary.
- A helper launch without a profile uses the launch default.
- An Office helper launch returns the start or wake guidance.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator/... ./internal/mcp/handlers)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/session-tab-management.spec.ts
```

## Files likely touched

- apps/backend/internal/orchestrator/workflow_adhoc_primary.go
- apps/backend/internal/orchestrator/event_handlers_workflow.go
- apps/backend/internal/orchestrator/task_operations.go
- apps/backend/internal/orchestrator/session_launch.go
- apps/backend/internal/orchestrator/workflow_session_target.go
- apps/backend/internal/task/repository/sqlite/session_primary.go

## Dependencies

02-managed-delivery supplies managed recipient selection.

## Parallelism

sequential

## Inputs

The linked design and the spawn binding test fixtures.

## Results

The orchestrator and MCP handler packages passed. The primary session browser
test passed 8 of 8 repeats on desktop.

Follow-up verification split reviewer binding, parking cleanup and task
publication into a helper that runs after the admission lock is released.
The orchestrator complexity check and focused workflow session tests passed.
The primary star survived a board update in both desktop repetitions.
