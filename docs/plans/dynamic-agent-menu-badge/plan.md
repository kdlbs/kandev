---
created: 2026-12-23
status: complete
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-001
system_design:
  - ../../specs/agents/system-design/dynamic-agent-menu-badge.md
legacy_specs: []
---

# Dynamic agent install badge in the Settings menu

## Overview

The Settings menu marks Dynamic as Not installed
([#6099](https://github.com/kdlbs/kandev/issues/6099)). Dynamic has no CLI, so
discovery never lists it.

## Approach

Skip the badge for the virtual `dynamic` agent where the menu branch is built.
Undetected CLI agents keep it. Discovery and the agent list do not change.

## Work orders

- [x] [Task 01: Drop the badge for Dynamic](task-01-drop-dynamic-badge.md)
