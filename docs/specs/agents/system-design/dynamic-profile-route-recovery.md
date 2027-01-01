---
status: current
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-002
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
created: 2026-12-02
updated: 2026-12-31
owners:
  - kandev
---

# Dynamic profile route recovery

## Purpose and ownership

This design extends the recovery states in
[dynamic routing](dynamic-agent-routing-02.md) with two dynamic agent profile
settings that are off by default. The profile already owns the candidate order
and the fallback rules, so the recovery choices travel with it. Both reuse the
existing route-action transaction and the bounded continuation package; neither
replays a prompt or a tool call.

## Storage and API

- `dynamic_agent_profiles.midturn_failover_enabled`,
  `failed_route_auto_retry_enabled` (integers, default 0), and
  `failed_route_auto_retry_max` (integer 1 to 3, default 1) sit next to the
  profile's optimistic `version`. Create, read, and the versioned
  update write them in the same row and transaction as the candidate document.
- The profile API carries them as `dynamic.midturn_failover_enabled`,
  `dynamic.failed_route_auto_retry_enabled`, and
  `dynamic.failed_route_auto_retry_max`. Every response includes them. An
  update that omits one keeps the value stored at the expected version; a
  stale version is rejected as a version conflict, so an old editor never
  overwrites a newer value. A limit outside 1 to 3 is a validation error.
- The dynamic profile editor shows the toggles and the limit under the
  candidate list and saves them with the rest of the profile draft through
  the dynamic profile API.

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
- A turn that the agent starts by itself has no prompt attempt record, because
  that record is cleared when the dispatched prompt settles. The lifecycle
  manager marks the failure event `native_async_failure` when a live native
  error terminal ends such a turn. Recovered terminals, numbered prompts,
  submission-bound terminals and maintenance-only turns are not marked. A marked
  failure passes the attempt fence only while no prompt attempt record exists;
  a record means that a newer prompt owns the session. Every other check stays
  the same, and the generation and execution claim still admits one handoff.
- The failed turn's cleanup and the successor launch can both own the failed
  execution's teardown, in either order. The cleanup marks its teardown claim as
  failure cleanup under the session guard that creates the claim and retains
  that marked token for completion and rollback. A replacement launch can take
  over only a claim with that mark, and it then preserves the incoming turn. A
  claim from a requested stop still rejects the replacement, and a requested
  stop that joins a live failure-cleanup claim clears `failureCleanup` under the
  session guard. Recording cleanup completion preserves `preserveActiveTurn` and
  `failureCleanup`, while rollback deletes only the cleanup's exact token so it
  cannot drop a replacement's protection. A rejected launch logs its cause
  before the route returns to manual recovery.
- For an `auto_provider_failover` generation the launch prompt is a fixed
  instruction to inspect durable state and continue the unfinished work. The
  user's requests reach the successor only through the continuation package. The
  durable route reason selects this prompt, so a launch deferred by the session
  ceiling uses it too. Manual actions and other relaunches keep their prompt.
  Before rolling back to a backend without this continuation-prompt selection,
  drain or cancel deferred `auto_provider_failover` ceiling launches so an older
  replay worker does not send the captured user prompt as the instruction.
- Completing a task does not end the conversation of an agent at work. The
  automatic `auto_provider_failover` successor therefore starts its created
  session with an internal continuation permission that task scheduling accepts
  on a `COMPLETED` task without writing its state. An explicit manual Retry or
  Try next route action also gets this permission from its manual origin. It
  carries through prompt dispatch and the missing-execution fresh-start
  fallback; ordinary prompts and automatic route actions do not receive it. Do
  not derive manual permission from session route reason, which a failed replay
  can rewrite. No automatic route reason, including `auto_failed_route_retry`
  and `retry_due`, sets the permission. A due policy wait/retry returns a
  completed task to manual recovery instead of resuming it. A ceiling-deferred
  dynamic relaunch stores its route reason in the payload and uses that captured
  reason when it replays, even if a failed sweep later changes the session
  projection. Its persisted launch origin independently preserves explicit
  manual permission on a replay, including older payloads without a route
  reason.
  A non-provider automatic relaunch on a completed task is refused and its
  deferred record is terminally dropped, so a later sweep cannot launch it.
  Automatic failed-route retry and due policy retry leave the session in
  `WAITING_FOR_INPUT` with manual recovery.
  Every other start on a completed task is still refused, as is any start on a
  `CANCELLED` task.
  The existing runtime-state guards keep the task completed while the successor
  runs and when its turn ends. The successor's session ownership and workflow
  evaluation match those of the agent it replaces. See
  [task completion](../../tasks/system-design/task-completion.md#follow-up-ownership).
- The failed turn settles before the handoff, so its `last_agent_error` is
  already stored. The successor starts without a resume-attempt error stamp, so
  its boot does not retire that error. The shared dynamic relaunch therefore
  retires it when the launch succeeds for an `auto_provider_failover` or
  `auto_failed_route_retry` generation. It uses the session snapshot read before
  the launch and the stamp-guarded metadata write, so a failure stored during
  the launch keeps its controls. Direct launches and ceiling replays share this
  step. A deferred or failed launch leaves the error active. The record and its
  message remain as history.
- For a dynamic session, the recovery message records the failed attempt's
  `execution_profile_id` and classified `failure_code` when it is created. The
  profile comes from the failure event, because the session row can already name
  the successor. After
  the error is retired, the relaunch adds `automatic_handoff` to that message:
  `outcome` (`switched` or `retried`), `failure_code`, `from_name` and `to_name`.
  The message is found by its stable ID from the session and error stamp. The
  names are copies, so later profile changes do not alter history. The data
  belongs to the message because the session keeps only its latest error, and a
  second handoff would replace it. A failed message update is logged and does
  not affect the launch or the retired error.
- `MessageRenderer` renders a message with valid `automatic_handoff` data as the
  handoff row before it selects `ActionMessage`, with or without stored recovery
  actions. The row uses
  one complete localized sentence for each reason and outcome. Missing or
  invalid data falls back to the existing recovery history.
- If the session ceiling defers a selected successor, the session keeps its
  current lifecycle state and the route remains `starting`. The durable deferred
  launch record owns the selected generation until admission becomes available.
  The launch replay starts that candidate or returns the route to manual
  recovery if launch fails.
- A successor on another profile starts a new native conversation inside the
  current harness generation. When its execution reports that conversation, the
  orchestrator moves the generation and the resume token to it in one guarded
  transaction. Recovery after a backend restart compares the live conversation
  with the generation and refuses an agent that the generation does not name.
- If a provider-capacity failure (the same five codes) leaves a task route in
  `action_required` or in `waiting` without an eligible candidate, and the
  driving dynamic profile enables `failed_route_auto_retry_enabled` (default
  off), the failure handler records one pending retry in the route's durable
  policy state (`failed_route_retry.pending`: generation, due time, and the
  failed candidate and code). The limit is read through the profile execution
  resolver from the same profile; a deleted, disabled, or unreadable profile
  reads as off. The due time is at least one minute away and no earlier
  than the earliest availability of a usable candidate. Each candidate must
  wait for all its applicable binding, keyword model, path/model and account
  circuits. Use the route's own candidate for `action_required` and all enabled
  candidates for `waiting`. A route whose usable candidates are all held is
  not scheduled. The
  write is fenced on the observed status and policy snapshot, and a pending
  retry for the same generation is reused, so a redelivered failure schedules
  once. The shared dynamic recovery timer, which also runs policy waits, fires
  at the due time; at startup it is re-armed from every `action_required` and
  `waiting` route that holds a pending retry. The run re-reads the profile
  setting, takes the same route-action lock and settled-turn check as a manual
  action, requires the session to be WAITING_FOR_INPUT, and consumes the
  pending retry in the same fenced write that counts the attempt, before it
  submits `retry` with `Automatic` set to the backend route-action
  transaction. The resolver resumes an `action_required` route or reselects a
  `waiting` route in candidate order and records `auto_failed_route_retry`.
  Consuming first makes the retry at most once: a crash between the write and
  the action leaves the route in its recovery state. The chain's attempt count
  and retried failures are carried to every later generation, so the profile
  limit (1 to 3, `failed_route_auto_retry_max`) and the repeated
  same-candidate, same-code stop survive the retry's own claims and a restart;
  a successful turn clears the chain only when its active turn and route
  generation still match the session. A manual Stop clears the durable pending
  retry and its timer, and rejects redelivery of that generation's failure.
  A manual Retry that claims a generation with a pending automatic retry clears
  that schedule in the same write and preserves the chain's attempt history.
  Before counting an attempt, the run rechecks the configured cap and the
  candidate circuits. A newer circuit deadline defers without consuming the
  attempt. An open recovery block prevents a context-flagged automatic route
  action from launching a successor, just as it does for a manual route action.
  A moved generation, a busy or settled session, or the setting turned off
  makes the run do nothing. When mid-turn
  failover is also enabled, its automatic Try next runs first; only when that
  handoff ends in `waiting` does the retry schedule. A person's Retry on a
  `waiting` route reselects the same way, instead of reporting a pending
  recovery. A manual Retry also starts a fresh candidate traversal when a
  stopped route has no selected candidate.

## Recovery actions while a route is pending (002)

The backend resume path rejects a session whose route is neither empty nor
`active`, except for an explicit recovery of a stranded `starting` or `retrying`
claim, and a history continuation that claims an `action_required` route. That
gate stays authoritative and unchanged.

One module in `apps/web/lib/` owns the web view of these states. It answers two
questions from `route_state` and `route_generation`: whether the route notice is
visible, and whether the route owns a given recovery action. `DynamicRouteRecovery`
uses the first. `useRecoveryChoices` and the stopped banner use the second to
filter their final choices, so early-return and authentication branches cannot
bypass it. Both read the live session from the store; a route update rerenders
them. The filter applies to actions on the same session, not to a choice that
opens the New session dialog.

While a route is pending, its controls live in one compact recovery notice.
`useDynamicRouteActions` owns the request, pending state and generation checks for
the route actions. When a session recovery model exists, `SessionRecoveryCard`
renders that notice and uses the hook; otherwise `DynamicRouteRecovery` renders
the same notice alone. Exactly one of them mounts the route actions. The preview
Plan tab keeps the same rule. Try next agent sends the existing `skip` action,
which the backend resolves like `try_next`, and `dynamicRouteOwnsRecovery`
continues to filter actions that relaunch the session, so a `retrying` route
still offers Resume in the menu. Route updates move the notice between states
without a reload. Layout, copy, scroll ownership and target sizes follow the
[recovery notice design](recovery-notices.md).

## Scenarios

- **GIVEN** a dynamic profile with mid-turn provider failover enabled and a
  task routed by it whose Fable candidate hits a rate limit after editing files, **WHEN**
  the failed turn settles, **THEN** Kandev submits one automatic Try next, the
  next candidate starts with the continuation package, and the failed prompt is
  not resent. After that launch succeeds, one transcript row says that Fable
  reached its limit and names the agent that continued. **WHEN** that chain returns to Fable and it hits the same rate
  limit again, **THEN** no further automatic handoff runs and the session keeps
  its recovery controls.

- **GIVEN** the same profile and an agent whose prompt completed while a
  background job was running, **WHEN** the job wakes the agent and that turn hits
  the rate limit, **THEN** Kandev submits one automatic Try next and does not
  send the completed prompt again.

- **GIVEN** a dynamic profile with automatic failed-route retry enabled and a
  task routed by it whose two candidates are both rate limited before any
  result, **WHEN** the route is left waiting and the earliest candidate limit
  resets four minutes later, **THEN** Kandev submits one automatic Retry at
  that time and the recovered candidate starts with the continuation package.
  **WHEN** that candidate fails the same way again, or the profile limit is
  reached, **THEN** no further automatic retry runs and the session keeps its
  recovery controls.
