---
status: active
system: ui
created: 2026-12-06
owners:
  - kandev
---

# Workflow settings layout

## Overview

Users need to scan a workflow and edit one step without losing their place.
UI owns this editor layout. The Tasks system owns workflow execution and saved workflow data.

## Requirements

### REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001: Focused workflow step settings

#### Acceptance criteria

- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.1:** The Workflows page shall retain the compact workflow list and one prominent Add workflow action. Import and export shall remain reachable in the page menu.
- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.2:** The step overview shall appear above workflow-wide fields. At a wide desktop viewport, opening a step shall show its settings below the connected step cards and above the workflow-wide fields. The cards shall show the workflow order, and the selected step shall be identifiable without color.
- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.3:** Step editing shall show the agent, instructions, and transitions before advanced settings. Each transition shall show its event and outcome. Active errors shall stay visible.
- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.4:** On phones, users shall select steps from a vertical list and open a full-height step editor. Back shall return to the same workflow and step position.
- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.5:** Step selection, Back, and viewport changes shall preserve drafts. Save, Discard, deep links, source ownership, and read-only workflow behavior shall retain their current rules.
- **AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.6:** A workflow shall offer a link to tasks in that workflow. Task activity and eligible agent sessions shall remain reachable through existing task routes.

## Out of scope

- Workflow execution, synchronization formats, and transition semantics.
- A new workflow canvas or workflow run history store.
