---
status: active
system: platform
created: 2026-12-15
owners:
  - kandev
---

# Background work graduation requirements

## Overview

Platform owns the retirement of installation controls. The [Agents contract](../../agents/requirements/background-work.md)
continues to own job identity, provider capabilities and the desktop and phone
experience. This requirement replaces the shared opt-out clauses of
AC-AGENTS-BACKGROUND-WORK-001.3 and 001.5.

## Terminology

A managed launch receives Kandev's typed startup payload. A retired override is
a saved value that can no longer influence behavior.

## Requirements

### REQ-PLATFORM-BG-GRADUATION-001: Standard inspection

**Intent:** Make background inspection consistently available after upgrade.

**User story:** As a task owner I want to inspect a supported job from the task without configuring an installation switch.

#### Acceptance criteria

- **AC-PLATFORM-BG-GRADUATION-001.1:** After a fresh start or upgrade in any shipped profile, Feature Toggles, the runtime registry API and the browser feature payload shall omit the shared toggle. Old true and false environment or database values shall have no effect. Editing the retired key shall fail without changing stored rows.
- **AC-PLATFORM-BG-GRADUATION-001.2:** On desktop and phone a user shall be able to open Background Work with no running job, observe one supported job across reconnect, and find its terminal state in history. A late snapshot shall neither duplicate nor revive it.
- **AC-PLATFORM-BG-GRADUATION-001.3:** HTTP, WebSocket and runtime actions shall retain ownership, permission, current-state and advertised capability checks. Unsupported operations and stale identities shall produce no provider action. Older or unmanaged peers shall keep their existing safe behavior. Independent provider toggles shall remain unchanged.
- **AC-PLATFORM-BG-GRADUATION-001.4:** Before release, operators shall be told that explicit opt-outs expire, what observations become available and how to roll back. An upgrade shall neither erase existing history nor infer live jobs from it.

## Out of scope

SSH, canvases, coordinator storage, new provider support, retention changes,
new control endpoints and provider admission or prompt delivery changes.
