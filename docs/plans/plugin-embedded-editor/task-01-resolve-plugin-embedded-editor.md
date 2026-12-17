---
id: "01-resolve-plugin-embedded-editor"
title: "Resolve embedded VS Code from the plugin launch record"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-PLUGIN-002
acceptance_criteria:
  - AC-EXECUTORS-PLUGIN-002.4
  - AC-EXECUTORS-PLUGIN-002.9
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
---

# Resolve embedded VS Code from the plugin launch record

## Summary

Offer **VS Code (Embedded)** on a plugin session only when its recorded
effective capabilities include the embedded editor.

## Scope

Add `SupportsEmbeddedVscodeForSession` to the editor capabilities package. Use
only negotiated capability inventory, recompute the capability intersection
when recovery finds a resource, and apply the same check to backend code-server
start and open-file requests. Reuse the running record loaded for task-session
status.

## Exclusions

- Built-in executor rules, the plugin protocol, and frontend code.

## Acceptance

1. A plugin session with negotiated effective support reports
   `embedded_vscode: true` and can open `internal_vscode`.
2. Manifest-only inventory in `allocating`, a downgraded recovered resource, or
   a missing running record reports `embedded_vscode: false` and blocks every
   backend code-server start path.
3. Built-in executor results and code-server paths remain unchanged.

## Regression evidence

| Scenario | Criterion | Check |
| --- | --- | --- |
| Resolver matrix for plugin and built-in executors | 002.9 | `TestSupportsEmbeddedVscodeForSession` |
| Open-editor with declared, undeclared, and missing records | 002.4, 002.9 | `TestOpenEditor_InternalVscodePluginExecutorRequiresCapability`, `TestOpenEditor_InternalVscodePluginExecutorWithoutRunningRecordFailsClosed` |
| Recovered resource capability intersection | 002.9 | `TestAcceptRecoveredPluginExecutorResourceIntersectsCapabilities` |
| Direct start and open-file guard | 002.9 | `TestVscodeHandlersRequireEffectivePluginEditorCapability` |
| Task-session status capability | 002.9 | `TestGetTaskSessionStatus_PluginExecutorEmbeddedVscodeFollowsDeclaredCapability` |
