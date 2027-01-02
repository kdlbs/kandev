---
id: "01-retire-terminal-background-work"
specification_version: 1
title: "Retire terminal background work from idle accounting"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-IDLE-PARKING-001
acceptance_criteria:
  - AC-EXECUTORS-IDLE-PARKING-001.2
  - AC-EXECUTORS-IDLE-PARKING-001.12
system_design:
  - ../../specs/executors/system-design/idle-runtime-parking.md
---

# Task 01: Retire terminal background work from idle accounting

## Summary

Clear the orchestrator's execution-scoped background-work guard when an ACP v2
provider reports a terminal workload observation, including replayed shell exits.

## In scope

- Retire the single registration matching a terminal background-work observation
  by work identity or source call identity within the reporting execution.
- Keep completion identity per execution so reordered launch completion does not
  restore finished work.
- Publish foreground activity and active subagent count like the existing
  background-complete path.

## Out of scope

- Provider adapters, persistence schema, UI, and idle policy changes.
- Treating unknown workload liveness as completion.

## Acceptance

1. A terminal ACP v2 background-shell observation makes a settled session an
   idle-suspension candidate; completing one of two shells keeps it excluded
   until both are terminal.
2. Duplicate unchanged events, late events from another execution, and terminal
   observations before launch completion do not leave a stale registration or
   clear unrelated work.
3. Replayed shell exits clear matching accounting, subagent unknown state keeps
   the guard, and activity publications match the existing completion path.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/turn_activity.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/background_work_acpv2_terminal_test.go",
    "docs/specs/executors/requirements/idle-runtime-parking.md",
    "docs/specs/executors/system-design/idle-runtime-parking.md"
  ],
  "scenarios": [
    {
      "id": "v2-terminal-releases-idle-suspension",
      "owner": "01-retire-terminal-background-work",
      "ac": ["AC-EXECUTORS-IDLE-PARKING-001.2", "AC-EXECUTORS-IDLE-PARKING-001.12"],
      "setup": "Register an ACP v2 background shell launch in an idle-suspension-enabled workspace fixture.",
      "action": "Deliver a terminal BackgroundWorkUpdated observation for that shell.",
      "expected": "The in-memory guard clears, the session leaves known work, and the idle scan calls SuspendIdle for its execution.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestACPv2TerminalShellObservationAllowsIdleSuspension$' -count=1)",
      "surfaces": []
    },
    {
      "id": "only-matching-work-and-publication",
      "owner": "01-retire-terminal-background-work",
      "ac": ["AC-EXECUTORS-IDLE-PARKING-001.2", "AC-EXECUTORS-IDLE-PARKING-001.12"],
      "setup": "Register two background shells in one execution and separately register two subagents, including one registration whose work ID differs from the observation identity.",
      "action": "Deliver terminal observations for one shell, one aliased shell, and for each subagent in turn.",
      "expected": "Only the matching sibling retires; idle suspension stays excluded until both shells finish; activity and active subagent count publish like the existing completion path.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestACPv2TerminalObservationRetiresOnlyMatchingWork|TestACPv2TerminalObservationPublishesActivityAndSubagentCount|TestACPv2TerminalObservationMatchesSourceCallWhenWorkIDDiffers)$' -count=1)",
      "surfaces": []
    },
    {
      "id": "duplicates-identity-and-ordering",
      "owner": "01-retire-terminal-background-work",
      "ac": ["AC-EXECUTORS-IDLE-PARKING-001.12"],
      "setup": "Register shells and subagents, deliver duplicate unchanged observations, a late observation from another execution, an execution-less observation, an identity-less observation, and terminal evidence before launch completion or launch registration; then rotate executions or start a new run with a reused call ID or work ID.",
      "action": "Apply each ordering, identity, and scope case through the stream event handler.",
      "expected": "Duplicates still clear memory; foreign, execution-less, identity-less and predecessor events do not retire current or sibling work; terminal evidence that names no launch call and arrives before launch registration blocks that work ID; a duplicate of a matched report and a matched completion both allow a new run with a reused work ID; successors can register and settle.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestACPv2TerminalObservationClearsAccountingWhenRecordUnchanged|TestACPv2TerminalObservationRespectsExecutionScope|TestACPv2TerminalObservationWithoutIdentityDoesNotRetireOldest|TestACPv2TerminalObservationBeforeLaunchCompletionDoesNotStick|TestACPv2CompletionIdentityDoesNotBlockSuccessorExecution|TestACPv2TerminalObservationBeforeLaunchRegistrationBlocksWorkID|TestACPv2MatchedCompletionAllowsNewRunWithReusedWorkID)$' -count=1)",
      "surfaces": []
    },
    {
      "id": "replay-and-subagent-state",
      "owner": "01-retire-terminal-background-work",
      "ac": ["AC-EXECUTORS-IDLE-PARKING-001.12"],
      "setup": "Persist a running shell row and register its in-memory accounting; separately register a subagent.",
      "action": "Replay a terminal shell exit, then deliver unknown followed by completed subagent observations.",
      "expected": "Replay clears matching accounting; unknown leaves the subagent guard and count set; completed clears both.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestCodexACPv2ReplayShellExitClearsBackgroundAccounting|TestACPv2UnknownSubagentObservationKeepsAccounting)$' -count=1)",
      "surfaces": []
    },
    {
      "id": "existing-completion-paths",
      "owner": "01-retire-terminal-background-work",
      "ac": ["AC-EXECUTORS-IDLE-PARKING-001.2"],
      "setup": "Register ACP v1 background work and deliver the existing background_complete and terminal tool-update observations; deliver a Codex replay exit.",
      "action": "Run existing completion and replay tests alongside the new package.",
      "expected": "Existing ACP v1 background_complete FIFO and identified retirement, ACP v1 terminal tool updates, and Codex replay delivery retain their behavior.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^(TestClaudeBackgroundTerminalExitRetiresExactAccounting|TestBackgroundCompletion_.*|TestCodexReplayExitDelivery)$' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

From the repository root:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -run 'TestACPv2Terminal|TestACPv2Unknown|TestCodexACPv2Replay' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/turn_activity.go apps/backend/internal/orchestrator/event_handlers_background_work.go apps/backend/internal/orchestrator/event_handlers_streaming.go apps/backend/internal/orchestrator/background_work_acpv2_terminal_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/turn_activity.go`
- `apps/backend/internal/orchestrator/event_handlers_background_work.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/background_work_acpv2_terminal_test.go`

## Dependencies

None.

## Risks

- A stale completion identity must not block a successor execution that reuses
  the provider's local tool-call ID; the execution-scoped regression covers it.
- An observation without a work or source-call identity must never fall back to
  FIFO retirement; the two-shell negative case covers it.

## Parallelism

`sequential`

## Inputs

- [Idle runtime parking requirements](../../specs/executors/requirements/idle-runtime-parking.md)
- [Idle runtime parking design](../../specs/executors/system-design/idle-runtime-parking.md)
- Existing completion-path tests used by the regression scenario.

## Results

Implemented the observation completion path, execution-scoped completion guard,
and replay retirement with all scenario checks passing.

```json
[
  {
    "id": "v2-terminal-releases-idle-suspension",
    "attempt": 1,
    "revision": "e1792bef62 + branch changes",
    "observed": "Terminal ACP v2 shell observation cleared the guard and the idle scan called SuspendIdle once for the execution. Regression failed before the fix.",
    "digest": "ef2b78c8c1a05376cda252b70a94c18125c26b436eafa95d5efd8861dc5b94f1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acpv2-idle-background-work/verification.md"
    ],
    "sha256": {
      "docs/plans/acpv2-idle-background-work/verification.md": "e92e5b77a085cfdc96df1c64f77fae6935977019c8f2a8df0678e07e8b062602"
    }
  },
  {
    "id": "only-matching-work-and-publication",
    "attempt": 1,
    "revision": "e1792bef62 + branch changes",
    "observed": "One of two shells retired while the sibling kept the idle guard set; both shell and aliased source-call observations retired; subagent count and foreground activity published on intermediate and final completion.",
    "digest": "ef2b78c8c1a05376cda252b70a94c18125c26b436eafa95d5efd8861dc5b94f1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acpv2-idle-background-work/verification.md"
    ],
    "sha256": {
      "docs/plans/acpv2-idle-background-work/verification.md": "e92e5b77a085cfdc96df1c64f77fae6935977019c8f2a8df0678e07e8b062602"
    }
  },
  {
    "id": "duplicates-identity-and-ordering",
    "attempt": 1,
    "revision": "e1792bef62 + branch changes",
    "observed": "Unchanged duplicate, pre-launch and work-ID pre-registration observations cleared or blocked memory; foreign, execution-less and identity-less events preserved work; predecessor completion identity did not block a successor execution, and a matched completion allowed a new run with a reused work ID.",
    "digest": "ef2b78c8c1a05376cda252b70a94c18125c26b436eafa95d5efd8861dc5b94f1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acpv2-idle-background-work/verification.md"
    ],
    "sha256": {
      "docs/plans/acpv2-idle-background-work/verification.md": "e92e5b77a085cfdc96df1c64f77fae6935977019c8f2a8df0678e07e8b062602"
    }
  },
  {
    "id": "replay-and-subagent-state",
    "attempt": 1,
    "revision": "e1792bef62 + branch changes",
    "observed": "Replayed shell exit cleared the in-memory registration; unknown subagent state kept the guard and completed state cleared it.",
    "digest": "ef2b78c8c1a05376cda252b70a94c18125c26b436eafa95d5efd8861dc5b94f1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acpv2-idle-background-work/verification.md"
    ],
    "sha256": {
      "docs/plans/acpv2-idle-background-work/verification.md": "e92e5b77a085cfdc96df1c64f77fae6935977019c8f2a8df0678e07e8b062602"
    }
  },
  {
    "id": "existing-completion-paths",
    "attempt": 1,
    "revision": "e1792bef62 + branch changes",
    "observed": "Existing ACP v1 background_complete, ACP v1 terminal tool-update accounting, and Codex replay delivery tests passed.",
    "digest": "ef2b78c8c1a05376cda252b70a94c18125c26b436eafa95d5efd8861dc5b94f1",
    "verdict": "pass",
    "evidence": [
      "docs/plans/acpv2-idle-background-work/verification.md"
    ],
    "sha256": {
      "docs/plans/acpv2-idle-background-work/verification.md": "e92e5b77a085cfdc96df1c64f77fae6935977019c8f2a8df0678e07e8b062602"
    }
  }
]
```
