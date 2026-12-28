---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
legacy_specs: []
---

# Implementation Plan: Unblock cancellation of agent-started turns

## Overview

Stop on an agent-started Claude turn stayed in "cancelling" until restart,
although the agent reported `cancelled` within 40 ms. A goroutine dump showed a
cycle. The completion callback published `agent.ready` while holding the startup
callback lease. The orchestrator's ready subscriber waited for the cancellation.
The cancellation waited for end evidence recorded only after publication, then
retired the process and waited for the lease.

## Technical approach

Record provider turn-end evidence before publishing the completion. Bound the
retirement's wait for leased callbacks, and advance the startup generation
without draining when the wait expires.

## Tests

`manager_interaction_agent_started_deadlock_test.go` covers
AC-TASKS-SESSION-TURN-SETTLEMENT-002.12 with a ready subscriber that blocks until
cancellation returns: one case with provider end evidence, one that retires.

## Work orders

- [x] [Task 01: Break the cancellation cycle](task-01-break-cycle.md)

## Risks

A callback that outlives the bounded wait can finish after retirement. It has
already passed its generation check, and publication is its last state change.
