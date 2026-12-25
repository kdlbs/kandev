---
id: "01-replay-prompt-ensure-dispatch-only"
title: "Replay prompt_ensure dispatch-only"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.5
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# Task 01: Replay prompt_ensure dispatch-only

## Summary

The ceiling sweep must not wait for an agent turn when it replays a
`prompt_ensure` record.

## In scope

- Pass `dispatchOnly=true` from `replayCeilingLaunchPromptEnsure`.
- Derive `dispatchOnly=true` in `StartSessionForWorkflowStep` when invoked for a
  `CeilingLaunchWorkflowStepEnsure` replay.
- Ignore `dispatch_only` in `ceilingDeferralsEquivalentForAdmission` for
  `prompt_ensure` records so a stored `dispatch_only=false` payload reconciles
  on repeat refusal instead of raising `ErrCeilingLaunchConflict`.
- Add replay tests for `prompt_ensure` dispatch-only, `prompt_ensure`
  re-refusal reconciliation, and `workflow_step_ensure` dispatch-only.

## Out of scope

Sweep concurrency, retry ordering, and non-deferred prompt callers.

## Acceptance

- A replayed `prompt_ensure` or `workflow_step_ensure` reaches the provider
  with dispatch-only set.
- A capacity re-refusal of a stored `dispatch_only=false` `prompt_ensure`
  reconciles without conflict and updates the stored reason and population.
- The replay reports success and existing ceiling replay tests pass.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'Test(Ceiling|ReplayCeiling|DrainDeferredCeiling|ClaimCeiling|ClearCeiling|PromptTask_|StartSessionForWorkflowStep|TryEnsureExecution|QueueAutoStart|WorkflowEntryDispatch|ValidateCeilingEntry)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- apps/backend/internal/orchestrator/ceiling_replay.go
- apps/backend/internal/orchestrator/ceiling_entry.go
- apps/backend/internal/orchestrator/task_operations.go
- apps/backend/internal/orchestrator/ceiling_boot_deadlock_test.go
- docs/specs/agents/requirements/session-concurrency-ceiling.md
- docs/specs/agents/system-design/session-concurrency-ceiling.md

## Dependencies

None.

## Risks

A turn failure after dispatch settles through the session error path instead
of the sweep.

## Parallelism

`sequential`

## Inputs

- REQ-AGENTS-SESSION-CEILING-001 and the linked system design.
- Live goroutine dumps showing the sweeper in `waitForPromptDone`.

## Results

- RED: the new test failed on the original code; the replay reached the
  provider with dispatch-only unset.
- GREEN:
  - `go test -C apps/backend -trimpath ./internal/orchestrator -run 'Test(Ceiling|ReplayCeiling|DrainDeferredCeiling|ClaimCeiling|ClearCeiling|PromptTask_|StartSessionForWorkflowStep|TryEnsureExecution|QueueAutoStart|WorkflowEntryDispatch|ValidateCeilingEntry)' -count=1`
    passed all existing and `prompt_ensure` tests (only the new
    `TestCeilingReplayWorkflowStepEnsureDispatchesWithoutWaitingForTurn`
    needed route/binding setup).
  - After seeding the route/binding fixture,
    `go test -C apps/backend -trimpath ./internal/orchestrator -run 'TestCeilingReplay(PromptEnsure|WorkflowStepEnsure)' -count=1 -v`
    passes all three replay regression tests (`0.251s`).
  - `python3 scripts/list-docs.py validate` and
    `python3 scripts/lint-spec-files.py --all` pass.
