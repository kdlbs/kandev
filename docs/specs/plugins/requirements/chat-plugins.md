---
status: draft
system: plugins
created: 2026-12-30
owners:
  - kandev
---

# A live view from chat

## Overview

With the experimental `features.workbench` flag enabled and Kanban off for a workspace, ask Home chat to make a view, then edit or undo it. The flag is off by default. The plugin system owns the checked card contract and live revision; Home supplies the chat and configured agent. No repository is required.

**Native code is trusted and runs with the viewer's access.** Private means limited distribution. Undo changes which code loads and cannot reverse actions already taken.

## Requirements

### REQ-PLUGINS-CHAT-001: Live workspace data

- **AC-PLUGINS-CHAT-001.1:** A typed view shall follow the viewer's selected chat through running, waiting and idle, distinguish loading, no selection and retryable failure, and clear old results on switch, access loss or unload. Existing published plugins shall still load.
- **AC-PLUGINS-CHAT-001.2:** Authorized views shall page through task summaries and task sessions, follow changes and open the correct core detail. Foreign IDs, obsolete responses and incompatible hosts shall yield no data or navigation.

### REQ-PLUGINS-CHAT-002: Checked drafts

- **AC-PLUGINS-CHAT-002.1:** Server and desktop hosts shall fetch a pinned, verified compiler on the first Check, then compile the starter offline without development tools and return located syntax, type and recipe errors. Offline first use and unsupported platforms shall return a clear error. A missing or failed compiler shall produce no runnable revision.
- **AC-PLUGINS-CHAT-002.2:** An authorized author shall create, check, resume and list a private draft from local or remote chat. Retries shall preserve one draft, stale edits shall conflict and checking shall leave live views untouched. Other users shall receive neither source nor authoring tools for that draft.

### REQ-PLUGINS-CHAT-003: Private activation

- **AC-PLUGINS-CHAT-003.1:** Only a checked card module that its author's browser has loaded successfully shall become live. A failed import, start or render, disconnect, expiry or stale confirmation shall preserve the previous live choice. Card code shall run in the browser as trusted code, not as backend code. Reading tasks, creating or moving tasks, or sending to the originating chat shall require the relevant card ability and **Allow** before use.
- **AC-PLUGINS-CHAT-003.2:** A clean check shall apply a revision by default. Undo shall restore up to five earlier applied card versions, or remove a first install. Browser Undo shall restore immediately; agent MCP Undo shall ask for confirmation before removing the first install. Desktop and phone users shall see a labelled status, retain access to chat and reach retry or recovery after a render failure.

### REQ-PLUGINS-CHAT-004: Private ownership

- **AC-PLUGINS-CHAT-004.1:** A card and its source shall remain private to its author and workspace; this feature shall not install or share cards with other people. A new card revision shall go live only while the installation has one person. A second person joining shall keep the current version and refuse later apply operations.

## Out of scope

Replacing Kanban, starting agents directly, messaging chats other than the originating chat, arbitrary packages, granting permissions through chat and isolating trusted card JavaScript are out of scope. The current card blocks, messaging, file and data boundaries are specified in [the card kit](chat-home-card-kit.md).
