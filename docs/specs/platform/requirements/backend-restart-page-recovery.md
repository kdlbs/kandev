---
status: active
system: platform
created: 2026-09-03
updated: 2026-12-29
owners:
  - kandev
---

# Backend Restart Page Recovery Requirements

## Overview

An open Kandev document can outlive the backend process that created it. The
document then contains old boot data, cached route data, and an old agent
settings interlock token. A later action can fail with an internal error, or it
can use data that no longer matches the running backend.

Kandev must detect a confirmed backend restart before the next user action. It
must reload a page the user has not touched, or show one clear reload notice on
every authenticated application route.

## Terminology

- **Backend generation:** One backend process lifetime, identified by its
  `boot_id`.
- **Page generation:** The backend generation in the document boot payload.
- **Reload-required state:** A document state that starts after proof that the
  backend generation changed. It ends only when the browser loads a new
  document.
- **Untouched document:** A document that has received no pointer press, click,
  key press, text input, paste, or drop since it loaded, and in which no
  embedded frame has taken focus. Any of these makes it a touched document
  until the next load. Scrolling with a wheel does not.
- **Application route:** An authenticated route inside the shared application
  shell. Login, setup, and other routes outside that shell are not application
  routes.

## Requirements

### REQ-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001: Detect and recover an old application document

**Intent:** Tell users to reload as soon as Kandev proves that an open document
belongs to an earlier backend process.

**User story:** As a Kandev user, I want an immediate reload alert after the
backend restarts. This alert stops me from using an old application document.

#### Acceptance criteria

- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.1:** Each application
  document shall receive the current backend `boot_id` in its boot payload.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.2:** After each successful
  WebSocket connection, the document shall request current system information
  without using a cached response.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.3:** If the returned
  `boot_id` differs from the page generation, Kandev shall enter the
  reload-required state without another user action.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.4:** Kandev shall not enter
  the reload-required state because of a disconnect, a failed identity request,
  or a response with the same `boot_id`.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.5:** While the document is in the reload-required state and is not
  reloading automatically, every application route shall show one persistent,
  non-dismissible, in-flow reload notice. Client-side navigation shall not hide
  or duplicate it.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.6:** The notice shall state that Kandev restarted and that a reload gets
  live data. It shall warn that the reload discards unsaved edits. It shall use
  informational styling, not error styling.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.7:** The notice shall include a **Reload** action. Kandev shall reload
  automatically only under criterion 001.13.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.8:** The reload action shall
  reload the current browser location. The new document shall use the current
  backend generation and clear the reload-required state.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.9:** A protected agent
  settings rejection with the stable stale-interlock code shall also enter the
  same reload-required state. This fallback shall suppress the internal error
  and duplicate operation errors.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.10:** An intentional restart
  or self-update flow shall use the same recovery state. Kandev shall show only
  one reload-required surface when that flow already owns the reload action.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.11:** Other authorization,
  connectivity, and settings errors shall keep their current behavior.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.12:** Desktop, tablet, and
  phone layouts shall provide the same recovery outcome. The action shall
  support keyboard use and a touch target of at least 44px on phone layouts.
  The notice shall not cause horizontal overflow or cover navigation.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.13:** When a `boot_id` change puts an untouched document into the
  reload-required state, Kandev shall reload the current location once without
  a user action. This includes a browser tab that was closed and reopened.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.14:** Kandev shall not reload a touched document automatically. It shall
  not reload automatically while an intentional restart or self-update flow
  owns the reload, or after a stale-interlock rejection.
- **AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.15:** Kandev shall reload a tab automatically at most once in 60 seconds.
  When it cannot record that limit, or the limit is reached, it shall show the
  notice instead.

## User-visible contract

The English notice uses this copy:

- Title: **Kandev restarted**
- Body: **Reload to get live data. Unsaved edits on this page will be lost.**
- Action: **Reload**

The [application recovery notices](../../ui/requirements/application-recovery-notices.md)
contract owns its presentation.

All visible copy is localized. Diagnostic details and the internal interlock
message do not appear in this alert.

## Scenarios

- **GIVEN** an application document from the current backend, **WHEN** its
  WebSocket reconnects to the same process, **THEN** no reload alert appears.
- **GIVEN** a touched application document, **WHEN** the backend restarts and the
  WebSocket reconnects, **THEN** the reload notice appears before another user
  action and the document does not reload.
- **GIVEN** an untouched application document, **WHEN** the backend restarts and
  the WebSocket reconnects, **THEN** the document reloads once at the same
  location and shows no notice.
- **GIVEN** a system information request fails, **WHEN** Kandev has no process
  identity proof, **THEN** only the existing connectivity behavior applies.
- **GIVEN** the reload alert is visible, **WHEN** the user changes application
  routes, **THEN** the same alert remains visible.
- **GIVEN** a profile save races with restart detection, **WHEN** the backend
  returns the stale-interlock code, **THEN** the same reload alert appears. The
  internal message stays hidden.
- **GIVEN** the reload alert is visible, **WHEN** the user selects **Reload**,
  **THEN** the browser reloads the current location. The new document
  does not contain the alert.

## Out of scope

- Automatic reload of a touched document, or detection of individual unsaved
  edits.
- Persistence or restoration of unsaved form data.
- A restart alert based only on a network failure or WebSocket disconnect.
- Changes to the security claims, token transport, or route scope of the
  interim settings interlock.
- Backend process history or restart metrics.

## Related requirements

- [Agent Runtime Availability](agent-runtime-availability.md)
- [Session subscription recovery](session-subscription-recovery.md)
- [Semantic Notifications](notifications.md)
