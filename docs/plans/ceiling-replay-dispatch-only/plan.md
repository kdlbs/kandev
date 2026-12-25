---
created: 2026-12-10
status: done
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
legacy_specs: []
---

# Implementation Plan: Ceiling replay dispatches without waiting for the turn

## Overview

One goroutine runs the ceiling sweep. A `prompt_ensure` replay passed the
stored `dispatch_only` value to `promptTask`. Workflow auto-start records
`dispatch_only=false`, so the replay waited in `waitForPromptDone` for the
whole agent turn. Goroutine dumps from a live instance showed the sweeper
blocked there for more than ten minutes. During that time, deferred launches,
idle queue drains, and deferral expiry stopped for every other task.

## Scope

### In scope

- Replay `prompt_ensure` and `workflow_step_ensure` records dispatch-only.
- Ignore `dispatch_only` in `prompt_ensure` admission equivalence so a stored
  `dispatch_only=false` record reconciles on repeat refusal instead of
  conflicting.
- Record the rule in the ceiling requirement and system design.

### Out of scope

- Retry ordering, sweep concurrency, and the original non-deferred callers.

## Technical approach

`replayCeilingLaunchPromptEnsure` passes `dispatchOnly=true`, and
`StartSessionForWorkflowStep` sets `dispatchOnly=true` when invoked for a
`CeilingLaunchWorkflowStepEnsure` replay. The caller that recorded the deferral
has already returned, and replay result handling reads only the dispatch error.
`ceilingDeferralsEquivalentForAdmission` ignores `dispatch_only` for
`prompt_ensure` records so re-refusal during replay updates the existing record
instead of returning `ErrCeilingLaunchConflict`. Dispatch-only prompts leave the
delivery submission for its terminal event, as other dispatch-only callers
already do.

## Tests

`ceiling_boot_deadlock_test.go`:
- `TestCeilingReplayPromptEnsureDispatchesWithoutWaitingForTurn`
- `TestCeilingReplayPromptEnsureReRefusalReconcilesStoredDispatchOnlyFalse`
- `TestCeilingReplayWorkflowStepEnsureDispatchesWithoutWaitingForTurn`

All cover AC-AGENTS-SESSION-CEILING-001.5.

## E2E tests

No rendered UI changes. The service test uses the real repository and executor;
only the provider boundary is simulated.

## Work orders

- [x] [Task 01: Replay prompt_ensure dispatch-only](task-01-replay-prompt-ensure-dispatch-only.md)

## Risks

A turn failure after dispatch no longer returns to the sweep. It settles
through the session error path, like any dispatch-only prompt.
