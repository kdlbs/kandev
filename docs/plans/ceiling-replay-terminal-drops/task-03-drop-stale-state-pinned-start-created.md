---
id: "03-drop-stale-state-pinned-start-created"
title: "Settle superseded state-pinned starts"
status: done
wave: 3
depends_on:
  - "02-drop-structurally-unavailable-entries"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.4
  - AC-AGENTS-SESSION-CEILING-001.5
  - AC-AGENTS-SESSION-CEILING-001.12
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# Task 03: Settle superseded state-pinned starts

## Summary

A `start_created` record can require the session to be in `CREATED`. If
another path starts the session first, replay can return
`ErrSessionStateChangedBeforeStart` before it checks the workflow binding.
Recovery can set the session back to `CREATED`. The sweep keeps the launch
while its binding is current or uncertain.

If a committed successor route supersedes the binding during replay, the
sweep clears the exact old record. The next eligible launch can use its slot.

## Implementation

- Read the task route after a bound `start_created` replay reports a
  `CREATED` state mismatch.
- Use the existing superseded settlement when a committed replacement
  disagrees with the stored binding.
- Exercise the persisted record in the sweep tests. Cover delivery after a
  session reset and admission of a successor record after supersession.

## Verification

```bash
(cd apps/backend && go test -race -trimpath ./internal/orchestrator -run '^(TestCeilingSweep|TestDrainDeferredCeilingLaunches|TestReplayCeilingDeferralRejects|TestValidateCeilingEntry|TestStartCreatedSession_SecondAutomaticLaunchOverCeilingIsDeferred)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

The two new sweep tests failed on the original PR code. The revised sweep
passes the focused race-enabled suite and the specification checks.
