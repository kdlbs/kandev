---
id: "01-route-plugin-terminals"
title: "Route plugin executor terminals through agentctl"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-002
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-002.1
  - AC-TASKS-TERMINAL-TARGET-002.2
  - AC-TASKS-TERMINAL-TARGET-002.3
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
---

# Route plugin executor terminals through agentctl

## Summary

Open terminals for plugin executor sessions in the provider runtime through
the execution's agentctl, using the existing remote shell path.

## Scope

Set `is_remote` when lifecycle clones plugin executor metadata. Recognize the
plugin remote runtime in `IsRemoteSession` and `ShouldUseContainerShell`, and
the stored executor type in the workspace-info fallback. Copy `is_remote` from
the checkpoint when the inventory store merges an existing row.

## Exclusions

- The shared remote shell path's initial command, teardown, liveness, and
  working directory handling.

## Acceptance

1. A running plugin execution is remote, and its terminals use agentctl.
2. A plugin session that is not in memory selects the same path from stored
   workspace information.
3. Launch and recovery keep the remote flag in memory and in the stored row,
   including a row stored before the flag existed.

## Regression evidence

| Scenario | Criterion | Check |
| --- | --- | --- |
| Running plugin execution | 002.1 | `TestIsRemoteSession_PluginRemoteRuntime` and `TestShouldUseContainerShell_PluginRemoteRuntime` use an in-memory execution. |
| Plugin session not in memory | 002.2 | `TestShouldUseContainerShell_PluginRemoteRuntime` reads the runtime from workspace information. |
| Launch, recovery, and legacy rows | 002.3 | The plugin launch and recovery tests read the stored record. `TestPluginExecutorInventoryCheckpointAddsRemoteFlagToExistingRow` checkpoints a row without the flag. |
