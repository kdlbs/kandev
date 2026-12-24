---
created: 2026-12-21
status: implemented
requirements:
  - REQ-AGENTS-MCP-APPLY-001
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
legacy_specs: []
---

# Qualify the managed Codex App Server update

## Overview

The managed Codex App Server upgrade must preserve live task MCP updates.
The [review finding](https://github.com/kdlbs/kandev/pull/6072#discussion_r5009185656)
identified that provider replacement admitted the previous pin and excluded
0.179.0. Qualify 0.179.0 with the native conformance fixture before admitting
it, and check future managed defaults against the qualified versions.

## Work orders

- [x] [Task 01: Qualify Codex App Server 0.179.0](task-01-codex-provider-replacement.md)
