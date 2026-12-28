---
status: active
system: office
created: 2026-12-06
owners:
  - kandev
---

# Office settings layout

## Overview

Office operators need to see the settings that affect the current job.
Office owns the visible settings choices and effective state for workspaces, routes, routines, projects, and agents.

## Requirements

### REQ-OFFICE-SETTINGS-LAYOUT-001: Find workspace settings by purpose

#### Acceptance criteria

- **AC-OFFICE-SETTINGS-LAYOUT-001.1:** Preferences shall show a single heading for each group. Configuration and sync shall identify local files, repository sync, and export as distinct actions.
- **AC-OFFICE-SETTINGS-LAYOUT-001.2:** Routing shall show default tier, provider fallback, and effective status before access to role and event overrides. Users shall be able to open and edit those overrides.
- **AC-OFFICE-SETTINGS-LAYOUT-001.3:** Workspace settings shall preserve supported links, dirty state, permission restrictions, error feedback, and confirmation behavior. Changed phone settings shall fit without horizontal document scrolling.

### REQ-OFFICE-SETTINGS-LAYOUT-002: Read and edit a routine schedule

#### Acceptance criteria

- **AC-OFFICE-SETTINGS-LAYOUT-002.1:** A routine shall show its assignee, its trigger or schedule state, and its next run where known. Enabled and scheduled shall be distinguishable.
- **AC-OFFICE-SETTINGS-LAYOUT-002.2:** Routine policy labels shall describe the effect of an active run or a missed occurrence. Raw schedule syntax and policy limits shall be available with their current validation.
- **AC-OFFICE-SETTINGS-LAYOUT-002.3:** On phones, routine controls shall stack in one column. The full selected policy shall be readable and its picker and save action shall remain reachable.

### REQ-OFFICE-SETTINGS-LAYOUT-003: Find project work and agent settings

#### Acceptance criteria

- **AC-OFFICE-SETTINGS-LAYOUT-003.1:** A project shall show its task list before repository and executor settings. Users shall be able to open a task and reach the existing project settings.
- **AC-OFFICE-SETTINGS-LAYOUT-003.2:** Agent configuration shall show identity and execution settings first. A summary of effective capabilities shall link to Permissions when available.
- **AC-OFFICE-SETTINGS-LAYOUT-003.3:** Project and agent controls shall retain their existing permissions, source state, validation, and save behavior on desktop and phone.

## Out of scope

- Provider precedence, approval rules, routine execution, and synchronization behavior.
- New settings navigation routes, workspace defaults, and permission models.
