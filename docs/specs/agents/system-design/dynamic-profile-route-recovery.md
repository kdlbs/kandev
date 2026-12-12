---
status: current
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
created: 2026-12-02
updated: 2026-12-11
owners:
  - kandev
---

# Dynamic profile route recovery

## Purpose and ownership

This design extends the recovery states in
[dynamic routing](dynamic-agent-routing-02.md) with a dynamic agent profile
setting that is off by default. The profile already owns the candidate order
and the fallback rules, so the recovery choice travels with it. It reuses the
existing route-action transaction and the bounded continuation package and
never replays a prompt or a tool call.

## Storage and API

- `dynamic_agent_profiles.midturn_failover_enabled` (integer, default 0) sits
  next to the profile's optimistic `version`. Create, read, and the versioned
  update write it in the same row and transaction as the candidate document.
- The profile API carries it as `dynamic.midturn_failover_enabled`. Every
  response includes it. An update that omits it keeps the value stored at the
  expected version; a stale version is rejected as a version conflict, so an
  old editor never overwrites a newer value.
- The dynamic profile editor shows the toggle under the candidate list and
  saves it with the rest of the profile draft.

## Behavior

- If a provider fails after output or effects, the failure route still
  declines and the session settles into its ordinary recovery state. A
  dynamic profile that enables `midturn_failover_enabled` (default off) adds
  one exception for a classified provider-capacity failure (`rate_limited`,
  `quota_limited`, `provider_unavailable`, `provider_overloaded`,
  `model_capacity`, fallback allowed). The trigger is fenced on the live
  prompt attempt: its execution and prompt generation must still own the
  session's evidence record, the evidence must be known, and the session must
  be a non-terminal, non-Office task session. The setting is read through the
  profile execution resolver from the session's logical profile (its source
  profile when materialized) when the failure arrives; a deleted, disabled, or
  unreadable profile, or dynamic routing turned off, reads as off. A
  process-local claim admits one
  handoff per failed route generation and per failed execution. It retains at
  most 64 recent execution IDs per session; the live prompt-attempt fence rejects
  stale executions outside that history. The orchestrator
  records the selected successor generation before it starts that candidate,
  so a fast successor failure keeps the prior candidate history. A detached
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
  surface in place. A completed turn resets the chain. Terminal sessions and
  deleted sessions release it. Recoverable sessions retain it to prevent repeat
  handoffs until the next successful turn. The chain is process-local: a
  restart forgets it, which can allow at most one further handoff per remaining
  candidate and never replays a turn.
- If the session ceiling defers a selected successor, the session keeps its
  current lifecycle state and the route remains `starting`. The durable deferred
  launch record owns the selected generation until admission becomes available.
  The launch replay starts that candidate or returns the route to manual
  recovery if launch fails.

## Scenarios

- **GIVEN** a dynamic profile with mid-turn provider failover enabled and a
  task routed by it whose Fable candidate hits a rate limit after editing files, **WHEN**
  the failed turn settles, **THEN** Kandev submits one automatic Try next, the
  next candidate starts with the continuation package, and the failed prompt is
  not resent. **WHEN** that chain returns to Fable and it hits the same rate
  limit again, **THEN** no further automatic handoff runs and the session keeps
  its recovery controls.
