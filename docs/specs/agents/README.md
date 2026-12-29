---
status: draft
system: agents
specification_version: 1
migration: in_progress
owners:
  - kandev
---

# Agent system

## Purpose

The agent system owns configured agent identities, profiles, roles, permissions,
provider capabilities, and agent-facing runtime contracts.

## Ownership

This system owns agent profile data, role governance, profile-backed utility
agents, provider model options, agent permissions, and the agent capability
surface shared by task and Office consumers. Provider-neutral background-work
identity, observations, and capabilities belong here; task storage and UI consume
them without owning protocol semantics. Existing prompt admission and public
session-activity authority remain with Tasks and Platform.

The proposed [remote authentication admission contract](requirements/remote-auth-admission.md)
keeps provider method and profile-binding evidence here. Executor authority and
workflow transition policy retain their existing owners.

Kandev-supplied provider integration plugins also belong here. Their launch
configuration, declared behaviors, and observations extend the provider contract.
These implementation assets are separate from marketplace plugins for the
Kandev host, which retain their own plugin-system ownership.

## Exclusions

- Durable work items and workflow transitions belong to the [task and workflow
  system](../tasks/README.md).
- Autonomous Office identities and dashboards belong to the [Office
  system](../office/README.md).
- Presentation-only behavior belongs to the [UI system](../ui/README.md).

## Specification map

### Requirements

- [Rich diff preview](requirements/rich-diff-preview.md)
- [Agent Resume and Runtime Recovery](requirements/agent-resume-runtime-recovery.md)
- [Agent Resume Archive Recovery](requirements/agent-resume-archive-recovery.md)
- [Agent Rich Output](requirements/agent-rich-output.md)
- [Agent Stall Recovery](requirements/agent-stall-recovery.md)
- [ACP version negotiation](requirements/acp-v2-preview.md)
- [OpenCode integration and context usage](requirements/opencode-kandev-plugin.md)
- [Google Antigravity ACP Agent](requirements/antigravity-acp-agent.md)
- [FreeHand ACP Agent](requirements/freehand-acp-agent.md)
- [Maki ACP Agent](requirements/maki-acp-agent.md)
- [Agent Install Detection Bounds](requirements/agent-install-detection-bounds.md)
- [Collapsible Agent Blocks on the Agents Settings Page](requirements/collapsible-agent-blocks.md)
- [Cursor Subagent Metadata](requirements/cursor-subagent-metadata.md)
- [Cursor Todos](requirements/cursor-todos.md)
- [Dynamic Agent Routing Rollout Blockers](requirements/dynamic-agent-routing-rollout-blockers.md)
- [Dynamic Agent Routing](requirements/dynamic-agent-routing.md)
- [Dynamic Provider Model Options](requirements/dynamic-provider-options.md)
- [Session configuration feedback](requirements/session-configuration-feedback.md)
- [External Agent Permission Resolution](requirements/external-permission-resolution.md)
- [Agent Git permission boundary](requirements/git-operations-permission-boundary.md)
- [Agent Creation Governance](requirements/governance.md)
- [Granular Agent Permissions](requirements/granular-permissions.md)
- [Hide Disabled Agent Profiles from Left Panel Navigation](requirements/hide-disabled-profiles-nav.md)
- [Injected Skill Naming](requirements/injected-skill-naming.md)
- [Mock-agent slow command duration syntax](requirements/mock-agent-slow-duration.md)
- [Native Code Review](requirements/native-code-review.md)
- [Native Code Review Writer Exclusion](requirements/native-code-review-writer-exclusion.md)
- [No Silent Model Fallback](requirements/no-silent-model-fallback.md)
- [Harness session continuity](requirements/harness-session-continuity.md) (draft)
- [Agent MCP Timeout Budgets](requirements/mcp-timeout-budgets.md)
- [No Silent Model Fallback](requirements/no-silent-model-fallback.md), including
  profile-selector warning placement and executor-authoritative task warnings.
- [Copy agent configuration to isolated executors](requirements/portable-agent-configuration.md)
- [Disable an Agent Profile](requirements/profile-disable.md)
- [Agent Profile Recent Use](requirements/profile-recent-use.md)
- [Duplicate an Agent Profile](requirements/profile-duplicate.md)
- [Agent Roles — Security, QA, and DevOps](requirements/roles.md)
- [Managed npm runtime recovery](requirements/managed-npm-runtime-recovery.md)
- [Managed Agent Runtime Versions and Updates](requirements/runtime-updates.md)
- [MCP Bridge Reliability](requirements/mcp-bridge-reliability.md)
- [MCP Protocol Compatibility](requirements/mcp-protocol-compatibility.md)
- [MCP tool discovery guidance](requirements/mcp-tool-discovery-guidance.md)
- [Simplify the agent settings profile layout](requirements/settings-profile-layout.md)
- [Spawn Session Effective Agent Profile](requirements/spawn-session-effective-profile.md)
- [Subagent context persistence](requirements/subagent-context-persistence.md)
- [Profile-backed Utility Agents](requirements/utility-agent-profiles.md)
- [Workspace MCP Configuration](requirements/workspace-mcp-configuration.md)
- [Plan injection budget](requirements/plan-injection-budget-01.md)
- [Probe Failure Diagnostics](requirements/probe-failure-diagnostics.md)
- [Unknown Bootstrap Failure Class](requirements/unknown-bootstrap-failure-class.md)

### System design

- [Rich diff preview](system-design/rich-diff-preview.md)
- [Native code review writer exclusion](system-design/native-code-review-writer-exclusion.md)
- [Native code review local sources](system-design/native-code-review-local-source.md)
- [Agent Resume and Runtime Recovery](system-design/agent-resume-runtime-recovery.md)
- [ACP version negotiation](system-design/acp-v2-preview.md)
- [OpenCode integration and context usage](system-design/opencode-kandev-plugin.md)
- [Google Antigravity ACP Agent](system-design/antigravity-acp-agent.md)
- [FreeHand ACP Agent](system-design/freehand-acp-agent.md)
- [Maki ACP Agent](system-design/maki-acp-agent.md)
- [Agent Install Detection Bounds](system-design/agent-install-detection-bounds.md)
- [Cursor Todos](system-design/cursor-todos.md)
- [Harness session continuity](system-design/harness-session-continuity.md) (draft)
- [Injected Skill Naming](system-design/injected-skill-naming.md)
- [Injected Skill Naming Migration](system-design/injected-skill-naming-migration.md)
- [Dynamic Agent Routing System Design Part 1](system-design/dynamic-agent-routing-01.md)
- [Dynamic Agent Routing System Design Part 2](system-design/dynamic-agent-routing-02.md)
- [Session configuration feedback](system-design/session-configuration-feedback.md)
- [Agent Profile Recent Use](system-design/profile-recent-use.md)
- [No Silent Model Fallback System Design Part 1](system-design/no-silent-model-fallback-01.md)
- [No Silent Model Fallback System Design Part 2](system-design/no-silent-model-fallback-02.md)
- [Managed Agent Runtime Versions and Updates System Design Part 1](system-design/runtime-updates-01.md)
- [Managed Agent Runtime Versions and Updates System Design Part 2](system-design/runtime-updates-02.md)
- [Managed npm runtime recovery](system-design/managed-npm-runtime-recovery.md)
- [Managed Runtime Default Activation](system-design/runtime-default-activation.md)
- [MCP Bridge Reliability](system-design/mcp-bridge-reliability.md)
- [Agent MCP Timeout Budgets](system-design/mcp-timeout-budgets.md)
- [MCP Protocol Compatibility](system-design/mcp-protocol-compatibility.md)
- [MCP tool discovery guidance](system-design/mcp-tool-discovery-guidance.md)
- [Subagent context persistence System Design Part 1](system-design/subagent-context-persistence-01.md)
- [Subagent context persistence System Design Part 2](system-design/subagent-context-persistence-02.md)
- [Subagent context persistence System Design Part 3](system-design/subagent-context-persistence-03.md)
- [Subagent context persistence System Design Part 4](system-design/subagent-context-persistence-04.md)
- [Subagent context persistence System Design Part 5](system-design/subagent-context-persistence-05.md)
- [Subagent context persistence System Design Part 6](system-design/subagent-context-persistence-06.md)
- [Subagent context persistence System Design Part 7](system-design/subagent-context-persistence-07.md)
- [Subagent context persistence System Design Part 8](system-design/subagent-context-persistence-08.md)
- [Profile-backed Utility Agents](system-design/utility-agent-profiles.md)
- [Workspace MCP Configuration](system-design/workspace-mcp-configuration.md)
- [Workspace MCP pending comparison](system-design/workspace-mcp-pending-changes.md)
- [Workspace MCP setup and resolution delivery](system-design/workspace-mcp-resolution-delivery.md)
- [Plan injection budget System Design Part 1](system-design/plan-injection-budget-01.md)
- [Plan injection budget System Design Part 2](system-design/plan-injection-budget-02.md)
- [Probe Failure Diagnostics](system-design/probe-failure-diagnostics.md)

## Migration record

Migration remains in progress while legacy source detail is extracted from the
canonical requirement and system-design documents. Use the catalog command to
find current sources.

## Related systems

- [Settings parity](../platform/requirements/agent-settings-parity.md): owns the
  shared discovery and interface contract. Agents retain profile data ownership.
- [Tasks](../tasks/README.md): consumes agent profiles for task execution.
- [Office](../office/README.md): consumes agent identities for autonomous work.
- [Platform](../platform/README.md): owns shared process and runtime services.
- [Costs](../costs/README.md): owns usage accounting and conversation cost projections from normalized provider observations.
