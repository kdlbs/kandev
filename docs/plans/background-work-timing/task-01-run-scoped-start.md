---
id: "01-run-scoped-start"
specification_version: 1
title: "Keep the start time with its run"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-TIMING-001
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.1
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.2
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.3
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.5
system_design:
  - ../../specs/agents/system-design/background-work-timing.md
---

# Task 01: Keep the start time with its run

## Summary

Store and publish the start of the current run when a new run replaces an open
one. Keep the first recorded start for every other update. Store no finish when
Kandev learned the outcome after the fact, settled an async Claude subagent at
prompt end, or found a Copilot exit in a later shell read. Use the recorded event
time, not the replay time, for jobs recovered after a backend restart.

## In scope

- Replacement detection in the task service and a transient upsert signal.
- `applyReplayShellExit`: store the outcome without a finish time.
- `applyWorkloadObservationPrecedence`: when a late outcome refines an `ended`
  job to completed, failed or interrupted, drop the settlement finish. A job that
  already has such an outcome keeps its recorded finish, including an absent one.
- `claudeSubagentSettlementObservation`: report the completed state without a
  finish time. Foreground completion is unchanged.
- `copilotShellLaunch.settle`: when a shell-result read supplies the exit code,
  report the outcome and code without a finish time. A stop result and a native
  completion report keep theirs.
- Recovered events: forward `RecoveredActivityAt` from
  `buildAgentStreamEventData` on an optional serialized field. It must survive the
  JSON round trip in `orchestrator/watcher`. Use it for the start and finish that
  the orchestrator fills in. Live events keep the current time.
- Amend `AC-AGENTS-SUBAGENT-LIFECYCLE-003.7` and its system design to require
  completion without a timestamp for async subagents settled at prompt end.
  Update the Go and E2E assertions that require one. The shared E2E helper serves
  both kinds, so its expected finish depends on the scenario.
- In the browser store, clearing an omitted start when a known run ID changes,
  and clearing `finished_at` whenever an applied update omits it.

## Out of scope

- UI, schema changes, reopening terminal jobs, alias merge rules, and repair of
  stored rows.

## Acceptance

- A replacement run's start is returned by the write, detail read and list read.
- A job replayed after a backend restart keeps the times of its recorded events.
- Same-run updates, stale-run updates and a first run ID keep the stored start.
- Replayed outcomes, late outcomes, async Claude subagents and Copilot exits found
  by a read have no finish after the write, reads and repeated
  terminal observations. A finish observed while the job was open is unchanged.
  The browser never keeps times that the committed update dropped.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/idle_activity_replay_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_claude_subagents.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_subagent_settlement_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_handoff_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_background_shell_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_native_completion_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_shell.go",
    "apps/backend/internal/orchestrator/background_work_projection_test.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/claude_subagent_background_accounting_test.go",
    "apps/backend/internal/task/models/background_work.go",
    "apps/backend/internal/task/service/background_work.go",
    "apps/backend/internal/task/service/background_work_timing_test.go",
    "apps/backend/internal/task/repository/sqlite/background_work.go",
    "apps/web/lib/state/slices/session-runtime/session-runtime-background-work.ts",
    "apps/web/lib/state/slices/session-runtime/background-work-state.test.ts",
    "apps/web/e2e/tests/chat/subagent-background-work-helpers.ts",
    "apps/web/e2e/tests/chat/subagent.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subagent.spec.ts",
    "docs/specs/agents/requirements/background-work.md",
    "docs/specs/agents/requirements/subagent-provider-lifecycle.md",
    "docs/specs/agents/system-design/subagent-provider-lifecycle.md"
  ],
  "scenarios": [
    {
      "id": "stored-run-start",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.5"],
      "owner": "01-run-scoped-start",
      "setup": "Record a running job without a run ID, then its first run ID, each with a different start.",
      "action": "Repeat the first run with a later start, record a replacement run with its own start, then replay the first run. Repeat with a replacement that has no start.",
      "expected": "The original start survives until the replacement. The replacement start, or its absence, is then returned by write, detail and list, and the replay does not change it.",
      "check": "TestBackgroundWorkReplacementRunOwnsStartTime against the SQLite repository.",
      "surfaces": []
    },
    {
      "id": "late-outcome-finish",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.3", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.4"],
      "owner": "01-run-scoped-start",
      "setup": "Record three running jobs with a start. Leave one open, settle one to ended, and complete one with an observed finish.",
      "action": "Replay a shell exit for the open job, record a completed outcome for the ended job, then repeat a terminal observation with a finish for all three.",
      "expected": "The first two have their outcome and no finish. The third keeps its first observed finish. An ended job without an outcome keeps its settlement finish.",
      "check": "TestBackgroundWorkLateOutcomeHasNoFinishTime against the SQLite repository.",
      "surfaces": []
    },
    {
      "id": "async-subagent-finish",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.3", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.4"],
      "owner": "01-run-scoped-start",
      "setup": "Start async Claude subagents and a foreground Claude subagent.",
      "action": "End the launching prompt, resume a settled subagent, then reload.",
      "expected": "Each async subagent has one completed row with no finish, before and after the resume and reload. The foreground subagent keeps its observed finish.",
      "check": "claude_subagent_settlement_test.go, TestClaudePromptEndAfterForegroundIdleWithoutTransferSettlesAsyncSubagent, TestClaudeSubagentDurableProjectionSingleRowAndSettlement, and the desktop and phone subagent specs.",
      "surfaces": []
    },
    {
      "id": "copilot-exit-finish",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.3", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.4"],
      "owner": "01-run-scoped-start",
      "setup": "Launch Copilot background shells.",
      "action": "Read one after it exits, stop one, and complete one through the native report.",
      "expected": "All three keep their current outcome and exit code. Only the read exit has no finish.",
      "check": "copilot_background_shell_test.go and copilot_native_completion_test.go.",
      "surfaces": []
    },
    {
      "id": "recovered-event-times",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.1", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.2", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.3"],
      "owner": "01-run-scoped-start",
      "setup": "Record a job launch without a start and a normalized terminal update in the delivery journal, both an hour old.",
      "action": "Replay them through the lifecycle manager and check the published events. Pass such events through the event bus and watcher into the projection, then do the same with live events.",
      "expected": "The recovered job has the recorded start and finish. A finish supplied by the provider is unchanged. Live events use the current time.",
      "check": "TestIdleActivityDurableReplayUsesJournalTimeWithoutChangingPayload and TestBackgroundWorkRecoveredEventsKeepRecordedTimes.",
      "surfaces": []
    },
    {
      "id": "browser-run-start",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.4", "AC-AGENTS-BACKGROUND-WORK-TIMING-001.5"],
      "owner": "01-run-scoped-start",
      "setup": "Load a running job with a run ID and start into the session runtime store.",
      "action": "Apply a same-run update without a start, then a replacement update without a start. Separately, apply a completed update without a finish to an ended job that has one.",
      "expected": "The same-run update keeps the start. The replacement clears both times. The completed job has no finish.",
      "check": "background-work-state.test.ts.",
      "surfaces": []
    }
  ]
}
```

## Verification

The most consequential failure is resetting the start when a run ID first
arrives for a job already on screen. The stored-run scenario covers it.

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -run 'Background|CodexReplayExit' ./internal/task/service ./internal/task/repository/sqlite)
(cd apps/backend && go test -trimpath -run 'IdleActivity|DurableReplay|DeliveryReplay' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -run 'ClaudeSubagent|ClaudePromptEnd|CopilotBackgroundShell|CopilotNativeShellCompletion' ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -run 'Background|CodexReplayExit|Monitor|OMP|ClaudeSubagent' ./internal/orchestrator)
(cd apps/web && pnpm exec vitest run lib/state/slices/session-runtime/background-work-state.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/subagent.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-subagent.spec.ts)
```

PostgreSQL runs the same upsert text. Confirm its CI job covers
`background_work_postgres_test.go` at the PR head.

## Files likely touched

- The files listed in `inputs`.

## Dependencies

None.

## Risks

- `upsertBackgroundWorkloadTx` binds arguments by position. Add the new argument
  in the order of its placeholder.

## Parallelism

`sequential`

## Inputs

- [Run-scoped start](../../specs/agents/system-design/background-work-timing.md#run-scoped-start).
- The `ClearCommand` path and `background_work_command_write_race_test.go`.

## Results

Implemented on 2026-12-30. Each new regression was seen failing first:

- Service: the replacement kept the 09:00 start, and the replayed exit had a
  finish.
- ACP: async settlement and the Copilot read exit had a finish.
- Lifecycle and orchestrator: the replayed launch had no recorded time, and the
  recovered job started at the replay time, one hour late.
- Browser store: the replacement kept the old start, and the late outcome kept
  the settlement finish.

`TestClaudeSubagentDurableProjectionSingleRowAndSettlement` passed on its first run
because its fixture now sends the new observation. The adapter tests own that
failure. The first complete service run failed because the shell still pointed at
a stopped PostgreSQL server. It passed without that variable.

The existing PostgreSQL background-work tests passed against a disposable local
PostgreSQL 18 server. No test exercises a replaced start on PostgreSQL.

`scripts/lint-go-changed` timed out after 20 minutes, so Go lint is left to CI.

The unchanged alias merge can still copy a settlement finish from an `ended`
duplicate to a completed one. Alias merge rules are out of scope.

```json
[
  {
    "id": "stored-run-start",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "The original start survived the first run ID, repeated updates and a stale replay. A replacement start, or its absence, was returned by write, detail and list.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-service.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red1.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-service.log": "f53f89f64ebd3608433365dab14a2a20773e64129d125d3ee1975f2e29ae0c44",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red1.log": "d11ff35a8eeb5704da3fdbdeb1cea59a2d1cf737cda787d06047f2cae6a8eaca"
    },
    "verdict": "pass"
  },
  {
    "id": "late-outcome-finish",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "The replayed and late outcomes had no finish, also after a repeated terminal observation. The observed finish and the settlement finish of an ended job were kept.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-service.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red1.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-service.log": "f53f89f64ebd3608433365dab14a2a20773e64129d125d3ee1975f2e29ae0c44",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red1.log": "d11ff35a8eeb5704da3fdbdeb1cea59a2d1cf737cda787d06047f2cae6a8eaca"
    },
    "verdict": "pass"
  },
  {
    "id": "async-subagent-finish",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "Async subagents had one completed row without a finish after settlement, resume and reload. Foreground subagents kept a finish. Desktop 4 passed, phone 4 passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-acp.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-orchestrator.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-e2e-desktop.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-e2e-phone.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-acp.log": "8c39050a13541c0154b458f917a9ffecb33b744bd5baff4a24ec5edf567dc4b0",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-orchestrator.log": "74b664c686beba161a79acd3fd5dfe6f1c1004f06cc02778d006ee7ded9349b2",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-e2e-desktop.log": "c62d3f34314816bf5d4ebb9bd573a54bee1a60f2b2ba56b1885a8873212ca95c",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-e2e-phone.log": "1813e7356b94f2fef5ae2057a3a3bfee5a59bdf37a5241f5c4683ce0e0dc460a",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red2.log": "c47f768fa63cd77fc74a924d1b1ba1d812f61c7c1fada2c29ff2d9cddbbce721"
    },
    "verdict": "pass"
  },
  {
    "id": "copilot-exit-finish",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "A read exit had its exit code and no finish. A stop and a native report had a finish.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-acp.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-acp.log": "8c39050a13541c0154b458f917a9ffecb33b744bd5baff4a24ec5edf567dc4b0",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red2.log": "c47f768fa63cd77fc74a924d1b1ba1d812f61c7c1fada2c29ff2d9cddbbce721"
    },
    "verdict": "pass"
  },
  {
    "id": "recovered-event-times",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "Replayed journal events were published with their recorded times. After the event bus and watcher, the job had the recorded start and finish. A provider finish was unchanged and live events used the current time.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-lifecycle.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-orchestrator.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red3.log",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red4.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-lifecycle.log": "76e1b54214e717246c83a5c7ddc57bea20a58580d076faf1158964f654b23ec0",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-orchestrator.log": "74b664c686beba161a79acd3fd5dfe6f1c1004f06cc02778d006ee7ded9349b2",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red3.log": "28e0b4d377b4d76b8a5cc13e81514421b0177f14c19a2cc842f63e9f2797c8e6",
      "~/.cache/kdev-control/runs/background-work-timing-20261230/red4.log": "ede79d478488fb617a84886ffc46baae1f176a6783c041a8eb4431ada729002a"
    },
    "verdict": "pass"
  },
  {
    "id": "browser-run-start",
    "attempt": 1,
    "revision": "239e4319da8 with uncommitted changes",
    "digest": "dff88f02fe7371f0b7e24c2d39ad4c3c82a35efaba0b842e3bbb03735d7a2449",
    "observed": "A same-run update and a first run ID kept the start. A replacement cleared both times. A late outcome cleared the settlement finish. 19 tests passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-store.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261230/t1-store.log": "b2cb50572e99e91022c273a5ca2cb2c85bd63b0f99266e408998e71a3920c826"
    },
    "verdict": "pass"
  }
]
```
