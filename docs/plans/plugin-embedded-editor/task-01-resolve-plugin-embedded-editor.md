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

Add `SupportsEmbeddedVscodeForSession` to the editor capabilities package. Load
the session's running executor record in the open-editor service and in the
task-session status path, and pass it to the resolver.

## Exclusions

- Built-in executor rules, the plugin protocol, and frontend code.

## Acceptance

1. A plugin session whose launch record declares the embedded editor reports
   `embedded_vscode: true` and can open `internal_vscode`.
2. A plugin session whose launch record does not declare it, or that has no
   running record, reports `embedded_vscode: false`, and the open-editor
   request returns the editor-unavailable error.
3. Built-in executor results are unchanged.

## Regression evidence

| Scenario | Criterion | Check |
| --- | --- | --- |
| Resolver matrix for plugin and built-in executors | 002.9 | `TestSupportsEmbeddedVscodeForSession` |
| Open-editor with declared, undeclared, and missing records | 002.4, 002.9 | `TestOpenEditor_InternalVscodePluginExecutorRequiresCapability`, `TestOpenEditor_InternalVscodePluginExecutorWithoutRunningRecordFailsClosed` |
| Task-session status capability | 002.9 | `TestGetTaskSessionStatus_PluginExecutorEmbeddedVscodeFollowsDeclaredCapability` |
