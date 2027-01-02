---
id: "04-cancelled-child-outcome"
specification_version: 1
title: "Show cancelled native children as stopped"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-007
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-LIFECYCLE-007.1
  - AC-AGENTS-SUBAGENT-LIFECYCLE-007.2
system_design:
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
---

# Task 04: Show cancelled native children as stopped

## Summary

Read the stop reason of an idle native child, so a cancelled child is not shown
as completed.

## In scope

- `cancelled` tool status and `interrupted` run state for an idle, cancelled
  child with no background work.

## Out of scope

- Other stop reasons, replayed frames and other adapters.

## Acceptance

- A live cancelled child shows as stopped on its card and job.
- A child with background work stays running.


## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/subagent_cancelled_test.go"], "scenarios": [{"id": "cancelled-child", "ac": ["AC-AGENTS-SUBAGENT-LIFECYCLE-007.1", "AC-AGENTS-SUBAGENT-LIFECYCLE-007.2"], "owner": "04-cancelled-child-outcome", "setup": "live native child states: cancelled, end_turn and cancelled with background work", "action": "project each state", "expected": "only the cancelled child without background work is cancelled and interrupted", "check": "acpv2 Go tests", "surfaces": []}]}
```

## Verification

Write the tests first and confirm that they fail for the stated reason.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/subagent_cancelled_test.go`

## Dependencies

None.

## Inputs

- [Native ACP child cancellation](../../specs/agents/system-design/subagent-provider-lifecycle.md#native-acp-child-cancellation)
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`: `projectSubagent`.

## Results

Passed on 2027-01-02. The cancelled cases failed before the change and the
adapter package passes after it.

```json
[
 {
  "id": "cancelled-child",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: adapter package passes, including the cancelled, ended and background cases",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "d0aa6de99dab5e913a1740be9fc061896994411012fb6e019060e7ea74558f94",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2.log": "7d0543a54552c6407e0c29e2c826fd3adc5e4187aff544738c279c3758496ade"
  }
 }
]
```
