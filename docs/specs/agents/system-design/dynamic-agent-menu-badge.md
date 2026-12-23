---
status: current
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
created: 2026-12-23
owners:
  - kandev
---

# Dynamic Agent Menu Badge System Design

## Purpose and boundaries

This design covers the install badge in the Settings menu for the Dynamic agent
(`AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33`). Discovery and the agent list do not
change.

## Settings menu install badge

`buildAgentsBranch` adds the Not installed badge to agents that CLI discovery did
not detect. It skips the agent named `dynamic`. That agent is virtual, so
discovery never lists it and a missing entry says nothing about its health.
