---
status: draft
system: ui
created: 2026-12-04
owners:
  - Kandev frontend
---

# Settings header actions

Users need to open Configuration Chat from settings without placing its launcher over a form control as they scroll.

## Requirements

### REQ-UI-SETTINGS-HEADER-ACTIONS-001: Configuration Chat on phones

#### Acceptance criteria

- **AC-UI-SETTINGS-HEADER-ACTIONS-001.1:** On a phone, the Settings header shall provide one visible 44px Configuration Chat action when the feature is available. The closed launcher shall leave the settings pane clear.
- **AC-UI-SETTINGS-HEADER-ACTIONS-001.2:** The action shall open the existing chat workspace and return focus to the launcher on dismissal. The opened chat, its close control, and any pending settings save actions shall fit the phone viewport.
- **AC-UI-SETTINGS-HEADER-ACTIONS-001.3:** Opening and dismissing chat, resizing the viewport, and navigating between settings pages shall preserve existing chat state and settings drafts according to their current lifecycles. Desktop shall retain its current launcher.

The [settings composition requirements](settings-composition.md) continue to own headings, group spacing, and form layout. This change uses the existing Configuration Chat controls and permissions.
