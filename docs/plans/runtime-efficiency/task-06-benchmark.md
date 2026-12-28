---
id: "06-benchmark"
specification_version: 1
title: "Measure concurrent task cost and foreground recovery"
status: paused
pause_reason: "Accepted open items: one candidate checkpoint timeout at 40 tasks and inconclusive latency. No further verification was requested."
wave: 2
depends_on: ["01-focus","02-scans","03-writer","04-catalog","05-maintenance"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.1
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.2
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.3
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.4
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.5
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.6
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 06: Measure concurrent task cost and foreground recovery

## Summary

Deliver a repeatable comparison runner for isolated debug builds. Also exercise the real browser focus lifecycle on desktop and phone with managed mock-agent fixtures. Follow the paired procedure in the manifest.

## In scope

Open, hide, switch and restore views, send numbered prompts, change files while hidden, complete turns, delete a sibling and restart. Compare steady state and burst windows.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- At 20 and 40 tasks the median periodic starts and total CPU decrease. No missing or duplicate messages, additional checkpoint failures, suppressed diagnostics or stale visible changes after reconnect. Record all sizes and latency distributions.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/domains/session/use-task-focus.ts",
    "apps/web/hooks/domains/session/use-task-focus.test.ts",
    "apps/web/lib/ws/client.ts",
    "apps/backend/internal/gateway/websocket/hub_session_mode.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_subscription.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_subscription_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status.go",
    "apps/backend/internal/agentctl/server/process/workspace_poll_mode.go",
    "apps/backend/internal/agentctl/server/process/manager_poll_mode_inherit_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_monitor.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_poll.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_untracked.go",
    "apps/backend/internal/agentctl/server/process/workspace_tracker.go",
    "apps/backend/internal/agentctl/server/process/workspace_poll_backoff_test.go",
    "apps/backend/internal/common/subproc/admission.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/task_delete_pressure_test.go",
    "apps/backend/internal/db/durability_barrier.go",
    "apps/backend/internal/agent/discovery/discovery.go",
    "apps/backend/internal/agent/discovery/discovery_test.go",
    "apps/backend/internal/agent/settings/controller/agent_discovery.go",
    "apps/backend/internal/agent/settings/controller/agent_discovery_test.go",
    "apps/backend/internal/agent/settings/handlers/handlers.go",
    "apps/backend/internal/analytics/service/usage_history_worker.go",
    "apps/backend/internal/analytics/service/usage_history_worker_test.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_batches.go",
    "apps/backend/internal/task/deliveryretention/worker_batches_test.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/task/statussummary/projector_contention_test.go",
    "apps/web/e2e/tests/task/runtime-efficiency.spec.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/tests/task/mobile-runtime-efficiency.spec.ts",
    "scripts/runtime-efficiency.py",
    "apps/backend/internal/agentctl/server/process/manager_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_diagnostics.go",
    "apps/backend/internal/gateway/websocket/hub_session_mode_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_poll_admission_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status_concurrency_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_index_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_test.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/agent/settings/controller/controller_test.go",
    "apps/backend/internal/agent/discovery/host_cli_sweep_budget_test.go",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_test.go",
    "apps/backend/internal/task/deliveryretention/worker_productive_test.go",
    "apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go"
  ],
  "scenarios": [
    {
      "id": "benchmark-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.1",
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.2",
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.3",
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.4",
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.5",
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.6"
      ],
      "owner": "06-benchmark",
      "setup": "Same seed and debug configuration for base and candidate with 1, 5, 10, 20 and 40 task worktrees.",
      "action": "Open, hide, switch and restore views, send numbered prompts, change files while hidden, complete turns, delete a sibling and restart. Compare steady state and burst windows.",
      "expected": "At 20 and 40 tasks the median periodic starts and total CPU decrease. No missing or duplicate messages, additional checkpoint failures, suppressed diagnostics or stale visible changes after reconnect. Record all sizes and latency distributions.",
      "check": "runtime-efficiency via Verification commands. A quiet run may conceal broken delivery. Match completed work, debug sentinel records and independent persisted readback. Keep raw samples outside the repository and summarize comparable runs.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "integrated"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.6, use the scenario above. A quiet run may conceal broken delivery. Match completed work, debug sentinel records and independent persisted readback. Keep raw samples outside the repository and summarize comparable runs. Use both browser projects for behavioral evidence. No rendered layout changes.

```bash
python3 scripts/runtime-efficiency.py --base 8999931fd77f580b8f8fae75fd9012e868e2348c --candidate working-tree --tasks 1,5,10,20,40 --pairs 3 --debug
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/runtime-efficiency.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-runtime-efficiency.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/task/runtime-efficiency.spec.ts`
- `apps/web/e2e/tests/task/mobile-runtime-efficiency.spec.ts`
- `scripts/runtime-efficiency.py`

## Dependencies

01-focus, 02-scans, 03-writer, 04-catalog, 05-maintenance

## Risks

A quiet run may conceal broken delivery. Match completed work, debug sentinel records and independent persisted readback. Keep raw samples outside the repository and summarize comparable runs.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Runs used base `8999931fd77f` and the working tree, debug logging on, on a 12-CPU
host shared with other work (load 22-75).

On 2026-12-28 the user accepted the two open items below and asked for no further
verification. Neither is resolved. A later rerun was stopped before completion.

Each cell is base then candidate. Git starts and CPU seconds are each the median of
three runs. Latency is the pooled p50 in milliseconds.

| Tasks | Periodic Git starts | Runtime CPU s | Task open | Send to persisted |
|---|---|---|---|---|
| 1 | 153 / 151 | 168 / 164 | 3780 / 2995 | 538 / 429 |
| 5 | 451 / 156 | 291 / 223 | 3782 / 4650 | 490 / 591 |
| 10 | 912 / 165 | 367 / 261 | 3834 / 5416 | 531 / 648 |
| 20 | 1696 / 172 | 679 / 341 | 7004 / 6441 | 821 / 785 |
| 40 | 3253 / 189 | 1233 / 612 | 6874 / 4381 | 1111 / 1228 |

- Periodic Git starts and total CPU fell at 20 and 40 tasks in every pair.
- Completed runs had 31 of 31 checkpoints. Their log-loss value was a string scan of
  the backend log and their debug check counted the whole file, so neither shows that
  diagnostics were complete in the measured windows.
- **Open: one checkpoint failure.** The first candidate run at 40 tasks, pair 0,
  ended after `runtime-check-024` with 25 of 26 checkpoints. The turn-start request
  to agentctl exceeded its deadline. A second attempt and both other candidate runs
  at 40 tasks passed; all three base runs passed. The cause is not established.
- **Open: latency.** Candidate p50 was higher at 5 and 10 tasks, and send latency
  slightly higher at 40. Host load varied within and between pairs, so
  `scripts/runtime-efficiency.py` load gating would mark the comparison inconclusive.
  Rerun on a quiet host before drawing a conclusion.
- Peak memory showed no consistent change.
- The runs were collected across several invocations. Sampler process-exit and
  restart faults were fixed between them, and completed samples were reused.
- After code review the journey now checks the restored Changes view per session,
  and the sampler reads sink-loss counters and per-window debug records. Both browser
  specs passed with these checks, and one two-task smoke sample reported no losses.
  The table above was not remeasured.
- The PR review fixup changes monitor handling of admission pressure, the update-status
  eligibility lookup and the availability broadcast wait. None of these was remeasured,
  so the table describes the candidate before them.
- Acceptance 001.6 requires no additional checkpoint failures. The recorded timeout
  violates that wording, so the work order is paused rather than done.
- Raw samples stay outside the repository, as the risks section requires. This table is
  the recorded summary of them.

Evidence is under `~/.cache/kdev-control/runs/`: samples in
`runtime-efficiency-pkiv0tvs/` and `runtime-efficiency-tzbd71ly/`, and the failed
log at `runtime-efficiency-0372/failed-40-0-candidate.log`.

## Resume

```json
{
  "progress": "Paired benchmark runs and both browser journeys are recorded. The PR review fixup changed backend code that was not remeasured. The work order is paused with its accepted open items.",
  "files": "docs/plans/runtime-efficiency/task-06-benchmark.md and the Task 06 checkbox in plan.md. Raw benchmark samples stay under ~/.cache/kdev-control/runs/, outside the repository.",
  "evidence": "Results table above: three paired runs per size, base 8999931fd77f against the working tree, debug logging on. After the fixup, the agentctl process package, settings controller and discovery packages passed under a clean environment, including the new admission-pressure regression test. Scoped Go lint reported 0 issues.",
  "remaining": "Acceptance 001.6 still has one candidate checkpoint timeout at 40 tasks (first candidate run, pair 0) and inconclusive latency at 5 and 10 tasks. The user accepted both and asked for no further verification.",
  "next": "Resume only if the user asks for a quiet-host rerun or the checkpoint timeout investigation. Then set status to done and replace this section with a fresh Results block."
}
```
