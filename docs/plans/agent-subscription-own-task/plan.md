---
created: 2026-12-31
status: implemented
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001
system_design:
  - ../../specs/tasks/system-design/agent-subscription-own-task.md
legacy_specs: []
---

# Implementation Plan: Own-task subscription loop

## Overview

Stop an agent that watches its own task from waking itself. This is one backend
change and can ship alone.

Evidence is from source, not a reproduction. `agentSubscriptionTaskSettled` digests
the latest turn of every session, including the watcher. A wake starts a watcher
turn, which changes the digest and produces the next wake. The first scenario
reproduces this before the fix.

## Scope

### In scope

- Task-target evaluation for a watcher in the same task.

### Out of scope

- A limit for mutual watches.
- UI changes.

Publication is deferred to the assigned PR step.

## Technical approach

Pass an excluded session through the existing evaluator. Rejecting own-task watches
would be simpler, but it removes a useful way to follow sibling sessions.

## Tests

- `001.1`, `001.2`, `001.4`: `agent_subscriptions_delivery_test.go`, next to
  `TestAgentSubscriptionTaskTargetSettledCyclesAndBlockers`.
- `001.3`: `agent_subscriptions_events_test.go`.

There is no browser test, because the change has no rendered result.

## Work orders

- [x] [Task 01: Exclude the watcher](task-01-exclude-watcher.md)

## Verification results

- Focused own-task regressions and all `AgentSubscription` tests passed under Go race mode.
- Changed-file Go lint reported 0 issues; `gofmt` and `git diff --check` passed.
- See [implementation evidence](evidence/implementation-results.md).

## Risks

- The admission baseline must use the same exclusion, or a new watch wakes at once.
