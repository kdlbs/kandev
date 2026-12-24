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

## ASCII UI preview

### UI-01: Expanded Agents branch

Open Settings > Agents in the desktop sidebar, or expand Agents on the phone
Settings index (`/settings`). The phone index uses the same tree and badge rule,
with touch rows in the existing scrolling page. Navigation and row actions do
not change.

```text
Before                         After
Agents (expanded)              Agents (expanded)
  Mock     [Not installed]       Mock     [Not installed]
  Dynamic  [Not installed]       Dynamic
```

The badge difference is required; the spacing is illustrative.
`AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33` is checked in desktop Chromium and
mobile-chrome with an undetected CLI and a saved Dynamic profile.

## Work orders

- [x] [Task 01: Drop the badge for Dynamic](task-01-drop-dynamic-badge.md)
