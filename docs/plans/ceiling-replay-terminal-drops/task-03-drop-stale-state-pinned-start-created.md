---
id: "03-drop-stale-state-pinned-start-created"
title: "Drop stale state-pinned start_created replays"
status: in_progress
wave: 3
depends_on:
  - "01-drop-invalid-launch-replays"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.5
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# Task 03: Drop stale state-pinned start_created replays

## Summary

A `start_created` record can pin the session state it may start from
(`required_session_state`, usually `CREATED`). If another path starts the
session first, every later replay fails the pinned-state check with
`ErrSessionStateChangedBeforeStart`. The sweep classifies that as a non-ceiling
failure and retries it on every pass, and the record keeps the task's single
deferral slot, so later automatic launches for the task are refused as
conflicts. A session never re-enters `CREATED`, so for a `CREATED` pin this
refusal is confirmed and permanent. Classify that case as a permanent failure so
the sweep drops the record.

## In scope

- In `replayCeilingLaunchStartCreated`, return the permanent-failure outcome
  when the record pins `CREATED` and the start reports
  `ErrSessionStateChangedBeforeStart`. Settlement reuses the existing
  `ceiling_dropped_launch_invalid` drop, including Office run settlement.
- Focused unit tests beside the replay tests: a `CREATED` pin is dropped, and a
  reachable `WAITING_FOR_INPUT` pin keeps its retry.

## Out of scope

- Records without a pinned state, or pinned to a state the session can reach
  again (such as `WAITING_FOR_INPUT`). They keep the existing retry.
- The session itself. The drop clears only the deferral record.
- Other launch kinds and the conflict between two different deferral kinds for
  the same task.

## Verification

```bash
cd apps/backend && go test ./internal/orchestrator/ -run 'TestReplayStartCreated_'
python3 scripts/lint-spec-files.py --all
```
