---
status: draft
system: plugins
created: 2026-12-30
owners:
  - kandev
---

# A live view from chat

## Overview

With Kanban and Office off, ask Home chat “Show me what my agent is doing”, rename the result and undo the edit. The plugin system owns the public data contract and which revision runs. Home supplies an ordinary chat and a configured agent. No repository is required.

**Native code is trusted and runs with the viewer's access.** Private means limited distribution. Undo changes which code loads and cannot reverse actions already taken.

## Requirements

### REQ-PLUGINS-CHAT-001: Live workspace data

- **AC-PLUGINS-CHAT-001.1:** A typed view shall follow the viewer's selected chat through running, waiting and idle, distinguish loading, no selection and retryable failure, and clear old results on switch, access loss or unload. Existing published plugins shall still load.
- **AC-PLUGINS-CHAT-001.2:** Authorized views shall page through task summaries and task sessions, follow changes and open the correct core detail. Foreign IDs, obsolete responses and incompatible hosts shall yield no data or navigation.

### REQ-PLUGINS-CHAT-002: Checked drafts

- **AC-PLUGINS-CHAT-002.1:** Server and desktop hosts shall fetch a pinned, verified compiler on the first Check, then compile the starter offline without development tools and return located syntax, type and recipe errors. Offline first use and unsupported platforms shall return a clear error. A missing or failed compiler shall produce no runnable revision.
- **AC-PLUGINS-CHAT-002.2:** An authorized author shall create, check, resume and list a private draft from local or remote chat. Retries shall preserve one draft, stale edits shall conflict and checking shall leave live views untouched. Other users shall receive neither source nor authoring tools for that draft.

### REQ-PLUGINS-CHAT-003: Private activation

- **AC-PLUGINS-CHAT-003.1:** Only a checked, current revision confirmed by the author's browser shall become active. A broken import, failed startup, disconnect or stale confirmation shall preserve the last confirmed choice through restart. Backend code and new permissions shall require human approval before execution, even solo.
- **AC-PLUGINS-CHAT-003.2:** Solo Apply shall go live immediately by default. An edit shall replace one card in place. One-click Undo shall restore the prior version or remove a first install. Agent MCP Undo shall restore the prior version, but ask the user to confirm before removing a first install. Desktop and phone users shall see a theme-aware, labelled status, retain chat and reach recovery by keyboard or touch even after a render failure.

### REQ-PLUGINS-CHAT-004: Distribution

- **AC-PLUGINS-CHAT-004.1:** The install setting shall allow stricter confirmation. From the second person joining, even mid-Apply, work shall remain author-only until one human approval shares a specific version with that workspace. Later edits and private Undo shall leave members on the approved version. Withdrawal or lost access shall remove it for affected viewers.

## Out of scope

Building Home, replacing Kanban, starting or stopping agents, arbitrary packages, granting permissions through chat and isolation of untrusted JavaScript. The small board follows the card proof.
