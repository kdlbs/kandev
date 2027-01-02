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
  child whose background work is reported empty. An absent background field is
  unknown and claims no status.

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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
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
  "digest": "fab9f1ed2d43c2986c1675e2125bf16e3d666b7734693b3427ac01d7fb6f030b",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2.log": "7d0543a54552c6407e0c29e2c826fd3adc5e4187aff544738c279c3758496ade"
  }
 },
 {
  "id": "cancelled-child",
  "attempt": 2,
  "observed": "2027-01-02: fixup rerun: adapter package passes with an absent background field now unknown rather than cancelled",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "fab9f1ed2d43c2986c1675e2125bf16e3d666b7734693b3427ac01d7fb6f030b",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2-attempt2.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-acpv2-attempt2.log": "50b94ac3f8ee1f511ecc666c59dd01a0a9fb90976cd0ef6e18d8a5160c520c9a"
  },
  "resolution": "Rerun after an absent background field became unknown instead of cancelled."
 }
]
```
