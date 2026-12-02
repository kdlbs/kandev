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

A per-workspace setting, off by default, lets a dynamic route recover from a
classified provider-capacity failure without waiting for a person. It
extend [Dynamic Agent Routing](dynamic-agent-routing.md).

## Requirements

### REQ-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001: Opt-in provider-capacity recovery

**Intent:** Continue a task on the next candidate only where a workspace manager
enabled it.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.1:** With workspace mid-turn provider failover enabled, a Kanban/task dynamic attempt that produced output or effects and then fails with fallback-eligible `rate_limited`, `quota_limited`, `provider_unavailable`, `provider_overloaded`, or `model_capacity` shall use the existing atomic Try next route action once per failed route generation, only after that turn settles. Its successor receives the bounded continuation package from durable task state; it shall not resend the failed prompt, replay tools, or reorder candidates. Different attempt/prompt identities, superseded or moved generations, duplicate deliveries, or a turn completed before handoff shall not advance. Stop automatic handoffs when the same candidate/code recurs in the chain or no eligible candidate remains; retain existing recovery. Other or unclassified codes, pre-result-safe failures, Office sessions, and disabled workspaces retain existing behavior.
- **AC-AGENTS-DYNAMIC-WORKSPACE-RECOVERY-001.2:** Store mid-turn provider failover per workspace, default off for new and existing workspaces. Preserve it through workspace HTTP, WebSocket, and boot-state round trips and omitted updates. Show its settings toggle only to workspace managers while dynamic agent routing is enabled.

## System design

- [Dynamic workspace route recovery](../system-design/dynamic-workspace-route-recovery.md)
