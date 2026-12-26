---
status: active
system: agents
created: 2026-12-02
updated: 2026-12-19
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

## System design

- [Dynamic profile route recovery](../system-design/dynamic-profile-route-recovery.md)
