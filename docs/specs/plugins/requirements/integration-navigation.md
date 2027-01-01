---
status: active
system: plugins
created: 2026-12-03
owners:
  - kandev
---

# Workspace integration navigation for plugins

## Overview

An integration plugin can publish a different enabled state for each workspace.
Users can hide links to disabled integrations in the workspace they are using.
The plugin system owns the registration and publication contract.

## Requirements

### REQ-PLUGINS-INTEGRATION-NAVIGATION-001: Workspace visibility for plugin integration links

A plugin author can link a navigation item to an integration the plugin owns.
The link follows the existing **Hide disabled integrations from left panel
navigation** preference.

#### Acceptance criteria

- **AC-PLUGINS-INTEGRATION-NAVIGATION-001.1:** A plugin author shall be able to
  supply an optional integration ID when registering an item in the Integrations
  section. The link applies only to an integration that the same plugin registers.
- **AC-PLUGINS-INTEGRATION-NAVIGATION-001.2:** When the preference is on and
  the plugin reports that the integration is disabled in the active workspace,
  Kandev shall hide the linked item. Kandev shall omit it from the desktop
  sidebar, mobile menu, and selectable sidebar shortcut targets.
- **AC-PLUGINS-INTEGRATION-NAVIGATION-001.3:** When the preference is off or the
  active workspace state is enabled or unknown, the item shall follow its
  existing placement rules. Items without a valid link shall follow those rules
  in every workspace.
- **AC-PLUGINS-INTEGRATION-NAVIGATION-001.4:** When the active workspace, the
  preference, or the linked integration state changes, the navigation and
  shortcut targets shall update without a page reload.
- **AC-PLUGINS-INTEGRATION-NAVIGATION-001.5:** When a link becomes unavailable,
  Kandev shall retain its saved layout position and visibility. Saved shortcuts
  to the link shall follow the unavailable target behavior. When the link
  becomes eligible again, Kandev shall restore the saved placement and resolve
  its saved shortcuts.

## Related requirements

- [Built-in integration navigation preference](../../integrations/requirements/enable-disable-toggle.md)
- [Sidebar customization and unavailable targets](../../ui/requirements/sidebar-customization.md)

## Out of scope

- Plugin integration card switches and task panel workspace context.
- Changes to plugin routes or integration permissions.

## Implementation plan

[Workspace integration navigation for plugins](../../../plans/plugin-integration-navigation/plan.md)
