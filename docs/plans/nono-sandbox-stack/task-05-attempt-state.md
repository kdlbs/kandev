---
id: "05-attempt-state"
title: "Persist immutable sandbox attempts"
status: done
wave: 5
depends_on:
  - "04-agentctl"
plan: "plan.md"
requirements:
  - REQ-AGENTS-SANDBOX-002
  - REQ-AGENTS-SANDBOX-003
acceptance_criteria:
  - AC-AGENTS-SANDBOX-002.3
  - AC-AGENTS-SANDBOX-003.2
system_design:
  - ../../specs/agents/system-design/sandbox-policies.md
---

# Persist immutable sandbox attempts

## Scope

Carry persisted attempt snapshots, lifecycle transitions, restart review,
bounded private state, and associated policy checks. Connection mediation,
approval decisions, and report persistence arrive in separate layers.

## Verification

Run the policy and attempt-store race tests on SQLite and PostgreSQL. Verify
that stale binding and revision authority blocks capture, old attempts
preserve their captured configuration, and cleanup protects retained state.

## Results

The policy and attempt race suites passed on SQLite and PostgreSQL 18.6.
Tests cover immutable policy and provider identity, stale authority, restart
review, and scoped state cleanup. The generic wrapper suite passed on Linux.
