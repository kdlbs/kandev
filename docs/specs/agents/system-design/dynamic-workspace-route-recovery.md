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
[dynamic routing](dynamic-agent-routing-02.md) with two workspace settings that
are off by default. Both reuse the existing route-action transaction and the
bounded continuation package; neither replays a prompt or a tool call.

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
- If a provider-capacity failure (the same five codes) leaves a task route in
  `action_required` or in `waiting` without an eligible candidate, and the
  workspace enables `dynamic_failed_route_auto_retry_enabled` (default off),
  the failure handler records one pending retry in the route's durable policy
  state (`failed_route_retry.pending`: generation, due time, and the failed
  candidate and code). The due time is the later of one minute and the
  earliest expiry of an open circuit of a candidate the retry could use: the
  route's own candidate for `action_required`, every enabled candidate for
  `waiting`. A route whose usable candidates are all held is not scheduled. The
  write is fenced on the observed status and policy snapshot, and a pending
  retry for the same generation is reused, so a redelivered failure schedules
  once. The shared dynamic recovery timer, which also runs policy waits, fires
  at the due time; at startup it is re-armed from every `action_required` and
  `waiting` route that holds a pending retry. The run takes the same
  route-action lock and settled-turn check as a manual action, requires the
  session to be WAITING_FOR_INPUT, and consumes the pending retry in the same
  fenced write that counts the attempt, before it submits `retry` with
  `Automatic` set to the backend route-action transaction. The resolver resumes
  an `action_required` route or reselects a `waiting` route in candidate order
  and records `auto_failed_route_retry`. Consuming first makes the retry at
  most once: a crash between the write and the action leaves the route in its
  recovery state. The chain's attempt count and retried failures are carried to
  every later generation, so the workspace limit (1 to 3,
  `dynamic_failed_route_auto_retry_max`) and the repeated same-candidate,
  same-code stop survive the retry's own claims and a restart; a successful
  turn clears the chain. A moved generation, a busy or settled session, or the
  setting turned off makes the run do nothing. When mid-turn failover is also
  enabled, its automatic Try next runs first; only when that handoff ends in
  `waiting` does the retry schedule. A person's Retry on a `waiting` route
  reselects the same way, instead of reporting a pending recovery.

## Scenarios

- **GIVEN** a workspace with mid-turn provider failover enabled and a dynamic
  task whose Fable candidate hits a rate limit after editing files, **WHEN**
  the failed turn settles, **THEN** Kandev submits one automatic Try next, the
  next candidate starts with the continuation package, and the failed prompt is
  not resent. **WHEN** that chain returns to Fable and it hits the same rate
  limit again, **THEN** no further automatic handoff runs and the session keeps
  its recovery controls.

- **GIVEN** a workspace with automatic failed-route retry enabled and a dynamic
  task whose two candidates are both rate limited before any result, **WHEN**
  the route is left waiting and the earliest candidate limit resets four
  minutes later, **THEN** Kandev submits one automatic Retry at that time and
  the recovered candidate starts with the continuation package. **WHEN** that
  candidate fails the same way again, or the workspace limit is reached,
  **THEN** no further automatic retry runs and the session keeps its recovery
  controls.
