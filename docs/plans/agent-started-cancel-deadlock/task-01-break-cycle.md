---
id: "01-break-cycle"
title: "Break the cancellation cycle"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.12
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Task 01: Break the cancellation cycle

## Acceptance

1. Stop on an agent-started turn returns while the ready subscriber waits on it.
2. A confirmed turn end does not retire the agent process.
3. Retirement still rejects callbacks from the stopped process.

## Verification

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle)
git diff --check
```

## Results

Both new tests failed before the change with "cancellation deadlocked against
the agent.ready publication" and passed after it.
