---
status: active
system: agents
created: 2026-12-02
updated: 2026-12-31
owners:
  - cfl
---

# Dynamic Profile Route Recovery Requirements

## Overview

A setting on each dynamic agent profile, off by default, lets a dynamic route
recover from a classified provider-capacity failure without waiting for a
person. The profile already owns the candidate order and the fallback rules,
so it also owns this recovery choice. It extends
[Dynamic Agent Routing](dynamic-agent-routing.md).

## Requirements

### REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001: Opt-in provider-capacity recovery

**Intent:** Continue a task on the next candidate only where the dynamic
profile that drives the route enables it.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1:** With mid-turn provider failover enabled on the dynamic profile that drives the route, a Kanban/task dynamic attempt that produced output or effects and then fails with fallback-eligible `rate_limited`, `quota_limited`, `provider_unavailable`, `provider_overloaded`, or `model_capacity` shall use the existing atomic Try next route action once per failed route generation, only after that turn settles. Its successor receives the bounded continuation package from durable task state; it shall not resend the failed prompt, replay tools, or reorder candidates. Different attempt/prompt identities, superseded or moved generations, duplicate deliveries, or a turn completed before handoff shall not advance. Stop automatic handoffs when the same candidate/code recurs in the chain or no eligible candidate remains; retain existing recovery. Other or unclassified codes, pre-result-safe failures, Office sessions, and profiles with the setting off, deleted, disabled, or unreadable retain existing behavior.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.2:** Store mid-turn provider failover on the versioned dynamic profile document, default off for new and existing dynamic profiles. Return it in every profile response, keep the stored value when an update omits it, and reject a stale profile version without changing it. Show its toggle in the dynamic profile editor while dynamic agent routing is enabled.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.3:** With automatic failed-route retry enabled on the dynamic profile that drives the route, a Kanban/task route failing with classified `rate_limited`, `quota_limited`, `provider_unavailable`, `provider_overloaded`, or `model_capacity` and ending in `action_required` or `waiting` without eligible candidates shall submit the existing Retry action once per generation, using its transaction and continuation package without prompt/tool replay. Wait at least one minute after failure and until the earliest open circuit expiry among usable candidates; record `auto_failed_route_retry`. Between successful turns enforce the profile retry limit; do not retry a candidate/code already retried. Persist pending retries across backend restart, but duplicate failures, restarts, moved/superseded generations, sessions not waiting for input, held candidates, or a setting turned off shall not submit another or stale retry. Other failures, Office sessions, profiles with the setting off, deleted, disabled, or unreadable, and declined/stopped cases retain existing recovery. A manual Retry that claims a generation with a pending automatic retry clears that schedule and preserves attempt history. Only a successful turn that owns the current route generation clears the chain. Manual Retry with no eligible candidate reselects in candidate order, including when a stopped route has no candidate. When enabled, mid-turn Try next runs first; automatic retry applies only after entering these recovery states.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.4:** Store automatic failed-route retry (default off) and its retry limit (1–3, default 1) on the versioned dynamic profile document for new and existing dynamic profiles. Return both in every profile response; an update that omits them keeps the stored values, a stale profile version is rejected, and a limit outside 1–3 is a validation error. While dynamic agent routing is enabled, show the toggle and limit in the dynamic profile editor independently of mid-turn failover.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5:** AC 001.1 shall also apply to a turn that the agent started after its dispatched prompt settled, for example when a background job finished, whether or not that turn produced output. The failure must come from the live execution's own terminal while no newer prompt owns the session. A failed turn that contained only provider maintenance, a recovered or replayed terminal, and a failure that a newer prompt owns shall not advance. The completed earlier prompt shall not be sent again.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6:** When the launch of an automatic mid-turn Try next or failed-route Retry succeeds, Kandev shall retire the session error that preceded it. Its recovery card and task error icon shall go away and the message composer shall return, also after a reload. A handoff that is declined, deferred or fails to launch shall not retire the error. A newer failure shall keep its own recovery actions.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7:** After that launch, the transcript shall show one quiet row in place of the error message. It shall name the agent profile that failed, the reason, and the profile that continued, or say that Kandev retried when the profile is the same. The original provider message shall be available through Show details. Each handoff shall keep its own row after later handoffs, reloads, and profile renames or deletion. If the row's data is missing, the existing error history shall appear. Desktop and phone shall show the same content without horizontal overflow.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8:** When the task was completed while its agent was still working, the automatic successor of AC 001.1 and 001.5 shall still launch and continue the conversation, and the task shall stay `COMPLETED` through the successor's launch, run and turn end. A person's explicit Retry or Try next route action may continue a completed task through the route prompt or its missing-execution fresh-start fallback; the task shall stay `COMPLETED` through launch, run and turn end. This permission belongs to the manual route action and shall not be inferred from mutable session route reason. Automatic failed-route Retry of AC 001.3 and a due policy wait/retry shall not resume a completed task. The failed-route Retry session shall remain `WAITING_FOR_INPUT`, keep its manual recovery, and drop a ceiling-deferred retry instead of retrying it on later sweeps. A due policy wait/retry shall return to manual recovery. A cancelled task and ordinary new work on a completed task shall stay refused.

The [mid-turn launch package](../../../plans/dynamic-midturn-successor-launch/plan.md) plans the 001.5 behavior and the repair of the 001.1 successor launch.
The [error retirement package](../../../plans/dynamic-handoff-error-retirement/plan.md) plans the 001.6 and 001.7 behavior.
The [completed-task successor package](../../../plans/dynamic-completed-task-successor/plan.md) plans the 001.8 behavior.

### REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-002: Route-owned recovery actions

**Intent:** Offer only recovery actions that Kandev will accept while a dynamic
route waits for a decision.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1:** While a session's route is `action_required`, `waiting`, `waiting_for_reset` or `retry_wait` and the route recovery notice offers its controls, the session's recovery card and stopped banner shall not offer actions that relaunch that same session outside the route: Resume, Start fresh session, Continue on new branch and runtime Retry. The error, its details, authentication help and read-only workspace restore shall remain.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2:** Continue from history shall remain available in `action_required`, where Kandev claims the failed route for it, and shall be omitted in the waiting states. Starting a different session shall remain available. A `retrying` route shall keep its recovery actions, because Kandev accepts an explicit Resume of a stranded retry.
- **AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.3:** The omitted actions shall return without a reload when the route leaves those states, or when no route notice applies. Sessions without a dynamic route shall be unchanged. Desktop and phone shall follow the same rule, with the route controls reachable and no horizontal overflow.

The [recovery package](../../../plans/acp-recovery-and-watch-links/plan.md) records implementation of this requirement.

## System design

- [Dynamic profile route recovery](../system-design/dynamic-profile-route-recovery.md)
