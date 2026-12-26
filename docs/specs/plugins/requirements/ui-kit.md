---
status: active
system: plugins
created: 2026-12-25
owners:
  - kandev
---

# Plugin UI kit requirements

## Overview

Plugin authors need a small, supported way to offer the same choices across
input modes. Plugins owns the SDK promise. The UI system owns the underlying
primitives. A gallery is an opt-in sample plugin. An independent example is a
forkable plugin maintained and built outside the Kandev checkout.

## Requirements

### REQ-PLUGINS-UI-KIT-001: Portable plugin controls

Authors should be able to predict which interactions the host handles and
which they need to test themselves.

#### Acceptance criteria

- **AC-PLUGINS-UI-KIT-001.1:** Authors shall find every exposed UI name classified by support, including supported styling, version and deprecation rules, adapter gaps, private boundaries and custom-content responsibilities. Existing plugins shall retain their controls. Authors shall be able to detect missing menu support and leave the rest of the plugin usable.
- **AC-PLUGINS-UI-KIT-001.2:** In the starter gallery, users shall open a named action menu, skip disabled choices, dismiss without changing state or select once, and regain visible trigger focus after keyboard selection or Escape. Touch users shall reach the same actions without hover, including after rotation and scrolling, with unclipped targets of at least 44 CSS pixels on phones and coarse pointers.
- **AC-PLUGINS-UI-KIT-001.3:** In light and dark themes users shall see readable sample typography, spacing, icons and status. Locale changes shall update visible and accessible names without resetting selection. Users shall distinguish loading, empty and failed previews, retry a failure to see results and leave the sample without changing task data or preferences.
- **AC-PLUGINS-UI-KIT-001.4:** Authors shall be able to fork and build the independent example from a separate local checkout with the public SDK alone and reproduce the gallery interaction and recovery on both layouts. Neither sample shall require private host imports. Without an enabled sample the ordinary workbench shall remain unchanged.

## Out of scope

General view replacement, trust or lifecycle audits, new grants, marketplace
distribution, enforcing custom markup styling and redesigning existing slots.
