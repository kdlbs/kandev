---
created: 2026-12-28
status: in_progress
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
system_design:
  - ../../specs/agents/system-design/session-ceiling-stale-deferral.md
legacy_specs: []
---

# Implementation plan: Replace a stale ceiling deferral

## Overview

[Issue #5967](https://github.com/kdlbs/kandev/issues/5967) reports a workflow
step that never starts. A task holds a deferred `resume` for its previous
session. The task moves to the next step while the ceiling is full, and the new
step's `start_created` launch is refused. `deferCeilingRefusal` keeps the
`resume` and returns a conflict, so the new launch is not queued. The next sweep
then drops the `resume` because the route changed. Nothing remains queued.

## Scope

Replace a stored launch only when entry validation proves it stale. Keep the
first-launch rule for valid and uncertain records. Queue order, capacity policy,
the auto-start failure handler, UI, and public APIs stay unchanged.

## Work orders

- [ ] [Task 01: Replace a stale stored launch](task-01-replace-stale-deferral.md)

## Risks

- Settlement calls automation and Office. It runs outside the task admission
  lock to avoid a lock cycle.
- A process exit between the drop and the new write loses the new launch, as an
  exit before the first write already does.
- A stale record that another dispatcher has claimed still causes a conflict.
