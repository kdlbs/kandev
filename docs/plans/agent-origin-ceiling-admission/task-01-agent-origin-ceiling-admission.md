---
id: "01-agent-origin-ceiling-admission"
title: "Admit agent-requested starts as automatic"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.13
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# Task 01: Admit agent-requested starts as automatic

## Summary

Mark the launch requests of an MCP-created task's auto-start as agent-requested
and admit them through the session ceiling as automatic, including replay.

## In scope

- `LaunchSessionRequest.Origin` set to `LaunchOriginAutomatic` (server-only),
  honored by `launchOriginForActivation` and `agentLaunchOrigin`.
- A server-only `AgentRequested` marker for direct MCP task starts, persisted in
  the sessionless `start` payload and restored on replay. Replay skips the
  workflow auto-start step check for this request while retaining task, entry,
  route, ownership, and terminal-PR checks.
- `launchStart`, `launchStartCreated`, and `launchInitialCreatePrompt` pass the
  automatic origin; `startCreatedSessionOptions.origin` drives seam 2 admission
  and manual creation authority. The `start_created` payload preserves the
  initial-create-prompt state and omits an unset origin for legacy equivalence.
- `launchAutoStartTask` marks its prepare, start, and start-created requests.
- Deferred initial-create responses keep their session ID and queued
  activation disposition.

## Out of scope

`spawn_session`, message follow-up resumes, recovery continuations, and the
user manual override.

## Verification

Commands run for this fixup and their results are recorded below.

```sh
(cd apps/backend && go test ./internal/orchestrator -run 'TestEvaluateCeilingStartDropReasons_AgentRequestedStartIgnoresWorkflowAutoStartEligibility|TestLaunchSession_AgentRequestedStartReplaysWithoutWorkflowAutoStartAction|TestInitialCreatePrompt_DeferredReturnsQueuedSessionResponse|TestInitialCreatePrompt_DeferredReplayArmsRoutedPassthroughEvidence|TestDrainDeferredCeilingLaunches_StillDeferredThenSucceedsOnceSlotFrees|TestSeam2StartCreatedPayloadPreservesInitialCreateAndOmitsEmptyOrigin')
(cd apps/backend && go test ./internal/mcp/handlers -run 'TestLaunchAutoStartTask')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

- Results:
  - Focused orchestrator regressions passed (`ok`, 1.436s).
  - MCP handler request marker test passed (`ok`, 0.353s).
  - `list-docs.py validate` passed (471 decisions and 2,158 specifications).
  - `lint-spec-files.py --all` passed.
  - `git diff --check` passed.
