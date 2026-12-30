---
status: active
system: plugins
created: 2026-12-29
owners: [kandev]
---

# Plugin stylesheet versioning

## Overview

Plugin authors can change their layout and styles together. The plugin host owns
the release selected for both resources across all plugin contributions.

## Requirements

### REQ-PLUGINS-STYLES-001: Consistent plugin styles across releases

Users should see the installed release's styling without clearing browser data.

#### Acceptance criteria

- **AC-PLUGINS-STYLES-001.1:** When a user opens Kandev after a plugin upgrade
  or activates the new version in an open tab, Kandev shall request every
  declared stylesheet under a distinct address for that release. With those
  files available, the plugin's controls shall use the new release's styles
  on desktop and phone, including after reload.
- **AC-PLUGINS-STYLES-001.2:** When a user reloads an unchanged plugin, Kandev
  shall reuse the same stylesheet addresses in declaration order. Plugins
  without declared styles shall generate no stylesheet requests.

## Out of scope

The host cannot supply missing package files or force an intermediary to honor
query parameters. Unavailable styles can leave the plugin partially styled.
Reloading after availability returns shall request the installed release again.
This change excludes custom assets loaded by plugin code and changes to plugin layouts.
