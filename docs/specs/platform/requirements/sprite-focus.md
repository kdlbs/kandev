---
status: active
system: platform
created: 2026-12-22
owners:
  - kandev
---

# Returning to a sleeping Sprite

## Overview

A user returning to a task can tell whether its workspace is sleeping and regain access without sending a message. This extends [remote continuity](remote-executor-continuity.md) across both [Sprite generations](../../executors/requirements/sprite-runtime.md). Focus means opening or returning to the active task in a visible foreground window.

## Requirements

### REQ-PLATFORM-SPRITE-FOCUS-001: Workspace recovery on focus

**Intent:** Users can leave tasks idle and return to the same conversation on Sprite 1 and Sprite 2.

#### Acceptance criteria

- **AC-PLATFORM-SPRITE-FOCUS-001.1:** On desktop and phone, the task cloud shall distinguish provider-confirmed standby or sleep, unknown status, manual stop and failed connection. The active session shall show recovery progress and indicate connection only after verification. Waiting for input and failed status reads alone shall never imply sleep or failure.
- **AC-PLATFORM-SPRITE-FOCUS-001.2:** When a disconnected eligible task gains focus, Kandev shall refresh unknown status and automatically wake a confirmed sleeping or standby Sprite and reconnect to its surviving session. It shall preserve task identity, history, modified and untracked files and any pending turn without submitting a prompt, repeating work or replacing the agent.
- **AC-PLATFORM-SPRITE-FOCUS-001.3:** Background polling, hover, hidden tabs, manual stops, workflow holds and healthy connections shall cause no focus wake. Concurrent focus events shall share a single wake per Sprite. Stale results shall never attach a switched or stopped session.
- **AC-PLATFORM-SPRITE-FOCUS-001.4:** When reconnection fails, desktop and phone shall offer a bounded user retry for transient failures, retain unknown status when evidence is unavailable and preserve explicit Resume or blocked recovery for missing or uncertain session ownership. No attempt shall replace a missing workspace.
- **AC-PLATFORM-SPRITE-FOCUS-001.5:** On either generation, focus shall restore a verified missing managed controller and recover the same eligible idle native conversation when the original workspace, history and exclusive ownership are proven. Concurrent file, Git and workspace reads shall neither initiate recovery nor displace it. A recoverable interruption shall preserve the prior task and session state and show recovery actions without reporting a failed task.
- **AC-PLATFORM-SPRITE-FOCUS-001.6:** Each sibling session shall recover only from its own complete matching checkpoint. Incomplete or conflicting evidence shall leave that session safely pending with a visible explanation, without repeated invalid attempts or interference with another session. New valid evidence shall permit reconsideration.

## Exclusions

No keepalive, new session creation, automatic prompt replay, provider migration or change to other executors.
