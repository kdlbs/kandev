---
status: current
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
created: 2026-12-02
updated: 2026-12-02
owners:
  - kandev
---

# Dynamic workspace route recovery

## Purpose and ownership

This design extends the recovery states in
[dynamic routing](dynamic-agent-routing-02.md) with a workspace setting that is
off by default. It reuses the existing route-action transaction and the
bounded continuation package and never replays a prompt or a tool call.

## Behavior

- If a provider fails after output or effects, the failure route still
  declines and the session settles into its ordinary recovery state. A
  workspace that enables `dynamic_midturn_failover_enabled` (default off) adds
  one exception for a classified provider-capacity failure (`rate_limited`,
  `quota_limited`, `provider_unavailable`, `provider_overloaded`,
  `model_capacity`, fallback allowed). The trigger is fenced on the live
  prompt attempt: its execution and prompt generation must still own the
  session's evidence record, the evidence must be known, and the session must
  be a non-terminal, non-Office task session. A process-local claim admits one
  handoff per failed route generation and per failed execution, so a
  redelivered failure never charges the successor's generation. A detached
  worker then takes the same per-session route-action lock and settled-turn
  check as a manual action, re-reads the session (same generation, no other
  execution, WAITING_FOR_INPUT, no completed turn since the claim), and
  submits `try_next` with `Automatic` set to the same backend route-action
  transaction. The resolver records `auto_provider_failover` as the route
  reason, the launch uses the automatic origin, and the successor receives the
  bounded continuation package without the failed attempt's conversation or
  tool output. The claim chain records each failed candidate and code since the
  last completed turn; a repeated code on a candidate already in the chain, an
  exhausted candidate list, or a stale generation leaves the existing recovery
  surface in place. The chain is process-local: a restart forgets it, which can
  allow at most one further handoff per remaining candidate and never replays a
  turn.

## Scenarios

- **GIVEN** a workspace with mid-turn provider failover enabled and a dynamic
  task whose Fable candidate hits a rate limit after editing files, **WHEN**
  the failed turn settles, **THEN** Kandev submits one automatic Try next, the
  next candidate starts with the continuation package, and the failed prompt is
  not resent. **WHEN** that chain returns to Fable and it hits the same rate
  limit again, **THEN** no further automatic handoff runs and the session keeps
  its recovery controls.
