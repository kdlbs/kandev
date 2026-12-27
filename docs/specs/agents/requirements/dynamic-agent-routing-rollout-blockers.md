---
status: active
system: agents
created: 2026-08-15
owners:
  - cfl
---
# Dynamic Agent Routing Rollout Blockers Requirements

## Overview

This repair spec amends [Dynamic Agent Routing](dynamic-agent-routing.md). It turns the review findings into release gates for the existing implementation plan. The telemetry-routing package remains separate and is not part of this repair.

## Requirements

### REQ-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001: Dynamic Agent Routing Rollout Blockers

**Intent:** This repair spec amends [Dynamic Agent Routing](dynamic-agent-routing.md). It turns the review findings into release gates for the existing implementation plan. The telemetry-routing package remains separate and is not part of this repair.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.1:** **GIVEN** a failed provider emitted a tool call, **WHEN** its lifecycle error arrives, **THEN** no replacement provider is launched and the route exposes a recovery action.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.2:** **GIVEN** three eligible candidates, **WHEN** the first two fail before any result, **THEN** the third receives the persisted continuation and becomes the selected execution profile.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.3:** **GIVEN** a waiting route, **WHEN** Retry or Try next is submitted, **THEN** one request performs the complete handoff and a launch failure returns an actionable non-starting state.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.4:** **GIVEN** a utility call attached to task session `S`, **WHEN** two calls start, **THEN** they use different `utility:` route identities and neither consumes task route state.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.5:** **GIVEN** two concrete profiles share one proven credential binding, **WHEN** one opens a quota circuit, **THEN** new selections skip that resource and a single expired probe controls recovery.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.6:** **GIVEN** the flag is disabled, **WHEN** a task picker is opened, **THEN** dynamic profiles are absent while existing dynamic settings and sessions are retained.
- **AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.7:** **GIVEN** the flag is disabled, **WHEN** the backend restarts with a persisted `retry_wait` or `waiting_for_reset` route, **THEN** no recovery timer is armed and no provider is launched, while the durable route state is retained.

## Migrated source detail

This repair spec amends [Dynamic Agent Routing](dynamic-agent-routing.md). It
turns the review findings into release gates for the existing implementation
plan. The telemetry-routing package remains separate and is not part of this
repair.

## Safety contract

- A provider replacement is allowed only when the failed attempt has explicit
  pre-result evidence. Any assistant output, thinking output, tool call, tool
  effect, missing evidence, or evidence-read failure fails closed. This default
  is unchanged for every dynamic profile that has not opted in.
- The only exception is the per-profile mid-turn provider failover setting,
  which is off by default. When the dynamic profile that drives the route
  enables it, a current task attempt
  with known output or effects that fails with a classified provider-capacity
  code (`rate_limited`, `quota_limited`, `provider_unavailable`,
  `provider_overloaded`, or `model_capacity`, with fallback allowed) performs
  one automatic Try next per failed route generation. The successor receives
  the bounded continuation package, never the failed prompt or replayed tools.
  A turn that the agent started itself follows the same exception under
  `AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5`.
  Missing or stale evidence, every other code, and a repeated same-code failure
  on a candidate already tried in that chain still fail closed into manual
  recovery. See [the dynamic profile recovery requirement](dynamic-profile-route-recovery.md#req-agents-dynamic-profile-recovery-001-opt-in-provider-capacity-recovery), especially `AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1`.
- A second, independent per-profile setting, also off by default, retries a
  route that such a provider-capacity failure left in `action_required` or in
  `waiting` with no eligible candidate. It submits the same Retry route action
  a person would, no earlier than one minute and no earlier than the earliest
  candidate circuit expiry, at most the profile limit (1 to 3) of times
  between successful turns, and never after the same candidate fails with the
  same code again. It never replaces a provider after output or effects by
  itself: it only resumes or reselects a route that is already in recovery, and
  the successor receives the bounded continuation package. Every declined case
  keeps the recovery controls. See `AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.3`.
- Before a cross-provider launch, the conductor builds and persists a bounded
  continuation package. The downstream adapter delivers that package in the
  replacement prompt and never reuses the predecessor ACP identity.
- Newly constructed continuation context and durable relaunch prompts exclude
  transcript rows already recorded for work still owned by the session queue.
  Pending entries, retained reservations, and unaccepted ordinary dispatch
  claims keep their existing delivery owner. An unreadable queue or claim
  inventory aborts reconstruction; it does not attest that the queue is empty.
  Explicit caller prompts, saved continuation packages, and in-memory retry
  prompts retain their existing authority.
- Launch fallback walks every eligible candidate once, subject to route
  generation fencing. A failure of one successor does not strand a configured
  third candidate.
- Retry and Try next are one atomic route action. The backend owns selection,
  predecessor shutdown, successor launch, and the final durable state. A launch
  failure leaves recovery controls available and never leaves a route in
  `starting` without an in-flight launch owner.
- Every utility invocation receives a unique transient route identity, even
  when its template is attached to a task session. Utility fallback also
  requires the same explicit pre-result evidence.
- The flag gates the durable recovery scheduler and the manual route-action
  launch path, not only new-route selection. A disabled flag refuses to arm a
  recovery timer, refuses to resume a due wait, and refuses a manual launch,
  leaving the persisted route state untouched.

## Shared health contract

- Concrete adapter families provide a non-secret credential-binding descriptor.
  Profiles that prove the same binding share the credential/provider circuit;
  unknown bindings use isolated profile scope.
- Qualifying classified failures open the candidate's correctly scoped circuit.
  Selection of an expired open circuit uses one exclusive probe lease, and the
  launch result releases that lease as success or failure.

## Settings and selection contract

- Settings shows all Dynamic profiles in a list and always provides an Add
  profile action. Each profile has a direct editor route.
- A dynamic profile exposes enablement, candidate enablement, ordering, and a
  configured action for provider errors (`retry_same`, `try_next`, or `stop`).
- Profile kind is preserved in flattened picker options. When the feature flag
  is off, dynamic profiles remain editable in settings but are excluded from
  every new-selection picker.
- Dynamic profiles do not offer Duplicate because the backend rejects dynamic
  profile duplication.

## Acceptance scenarios

- **GIVEN** a failed provider emitted a tool call, **WHEN** its lifecycle error
  arrives, **THEN** no replacement provider is launched and the route exposes a
  recovery action.
- **GIVEN** three eligible candidates, **WHEN** the first two fail before any
  result, **THEN** the third receives the persisted continuation and becomes
  the selected execution profile.
- **GIVEN** a waiting route, **WHEN** Retry or Try next is submitted, **THEN**
  one request performs the complete handoff and a launch failure returns an
  actionable non-starting state.
- **GIVEN** a utility call attached to task session `S`, **WHEN** two calls
  start, **THEN** they use different `utility:` route identities and neither
  consumes task route state.
- **GIVEN** two concrete profiles share one proven credential binding, **WHEN**
  one opens a quota circuit, **THEN** new selections skip that resource and a
  single expired probe controls recovery.
- **GIVEN** the flag is disabled, **WHEN** a task picker is opened, **THEN**
  dynamic profiles are absent while existing dynamic settings and sessions are
  retained.
- **GIVEN** the flag is disabled, **WHEN** the backend restarts with a
  persisted `retry_wait` or `waiting_for_reset` route, **THEN** no recovery
  timer is armed and no provider is launched, while the durable route state is
  retained.

## Scope boundary

This repair covers the existing dynamic-agent-routing backend and settings
plan. It does not implement telemetry routing, cost or subscription signals,
Office handoff, or the dedicated rollout E2E wave.
