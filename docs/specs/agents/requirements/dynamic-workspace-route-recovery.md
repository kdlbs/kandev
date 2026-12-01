---
status: draft
system: agents
created: 2026-12-02
updated: 2026-12-02
owners:
  - cfl
---

# Dynamic Workspace Route Recovery Requirements

## Overview

Two per-workspace settings, both off by default, let a dynamic route recover
from a classified provider-capacity failure without waiting for a person. They
extend [Dynamic Agent Routing](dynamic-agent-routing.md).

## Requirements

### REQ-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001: Opt-in provider-capacity recovery

**Intent:** Continue a task on the next candidate, or retry its route once the
provider limit passes, only where a workspace manager enabled it.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.1:** With workspace mid-turn provider failover enabled, a Kanban/task dynamic attempt that produced output or effects and then fails with fallback-eligible `rate_limited`, `quota_limited`, `provider_unavailable`, `provider_overloaded`, or `model_capacity` shall use the existing atomic Try next route action once per failed route generation, only after that turn settles. Its successor receives the bounded continuation package from durable task state; it shall not resend the failed prompt, replay tools, or reorder candidates. Different attempt/prompt identities, superseded or moved generations, duplicate deliveries, or a turn completed before handoff shall not advance. Stop automatic handoffs when the same candidate/code recurs in the chain or no eligible candidate remains; retain existing recovery. Other or unclassified codes, pre-result-safe failures, Office sessions, and disabled workspaces retain existing behavior.
- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.2:** Store mid-turn provider failover per workspace, default off for new and existing workspaces. Preserve it through workspace HTTP, WebSocket, and boot-state round trips and omitted updates. Show its settings toggle only to workspace managers while dynamic agent routing is enabled.
- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.3:** With workspace automatic failed-route retry enabled, a Kanban/task route failing with classified `rate_limited`, `quota_limited`, `provider_unavailable`, `provider_overloaded`, or `model_capacity` and ending in `action_required` or `waiting` without eligible candidates shall submit the existing Retry action once per generation, using its transaction and continuation package without prompt/tool replay. Wait at least one minute after failure and until the earliest open circuit expiry among usable candidates; record `auto_failed_route_retry`. Between successful turns enforce the workspace retry limit; do not retry a candidate/code already retried. Persist pending retries across backend restart, but duplicate failures, restarts, moved/superseded generations, sessions not waiting for input, held candidates, or a disabled setting shall not submit another or stale retry. Other failures, Office or disabled workspaces, and declined/stopped cases retain existing recovery. Manual Retry with no eligible candidate reselects in candidate order. When enabled, mid-turn Try next runs first; automatic retry applies only after entering these recovery states.
- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.4:** Store per-workspace automatic failed-route retry (default off) and its retry limit (1–3, default 1) for new and existing workspaces through HTTP, WebSocket, and boot-state round trips. Omitted updates preserve saved values; reject limits outside 1–3 as validation errors. While dynamic agent routing is enabled, show workspace managers this toggle and limit independently of mid-turn failover.

## System design

- [Dynamic workspace route recovery](../system-design/dynamic-workspace-route-recovery.md)
