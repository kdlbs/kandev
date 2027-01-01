---
status: draft
system: office
created: 2026-12-15
owners:
  - jcfs
---

# Automation creation navigation requirements

## Overview

The Office automation overview and sidebar are where people return to check runs.
They need a predictable way to start another automation there.

## Requirements

### REQ-OFFICE-AUTOMATION-NAV-001: Create from the active workspace

**Intent:** Keep creation discoverable after the first automation.

**User story:** As a workspace member, I want to start another automation while
reviewing runs so I can skip the search through workspace settings.

#### Acceptance criteria

- **AC-OFFICE-AUTOMATION-NAV-001.1:** With zero, one or many automations, the
  expanded desktop Automations section shall offer one labelled New Automation
  link alongside Open automations. Existing automation links shall remain usable.
- **AC-OFFICE-AUTOMATION-NAV-001.2:** The overview shall keep a primary creation
  action beside Refresh even with existing runs. All creation shortcuts shall
  open the active workspace's blank editor directly, including after a workspace
  switch. With no resolved workspace they shall provide no invalid destination.
- **AC-OFFICE-AUTOMATION-NAV-001.3:** On phones the overview shall show a plus and
  New with the full accessible name New Automation. At default scale the visible
  button shall be 28 px tall. Both header actions shall have separate tap targets
  at least 44 px square. Desktop shall show the full label.
- **AC-OFFICE-AUTOMATION-NAV-001.4:** Export, Import YAML and New Automation in
  workspace settings shall share the standard height, 28 px at default desktop
  scale and at least 44 px on touch devices. All three actions shall remain available.

## Out of scope

Editor fields, save behavior, scheduling, run history and global button styling.
