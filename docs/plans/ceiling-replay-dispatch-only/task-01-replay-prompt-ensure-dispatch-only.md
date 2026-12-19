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
- Add a replay test with a stored `dispatch_only=false` payload.

## Out of scope

Sweep concurrency, retry ordering, and non-deferred prompt callers.

## Acceptance

- A replayed `prompt_ensure` reaches the provider with dispatch-only set.
- The replay reports success and existing ceiling replay tests pass.

## Verification

```bash
(cd apps/backend && go test ./internal/orchestrator -run 'Test(Ceiling|ReplayCeiling|DrainDeferredCeiling|ClaimCeiling|ClearCeiling|PromptTask_|StartSessionForWorkflowStep|TryEnsureExecution|QueueAutoStart|WorkflowEntryDispatch|ValidateCeilingEntry)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- apps/backend/internal/orchestrator/ceiling_replay.go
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
- GREEN: the new test passes. `go vet ./internal/orchestrator` and the
  verification command above pass (34.8 seconds).
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`,
  and `git diff --check` pass.
