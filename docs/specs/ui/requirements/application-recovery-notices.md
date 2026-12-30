---
status: active
system: ui
created: 2026-12-29
updated: 2026-12-29
owners:
  - kandev
---

# Application Recovery Notice Requirements

## Overview

Kandev shows application-wide problems above the current route, or in place of
the route when it cannot render. These surfaces must tell the user what happened
and what to do next. They must not take more space or look more severe than the
problem justifies.

This contract owns presentation. The owning systems keep the conditions,
permissions, and recovery actions for
[backend restart](../../platform/requirements/backend-restart-page-recovery.md),
[agent runtime availability](../../platform/requirements/agent-runtime-availability.md),
[connectivity](ws-connectivity-warning.md), and
[database maintenance progress](../../system-page/requirements/database-maintenance-progress.md).

## Requirements

### REQ-UI-APPLICATION-RECOVERY-NOTICES-001: Compact application notices

**Intent:** Users notice an application-wide problem without losing their place.

#### Acceptance criteria

- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.1:** Each application notice shall
  use one full-width in-flow bar above route content. It shall contain an icon,
  a short title, one short explanation, and any available actions. When its text
  fits on one line on desktop, the bar shall be no taller than 40px.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.2:** Severity shall match impact.
  Stopped agents use error styling. A lost connection uses warning styling.
  A backend restart uses informational styling. Recovery in progress uses
  neutral styling. Expected background work uses neutral styling. Title and body
  text shall use normal text colors.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.3:** When several notices apply, the
  region shall show one, in this order: agent runtime, backend restart, lost
  connection, database maintenance progress. A labelled control shall show how many
  others exist and shall reveal them with their actions.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.4:** The agent runtime notice shall
  distinguish stopped, failed retry, outdated retry, and recovering states. When
  the user cannot act in Kandev, it shall name the next step. It shall state
  that saved work is safe unless a failed retry needs that space.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.5:** On phone, actions shall have a
  44px touch target. A notice with one action shall keep it beside the text.
  Notices shall not cause horizontal overflow at 320px or cover navigation.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-001.6:** Notices shall announce changes to
  assistive technology, support keyboard operation, and not rely on color.

### REQ-UI-APPLICATION-RECOVERY-NOTICES-002: Full-page failures

**Intent:** A page that cannot render still tells the user how to recover.

#### Acceptance criteria

- **AC-UI-APPLICATION-RECOVERY-NOTICES-002.1:** When application startup fails,
  Kandev shall show a centered page titled **Kandev could not start** with a
  short next step and a **Reload** action. It shall not show unstyled text.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-002.2:** When a route fails to render,
  Kandev shall keep navigation available and state that the rest of Kandev still
  works. It shall offer **Reload** and **Copy error details**.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-002.3:** Raw error text shall not appear on
  screen. It shall reach the clipboard only after the user selects **Copy error
  details**. The user shall see whether the copy succeeded.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-002.4:** When the installed offline page
  opens, it shall state that Kandev cannot be reached and ask the user to check
  both Kandev and the network. It shall not claim that the device is offline.
- **AC-UI-APPLICATION-RECOVERY-NOTICES-002.5:** While the offline page is visible,
  it shall check every five seconds whether Kandev is ready. It shall reload the
  current location when Kandev is ready. **Try now** shall reload immediately.

## Out of scope

- Toasts, inline form errors, and plugin or panel error surfaces.
- Restart and self-update progress surfaces, and the backend startup page.
- Changes to retry limits, reconnect timing, or runtime recovery.
